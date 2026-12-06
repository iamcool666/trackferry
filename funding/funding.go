// Package funding is how far the tips have carried the native apps, and who carried them. The
// author's own service has the numbers the moment a tip arrives, and the list of partners;
// progress.json in the repository is the copy the author edits by hand. Every TrackFerry asks
// the service first, GitHub and its mirrors when the service is slow or down, keeps the last
// answer, and falls back to the copy it was built with.
package funding

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed progress.json
var builtin []byte

// Goal is one milestone: what opens when the tips reach At yuan.
type Goal struct {
	At     float64 `json:"at"`
	Title  string  `json:"title"`
	Detail string  `json:"detail,omitempty"`
}

// Progress is the file as the owner writes it.
type Progress struct {
	Raised  float64 `json:"raised"`
	Backers int     `json:"backers,omitempty"`
	Updated string  `json:"updated,omitempty"` // the day the owner last changed it, as written
	Note    string  `json:"note,omitempty"`
	Goals   []Goal  `json:"goals"`
}

// View is what the page gets: the numbers and where they came from.
type View struct {
	Progress
	From      string    `json:"from"`                 // self | github | mirror | saved | builtin
	FetchedMS int64     `json:"fetched_ms,omitempty"` // when they were read from the network
	Error     string    `json:"error,omitempty"`      // why the last read failed, when it did
	Partners  []Partner `json:"partners,omitempty"`   // who tipped, most first; kept when a read fails
}

// Partner is one person on the list. Amounts are in fen, as the service gives them.
type Partner struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Avatar  string `json:"avatar,omitempty"` // a file name for /api/about/partners/avatar/
	Message string `json:"message,omitempty"`
	Amount  int64  `json:"amount"`
	Count   int    `json:"count,omitempty"`
	FirstAt string `json:"first_at,omitempty"`
	LastAt  string `json:"last_at,omitempty"`
}

var avatarName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,79}\.(png|jpe?g|webp|gif)$`)

// ParsePartners reads and checks the service's list. A bad entry fails the whole list, so a
// broken answer never replaces a good one; an odd avatar path only loses the picture. Names
// and pictures are shown as the service gives them: whether one is masked is its call.
func ParsePartners(b []byte) ([]Partner, error) {
	var in struct {
		Items *[]Partner `json:"items"`
	}
	if err := json.Unmarshal(b, &in); err != nil || in.Items == nil {
		return nil, errors.New("名单不是合法的 JSON")
	}
	items := *in.Items
	if len(items) > 2000 { // kept in the service's order, the most first
		items = items[:2000]
	}
	out := make([]Partner, 0, len(items))
	for i, p := range items {
		if p.Amount < 0 || p.Amount > 1e10 || p.Count < 0 || utf8.RuneCountInString(p.Name) > 40 || utf8.RuneCountInString(p.Message) > 200 ||
			len(p.FirstAt) > 40 || len(p.LastAt) > 40 {
			return nil, fmt.Errorf("名单第 %d 位不对", i+1)
		}
		name, ok := strings.CutPrefix(p.Avatar, "/avatars/")
		if !ok || !avatarName.MatchString(name) {
			name = ""
		}
		p.Avatar = name
		out = append(out, p)
	}
	return out, nil
}

// Parse reads and checks a progress file: a mistyped edit on GitHub must not break the page.
func Parse(b []byte) (Progress, error) {
	var p Progress
	d := json.NewDecoder(bytes.NewReader(b))
	if err := d.Decode(&p); err != nil {
		return p, errors.New("进度文件不是合法的 JSON")
	}
	switch {
	case p.Raised < 0 || p.Raised > 1e8:
		return p, errors.New("raised 不对")
	case p.Backers < 0 || p.Backers > 1e6:
		return p, errors.New("backers 不对")
	case len(p.Goals) == 0 || len(p.Goals) > 6:
		return p, errors.New("goals 要有 1 到 6 个")
	case utf8.RuneCountInString(p.Note) > 140 || utf8.RuneCountInString(p.Updated) > 20:
		return p, errors.New("note 或 updated 太长")
	}
	last := 0.0
	for i, g := range p.Goals {
		if g.At <= last || g.At > 1e8 || g.Title == "" || utf8.RuneCountInString(g.Title) > 24 || utf8.RuneCountInString(g.Detail) > 80 {
			return p, fmt.Errorf("第 %d 个目标不对：金额要从小到大，标题不能空", i+1)
		}
		last = g.At
	}
	return p, nil
}

// Builtin is the copy this build carries.
func Builtin() Progress {
	p, err := Parse(builtin)
	if err != nil {
		panic("funding: built-in progress.json: " + err.Error())
	}
	return p
}

// Self is the author's service. It is asked first and waited for up to SelfWait; GitHub and
// the mirrors are asked at the same time, so a slow or dead service costs at most that wait.
// "" leaves it out.
var Self = "https://tfapi.iuio.de/add55890"

// SelfWait is how long an answer from GitHub or a mirror waits for the service to answer.
var SelfWait = 3 * time.Second

// Places the hand-edited copy is read from: GitHub itself, then jsDelivr's mirrors of it, which
// often answer where GitHub does not. All are asked at once; the first good answer is used.
var Places = []struct{ From, URL string }{
	{"github", "https://raw.githubusercontent.com/madrays/trackferry/main/funding/progress.json"},
	{"mirror", "https://cdn.jsdelivr.net/gh/madrays/trackferry@main/funding/progress.json"},
	{"mirror", "https://fastly.jsdelivr.net/gh/madrays/trackferry@main/funding/progress.json"},
	{"mirror", "https://testingcf.jsdelivr.net/gh/madrays/trackferry@main/funding/progress.json"},
}

// Fresh is how long a read is used before the network is asked again.
const Fresh = 20 * time.Minute

// Keeper reads the progress and keeps the last good answer, in memory and in File.
type Keeper struct {
	Client  *http.Client // the update checker's: it goes through the update proxy
	Enabled bool         // false: never asks the network (update checks are off)
	File    string       // where the last good answer is kept; "" keeps none. Pictures go beside it.
	Log     *slog.Logger

	mu     sync.Mutex
	view   *View
	asked  time.Time
	self   bool // the service has answered, now or before a restart
	asking chan struct{}
}

type saved struct {
	Progress  Progress  `json:"progress"`
	From      string    `json:"from"`
	FetchedMS int64     `json:"fetched_ms"`
	Partners  []Partner `json:"partners,omitempty"`
	Self      bool      `json:"self,omitempty"` // the service has answered at least once
}

// Get returns the progress, reading it again when the last read is older than Fresh. A read
// that fails returns the last good answer, or the built-in copy.
func (k *Keeper) Get(ctx context.Context) View {
	k.mu.Lock()
	if k.asking == nil {
		k.asking = make(chan struct{}, 1)
	}
	if k.view == nil {
		k.view = k.load()
	}
	v := *k.view
	due := k.Enabled && k.Client != nil && time.Since(k.asked) >= Fresh
	k.mu.Unlock()
	if !due {
		return v
	}
	select {
	case k.asking <- struct{}{}:
	default:
		return v // another request is reading it now
	}
	defer func() { <-k.asking }()
	var partners []Partner
	var listed error
	done := make(chan struct{})
	go func() {
		defer close(done)
		partners, listed = k.partners(ctx)
	}()
	got, from, err := k.read(ctx)
	<-done
	k.mu.Lock()
	defer k.mu.Unlock()
	k.asked = time.Now()
	if err == nil && from != "self" && k.self {
		// The service has answered before and the copies on GitHub are no longer kept by
		// hand, so what it last said is newer than they are: keep that until it is back.
		err = errors.New("实时服务暂时连不上")
	}
	if listed == nil {
		k.view.Partners = partners
	} else if k.Log != nil && Self != "" {
		k.Log.Warn("同路人名单　读不到，用上次的", "原因", listed.Error())
	}
	if err != nil {
		if k.Log != nil {
			k.Log.Warn("赞赏进度　读不到，用上次的", "原因", err.Error())
		}
		k.view.Error = err.Error()
		if listed == nil {
			k.save()
		}
		return *k.view
	}
	k.self = k.self || from == "self"
	k.view = &View{Progress: got, From: from, FetchedMS: time.Now().UnixMilli(), Partners: k.view.Partners}
	k.save()
	return *k.view
}

func (k *Keeper) load() *View {
	if k.File != "" {
		if b, err := os.ReadFile(k.File); err == nil {
			var s saved
			if json.Unmarshal(b, &s) == nil {
				k.self = s.Self || s.From == "self"
				if s.From == "builtin" { // only the list was ever read: this build's numbers
					return &View{Progress: Builtin(), From: "builtin", Partners: s.Partners}
				}
				if p, err := Parse(mustJSON(s.Progress)); err == nil {
					return &View{Progress: p, From: "saved", FetchedMS: s.FetchedMS, Partners: s.Partners}
				}
			}
		}
	}
	return &View{Progress: Builtin(), From: "builtin"}
}

func (k *Keeper) save() {
	if k.File == "" {
		return
	}
	b := mustJSON(saved{Progress: k.view.Progress, From: k.view.From, FetchedMS: k.view.FetchedMS, Partners: k.view.Partners, Self: k.self})
	_ = os.MkdirAll(filepath.Dir(k.File), 0o700)
	tmp := k.File + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, k.File)
	}
}

func (k *Keeper) read(ctx context.Context) (Progress, string, error) {
	// Asked all at once. The service's answer is the one wanted; a good answer from GitHub or a
	// mirror is used when the service has failed or has not answered within SelfWait.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type answer struct {
		p    Progress
		from string
		err  error
	}
	asked := len(Places)
	got := make(chan answer, asked+1)
	ask := func(from, u string) {
		x, err := k.fetch(ctx, u)
		got <- answer{x, from, err}
	}
	for _, p := range Places {
		go ask(p.From, p.URL)
	}
	selfPending := Self != ""
	var wait <-chan time.Time
	if selfPending {
		asked++
		go ask("self", Self+"/progress.json")
		t := time.NewTimer(SelfWait)
		defer t.Stop()
		wait = t.C
	}
	var spare *answer
	var last error
	for asked > 0 {
		select {
		case a := <-got:
			asked--
			switch {
			case a.from == "self" && a.err == nil:
				return a.p, a.from, nil
			case a.from == "self":
				selfPending, last = false, a.err
			case a.err != nil:
				last = a.err
			case spare == nil:
				spare = &a
			}
		case <-wait:
			selfPending, wait = false, nil
		}
		if spare != nil && !selfPending {
			return spare.p, spare.from, nil
		}
	}
	if spare != nil {
		return spare.p, spare.from, nil
	}
	return Progress{}, "", last
}

func (k *Keeper) fetch(ctx context.Context, u string) (Progress, error) {
	b, err := k.get(ctx, u, 64<<10)
	if err != nil {
		return Progress{}, err
	}
	return Parse(b)
}

// partners reads the list from the service. Only the service has one.
func (k *Keeper) partners(ctx context.Context) ([]Partner, error) {
	if Self == "" {
		return nil, errors.New("没有名单服务")
	}
	b, err := k.get(ctx, Self+"/partners", 1<<20)
	if err != nil {
		return nil, err
	}
	return ParsePartners(b)
}

func (k *Keeper) get(ctx context.Context, u string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "trackferry")
	req.Header.Set("Cache-Control", "no-cache")
	res, err := k.Client.Do(req)
	if err != nil {
		return nil, errors.New("连不上")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("返回 %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, errors.New("没读完")
	}
	if int64(len(b)) > limit {
		return nil, errors.New("太大")
	}
	return b, nil
}

// ErrNoAvatar is a picture that is not on the list, not saved and cannot be fetched.
var ErrNoAvatar = errors.New("没有这张头像")

// Avatar returns a partner's picture and its type. A picture is saved beside File once
// fetched; its name carries a hash of it, so a saved one is never stale and is served
// whether or not the service can be reached.
func (k *Keeper) Avatar(ctx context.Context, name string) ([]byte, string, error) {
	if !avatarName.MatchString(name) {
		return nil, "", ErrNoAvatar
	}
	var file string
	if k.File != "" {
		file = filepath.Join(filepath.Dir(k.File), "partners", name)
		if b, err := os.ReadFile(file); err == nil {
			return b, http.DetectContentType(b), nil
		}
	}
	k.mu.Lock()
	listed := false
	if k.view != nil {
		for _, p := range k.view.Partners {
			listed = listed || p.Avatar == name
		}
	}
	k.mu.Unlock()
	if !listed || !k.Enabled || k.Client == nil || Self == "" {
		return nil, "", ErrNoAvatar
	}
	b, err := k.get(ctx, Self+"/avatars/"+name, 1<<20)
	if err != nil {
		return nil, "", err
	}
	kind := http.DetectContentType(b)
	if !strings.HasPrefix(kind, "image/") {
		return nil, "", ErrNoAvatar
	}
	if file != "" && os.MkdirAll(filepath.Dir(file), 0o700) == nil {
		tmp := file + ".tmp"
		if os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, file)
		}
	}
	return b, kind, nil
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

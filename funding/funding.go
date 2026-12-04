// Package funding is how far the tips have carried the native apps. The numbers live in
// progress.json in the repository: the owner edits them on GitHub, every TrackFerry reads them
// from there (or a mirror), keeps the last answer, and falls back to the copy it was built with.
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
	From      string `json:"from"`                 // github | mirror | saved | builtin
	FetchedMS int64  `json:"fetched_ms,omitempty"` // when they were read from the network
	Error     string `json:"error,omitempty"`      // why the last read failed, when it did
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

// Places the file is read from, in order: GitHub itself, then jsDelivr's mirrors of it, which
// often answer where GitHub does not.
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
	File    string       // where the last good answer is kept; "" keeps none
	Log     *slog.Logger

	mu     sync.Mutex
	view   *View
	asked  time.Time
	asking chan struct{}
}

type saved struct {
	Progress  Progress `json:"progress"`
	From      string   `json:"from"`
	FetchedMS int64    `json:"fetched_ms"`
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
	got, from, err := k.read(ctx)
	k.mu.Lock()
	defer k.mu.Unlock()
	k.asked = time.Now()
	if err != nil {
		if k.Log != nil {
			k.Log.Warn("赞赏进度　读不到，用上次的", "原因", err.Error())
		}
		k.view.Error = err.Error()
		return *k.view
	}
	k.view = &View{Progress: got, From: from, FetchedMS: time.Now().UnixMilli()}
	k.save()
	return *k.view
}

func (k *Keeper) load() *View {
	if k.File != "" {
		if b, err := os.ReadFile(k.File); err == nil {
			var s saved
			if json.Unmarshal(b, &s) == nil {
				if p, err := Parse(mustJSON(s.Progress)); err == nil {
					return &View{Progress: p, From: "saved", FetchedMS: s.FetchedMS}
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
	b := mustJSON(saved{Progress: k.view.Progress, From: k.view.From, FetchedMS: k.view.FetchedMS})
	_ = os.MkdirAll(filepath.Dir(k.File), 0o700)
	tmp := k.File + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, k.File)
	}
}

func (k *Keeper) read(ctx context.Context) (Progress, string, error) {
	// Asked all at once: the first good answer wins, so a blocked GitHub costs no extra wait.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type answer struct {
		p    Progress
		from string
		err  error
	}
	got := make(chan answer, len(Places))
	for _, p := range Places {
		go func() {
			x, err := k.fetch(ctx, p.URL)
			got <- answer{x, p.From, err}
		}()
	}
	var last error
	for range Places {
		a := <-got
		if a.err == nil {
			return a.p, a.from, nil
		}
		last = a.err
	}
	return Progress{}, "", last
}

func (k *Keeper) fetch(ctx context.Context, u string) (Progress, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return Progress{}, err
	}
	req.Header.Set("User-Agent", "trackferry")
	req.Header.Set("Cache-Control", "no-cache")
	res, err := k.Client.Do(req)
	if err != nil {
		return Progress{}, errors.New("连不上 GitHub 和镜像")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Progress{}, fmt.Errorf("返回 %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return Progress{}, errors.New("没读完")
	}
	return Parse(b)
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// Package routing decides who plays a request: the local library, an online platform, or
// Xiao AI. Every layer's answer is kept, so a decision can be explained afterwards.
package routing

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"slices"
	"strings"
	"time"

	"trackferry/internal/intent"
	"trackferry/internal/library"
	"trackferry/internal/live"
	"trackferry/internal/names"
	"trackferry/internal/online"
	"trackferry/internal/store"
)

// Decisions.
const (
	Local  = "local"
	Online = "online"
	Native = "native"
)

// QueueSong is a member of a singer's mixed local and online playback queue.
type QueueSong struct {
	Online     string
	Title      string
	Artist     string
	Cover      string
	DurationMS int64
}

// Candidate is one song a layer considered.
type Candidate struct {
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Detail     string `json:"detail,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
	Cover      string `json:"cover,omitempty"`
}

// Layer is one stop on the way.
type Layer struct {
	Name       string      `json:"name"` // library | kuwo | kugou | migu | netease | xiaomi
	State      string      `json:"state"`
	Opinion    bool        `json:"opinion,omitempty"` // only asked who sang it first, not for audio
	MS         int64       `json:"ms"`
	Detail     string      `json:"detail,omitempty"`
	Candidates []Candidate `json:"candidates"`
}

// Route is a decision.
type Route struct {
	Preview    bool     `json:"preview"` // watch-only: nothing was played
	Decision   string   `json:"decision"`
	Reason     string   `json:"reason,omitempty"` // why Xiao AI keeps it
	Source     string   `json:"source,omitempty"` // library | kuwo | kugou | migu | netease
	Title      string   `json:"title,omitempty"`
	Artist     string   `json:"artist,omitempty"`
	Path       string   `json:"path,omitempty"`
	TrackID    int64    `json:"track_id,omitempty"`
	Online     string   `json:"online,omitempty"` // key of the online song, to play it again
	Cover      string   `json:"cover,omitempty"`
	Album      string   `json:"album,omitempty"`
	// Platform and PlatformName say which platform an online song came from, for the page.
	Platform     string `json:"platform,omitempty"`
	PlatformName string `json:"platform_name,omitempty"`
	DurationMS int64    `json:"duration_ms,omitempty"`
	List       string   `json:"list,omitempty"`   // the list that plays on after it
	Others     []string `json:"others,omitempty"` // other singers of the same title in the library
	Basis      []Fact   `json:"basis,omitempty"`
	Layers     []Layer  `json:"layers"`
	MS         int64    `json:"ms"`

	match *library.Match
	found *online.Found
	asked string
	queue       []int64
	order       []int64
	onlineQueue []QueueSong
}

// Match is the local file chosen, if any.
func (r *Route) Match() *library.Match { return r.match }

// Found is the online song chosen, if any.
func (r *Route) Found() *online.Found { return r.found }

// Asked names the request the online song answers; the cache remembers it.
func (r *Route) Asked() string { return r.asked }

// askedKey is the same for requests that mean the same song.
func askedKey(in intent.Intent, query string) string {
	return names.Norm(in.Title) + "|" + names.Norm(in.Artist) + "|" + strings.Join(names.Versions(query), ",")
}

// Router is safe for concurrent use.
type Router struct {
	Library *library.Library
	Online  *online.Service // nil: no online layer
	// Cached returns the song kept from the last time this was asked; optional.
	Cached func(asked string) *online.Found
	// Lists reads the lists of 飞牛音乐; optional.
	Lists Lists
	Log   *slog.Logger
	// Openable reports whether a local file can be read right now (nil: assume so).
	Openable func(rel string) bool
}

// Preference keys.
const settingPrefix = "source."
const settingOrder = "source.order"

// LoadSettings applies a stored order and the stored source switches.
func (r *Router) LoadSettings(ctx context.Context, st *store.Store) {
	// The order first: it decides which platform is tried before the others.
	if v, err := st.Setting(ctx, settingOrder); err == nil && v != "" {
		var names []string
		for _, n := range strings.Split(v, ",") {
			if n = strings.TrimSpace(n); n != "" {
				names = append(names, n)
			}
		}
		r.Online.SetOrder(names)
	}
	for _, h := range r.health() {
		if v, err := st.Setting(ctx, settingPrefix+h.Source); err == nil && v != "" {
			r.Online.SetEnabled(h.Source, v == "on")
		}
	}
	if r.Online != nil {
		if v, err := st.Setting(ctx, qualitySetting); err == nil && v != "" {
			// Preserve the meaning of settings saved by older two-tier versions.
			switch v {
			case "high":
				v = string(online.HiRes)
			case "standard":
				v = string(online.MP3128)
			}
			r.Online.SetQuality(online.Quality(v))
		}
	}
}

const qualitySetting = "online.quality"

// SetQuality changes the online audio quality and remembers it; false for a value that is not one.
func (r *Router) SetQuality(ctx context.Context, st *store.Store, q online.Quality) (bool, error) {
	if r.Online == nil || !r.Online.SetQuality(q) {
		return false, nil
	}
	return true, st.SetSetting(ctx, qualitySetting, string(q))
}

// Quality is the online audio quality asked for first.
func (r *Router) Quality() online.Quality {
	if r.Online == nil {
		return online.HiRes
	}
	return r.Online.Quality()
}

// SetSourceOrder stores the order the platforms are asked in and applies it at once.
func (r *Router) SetSourceOrder(ctx context.Context, st *store.Store, names []string) error {
	if r.Online == nil {
		return nil
	}
	r.Online.SetOrder(names)
	return st.SetSetting(ctx, settingOrder, strings.Join(names, ","))
}


// SetSource switches an online source and remembers it.
func (r *Router) SetSource(ctx context.Context, st *store.Store, name string, on bool) (bool, error) {
	if r.Online == nil || !r.Online.SetEnabled(name, on) {
		return false, nil
	}
	v := "off"
	if on {
		v = "on"
	}
	return true, st.SetSetting(ctx, settingPrefix+name, v)
}

func (r *Router) health() []online.Health {
	if r.Online == nil {
		return nil
	}
	return r.Online.Health()
}

func Readings(in intent.Intent) []online.Reading {
	out := []online.Reading{{Title: in.Title, Artist: in.Artist}}
	if in.Artist != "" {
		// "我的天空" was split at 的; the whole phrase may be the title.
		return append(out, online.Reading{Title: in.Artist + "的" + in.Title})
	}
	if f := strings.Fields(in.Title); len(f) > 1 {
		a, b := strings.Join(f[:len(f)-1], " "), f[len(f)-1]
		out = []online.Reading{{Title: b, Artist: a}, {Title: a, Artist: b}, {Title: in.Title}}
		if len(f) > 2 {
			out = append(out[:2], online.Reading{Title: strings.Join(f[1:], " "), Artist: f[0]}, online.Reading{Title: in.Title})
		}
	}
	// No space to split on, and the whole phrase reads as a title: "岛岛的风的轮廓" is 岛岛's
	// 风的轮廓. Every 的 is tried, the longest singer name first, and the plain title last.
	if len(out) == 1 {
		rs := []rune(in.Title)
		var readings []online.Reading
		for i := 1; i < len(rs)-1; i++ {
			if rs[i] != '的' {
				continue
			}
			artist, title := string(rs[:i]), string(rs[i+1:])
			if len([]rune(artist)) < 1 || len([]rune(title)) < 1 {
				continue
			}
			readings = append(readings, online.Reading{Title: title, Artist: artist})
		}
		slices.Reverse(readings) // longest singer name first
		out = append(readings, out...)
	}
	return out
}


// Decide routes a recognised command.
func (r *Router) Decide(ctx context.Context, in intent.Intent, query string) *Route {
	start := time.Now()
	tr := live.From(ctx)
	rt := &Route{Decision: Native, Layers: []Layer{}}
	version := in.Kind == intent.KindVersion // "another version" must not find the same one
	rt.Because("听成", "%s", Heard(query, in))
	defer func() {
		final := Layer{Name: "xiaomi", State: online.StateSkipped, Candidates: []Candidate{}}
		if rt.Decision == Native {
			final.State = online.StateHit
		}
		rt.Layers = append(rt.Layers, final)
		rt.MS = time.Since(start).Milliseconds()
		tr.Route(*rt)
	}()
	switch in.Kind {
	case intent.KindControl:
		rt.Reason = "播放控制由小爱处理"
		return rt
	case intent.KindArtist, intent.KindRandom:
		// "范特西的专辑" may be an album by its name.
		if in.Kind == intent.KindArtist && strings.Contains(query, "专辑") && len(r.Library.ArtistIDs(in.Artist)) == 0 {
			if as := r.Library.FindAlbums(in.Artist, ""); len(as) > 0 {
				r.album(rt, intent.Intent{Kind: intent.KindList, Control: intent.ListAlbum, Title: in.Artist}, 0)
				tr.Layer("library", rt.Layers[0])
				return rt
			}
		}
		r.pick(ctx, rt, in)
		tr.Layer("library", rt.Layers[0])
		return rt
	case intent.KindList:
		if in.Control == intent.ListAlbum {
			prev, _ := ctx.Value(prevKey{}).(Previous)
			r.album(rt, in, prev.Track)
			tr.Layer("library", rt.Layers[0])
			return rt
		}
		tr.Layer("library", Layer{Name: "library", State: online.StateAsking, Candidates: []Candidate{}})
		r.list(ctx, rt, in)
		tr.Layer("library", rt.Layers[0])
		return rt
	case intent.KindVersion:
		prev, _ := ctx.Value(prevKey{}).(Previous)
		if prev.Title != "" {
			// Normalize a possibly misheard singer against the library's known
			// alternate performers before filtering local and online candidates.
			// For example, "信乐队" should resolve to the indexed "信乐团".
			if normalized, ok := r.version(ctx, in, query); ok {
				in = normalized
			}
			r.versionRoute(ctx, rt, in, query, prev)
			return rt
		}
		var ok bool
		if in, ok = r.version(ctx, in, query); !ok {
			if prev.Title != "" && r.Online != nil {
				found, outs := r.Online.FindOtherVersion(ctx, prev.Title, prev.Tried, "")
				for _, o := range outs {
					rt.Layers = append(rt.Layers, layer(o))
				}
				if found != nil {
					rt.takeOnline(found)
					rt.Because("选它", "按已配置音源优先级，找到第一个可播放的不同版本")
					return rt
				}
			}
			rt.Reason = "没有别的版本"
			return rt
		}
		rt.Because("改成找", "%s", strings.TrimSpace(strings.Join([]string{in.Artist, in.Title}, " ")))
		if in.Kind == intent.KindArtist {
			r.pick(ctx, rt, in)
			tr.Layer("library", rt.Layers[0])
			return rt
		}
	case intent.KindSong:
	default:
		rt.Reason = "不是点歌"
		return rt
	}
	tr.Layer("library", Layer{Name: "library", State: online.StateAsking, Candidates: []Candidate{}})
	hit, rivals := r.local(rt, in, query)
	tr.Layer("library", rt.Layers[0])
	if hit {
		return rt
	}
	misheard := 0
	if len(rivals) == 0 && !version {
		misheard = r.misheard(in, query)
	}
	// A single near match by the named singer is almost certainly what was meant; do not
	// spend a full online search round-trip before playing a local file.
	if misheard == 1 && r.near(rt, in, query) {
		rt.Because("不问线上", "曲库里只有这一首差一个字，歌手也对得上")
		tr.Layer("library", rt.Layers[0])
		return rt
	}
	if len(rivals) > 0 && (r.Online == nil || r.sure(rivals)) {
		r.settle(rt, rivals, nil)
		return rt
	}
	if r.Online == nil {
		if version || !r.near(rt, in, query) {
			rt.Reason = "曲库没有这首歌"
		}
		return rt
	}
	if !version {
		rt.asked = askedKey(in, query)
	}
	if rt.asked != "" && len(rivals) == 0 && r.Cached != nil {
		if f := r.Cached(rt.asked); f != nil && r.Online.Enabled(f.Candidate.Source) {
			rt.takeOnline(f)
			l := Layer{Name: rt.Source, State: online.StateHit, Detail: "以前放过，缓存里有", Candidates: []Candidate{}}
			rt.Layers = append(rt.Layers, l)
			tr.Layer(rt.Source, l)
			rt.Because("选它", "以前放过，缓存里有，不用再去找")
			return rt
		}
	}
	if len(rivals) > 0 || misheard > 0 {
		// The platforms are only asked for an opinion, or the library has what was likely meant,
		// so they get less time.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 2500*time.Millisecond)
		defer cancel()
	}
	if tr != nil {
		ctx = online.WithProgress(ctx, func(o online.Outcome) { tr.Layer(o.Source, opinion(layer(o), rivals)) })
	}
	found, outs := r.Online.Find(ctx, Readings(in), query)
	restricted, exact := false, false
	for _, o := range outs {
		restricted = restricted || o.State == online.StateRestricted
		exact = exact || o.State == online.StateRestricted && !o.Near
		rt.Layers = append(rt.Layers, opinion(layer(o), rivals))
	}
	if len(rivals) > 0 {
		if found != nil && found.Near {
			found = nil
		}
		r.settle(rt, rivals, found)
		return rt
	}
	// Nothing is as it was said: the library may have what was meant.
	if (found == nil || found.Near) && !exact && !version && r.near(rt, in, query) {
		tr.Layer("library", rt.Layers[0])
		return rt
	}
	if found != nil && found.Near {
		rt.asked = "" // a guess is not kept as the answer
	}
	if found == nil {
		rt.Reason = reason(outs, restricted)
		return rt
	}
	rt.takeOnline(found)
	rt.online(outs)
	return rt
}


// versionRoute searches the library and every enabled online source together. The local
// library has first priority; online results follow the configured source order.
func (r *Router) versionRoute(ctx context.Context, rt *Route, in intent.Intent, query string, prev Previous) {
	start := time.Now()
	rt.Because("上一首", "%s", strings.TrimSpace(prev.Title+" "+prev.Artist))
	if in.Artist != "" && names.SameArtist(in.Artist, prev.Artist) {
		rt.Reason = "当前已经是这位歌手的版本"
		rt.Because("没换版本", "%s", rt.Reason)
		return
	}

	tried := slices.Clone(prev.Tried)
	if prev.Artist != "" && !slices.ContainsFunc(tried, func(s string) bool { return names.SameArtist(s, prev.Artist) }) {
		tried = append(tried, prev.Artist)
	}
	type onlineResult struct {
		found *online.Found
		outs  []online.Outcome
	}
	var result <-chan onlineResult
	if r.Online != nil {
		ch := make(chan onlineResult, 1)
		result = ch
		go func() {
			f, outs := r.Online.FindOtherVersion(ctx, prev.Title, tried, in.Artist)
			ch <- onlineResult{found: f, outs: outs}
		}()
	}

	local := Layer{Name: "library", State: online.StateMiss, Candidates: []Candidate{}}
	matches := r.Library.Song(prev.Title, "", query).Matches
	for _, m := range matches {
		if slices.ContainsFunc(tried, func(s string) bool { return names.SameArtist(s, m.Artist) }) {
			continue
		}
		if in.Artist != "" && !names.ArtistMatch(m.Artist, in.Artist) {
			continue
		}
		local.Candidates = append(local.Candidates, Candidate{Title: m.Title, Artist: m.Artist, DurationMS: m.DurationMS, Cover: m.Cover})
		if !r.openable(m) {
			local.State, local.Detail = online.StateError, "文件暂时读不到"
			continue
		}
		local.State, local.Detail = online.StateHit, "曲库找到不同歌手的可播放版本"
		rt.take(m)
		break
	}
	local.MS = time.Since(start).Milliseconds()
	if result != nil {
		onlineFound := <-result
		for _, o := range onlineFound.outs {
			rt.Layers = append(rt.Layers, layer(o))
		}
		if rt.Decision == Native && onlineFound.found != nil {
			rt.takeOnline(onlineFound.found)
			rt.Because("选它", "曲库没有可播放的其他版本，按在线音源优先级选择第一个可播放版本")
		}
	}
	rt.Layers = append([]Layer{local}, rt.Layers...)
	if rt.Decision == Native {
		rt.Reason = "没有找到其他可播放版本"
		if local.State == online.StateError {
			rt.Reason = "曲库中的其他版本暂时无法读取，线上也没有可播放版本"
		}
		return
	}
	if rt.Decision == Local {
		rt.Because("选它", "优先使用曲库中尚未播放过的版本")
	}
	if rt.Decision == Online {
		rt.Because("选它", "按音源优先级选择第一个可播放的不同版本")
	}
}

func (rt *Route) takeOnline(f *online.Found) {
	c := f.Candidate
	rt.Decision, rt.Source, rt.Title, rt.Artist, rt.found, rt.Online = Online, c.Source, c.Title, c.Artist, f, c.Key
	// The online source keeps the picture and the words: the page fetches them by this id.
	if online.IsOnlineID(c.ID) {
		rt.Cover = c.ID
	}
	rt.Platform, rt.PlatformName = online.PlatformOf(c.ID), online.LxName(online.PlatformOf(c.ID))
	rt.DurationMS = f.Stream.Duration.Milliseconds()
	if f.Unprobed {
		rt.DurationMS = c.DurationMS // the listing's, as nothing was read to check it
	}
}
func layer(o online.Outcome) Layer {

	l := Layer{Name: o.Source, State: o.State, MS: o.MS, Detail: o.Detail, Candidates: []Candidate{}}
	for _, c := range o.Candidates {
		d := c.Why
		if d == "" && c.Restricted {
			d = "要会员"
		}
		l.Candidates = append(l.Candidates, Candidate{Title: c.Title, Artist: c.Artist, Detail: d, DurationMS: c.DurationMS, Cover: onlineCover(c.ID)})
	}
	return l
}

// opinion turns a platform's answer into who it thinks sang the song first. Whether it would
// let us play it does not matter.
func opinion(l Layer, rivals []library.Match) Layer {
	if len(rivals) == 0 {
		return l
	}
	l.Opinion, l.Detail = true, ""
	if l.State == online.StateAsking || l.State == online.StateDisabled || l.State == online.StateOpen {
		return l
	}
	if who := l.vote(rivals); who != "" {
		l.State, l.Detail = online.StateHit, "原唱是"+who
	} else if l.State != online.StateError && l.State != online.StateTimeout {
		l.State, l.Detail = online.StateMiss, "说不准原唱"
	}
	return l
}

func (l Layer) vote(rivals []library.Match) string {
	for _, c := range l.Candidates {
		for _, m := range rivals {
			if names.Norm(c.Title) == names.Norm(m.Title) && names.SameArtist(m.Artist, c.Artist) {
				return m.Artist
			}
		}
	}
	return ""
}

// sure reports that the library alone settles it: a favourite, or a singer it has far more of.
func (r *Router) sure(rivals []library.Match) bool {
	count := map[string]int{}
	for _, m := range rivals {
		if m.Favorite {
			return true
		}
		count[m.Artist] = r.Library.Count(m.Artist)
	}
	best, next := 0, 0
	for _, n := range count {
		if n > best {
			best, next = n, best
		} else if n > next {
			next = n
		}
	}
	return best >= 6 && best >= next*4
}

// settle picks one of several same-named songs in the library: the singer the platforms agree
// on, else the favourite, else the singer the library has most of. A song that is there is
// always played; the others stay listed so another can be asked for by its singer.
func (r *Router) settle(rt *Route, rivals []library.Match, found *online.Found) {
	play := func(m library.Match, why string) bool {
		if !r.openable(m) {
			return false
		}
		l := &rt.Layers[0]
		l.State, l.Detail = online.StateHit, why
		rt.Reason = ""
		rt.Because("选它", "%s", why)
		rt.take(m)
		for _, o := range rivals {
			if !names.ArtistMatch(o.Artist, m.Artist) && !slices.Contains(rt.Others, o.Artist) && len(rt.Others) < 4 {
				rt.Others = append(rt.Others, o.Artist)
			}
		}
		return true
	}
	for _, l := range rt.Layers {
		if !l.Opinion {
			continue
		}
		if who := l.vote(rivals); who != "" {
			for _, m := range rivals {
				if m.Artist == who && play(m, "同名歌曲，原唱是"+who) {
					return
				}
			}
		}
	}
	if found != nil {
		for _, m := range rivals {
			if names.SameArtist(m.Artist, found.Candidate.Artist) && play(m, "同名歌曲，线上公认是"+m.Artist) {
				return
			}
		}
	}
	order := slices.Clone(rivals)
	// Versions and formats first decide, then how much of the singer is in the library.
	slices.SortStableFunc(order, func(a, b library.Match) int {
		if a.Favorite != b.Favorite {
			if a.Favorite {
				return -1
			}
			return 1
		}
		if x, y := a.Score/10, b.Score/10; x != y {
			return x - y
		}
		return r.Library.Count(b.Artist) - r.Library.Count(a.Artist)
	})
	for i, m := range order[:min(4, len(order))] {
		why := "没有更多依据"
		if i == 0 && len(order) > 1 {
			o := order[1]
			switch {
			case m.Favorite && !o.Favorite:
				why = "你收藏了它"
			case m.Score/10 != o.Score/10:
				why = "歌名或版本更贴近你说的"
			default:
				if n, k := r.Library.Count(m.Artist), r.Library.Count(o.Artist); n > k {
					why = fmt.Sprintf("曲库里 %d 首，比%s的 %d 首多", n, o.Artist, k)
				}
			}
		}
		if play(m, "几位歌手都唱过，先放"+m.Artist+"的："+why) {
			return
		}
	}
	rt.Layers[0].State, rt.Layers[0].Detail = online.StateError, "文件暂时读不到"
	rt.Reason = "曲库里的文件暂时读不到"
}

func reason(outs []online.Outcome, restricted bool) string {
	n := map[string]int{}
	for _, o := range outs {
		n[o.State]++
	}
	switch {
	case restricted:
		return "曲库没有，线上只有会员或试听版本"
	case n[online.StateDisabled] == len(outs):
		return "曲库没有，线上音源都关着"
	case n[online.StateMiss] == len(outs):
		return "曲库和线上都没有这首歌"
	case n[online.StateMiss] > 0:
		return "曲库没有，线上没找到（有音源没答上来）"
	}
	return "曲库没有，线上音源都没答上来"
}

func (r *Router) local(rt *Route, in intent.Intent, query string) (bool, []library.Match) {
	start := time.Now()
	l := Layer{Name: "library", State: online.StateMiss, Candidates: []Candidate{}}
	defer func() { l.MS = time.Since(start).Milliseconds(); rt.Layers = append([]Layer{l}, rt.Layers...) }()
	if r.Library.Size() == 0 {
		l.State, l.Detail = online.StateError, "曲库还没有索引到歌"
		return false, nil
	}
	res, ok := library.Result{}, false
	for _, rd := range Readings(in) {
		if res = r.Library.Song(rd.Title, rd.Artist, query); len(res.Matches) > 0 {
			ok = true
			break
		}
	}
	if !ok {
		if in.Artist == "" {
			res, _, _ = r.Library.Split(in.Title, query)
		}
		if len(res.Matches) == 0 {
			// Same title by someone else explains the miss.
			if in.Artist != "" {
				if other := r.Library.Song(in.Title, "", query); len(other.Matches) > 0 {
					l.Detail = fmt.Sprintf("有《%s》，但不是%s唱的", in.Title, in.Artist)
					l.Candidates = show(other.Matches)
				}
			}
			if l.Detail == "" {
				l.Detail = fmt.Sprintf("%d 首里没有歌名叫《%s》的", r.Library.Size(), in.Title)
			}
			return false, nil
		}
	}
	l.Candidates = show(res.Matches)
	if res.Ambiguous {
		l.State = online.StateAmbiguous
		l.Detail = "同名歌曲：" + strings.Join(res.Artists[:min(4, len(res.Artists))], "、")
		return false, res.Matches
	}
	for _, m := range res.Matches[:min(3, len(res.Matches))] {
		if !r.openable(m) {
			l.Detail = "文件暂时读不到"
			continue
		}
		l.State, l.Detail = online.StateHit, ""
		rt.Because("选它", "%s", chose(m, res.Matches, query))
		rt.take(m)
		return true, nil
	}
	l.State = online.StateError
	return false, nil
}

// near plays the song of the library that was meant, if a character of it was misheard.
func (r *Router) near(rt *Route, in intent.Intent, query string) bool {
	start := time.Now()
	for _, rd := range Readings(in) {
		res := r.Library.Near(rd.Title, rd.Artist, query)
		if len(res.Matches) == 0 {
			continue
		}
		was, basis := rt.Layers[0], len(rt.Basis)
		rt.Layers[0].Candidates = show(res.Matches)
		if res.Ambiguous {
			for i := range rt.Layers {
				rt.Layers[i].Opinion = false
			}
		}
		r.settle(rt, res.Matches, nil)
		if rt.Decision != Local {
			rt.Layers[0], rt.Basis, rt.Reason = was, rt.Basis[:basis], ""
			continue
		}
		why := "按听错一个字，放" + strings.TrimSpace(rt.Artist+"的《"+rt.Title+"》")
		rt.Layers[0].MS += time.Since(start).Milliseconds()
		rt.Layers[0].Detail = why
		rt.Basis = append(rt.Basis[:basis], Fact{"选它", why})
		rt.asked = ""
		return true
	}
	return false
}


 // misheard tells what the library has a character off what was said: 0 nothing, 1 a single
 // song by the singer that was named, 2 something less certain.
func (r *Router) misheard(in intent.Intent, query string) int {
	uncertain := false
	for i, rd := range Readings(in) {
		res := r.Library.Near(rd.Title, rd.Artist, query)
		if len(res.Matches) == 0 {
			continue
		}
		if i > 0 || in.Artist == "" || res.Ambiguous {
			uncertain = true
			continue
		}
		title := names.Norm(res.Matches[0].Title)
		singleSinger := true
		for _, m := range res.Matches {
			// Copies of one song in other formats are still the one song.
			if names.Norm(m.Title) != title || !names.CreditNear(m.Artist, in.Artist) {
				singleSinger = false
				break
			}
		}
		if singleSinger {
			return 1
		}
		uncertain = true
	}
	if uncertain {
		return 2
	}
	return 0
}

func (r *Router) openable(m library.Match) bool {
	return r.Openable == nil || r.Openable(m.Path)
}

func (rt *Route) take(m library.Match) {
	rt.Decision, rt.Source, rt.Title, rt.Artist, rt.Path, rt.DurationMS, rt.match = Local, "library", m.Title, m.Artist, m.Path, m.DurationMS, &m
	rt.TrackID, rt.Cover, rt.Album = m.ID, m.Cover, m.Album
}

const artistQueueTarget = 20

// playableArtistIDs counts only local files that can be opened now. Unreadable indexed files
// must not make a singer's queue look full and suppress LX supplementation.
func (r *Router) playableArtistIDs(artist string) []int64 {
	all := r.Library.ArtistIDs(artist)
	ids := make([]int64, 0, len(all))
	for _, id := range all {
		if _, ok := r.Track(id); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

func (r *Router) pick(ctx context.Context, rt *Route, in intent.Intent) {
	start := time.Now()
	l := Layer{Name: "library", State: online.StateMiss, Candidates: []Candidate{}}
	if in.Kind == intent.KindArtist && len(r.Library.ArtistIDs(in.Artist)) == 0 {
		if a := r.Library.NearArtist(in.Artist); a != "" {
			rt.Because("改成找", "曲库里没有%s，按听错一个字找%s", in.Artist, a)
			in.Artist = a
		}
	}

	// Start the LX singer search before touching the local library. Both layers work
	// at the same time; the local result must not delay asking the online source.
	type artistSearch struct {
		candidates []online.Candidate
		outs       []online.Outcome
	}
	var onlineResult <-chan artistSearch
	if in.Kind == intent.KindArtist && r.Online != nil {
		ch := make(chan artistSearch, 1)
		onlineResult = ch
		go func() {
			candidates, outs := r.Online.FindArtistCandidates(ctx, in.Artist, 60)
			ch <- artistSearch{candidates: candidates, outs: outs}
		}()
	}
	type randomSearch struct {
		found     *online.Found
		outs      []online.Outcome
		candidates []online.Candidate
		cached    bool
		localOnly bool
	}
	var randomResult <-chan randomSearch
	if in.Kind == intent.KindRandom && r.Online != nil {
		ch := make(chan randomSearch, 1)
		randomResult = ch
		go func() {
			if candidates := r.Online.TakeRandomCache(); len(candidates) > 0 {
				ch <- randomSearch{candidates: candidates, cached: true}
				return
			}
			found, outs := r.Online.FindRandom(ctx, 60)
			ch <- randomSearch{found: found, outs: outs}
		}()
	}

	artistIDs := []int64{}
	if in.Kind == intent.KindArtist {
		artistIDs = r.playableArtistIDs(in.Artist)
	}
	localPlayed := false
	for range 5 {
		var m library.Match
		n := 0
		if in.Kind == intent.KindArtist {
			m, n = r.Library.Artist(in.Artist)
		} else {
			m, n = r.Library.Random()
		}
		if n == 0 {
			break
		}
		if !r.openable(m) {
			l.State, l.Detail = online.StateError, "文件暂时读不到"
			continue
		}
		l.State, l.Detail = online.StateHit, fmt.Sprintf("从 %d 首里随机", n)
		l.Candidates = show([]library.Match{m})
		rt.Because("选它", "从 %d 首里随机抽到", n)
		rt.take(m)
		localPlayed = true
		if in.Kind == intent.KindArtist {
			artistIDs = r.playableArtistIDs(in.Artist)
			if len(artistIDs) > 1 {
				rt.List, rt.queue, rt.order = in.Artist+"的歌", shuffled(artistIDs, m.ID), artistIDs
				l.Detail = fmt.Sprintf("%s的 %d 首本地歌曲，连着放", in.Artist, len(artistIDs))
				rt.Basis[len(rt.Basis)-1].Text = l.Detail
			}
		}
		break
	}

	if !localPlayed {
		rt.Reason = "曲库里没有可以随机的歌"
		if in.Kind == intent.KindArtist {
			rt.Reason = "曲库里没有" + in.Artist + "的歌"
		}
	}

	// Join the parallel LX search after the local selection has completed. The queue
	// still contains both sources, with duplicate titles removed.
	if in.Kind == intent.KindRandom && randomResult != nil {
		result := <-randomResult
		for _, o := range result.outs {
			rt.Layers = append(rt.Layers, layer(o))
		}
		if result.cached {
			pool := r.Online.OfferTemporary(result.candidates)
			if localPlayed && rand.Intn(2) != 0 {
				// Keep the local song first. The nine LX entries remain metadata-only
				// until each one is actually reached by the queue.
				result.found = &online.Found{Queue: pool}
				result.localOnly = true
			} else {
				rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
				for _, candidate := range pool {
					found, err := r.Online.Take(ctx, candidate.Key)
					if err == nil {
						found.Queue = pool
						result.found = found
						break
					}
				}
				if result.found == nil {
					// A stale or unplayable standby pool must never block the old
					// multi-source random route.
					result.found, result.outs = r.Online.FindRandom(ctx, 60)
					for _, o := range result.outs {
						rt.Layers = append(rt.Layers, layer(o))
					}
				}
			}
		}
		if result.found != nil && !result.localOnly {
			// The route may already hold the local random draw; clear its local identity
			// before replacing it with the online selection.
			rt.match, rt.TrackID, rt.Path, rt.Album = nil, 0, "", ""
			rt.Basis, rt.Others = nil, nil
			rt.takeOnline(result.found)
			rt.Reason = ""
			current := result.found.Candidate
			rt.onlineQueue = append([]QueueSong{{Online: current.Key, Title: current.Title, Artist: current.Artist,
				Cover: onlineCover(current.ID), DurationMS: current.DurationMS}},
				r.randomQueue(result.found.Queue, current.Key, 9)...)
			l.State = online.StateHit
			l.Detail = fmt.Sprintf("本地曲库与在线音源并行随机抽取，在线首播，另有 %d 首候选排队", len(rt.onlineQueue))
			l.Candidates = []Candidate{{Title: result.found.Candidate.Title, Artist: result.found.Candidate.Artist,
				DurationMS: result.found.Candidate.DurationMS, Cover: onlineCover(result.found.Candidate.ID)}}
			rt.Because("选它", "本地曲库与所有已启用在线音源并行获取候选，随机选中在线歌曲，其余可用候选加入连续队列")
		} else if result.found == nil && !localPlayed {
			rt.Reason = "本地曲库和在线音源都没有可随机播放的歌曲"
			if len(result.outs) > 0 && result.outs[0].Detail != "" {
				rt.Reason += "；" + result.outs[0].Detail
			}
		} else if result.found != nil && localPlayed {
			// Include the currently playing local song as queue slot zero. The
			// dispatcher advances from q.pos, so future online songs follow it.
			rt.queue, rt.order = []int64{rt.TrackID}, []int64{rt.TrackID}
			rt.onlineQueue = r.randomQueue(result.found.Queue, "", 9)
			l.Detail = fmt.Sprintf("本地曲库首播，另有 %d 首在线候选排队", len(rt.onlineQueue))
			rt.Because("随机来源", "本地曲库与在线音源均找到可播放歌曲，随机选中本地歌曲，在线候选加入连续队列")
		}
	}
	if in.Kind == intent.KindArtist && onlineResult != nil {
		result := <-onlineResult
		for _, o := range result.outs {
			rt.Layers = append(rt.Layers, layer(o))
		}
		if localPlayed {
			additions := r.artistQueue(result.candidates, artistIDs, artistQueueTarget-len(artistIDs))
			if len(additions) > 0 {
				if len(rt.queue) == 0 {
					rt.queue, rt.order = []int64{rt.TrackID}, []int64{rt.TrackID}
				}
				rt.List = in.Artist + "的歌"
				rt.onlineQueue = additions
				l.Detail = fmt.Sprintf("%s的 %d 首本地歌曲 + %d 首在线音源歌曲，连着放", in.Artist, len(artistIDs), len(additions))
				rt.Basis[len(rt.Basis)-1].Text = l.Detail
				rt.Because("补充歌单", "本地与在线音源并行搜索，合并成最多 %d 首的连续播放队列", artistQueueTarget)
			}
		} else if len(result.candidates) > 0 {
			ctxTake, cancel := context.WithTimeout(ctx, 2*5*time.Second)
			defer cancel()
			var found *online.Found
			for _, c := range result.candidates[:min(20, len(result.candidates))] {
				if f, err := r.Online.Take(ctxTake, c.Key); err == nil {
					found = f
					break
				}
			}
			if found != nil {
				rt.takeOnline(found)
				rt.Reason = ""
				rt.List = in.Artist + "的歌"
				rt.onlineQueue = r.artistQueue(result.candidates, nil, artistQueueTarget)
				key := found.Candidate.Key
				foundSong := QueueSong{Online: key, Title: found.Candidate.Title, Artist: found.Candidate.Artist,
					Cover: onlineCover(found.Candidate.ID), DurationMS: found.Candidate.DurationMS}
				foundAt := -1
				for i := range rt.onlineQueue {
					if rt.onlineQueue[i].Online == key {
						foundAt = i
						break
					}
				}
				if foundAt >= 0 {
					ordered := make([]QueueSong, 0, len(rt.onlineQueue))
					ordered = append(ordered, foundSong)
					ordered = append(ordered, rt.onlineQueue[:foundAt]...)
					ordered = append(ordered, rt.onlineQueue[foundAt+1:]...)
					rt.onlineQueue = ordered
				} else {
					rt.onlineQueue = append([]QueueSong{foundSong}, rt.onlineQueue...)
				}
				l.Detail = fmt.Sprintf("LX 找到 %d 首，建立在线连续播放队列", len(rt.onlineQueue))
				rt.Because("选它", "本地没有可播放歌曲，使用并行搜索到的 LX 结果")
			} else if len(result.outs) > 0 {
				rt.Reason += "；" + result.outs[0].Detail
			}
		} else if len(result.outs) > 0 && !localPlayed {
			rt.Reason += "；" + result.outs[0].Detail
		}
	}
	l.MS = time.Since(start).Milliseconds()
	rt.Layers = append([]Layer{l}, rt.Layers...)
}

// randomQueue turns the random discovery pool into temporary online queue entries.
// The currently playing online song is excluded; a local first song excludes nothing.
// RandomQueueBatch prepares the next ten LX queue entries without resolving their streams.
func (r *Router) RandomQueueBatch(ctx context.Context, limit int) []QueueSong {
	if r.Online == nil {
		return nil
	}
	candidates, err := r.Online.RandomBatch(ctx, limit)
	if err != nil {
		return nil
	}
	return r.randomQueue(candidates, "", limit)
}

func (r *Router) randomQueue(candidates []online.Candidate, excludeKey string, limit int) []QueueSong {
	if limit <= 0 {
		return nil
	}
	offered := r.Online.OfferTemporary(candidates)
	seen := map[string]bool{}
	out := make([]QueueSong, 0, min(limit, len(offered)))
	for _, c := range offered {
		if c.Key == "" || c.Key == excludeKey || c.Title == "" {
			continue
		}
		key := names.Norm(c.Title) + "|" + names.Norm(c.Artist)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, QueueSong{Online: c.Key, Title: c.Title, Artist: c.Artist,
			Cover: onlineCover(c.ID), DurationMS: c.DurationMS})
		if len(out) == limit {
			break
		}
	}
	return out
}

// artistQueue turns temporary LX candidates into queue entries, excluding songs already in the
// local library and keeping the local tracks ahead of online additions.
func (r *Router) artistQueue(candidates []online.Candidate, localIDs []int64, limit int) []QueueSong {
	if limit <= 0 {
		return nil
	}
	localTitles := make(map[string]bool, len(localIDs))
	for _, id := range localIDs {
		if m, ok := r.Library.Track(id); ok {
			localTitles[names.Norm(m.Title)] = true
		}
	}
	seen := map[string]bool{}
	out := make([]QueueSong, 0, min(limit, len(candidates)))
	for _, c := range candidates {
		title := names.Norm(c.Title)
		if c.Key == "" || title == "" || localTitles[title] || seen[title] {
			continue
		}
		seen[title] = true
		out = append(out, QueueSong{Online: c.Key, Title: c.Title, Artist: c.Artist,
			Cover: onlineCover(c.ID), DurationMS: c.DurationMS})
		if len(out) == limit {
			break
		}
	}
	return out
}

func show(ms []library.Match) []Candidate {
	out := []Candidate{}
	for _, m := range ms[:min(6, len(ms))] {
		c := Candidate{Title: m.Title, Artist: m.Artist, Detail: m.Path, DurationMS: m.DurationMS, Cover: m.Cover}
		if m.GUID != "" {
			c.Detail = m.Album
		}
		out = append(out, c)
	}
	return out
}

// JSON encodes the route for storage.
func (r *Route) JSON() []byte {
	b, _ := json.Marshal(r)
	return b
}

// Label names the song for people.
func (r *Route) Label() string {
	s := r.Title
	if r.Artist != "" {
		s = r.Artist + " - " + s
	}
	return s
}

// ForTest is an online route for other packages' tests.
func ForTest(title, artist string) *Route {
	return &Route{Decision: Online, Source: "kuwo", Title: title, Artist: artist, Layers: []Layer{}, found: &online.Found{}}
}

// onlineCover is the picture id of an online song: only a source with its own ids has one.
func onlineCover(id string) string {
	if online.IsOnlineID(id) {
		return id
	}
	return ""
}


// SongQueueExtension contains songs found after the current song has already been pushed.
type SongQueueExtension struct {
	LocalIDs []int64
	Online   []QueueSong
}

// ExtendSongQueue discovers up to 19 more songs for a 01 song-name request.
// Local songs are preferred for a local hit; online sources fill only the remaining slots.
// An online hit stays on the exact source that supplied the current song.
func (r *Router) ExtendSongQueue(ctx context.Context, rt *Route) SongQueueExtension {
	var out SongQueueExtension
	if rt == nil || rt.Artist == "" || r.Library == nil {
		return out
	}
	const maxMore = artistQueueTarget - 1
	seen := map[string]bool{}
	mark := func(title string) bool {
		key := names.Norm(title)
		if key == "" || seen[key] {
			return false
		}
		seen[key] = true
		return true
	}
	mark(rt.Title)

	switch rt.Decision {
	case Local:
		ids := r.playableArtistIDs(rt.Artist)
		var others []int64
		for _, id := range ids {
			if id == rt.TrackID {
				continue
			}
			t, ok := r.Library.Track(id)
			if !ok || !names.ArtistMatch(t.Artist, rt.Artist) || !mark(t.Title) {
				continue
			}
			others = append(others, id)
		}
		if len(others) > 0 {
			// Keep the current song first; shuffle only the songs that follow it.
			rand.Shuffle(len(others), func(i, j int) { others[i], others[j] = others[j], others[i] })
			out.LocalIDs = append(out.LocalIDs, others[:min(maxMore, len(others))]...)
		}
		remaining := maxMore - len(out.LocalIDs)
		if remaining <= 0 || r.Online == nil {
			return out
		}
		candidates, _ := r.Online.FindArtistCandidates(ctx, rt.Artist, remaining+4)
		for _, c := range candidates {
			if len(out.LocalIDs)+len(out.Online) >= maxMore {
				break
			}
			if c.Restricted || c.ID == "" || !names.ArtistMatch(c.Artist, rt.Artist) || !mark(c.Title) {
				continue
			}
			out.Online = append(out.Online, QueueSong{Online: c.Key, Title: c.Title, Artist: c.Artist,
				Cover: onlineCover(c.ID), DurationMS: c.DurationMS})
		}
	case Online:
		if r.Online == nil {
			return out
		}
		candidates := r.Online.FindArtistCandidatesFromSource(ctx, rt.Source, rt.Artist, maxMore)
		for _, c := range candidates {
			if len(out.Online) >= maxMore {
				break
			}
			if c.Restricted || c.ID == "" || !names.ArtistMatch(c.Artist, rt.Artist) || !mark(c.Title) {
				continue
			}
			out.Online = append(out.Online, QueueSong{Online: c.Key, Title: c.Title, Artist: c.Artist,
				Cover: onlineCover(c.ID), DurationMS: c.DurationMS})
		}
	}
	return out
}

package online

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"trackferry/internal/names"
)

// 放不了的歌和提前要好的下一首。
//
// 一首在线歌连同换别家找也都放不了时，记下它和原因：半天之内列表把它标成「放不了」、建队列时
// 跳过它，轮到它时也不再白等一遍。只记确定的失败（版权、试听、平台说没有音频），超时、连不上、
// 限流这类说不准的不记。打开一个平台时全部忘掉，那时可能就有了。
//
// 一首在线歌开始放时，后台先把它在列表里的下一首要好：能放的话轮到它时直接用，放不了的话提前
// 记下来，再往后看一首。

// deadFor is how long a song that could not be had is not tried again by itself.
const deadFor = 12 * time.Hour

// readyFor is how long an address got ahead of time is used: well within what platforms give.
const readyFor = 8 * time.Minute

// aheadMost is how many songs that cannot be had a lookahead steps over at most.
const aheadMost = 3

// followMost bounds the songs whose next one is known.
const followMost = 20000

// ErrUnplayable is a song found not to play a short while ago.
var ErrUnplayable = errors.New("这首放不了")

type deadMark struct {
	until time.Time
	why   string
}

// deadError is the error of a song found not to play: its message is why.
type deadError struct{ why string }

func (e deadError) Error() string        { return e.why }
func (e deadError) Is(target error) bool { return target == ErrUnplayable }

// takeError keeps what went wrong under the message for people.
type takeError struct {
	msg string
	err error
}

func (e takeError) Error() string { return e.msg }
func (e takeError) Unwrap() error { return e.err }

// ErrSourceOff is a song whose platform is switched off.
var ErrSourceOff = errors.New("这个音源关着")

// Want is a song of a list, in the order it plays.
type Want struct {
	Key, Title, Artist string
}

type ready struct {
	at time.Time
	f  *Found
}

type ahead struct {
	mu     sync.Mutex
	dead   map[string]deadMark
	next   map[string]Want
	ready  map[string]ready
	asking map[string]bool
}

func nameMark(title, artist string) string {
	if strings.TrimSpace(title) == "" {
		return ""
	}
	return "name\x00" + names.Norm(title) + "\x00" + names.Norm(artist)
}

// Dead says why a song does not play, when it was found so in the last half day: by its key, or
// by its title and singer after every platform was asked for them.
func (s *Service) Dead(key, title, artist string) (string, bool) {
	a := &s.ahead
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for _, k := range []string{key, nameMark(title, artist)} {
		if k == "" {
			continue
		}
		if m, ok := a.dead[k]; ok {
			if now.Before(m.until) {
				return m.why, true
			}
			delete(a.dead, k)
		}
	}
	if t, ar, ok := ByName(key); ok {
		if m, ok := a.dead[nameMark(t, ar)]; ok && now.Before(m.until) {
			return m.why, true
		}
	}
	return "", false
}

func (s *Service) markDead(key, title, artist, why string) {
	a := &s.ahead
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dead == nil {
		a.dead = map[string]deadMark{}
	}
	if len(a.dead) > followMost {
		clear(a.dead)
	}
	m := deadMark{until: time.Now().Add(deadFor), why: why}
	a.dead[key] = m
	if t, ar, ok := ByName(key); ok {
		title, artist = t, ar
	}
	if n := nameMark(title, artist); n != "" {
		a.dead[n] = m
	}
	delete(a.ready, key)
	s.log.Info("音源　记下放不了的歌", "歌名", title, "歌手", artist, "原因", why)
}

func (s *Service) clearDead(key, title, artist string) {
	a := &s.ahead
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.dead, key)
	if t, ar, ok := ByName(key); ok {
		title, artist = t, ar
	}
	if n := nameMark(title, artist); n != "" {
		delete(a.dead, n)
	}
}

// forgetDead forgets every song found not to play: a platform switched on may have them.
func (s *Service) forgetDead() {
	a := &s.ahead
	a.mu.Lock()
	clear(a.dead)
	a.mu.Unlock()
}

// Follow says what plays after what: songs in the order a list plays them, so that while one
// plays the next is got ready.
func (s *Service) Follow(order []Want) {
	a := &s.ahead
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.next == nil || len(a.next)+len(order) > followMost {
		a.next = map[string]Want{}
	}
	for i := 0; i+1 < len(order); i++ {
		if order[i].Key != "" && order[i+1].Key != "" && order[i].Key != order[i+1].Key {
			a.next[order[i].Key] = order[i+1]
		}
	}
}

// readyOne is the address of key got ahead of time, once.
func (s *Service) readyOne(key string) *Found {
	a := &s.ahead
	a.mu.Lock()
	defer a.mu.Unlock()
	r, ok := a.ready[key]
	if !ok {
		return nil
	}
	delete(a.ready, key)
	if time.Since(r.at) > readyFor {
		return nil
	}
	return r.f
}

// Ahead gets the song after key ready in the background: the one a list plays next.
func (s *Service) Ahead(key string) { s.ahead1(key, aheadMost) }

func (s *Service) ahead1(key string, left int) {
	if left <= 0 {
		return
	}
	a := &s.ahead
	a.mu.Lock()
	w, ok := a.next[key]
	if ok {
		r, have := a.ready[w.Key]
		if a.asking[w.Key] || have && time.Since(r.at) < readyFor/2 {
			ok = false
		}
	}
	if ok {
		if a.asking == nil {
			a.asking = map[string]bool{}
		}
		a.asking[w.Key] = true
	}
	a.mu.Unlock()
	if !ok {
		return
	}
	go func() {
		defer func() {
			a.mu.Lock()
			delete(a.asking, w.Key)
			a.mu.Unlock()
		}()
		if _, dead := s.Dead(w.Key, w.Title, w.Artist); dead {
			s.ahead1(w.Key, left-1)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		f, err := s.takeOr(ctx, w.Key, w.Title, w.Artist, false)
		switch {
		case err == nil:
			a.mu.Lock()
			if a.ready == nil {
				a.ready = map[string]ready{}
			}
			for k, r := range a.ready {
				if time.Since(r.at) > readyFor {
					delete(a.ready, k)
				}
			}
			a.ready[w.Key] = ready{at: time.Now(), f: f}
			a.mu.Unlock()
		case errors.Is(err, ErrUnplayable):
			s.ahead1(w.Key, left-1) // found not to play: the one after it is next
		}
	}()
}

// definite is a failure that asking again soon would not change.
func definite(err error) bool {
	for _, k := range []error{ErrRestricted, ErrTrial, ErrNoAudio, ErrGone, ErrSourceOff} {
		if errors.Is(err, k) {
			return true
		}
	}
	return false
}

// settled is a lookup by name every platform answered: none timed out, failed or was skipped.
func settled(outs []Outcome) bool {
	for _, o := range outs {
		switch o.State {
		case StateError, StateTimeout, StateOpen:
			return false
		}
	}
	return true
}

type freshKey struct{}

// Fresh asks for a song again even when it was found not to play a short while ago: a song
// picked by hand.
func Fresh(ctx context.Context) context.Context { return context.WithValue(ctx, freshKey{}, true) }

func fresh(ctx context.Context) bool { v, _ := ctx.Value(freshKey{}).(bool); return v }

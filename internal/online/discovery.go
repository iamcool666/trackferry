package online

import (
	"context"
	"math/rand"
	"slices"
	"sync"
	"time"

	"trackferry/internal/names"
)

type discoveryAnswer struct {
	candidates []Candidate
	outcome Outcome
}

// FindRandom searches every enabled source for a broad music pool, then chooses the
// first candidate in a randomized order whose full audio can actually be resolved.
func (s *Service) FindRandom(ctx context.Context, limit int) (*Found, []Outcome) {
	if limit <= 0 {
		limit = 40
	}
	s.mu.Lock()
	entries := slices.Clone(s.srcs)
	enabled, open := make([]bool, len(entries)), make([]bool, len(entries))
	now := time.Now()
	for i, e := range entries {
		enabled[i], open[i] = e.enabled, now.Before(e.open)
	}
	s.mu.Unlock()

	answers := make([]discoveryAnswer, len(entries))
	var wg sync.WaitGroup
	for i, e := range entries {
		answers[i].outcome = Outcome{Source: e.src.Name(), Candidates: []Candidate{}}
		switch {
		case !enabled[i]:
			answers[i].outcome.State = StateDisabled
			continue
		case open[i]:
			answers[i].outcome.State, answers[i].outcome.Detail = StateOpen, "连续失败，暂停询问一会儿"
			continue
		}
		wg.Go(func() {
			start := time.Now()
			// LX's discovery endpoint may fetch a recommendation feed and convert
			// platform IDs before returning. The ordinary 2.2s search deadline is
			// too short for that multi-provider work and caused false "no songs" results.
			budget := searchTimeout
			if _, ok := e.src.(interface {
				Random(context.Context, int) ([]Candidate, error)
			}); ok {
				budget = 12 * time.Second
			}
			searchCtx, cancel := context.WithTimeout(ctx, budget)
			defer cancel()
			s.sem <- struct{}{}
			var candidates []Candidate
			var err error
			if randomSource, ok := e.src.(interface {
				Random(context.Context, int) ([]Candidate, error)
			}); ok {
				candidates, err = randomSource.Random(searchCtx, limit)
			} else {
				candidates, err = s.search(searchCtx, e.src, "热门歌曲")
			}
			<-s.sem
			answers[i].outcome.MS = time.Since(start).Milliseconds()
			if err != nil {
				s.record(e, time.Since(start), err)
				answers[i].outcome.State, answers[i].outcome.Detail = StateError, describe(err)
				if searchCtx.Err() == context.DeadlineExceeded {
					answers[i].outcome.State = StateTimeout
				}
				return
			}
			s.record(e, time.Since(start), nil)
			seen := map[string]bool{}
			for _, c := range candidates {
				key := names.Norm(c.Title) + "|" + names.Norm(c.Artist)
				if c.ID == "" || c.Title == "" || c.Restricted || seen[key] {
					continue
				}
				seen[key] = true
				c.Key = c.Source + ":" + c.ID
				answers[i].candidates = append(answers[i].candidates, c)
			}
			answers[i].candidates = answers[i].candidates[:min(limit, len(answers[i].candidates))]
			answers[i].outcome.Candidates = slices.Clone(answers[i].candidates[:min(shownPerSource, len(answers[i].candidates))])
			if len(answers[i].candidates) == 0 {
				answers[i].outcome.State, answers[i].outcome.Detail = StateMiss, "没有可用的随机歌曲候选"
			} else {
				answers[i].outcome.State, answers[i].outcome.Detail = StateHit, "已找到随机歌曲候选，正在核对音频"
			}
		})
	}
	wg.Wait()

	var pool []Candidate
	for i := range answers { // source preference order is retained before random selection
		pool = append(pool, answers[i].candidates...)
	}
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	// Keep every recommendation available to the playback queue, not just the
	// first candidate whose stream we can resolve now.
	pool = s.OfferTemporary(pool)
	ctx, cancel := context.WithTimeout(ctx, 2*totalBudget)
	defer cancel()
	for _, c := range pool {
		if ctx.Err() != nil {
			break
		}
		var src Source
		for _, e := range entries {
			if e.src.Name() == c.Source {
				src = e.src
				break
			}
		}
		if src == nil {
			continue
		}
		start := time.Now()
		stream, err := s.resolveOne(ctx, src, c)
		for i := range answers {
			if answers[i].outcome.Source == c.Source {
				answers[i].outcome.MS += time.Since(start).Milliseconds()
				if err != nil {
					answers[i].outcome.Detail = "候选音频不可播放，继续尝试其他歌曲"
				}
				break
			}
		}
		if err != nil {
			continue
		}
		f := &Found{Candidate: c, Stream: stream, Unprobed: unprobed(src)}
		f.Queue = slices.Clone(pool)
		return f, outcomes(answers)
	}
	return nil, outcomes(answers)
}

// FindOtherVersion searches every enabled source for the exact title, excluding singers
// already played. Results are resolved in source preference order; the first playable
// different version wins.
func (s *Service) FindOtherVersion(ctx context.Context, title string, tried []string, artist string) (*Found, []Outcome) {
	s.mu.Lock()
	entries := slices.Clone(s.srcs)
	enabled, open := make([]bool, len(entries)), make([]bool, len(entries))
	now := time.Now()
	for i, e := range entries {
		enabled[i], open[i] = e.enabled, now.Before(e.open)
	}
	s.mu.Unlock()
	answers := make([]discoveryAnswer, len(entries))
	var wg sync.WaitGroup
	for i, e := range entries {
		answers[i].outcome = Outcome{Source: e.src.Name(), Candidates: []Candidate{}}
		switch {
		case !enabled[i]:
			answers[i].outcome.State = StateDisabled
			continue
		case open[i]:
			answers[i].outcome.State, answers[i].outcome.Detail = StateOpen, "连续失败，暂停询问一会儿"
			continue
		}
		wg.Go(func() {
			start := time.Now()
			searchCtx, cancel := context.WithTimeout(ctx, searchTimeout)
			defer cancel()
			s.sem <- struct{}{}
			found, err := s.search(searchCtx, e.src, title)
			<-s.sem
			answers[i].outcome.MS = time.Since(start).Milliseconds()
			if err != nil {
				s.record(e, time.Since(start), err)
				answers[i].outcome.State, answers[i].outcome.Detail = StateError, describe(err)
				if searchCtx.Err() == context.DeadlineExceeded {
					answers[i].outcome.State = StateTimeout
				}
				return
			}
			s.record(e, time.Since(start), nil)
			for _, c := range found {
				if c.ID == "" || names.Norm(c.Title) != names.Norm(title) || c.Restricted ||
					slices.ContainsFunc(tried, func(t string) bool { return names.SameArtist(t, c.Artist) }) ||
					artist != "" && !names.ArtistMatch(c.Artist, artist) {
					continue
				}
				c.Key = c.Source + ":" + c.ID
				answers[i].candidates = append(answers[i].candidates, c)
			}
			answers[i].outcome.Candidates = slices.Clone(answers[i].candidates[:min(shownPerSource, len(answers[i].candidates))])
			if len(answers[i].candidates) == 0 {
				answers[i].outcome.State, answers[i].outcome.Detail = StateMiss, "没有找到未播放过的可选版本"
			} else {
				answers[i].outcome.State, answers[i].outcome.Detail = StateHit, "找到不同歌手的版本，正在核对音频"
			}
		})
	}
	wg.Wait()
	// Resolve in the configured source order, not in goroutine completion order.
	ctx, cancel := context.WithTimeout(ctx, 2*totalBudget)
	defer cancel()
	for i, e := range entries {
		for _, c := range answers[i].candidates {
			if ctx.Err() != nil {
				break
			}
			start := time.Now()
			stream, err := s.resolveOne(ctx, e.src, c)
			answers[i].outcome.MS += time.Since(start).Milliseconds()
			if err != nil {
				answers[i].outcome.Detail = "该版本不可播放，继续尝试"
				continue
			}
			s.offMu.Lock()
			if s.offered == nil {
				s.offered = map[string]Candidate{}
			}
			s.offered[c.Key] = c
			s.order = append(s.order, c.Key)
			s.offMu.Unlock()
			return &Found{Candidate: c, Stream: stream, Unprobed: unprobed(e.src)}, outcomes(answers)
		}
	}
	return nil, outcomes(answers)
}

func outcomes(answers []discoveryAnswer) []Outcome {
	out := make([]Outcome, 0, len(answers))
	for _, a := range answers {
		out = append(out, a.outcome)
	}
	return out
}


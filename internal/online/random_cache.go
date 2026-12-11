package online

import (
	"context"
	"errors"
	"slices"
	"time"
)

type randomDiscoverer interface {
	Random(context.Context, int) ([]Candidate, error)
}

// StartRandomCache prepares the first ten LX recommendations in the background. It stores
// song metadata only; every stream URL is resolved when its song is actually played.
func (s *Service) StartRandomCache(ctx context.Context) {
	go func() {
		if err := s.RefreshRandomCache(ctx); err != nil && ctx.Err() == nil && s.log != nil {
			s.log.Warn("随机播放　备用歌曲准备失败", "原因", describe(err))
		}
	}()
}

// RefreshRandomCache replaces the initial standby batch with ten fresh LX candidates.
func (s *Service) RefreshRandomCache(ctx context.Context) error {
	candidates, err := s.randomBatch(ctx, 10)
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		return errors.New("洛雪随机推荐没有返回可用歌曲")
	}
	s.randomMu.Lock()
	s.randomCache = slices.Clone(candidates)
	s.randomMu.Unlock()
	return nil
}

// TakeRandomCache consumes the prepared batch once. An empty result means callers should
// use the ordinary multi-source random path instead.
func (s *Service) TakeRandomCache() []Candidate {
	s.randomMu.Lock()
	defer s.randomMu.Unlock()
	out := slices.Clone(s.randomCache)
	s.randomCache = nil
	return out
}

// RandomBatch fetches one fresh batch for a queue that is reaching its last song.
func (s *Service) RandomBatch(ctx context.Context, limit int) ([]Candidate, error) {
	return s.randomBatch(ctx, limit)
}

func (s *Service) randomBatch(ctx context.Context, limit int) ([]Candidate, error) {
	if limit <= 0 {
		limit = 10
	}
	var chosen *entry
	s.mu.Lock()
	for _, e := range s.srcs {
		if e.src.Name() == "lx" && e.enabled && !time.Now().Before(e.open) {
			if _, ok := e.src.(randomDiscoverer); ok {
				chosen = e
				break
			}
		}
	}
	s.mu.Unlock()
	if chosen == nil {
		return nil, errors.New("洛雪随机推荐音源未启用")
	}
	discoverer := chosen.src.(randomDiscoverer)
	start := time.Now()
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	select {
	case s.sem <- struct{}{}:
	case <-cctx.Done():
		return nil, cctx.Err()
	}
	candidates, err := discoverer.Random(cctx, limit)
	<-s.sem
	s.record(chosen, time.Since(start), err)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	filtered := make([]Candidate, 0, min(limit, len(candidates)))
	for _, c := range candidates {
		key := c.Title + "|" + c.Artist
		if c.ID == "" || c.Title == "" || c.Restricted || seen[key] {
			continue
		}
		seen[key] = true
		filtered = append(filtered, c)
		if len(filtered) == limit {
			break
		}
	}
	return s.OfferTemporary(filtered), nil
}

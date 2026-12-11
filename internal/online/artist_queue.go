package online

import (
	"context"
	"slices"
	"time"

	"trackferry/internal/names"
)

// FindArtistCandidatesFromSource searches one selected platform only. It is used when
// extending a song queue: a song found on one online source must not silently switch sources.
func (s *Service) FindArtistCandidatesFromSource(ctx context.Context, sourceName, artist string, limit int) []Candidate {
	if sourceName == "" || artist == "" {
		return nil
	}
	if limit <= 0 {
		limit = 19
	}
	src, ok := s.source(sourceName)
	if !ok {
		return nil
	}

	start := time.Now()
	searchCtx, cancel := context.WithTimeout(ctx, 2*searchTimeout)
	defer cancel()
	s.sem <- struct{}{}
	var candidates []Candidate
	var err error
	if lx, ok := src.(*Lx); ok {
		candidates, err = lx.ArtistSongs(searchCtx, artist, limit*2)
	} else {
		var found []Candidate
		found, err = s.search(searchCtx, src, artist)
		if err == nil {
			for _, c := range found {
				if names.ArtistMatch(c.Artist, artist) {
					candidates = append(candidates, c)
				}
			}
		}
	}
	<-s.sem
	if err != nil {
		for _, e := range s.srcs {
			if e.src.Name() == sourceName {
				s.record(e, time.Since(start), err)
				break
			}
		}
		return nil
	}
	for _, e := range s.srcs {
		if e.src.Name() == sourceName {
			s.record(e, time.Since(start), nil)
			break
		}
	}
	for i := range candidates {
		candidates[i].Source = sourceName
	}
	seen := map[string]bool{}
	out := make([]Candidate, 0, min(limit, len(candidates)))
	for _, c := range candidates {
		key := names.Norm(c.Title) + "|" + names.Norm(c.Artist)
		if c.ID == "" || c.Title == "" || c.Restricted || !names.ArtistMatch(c.Artist, artist) || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c)
		if len(out) == limit {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return slices.Clone(s.OfferTemporary(out))
}

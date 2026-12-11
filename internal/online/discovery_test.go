package online

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

type discoveryTestSource struct {
	name string
	songs []Candidate
}

func (s discoveryTestSource) Name() string { return s.name }
func (s discoveryTestSource) Search(context.Context, string) ([]Candidate, error) {
	return append([]Candidate(nil), s.songs...), nil
}
func (s discoveryTestSource) Resolve(_ context.Context, c Candidate) (string, error) {
	return "https://audio.invalid/" + c.ID, nil
}
func (discoveryTestSource) Unprobed() bool { return true }

func TestFindOtherVersionUsesSourcePriorityAndExcludesTriedSingers(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	first := discoveryTestSource{name: "first", songs: []Candidate{
		{Source: "first", ID: "same", Title: "晴天", Artist: "周杰伦", Duration: time.Minute},
		{Source: "first", ID: "alt", Title: "晴天", Artist: "翻唱歌手", Duration: time.Minute},
	}}
	second := discoveryTestSource{name: "second", songs: []Candidate{
		{Source: "second", ID: "alt2", Title: "晴天", Artist: "另一歌手", Duration: time.Minute},
	}}
	s := New(log, nil, first, second)
	got, outs := s.FindOtherVersion(context.Background(), "晴天", []string{"周杰伦"}, "")
	if got == nil || got.Candidate.ID != "alt" || got.Candidate.Source != "first" {
		t.Fatalf("wanted first source's first playable alternate, got %#v", got)
	}
	if len(outs) != 2 || outs[0].State != StateHit {
		t.Fatalf("unexpected source outcomes: %#v", outs)
	}
}

func TestFindRandomResolvesAPlayableCandidate(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	src := discoveryTestSource{name: "random", songs: []Candidate{
		{Source: "random", ID: "paid", Title: "会员歌曲", Artist: "歌手", Restricted: true},
		{Source: "random", ID: "free", Title: "可播放歌曲", Artist: "歌手", Duration: time.Minute},
		{Source: "random", ID: "free2", Title: "第二首可播放歌曲", Artist: "另一歌手", Duration: time.Minute},
	}}
	s := New(log, nil, src)
	got, outs := s.FindRandom(context.Background(), 10)
	if got == nil || (got.Candidate.ID != "free" && got.Candidate.ID != "free2") {
		t.Fatalf("wanted one of the playable random candidates, got %#v", got)
	}
	if len(outs) != 1 || outs[0].State != StateHit {
		t.Fatalf("unexpected source outcomes: %#v", outs)
	}
	if len(got.Queue) != 2 {
		t.Fatalf("wanted both playable recommendations retained for queue, got %#v", got.Queue)
	}
	queued := map[string]bool{}
	for _, c := range got.Queue {
		if c.Key == "" {
			t.Fatalf("random queue candidate has no take key: %#v", c)
		}
		queued[c.ID] = true
	}
	if !queued["free"] || !queued["free2"] || queued["paid"] {
		t.Fatalf("random queue should retain both playable songs and exclude restricted songs: %#v", got.Queue)
	}
}

type countingArtistSource struct {
	name string
	calls atomic.Int32
	songs []Candidate
}

func (s *countingArtistSource) Name() string { return s.name }
func (s *countingArtistSource) Search(context.Context, string) ([]Candidate, error) {
	s.calls.Add(1)
	return append([]Candidate(nil), s.songs...), nil
}
func (s *countingArtistSource) Resolve(_ context.Context, c Candidate) (string, error) {
	return "https://audio.invalid/" + c.ID, nil
}
func (*countingArtistSource) Unprobed() bool { return true }

func TestFindArtistCandidatesFromSourceOnlySearchesSelectedSource(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	kuwo := &countingArtistSource{name: "kuwo", songs: []Candidate{
		{Source: "kuwo", ID: "k1", Title: "七里香", Artist: "周杰伦"},
		{Source: "kuwo", ID: "k2", Title: "晴天", Artist: "翻唱歌手"},
		{Source: "kuwo", ID: "k3", Title: "会员歌曲", Artist: "周杰伦", Restricted: true},
	}}
	netease := &countingArtistSource{name: "netease", songs: []Candidate{
		{Source: "netease", ID: "n1", Title: "青花瓷", Artist: "周杰伦"},
	}}
	s := New(log, nil, kuwo, netease)
	got := s.FindArtistCandidatesFromSource(context.Background(), "kuwo", "周杰伦", 10)
	if len(got) != 1 || got[0].ID != "k1" || got[0].Key != "kuwo:k1" {
		t.Fatalf("selected-source candidates = %#v", got)
	}
	if kuwo.calls.Load() != 1 || netease.calls.Load() != 0 {
		t.Fatalf("source calls: kuwo=%d netease=%d", kuwo.calls.Load(), netease.calls.Load())
	}
}

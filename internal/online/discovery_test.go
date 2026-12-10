package online

import (
	"context"
	"log/slog"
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
	if got == nil || got.Candidate.ID != "free" {
		t.Fatalf("wanted playable random candidate, got %#v", got)
	}
	if len(outs) != 1 || outs[0].State != StateHit {
		t.Fatalf("unexpected source outcomes: %#v", outs)
	}
	if len(got.Queue) != 2 {
		t.Fatalf("wanted both playable recommendations retained for queue, got %#v", got.Queue)
	}
	for _, c := range got.Queue {
		if c.Key == "" {
			t.Fatalf("random queue candidate has no take key: %#v", c)
		}
	}
}

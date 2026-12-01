package takeover

import (
	"context"
	"slices"
	"testing"
	"time"

	"trackferry/internal/xiaomi"
)

type anonymousSpeech struct{ *fakeSpeaker }

func (s anonymousSpeech) PlayStatus(_ context.Context, _ string) (xiaomi.PlayStatus, error) {
	return xiaomi.PlayStatus{Status: xiaomi.PlayPlaying, Volume: s.lastVolume(), Position: -1}, nil
}

func TestInterruptVoiceStopsIdleAndAnonymousPlayback(t *testing.T) {
	for _, tt := range []string{"idle", "anonymous playing"} {
		t.Run(tt, func(t *testing.T) {
			e, speaker, st := setup(t)
			e.checks = nil
			speaker.playing = ""
			if tt == "anonymous playing" {
				e.sp = anonymousSpeech{speaker}
			}
			before := speaker.lastVolume()
			sent, err := e.InterruptVoice(t.Context(), "d1")
			if !sent || err != nil {
				t.Fatalf("sent=%t err=%v", sent, err)
			}
			speaker.mu.Lock()
			calls := slices.Clone(speaker.calls)
			speaker.mu.Unlock()
			if !slices.Contains(calls, "pause") || !slices.Contains(calls, "stop") {
				t.Fatal(calls)
			}
			if got := speaker.lastVolume(); got != before {
				t.Fatalf("volume got %d want %d", got, before)
			}
			if _, pending, err := st.PendingVolume(t.Context(), "d1"); err != nil || pending {
				t.Fatalf("mute recovery still pending: %t %v", pending, err)
			}
		})
	}
}

func TestInterruptVoiceLeavesIdentifiedMusicAlone(t *testing.T) {
	e, speaker, _ := setup(t)
	speaker.playing = "external song"
	sent, err := e.InterruptVoice(t.Context(), "d1")
	if sent || err != nil {
		t.Fatalf("sent=%t err=%v", sent, err)
	}
	speaker.mu.Lock()
	defer speaker.mu.Unlock()
	if slices.Contains(speaker.calls, "stop") || slices.Contains(speaker.calls, "volume") {
		t.Fatal(speaker.calls)
	}
}

func (f *fakeSpeaker) lastVolume() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.volume
}

func TestVolumeWhileMutedIsTheOneThatComesBack(t *testing.T) {
	e, sp, st := setup(t)
	if err := e.SetVolume(context.Background(), "d1", 12); err != nil || sp.lastVolume() != 12 {
		t.Fatal(err, sp.lastVolume())
	}
	e.Start(context.Background(), req(sp))
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if _, ok, _ := st.PendingVolume(context.Background(), "d1"); ok && e.held("d1") && sp.lastVolume() == 0 {
			break
		}
	}
	if err := e.SetVolume(context.Background(), "d1", 55); err != nil {
		t.Fatal(err)
	}
	if v := sp.lastVolume(); v != 0 && v != 55 {
		t.Fatal(v)
	}
	for end := time.Now().Add(2 * time.Second); sp.lastVolume() != 55; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(sp.lastVolume())
		}
	}
}

func TestPressedPauseStaysPaused(t *testing.T) {
	e, sp, _ := setup(t)
	e.timing.Look, e.timing.LookClose, e.timing.Pause = 10*time.Millisecond, 10*time.Millisecond, 30*time.Millisecond
	r := req(sp)
	r.Track.Length = time.Hour
	r.Track.Resume = func(context.Context, time.Duration) (Track, time.Duration, error) {
		t.Error("continued by itself")
		return Track{}, 0, context.Canceled
	}
	e.Start(context.Background(), r)
	time.Sleep(700 * time.Millisecond)
	if err := e.Press(context.Background(), "d1", ControlPause); err != nil {
		t.Fatal(err)
	}
	sp.mu.Lock()
	sp.playing = ""
	sp.mu.Unlock()
	e.Woke("d1") // and waking it does not bring the song back
	time.Sleep(300 * time.Millisecond)
}

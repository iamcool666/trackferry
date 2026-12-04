package api

import (
	"testing"

	"trackferry/internal/takeover"
)

func TestStartOfFindsTheTappedRow(t *testing.T) {
	songs := []listSong{
		{Item: takeover.Item{ID: 7}, Ref: "lib:7"},
		{Item: takeover.Item{Online: "qq:a"}, Ref: "qq:a"},
		{Item: takeover.Item{ID: 9}, Ref: "lib:9"},
	}
	for _, c := range []struct {
		ref   string
		track int64
		at    int
		found bool
	}{
		{"", 0, -1, true},     // the whole list
		{"qq:a", 0, 1, true},  // an online row
		{"", 9, 2, true},      // an older page that sends the track
		{"gone", 7, 0, true},  // ref moved, track still there
		{"gone", 0, 0, false}, // the row left the list
		{"", 42, 0, false},
	} {
		at, found := startOf(songs, c.ref, c.track)
		if at != c.at || found != c.found {
			t.Errorf("%q %d: got %d %v", c.ref, c.track, at, found)
		}
	}
}

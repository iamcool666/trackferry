package main

import (
	"encoding/xml"
	"os"
	"strings"
	"testing"

	"trackferry/funding"
)

func TestDraw(t *testing.T) {
	for _, raised := range []float64{0, 25, 499, 500, 750, 1000, 5000} {
		p := funding.Builtin()
		p.Raised, p.Backers = raised, 3
		s := draw(p)
		if err := xml.Unmarshal([]byte(s), new(struct{})); err != nil {
			t.Fatalf("¥%v: not valid XML: %v", raised, err)
		}
		for _, g := range p.Goals {
			if !strings.Contains(s, yuan(g.At)) || !strings.Contains(s, g.Title) {
				t.Fatalf("goal %v missing", g.At)
			}
		}
	}
	p := funding.Builtin()
	p.Goals[0].Title = `<b>&"`
	if strings.Contains(draw(p), "<b>") {
		t.Fatal("title not escaped")
	}
}

func TestYuan(t *testing.T) {
	for v, want := range map[float64]string{0: "¥0", 25: "¥25", 1000: "¥1,000", 1234567: "¥1,234,567", 24.6: "¥24.60", 68.88: "¥68.88", 1000.5: "¥1,000.50"} {
		if got := yuan(v); got != want {
			t.Errorf("yuan(%v) = %q, want %q", v, got, want)
		}
	}
}

// TestInStep catches a day where progress.json and the block at the top of
// progress.svg were not edited together.
func TestInStep(t *testing.T) {
	b, err := os.ReadFile("../progress.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := funding.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	svg, err := os.ReadFile("../progress.svg")
	if err != nil {
		t.Fatal(err)
	}
	s := string(svg)
	for _, want := range []string{
		"--raised:" + plain(p.Raised) + "}",
		`<text id="raised">` + yuan(p.Raised) + "</text>",
		`<text id="backers">` + backers(p.Backers) + "</text>",
		`<text id="updated">` + updated(p.Updated) + "</text>",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("progress.svg is out of step with progress.json: missing %s", want)
		}
	}
	// The goals are drawn into the card, so a change there needs a redraw.
	for _, g := range p.Goals {
		if !strings.Contains(s, esc(g.Title)) || !strings.Contains(s, yuan(g.At)) {
			t.Errorf("goal %q changed: run go run ./funding/card", g.Title)
		}
	}
}

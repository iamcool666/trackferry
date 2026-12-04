package funding

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestBuiltinParses(t *testing.T) {
	if p := Builtin(); len(p.Goals) == 0 {
		t.Fatal("built-in progress has no goals")
	}
}

func TestParseRejectsBadEdits(t *testing.T) {
	for _, s := range []string{
		`{"raised": 1, "goals": []}`,
		`{"raised": -1, "goals": [{"at": 500, "title": "a"}]}`,
		`{"raised": 1, "goals": [{"at": 500, "title": "a"}, {"at": 400, "title": "b"}]}`,
		`{"raised": 1, "goals": [{"at": 500, "title": ""}]}`,
		`{"raised": 1, goals: []`,
	} {
		if _, err := Parse([]byte(s)); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
}

func TestKeeperFallsBackAndRemembers(t *testing.T) {
	ok := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ok {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"raised": 320, "backers": 9, "goals": [{"at": 500, "title": "安卓"}, {"at": 1000, "title": "iOS"}]}`))
	}))
	defer srv.Close()
	was := Places
	Places = []struct{ From, URL string }{{"github", srv.URL}}
	defer func() { Places = was }()

	file := filepath.Join(t.TempDir(), "funding.json")
	k := &Keeper{Client: srv.Client(), Enabled: true, File: file}
	if v := k.Get(context.Background()); v.From != "github" || v.Raised != 320 {
		t.Fatalf("first read: %+v", v)
	}
	// A new start with the network down keeps the last answer.
	ok = false
	k2 := &Keeper{Client: srv.Client(), Enabled: true, File: file}
	if v := k2.Get(context.Background()); v.From != "saved" || v.Raised != 320 || v.Error == "" {
		t.Fatalf("offline read: %+v", v)
	}
	// With nothing saved and checks off, the built-in copy.
	k3 := &Keeper{Enabled: false, File: filepath.Join(t.TempDir(), "none.json")}
	if v := k3.Get(context.Background()); v.From != "builtin" {
		t.Fatalf("builtin read: %+v", v)
	}
}

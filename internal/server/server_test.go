package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"testing/fstest"
	"time"

	"daemon-village/internal/activity"
	"daemon-village/internal/adapter/demo"
	"daemon-village/internal/errand"
	"daemon-village/internal/model"
	"daemon-village/internal/pack"
	"daemon-village/internal/plots"
	"daemon-village/internal/questlog"
	"daemon-village/internal/village"
)

var update = flag.Bool("update", false, "rewrite web/src/fixture.gen.ts")

func newServer(t *testing.T, dev bool) *Server {
	t.Helper()
	p, err := pack.Load(os.DirFS("../../packs/default"))
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Unix(1_800_000_000, 0) }
	cfg := village.DefaultConfig()
	source := demo.New(now)
	cfg.Landmarks = source.Landmarks()
	s := &Server{
		Adapter: source, Config: cfg, Pack: p, Dev: dev, Now: now, Log: questlog.Open("", p), Plots: plots.Open(""),
		Web: fstest.MapFS{"index.html": {Data: []byte("hi")}},
	}
	s.Events, s.Director = activity.Open(""), errand.NewDirector(nil, nil)
	s.Director.Title = func(c string) string { return p.Characters[c].Title }
	s.Poll(context.Background())
	return s
}

func get(s *Server, method, url string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest(method, url, nil))
	return w
}

func TestForceEveryDemoState(t *testing.T) {
	s := newServer(t, true)
	for _, who := range []string{"puppy", "projectionist", "owl", "frigate", "robot"} {
		for _, state := range []model.State{model.StateIdle, model.StateBusy, model.StateAsleep, model.StateFainting, model.StateHeavy, model.StateSick, model.StateDizzy} {
			w := get(s, "GET", "/api/v1/state?force="+who+":"+string(state))
			var snap model.Snapshot
			if err := json.Unmarshal(w.Body.Bytes(), &snap); err != nil {
				t.Fatalf("%s:%s: %d %s", who, state, w.Code, w.Body)
			}
			found := false
			for _, v := range snap.Villages[0].Villagers {
				found = found || ((v.Character == who || v.Name == who) && v.State == state)
			}
			if !found {
				t.Errorf("%s was not %s", who, state)
			}
		}
	}
	if len(s.Log.After(0)) != 0 {
		t.Error("forced states reached the quest log")
	}
	if snap := s.current(); snap.Villages[0].Villagers[2].State != model.StateIdle {
		t.Error("forcing a state changed what other viewers see")
	}
}

func TestForceRefused(t *testing.T) {
	if w := get(newServer(t, false), "GET", "/api/v1/state?force=owl:fainting"); w.Code != http.StatusForbidden {
		t.Errorf("without --dev: got %d", w.Code)
	}
	for _, bad := range []string{"owl", "owl:dancing", "ghost:idle"} {
		if w := get(newServer(t, true), "GET", "/api/v1/state?force="+bad); w.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d", bad, w.Code)
		}
	}
}

func TestOnlyGET(t *testing.T) {
	for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		for _, url := range []string{"/", "/api/v1/state", "/api/v1/events", "/pack/pack.json"} {
			if w := get(newServer(t, true), m, url); w.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s: got %d", m, url, w.Code)
			}
		}
	}
}

func TestGalleryNeedsDev(t *testing.T) {
	for dev, want := range map[bool]int{true: 200, false: 404} {
		s := newServer(t, dev)
		s.Web = fstest.MapFS{"gallery.html": {Data: []byte("hi")}}
		if w := get(s, "GET", "/gallery.html"); w.Code != want {
			t.Errorf("dev %v: got %d", dev, w.Code)
		}
	}
}

func TestPackFiles(t *testing.T) {
	s := newServer(t, false)
	for url, want := range map[string]int{
		"/pack/pack.json": 200, "/pack/characters/owl.png": 200, "/pack/LICENSE": 404, "/pack/": 404,
	} {
		if w := get(s, "GET", url); w.Code != want {
			t.Errorf("%s: got %d, want %d", url, w.Code, want)
		}
	}
}

type broken struct{}

func (broken) Name() string { return "broken" }
func (broken) Observe(context.Context) ([]model.HostObservation, error) {
	return nil, errors.New("down")
}

func TestFailedPollGoesStale(t *testing.T) {
	s := newServer(t, false)
	s.Adapter = broken{}
	start := s.Now()
	s.Now = func() time.Time { return start.Add(4 * time.Minute) }
	s.Poll(context.Background())
	v := s.current().Villages
	if len(v) != 1 || !v[0].Stale || len(v[0].Villagers) != 15 {
		t.Errorf("want the old village marked stale, got %+v", v)
	}
	// The failure is in the quest log, and "after" skips what is already known.
	read := func(url string) (out model.Events) {
		if err := json.Unmarshal(get(s, "GET", url).Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	all := read("/api/v1/events").Events
	if len(all) != 1 || all[0].Kind != model.EventFog || s.current().LatestEventID != all[0].ID {
		t.Fatalf("got %+v", all)
	}
	if rest := read(fmt.Sprint("/api/v1/events?after=", all[0].ID)).Events; rest == nil || len(rest) != 0 {
		t.Errorf("got %+v", rest)
	}
	if w := get(s, "GET", "/api/v1/events?after=x"); w.Code != http.StatusBadRequest {
		t.Errorf("got %d", w.Code)
	}
}

// TestTypeScriptFixture writes real responses as typed TypeScript. If the Go
// and TypeScript types differ, "npm run check" fails.
func TestTypeScriptFixture(t *testing.T) {
	const file = "../../web/src/fixture.gen.ts"
	s := newServer(t, true)
	s.Config.Kiosk = &model.Kiosk{DimFrom: "22:00", DimTo: "07:00", DimPercent: 25}
	s.Downloader = s.Adapter.(*demo.Adapter).Queue()
	s.Poll(context.Background())
	s.Happen(activity.Event{Type: activity.DownloadGrabbed, Source: "radarr", Actor: "radarr"})
	s.Act(true)
	state := get(s, "GET", "/api/v1/state?force=owl:fainting&force=projectionist:asleep").Body.Bytes()
	manifest, err := os.ReadFile("../../packs/default/pack.json")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	b.WriteString("// Generated by \"make generate\". Do not edit.\nimport type { Events, Pack, Snapshot } from \"./api\";\n\nexport const snapshot: Snapshot = ")
	if err := json.Indent(&b, bytes.TrimSpace(state), "", "  "); err != nil {
		t.Fatal(err)
	}
	b.WriteString(";\n\nexport const events: Events = ")
	sample, err := json.MarshalIndent(model.Events{Events: []model.Event{{ID: 2, FirstMs: 1, AtMs: 2, Count: 2, HostID: "demo", Name: "frigate", Kind: model.EventFainting, Text: "a", Detail: "b"}}}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b.Write(sample)
	b.WriteString(";\n\nexport const pack: Pack = ")
	b.Write(bytes.TrimSpace(manifest))
	b.WriteString(";\n")
	if *update {
		if err := os.WriteFile(file, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(old, b.Bytes()) {
		t.Error("web/src/fixture.gen.ts is out of date: run \"make generate\"")
	}
}

package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"daemon-village/internal/activity"
	"daemon-village/internal/model"
)

func TestAnEventReachesTheBrowser(t *testing.T) {
	s := newServer(t, false)
	now := time.Unix(1_800_000_000, 0)
	s.Now = func() time.Time { return now }
	s.Happen(activity.Event{
		Type: activity.DownloadGrabbed, Source: "radarr", Actor: "radarr",
		Item: activity.Item{Title: "<b>Bunny</b>"}, Hints: map[string][]string{"downloader": {"SABnzbd"}},
	})
	s.Act(false)
	if len(s.current().Errands) != 0 {
		t.Error("did not wait for more")
	}
	now = now.Add(10 * time.Second)
	s.Act(false)
	var snap model.Snapshot
	json.Unmarshal(get(s, "GET", "/api/v1/state").Body.Bytes(), &snap)
	if len(snap.Errands) != 1 || snap.Errands[0].Steps[1].Who != "demo/demo-radarr" || snap.Errands[0].Steps[1].To != "demo/demo-sabnzbd" {
		t.Fatalf("%+v", snap.Errands)
	}
	told := get(s, "GET", "/api/v1/events").Body.String()
	hidden := get(s, "GET", "/api/v1/events?titles=hide").Body.String()
	if !strings.Contains(told, "Bunny") || strings.Contains(told, "plainText") {
		t.Error(told)
	}
	if strings.Contains(hidden, "Bunny") || !strings.Contains(hidden, "a parcel") {
		t.Error(hidden)
	}
	// Even an answer opened as a page would not run what a title contains.
	if strings.Contains(told, "<b>") {
		t.Error("markup is not escaped")
	}
}

func TestTryingAnErrand(t *testing.T) {
	s := newServer(t, true)
	for _, kind := range activity.Types {
		var snap model.Snapshot
		w := get(s, "GET", "/api/v1/state?errand="+string(kind)+":3")
		if json.Unmarshal(w.Body.Bytes(), &snap) != nil || len(snap.Errands) != 1 || snap.Errands[0].Count != 3 {
			t.Errorf("%s: %d %+v", kind, w.Code, snap.Errands)
		}
	}
	if len(s.current().Errands)+len(s.Log.After(0)) != 0 {
		t.Error("trying one out changed what others see")
	}
	for _, bad := range []string{"nothing", "test:0", "test:x", "test:101"} {
		if w := get(s, "GET", "/api/v1/state?errand="+bad); w.Code != 400 {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	if w := get(newServer(t, false), "GET", "/api/v1/state?errand=test"); w.Code != 403 {
		t.Errorf("without --dev: %d", w.Code)
	}
}

func TestHideTitlesEverywhere(t *testing.T) {
	s := newServer(t, false)
	s.Config.HideTitles = true
	s.Events.HideTitles = true
	s.Happen(activity.Event{Type: activity.ImportFailed, Source: "radarr", Actor: "radarr", Item: activity.Item{Title: "Bunny"}})
	s.Act(true)
	if got := get(s, "GET", "/api/v1/events").Body.String(); strings.Contains(got, "Bunny") || !strings.Contains(got, `"kind":"setback"`) {
		t.Error(got)
	}
}

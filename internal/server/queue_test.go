package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strings"
	"testing"

	"daemon-village/internal/activity"
	"daemon-village/internal/adapter"
	"daemon-village/internal/model"
)

type fakeQueue struct {
	d   model.Downloads
	err error
}

func (f *fakeQueue) Name() string                                       { return "sabnzbd" }
func (f *fakeQueue) Downloads(context.Context) (model.Downloads, error) { return f.d, f.err }

func TestQueueOnTheSheet(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	s := newServer(t, false)
	s.Adapter = renamed{s.Adapter} // the demo logs nothing about its queue
	release, half := "Some.Film.2024-GRP", 50.0
	q := &fakeQueue{d: model.Downloads{Known: true, Status: model.DownloadsRunning, Title: release, Key: activity.KeyOf(release), Percent: &half}}
	read := func(url string) (d *model.Downloads) {
		t.Helper()
		body := get(s, "GET", url).Body.Bytes()
		var snap model.Snapshot
		if err := json.Unmarshal(body, &snap); err != nil {
			t.Fatal(err)
		}
		for _, v := range snap.Villages[0].Villagers {
			if v.Name == "sabnzbd" {
				d = v.Sheet.Downloads
			} else if v.Sheet.Downloads != nil {
				t.Errorf("%s has a queue", v.Name)
			}
		}
		if strings.Contains(url, "hide") && bytes.Contains(body, []byte("Film")) {
			t.Error("a hidden title was sent")
		}
		return d
	}
	const all, hidden = "/api/v1/state", "/api/v1/state?titles=hide"
	if read(all) != nil {
		t.Error("a queue that nobody reads")
	}
	s.Downloader = q
	s.Poll(context.Background())
	if d := read(all); d == nil || d.Title != release || *d.Percent != 50 {
		t.Fatalf("%+v", d)
	}
	s.Happen(activity.Event{Type: activity.DownloadGrabbed, Source: "radarr", Actor: "radarr", Item: activity.Item{Title: "Some Film", Key: activity.KeyOf(release)}})
	s.Poll(context.Background())
	if d := read(hidden); d.Title != "" || *d.Percent != 50 {
		t.Errorf("%+v", d)
	}
	if d := read(all); d.Title != "Some Film" { // also: hiding changes nothing for others
		t.Errorf("%+v", d)
	}
	s.Config.HideTitles = true
	s.Poll(context.Background())
	if d := read(all); d.Title != "" {
		t.Errorf("%+v", d)
	}
	q.err = errors.New("HTTP 500")
	s.Poll(context.Background())
	s.Poll(context.Background())
	if d := read(all); d == nil || d.Known || d.Percent != nil {
		t.Errorf("old numbers without an answer: %+v", d)
	}
	if n := strings.Count(logged.String(), "sabnzbd:"); n != 2 || strings.Contains(logged.String(), "Film") {
		t.Errorf("logged %s", logged.String())
	}
	s.DownloaderAt = "nobody"
	s.Downloader = other{q}
	if read(all) != nil {
		t.Error("guessed whose queue it is")
	}
}

type renamed struct{ adapter.Adapter }

func (renamed) Name() string { return "test" }

type other struct{ *fakeQueue }

func (other) Name() string { return "unknown-app" }

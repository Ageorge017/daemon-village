package beszel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"daemon-village/internal/model"
)

// TestRecorded replays answers of a real hub, saved by tools/record.
func TestRecorded(t *testing.T) {
	b, err := os.ReadFile("testdata/recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Info       json.RawMessage
		Systems    []json.RawMessage
		Memory     []json.RawMessage `json:"system_details"`
		Containers []json.RawMessage
		Details    map[string]json.RawMessage
		Stats      map[string]map[string][]json.RawMessage `json:"system_stats"`
	}
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 12, 0, 5, 0, time.UTC) // the last refresh was at 12:00:00
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", now.Format(http.TimeFormat))
		items := func(rows []json.RawMessage) { json.NewEncoder(w).Encode(map[string]any{"items": rows}) }
		q := r.URL.Query()
		switch path := strings.TrimPrefix(r.URL.Path, "/api/"); path {
		case "collections/users/auth-with-password":
			w.Write([]byte(`{"token":"t","record":{"role":"readonly"}}`))
		case "beszel/info":
			w.Write(rec.Info)
		case "collections/systems/records":
			items(rec.Systems)
		case "collections/system_details/records":
			items(rec.Memory)
		case "collections/containers/records":
			items(rec.Containers)
		case "beszel/containers/info":
			json.NewEncoder(w).Encode(map[string]string{"info": string(rec.Details[q.Get("container")])})
		case "collections/system_stats/records":
			f := strings.Split(q.Get("filter"), "'") // system='…' && type='…'
			items(rec.Stats[f[1]][f[3]])
		default:
			t.Errorf("unexpected request for %s", path)
		}
	}))
	defer hub.Close()

	a, err := New(hub.URL, "village@example.com", "x", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	hosts, err := a.Observe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != len(rec.Systems) || !strings.HasPrefix(a.version, testedVersion) || a.noDetails {
		t.Errorf("%d hosts, version %s, details off: %v", len(hosts), a.version, a.noDetails)
	}
	containers, disks := 0, 0
	for _, h := range hosts {
		f := h.Facts
		if h.Status != model.HostUp || !h.Reachable || h.MemTotal == nil || f.Uptime == nil || f.CPUPercent == nil || f.MemPercent == nil || f.Disk == nil || f.Disks == nil {
			t.Errorf("%s: incomplete: %+v %+v", h.Name, h.Status, f)
			continue
		}
		disks += len(f.Disks)
		for _, c := range h.Containers {
			containers++
			if c.Phase != model.PhaseRunning || c.MemUsed == nil || c.CPUPercent == nil || c.StartedAt == nil || c.StartedAt.After(now) || c.Health == "" {
				t.Errorf("%s on %s: incomplete: %+v", c.Name, h.Name, c)
			}
		}
	}
	if containers != len(rec.Containers) || disks != 1 {
		t.Errorf("%d containers and %d extra disks", containers, disks)
	}
}

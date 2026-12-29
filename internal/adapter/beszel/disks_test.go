package beszel

import (
	"testing"
	"time"

	"daemon-village/internal/model"
)

func statistics(at time.Time, used, nas float64) map[string]any {
	s := map[string]any{"cpu": 3, "d": 100.0, "du": used, "ni": map[string]any{"eth0": []int{1, 2}}}
	if nas > 0 {
		s["efs"] = map[string]any{"NAS": map[string]any{"d": 8000.0, "du": nas}}
	}
	return map[string]any{"created": at.UTC().Format("2006-01-02 15:04:05.000Z"), "stats": s}
}

func TestHostFacts(t *testing.T) {
	h := newHub(t)
	h.add("aaa", "frigate")
	h.systems[0]["info"] = map[string]any{"h": "private-name", "u": 7200, "cpu": 12.5, "mp": 40.0, "dp": 25.0, "la": []int{1, 2, 3}}
	a := h.adapter()
	if f := look(t, a).Facts; f.Disk != nil || f.Disks != nil || *f.Uptime != 2*time.Hour || *f.CPUPercent != 12.5 || *f.MemPercent != 40 {
		t.Errorf("without statistics: %+v", f)
	}
	ago := func(days int) time.Time { return h.now.Add(time.Duration(-days) * 24 * time.Hour) }
	h.stats = statistics(h.now, 25, 4000)
	// The share was only added to Beszel 20 days ago.
	h.history = []map[string]any{statistics(ago(29), 20, 0), statistics(ago(20), 20, 3000), statistics(ago(10), 20, 3500)}
	h.tick(time.Minute, "frigate")
	f := look(t, a).Facts
	if d := f.Disks["NAS"]; f.Disk.Used != 25*gib || f.Disk.Total != 100*gib || d.Used != 4000*gib || d.Total != 8000*gib || d.Then != 3000*gib || d.Days != 20 {
		t.Errorf("got %+v %+v", f.Disk, f.Disks)
	}
	h.stats = statistics(h.now, 25, 0) // the share is gone
	h.tick(time.Minute, "frigate")
	if f := look(t, a).Facts; f.Disks == nil || len(f.Disks) != 0 {
		t.Errorf("a disk that is gone is not unknown: %+v", f.Disks)
	}
}

func TestStatus(t *testing.T) {
	h := newHub(t)
	a := h.adapter()
	for status, want := range map[string]model.HostStatus{"up": model.HostUp, "down": model.HostDown, "paused": model.HostPaused, "pending": model.HostPaused} {
		h.systems[0]["status"] = status
		if got := look(t, a); got.Status != want || got.Reachable != (status == "up") || got.Direct {
			t.Errorf("%s: %+v", status, got)
		}
	}
}

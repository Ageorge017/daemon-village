package village

import (
	"strings"
	"testing"
	"time"

	"daemon-village/internal/model"
	"daemon-village/internal/storage"
)

func TestLevelsDoNotFlicker(t *testing.T) {
	l := &Levels{}
	for _, s := range []struct {
		percent float64
		want    model.Level
	}{
		{79.9, model.LevelNormal}, {80, model.LevelWarning}, {78.5, model.LevelWarning}, {77.9, model.LevelNormal}, {79, model.LevelNormal},
		{90, model.LevelHigh}, {89, model.LevelHigh}, {87, model.LevelWarning}, {95, model.LevelCritical}, {94, model.LevelCritical}, {93, model.LevelCritical},
		{92.9, model.LevelHigh}, {97, model.LevelCritical}, {10, model.LevelNormal}, {100, model.LevelCritical}, {79, model.LevelWarning},
	} {
		if got := l.level("nas", s.percent); got != s.want {
			t.Errorf("%v%%: got %s, want %s", s.percent, got, s.want)
		}
		if again := l.level("nas", s.percent); again != s.want {
			t.Errorf("%v%% again: %s", s.percent, again)
		}
	}
}

func world(facts *model.HostFacts) model.HostObservation {
	return model.HostObservation{ID: "1", Name: "one", Reachable: true, Status: model.HostUp, ObservedAt: time.Now(), Facts: facts}
}

func build(t *testing.T, h model.HostObservation, config string, x Extra, now time.Time) []model.Landmark {
	t.Helper()
	cfg, err := ParseConfig([]byte(`{"landmarks": [` + config + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	v := []model.Village{Build(h, cfg, testPack(), now)}
	x.Source = "Beszel"
	AddLandmarks(v, []model.HostObservation{h}, cfg, x, now)
	return v[0].Landmarks
}

func TestStorage(t *testing.T) {
	const tb = 1 << 40
	own := model.Disk{Used: tb / 4, Total: tb}
	disks := func(d ...model.Disk) *model.HostFacts {
		f := &model.HostFacts{Disk: &own, Disks: map[string]model.Disk{}}
		for _, x := range d {
			f.Disks["nas"] = x
		}
		return f
	}
	good := storage.Reading{Used: tb, Total: 4 * tb, Type: "nfs"}
	const both, path = `{"type":"storage","name":"NAS","neighborhood":"one","source":{"beszel":"NAS","path":"/nas"}}`, `{"type":"storage","name":"NAS","neighborhood":"one","source":{"path":"/nas"}}`
	for _, tt := range []struct {
		name, config string
		facts        *model.HostFacts
		reading      storage.Reading
		cond         model.Condition
		percent      float64 // -1: none
		reason       string
	}{
		{"Beszel first", both, disks(model.Disk{Used: tb, Total: 2 * tb}), good, model.ConditionInUse, 50, "50% full"},
		{"then the path", both, disks(), good, model.ConditionInUse, 25, "25%"},
		{"path when Beszel is silent about disks", both, &model.HostFacts{}, good, model.ConditionInUse, 25, "25%"},
		{"neither", both, disks(), storage.Reading{Problem: "Not mounted? Found ext4"}, model.ConditionBoarded, -1, "lists no disk"},
		{"no size", both, disks(model.Disk{}), storage.Reading{Problem: "x"}, model.ConditionBoarded, -1, "no size"},
		{"the host's own disk", both, disks(own), storage.Reading{Problem: "x"}, model.ConditionBoarded, -1, "own disk"},
		{"only a path", path, nil, good, model.ConditionInUse, 25, "25%"},
		{"not mounted", path, nil, storage.Reading{Problem: "Not mounted? Found ext4"}, model.ConditionBoarded, -1, "Found ext4"},
	} {
		got := build(t, world(tt.facts), tt.config, Extra{Paths: map[string]storage.Reading{"/nas\nnetwork": tt.reading}}, time.Now())[1]
		if got.Condition != tt.cond || !strings.Contains(got.Reason, tt.reason) || (got.Percent == nil) != (tt.percent < 0) || got.Percent != nil && *got.Percent != tt.percent {
			t.Errorf("%s: %+v", tt.name, got)
		}
		if tt.cond == model.ConditionBoarded && (got.Level != model.LevelUnknown || got.Hint == "" || got.UsedBytes != nil) {
			t.Errorf("%s: numbers nobody can trust: %+v", tt.name, got)
		}
	}
}

func TestHosts(t *testing.T) {
	up := 50 * time.Hour
	now := time.Now()
	for _, tt := range []struct {
		name   string
		status model.HostStatus
		age    time.Duration
		cond   model.Condition
		level  model.Level
	}{
		{"up", model.HostUp, 0, model.ConditionUp, model.LevelNormal},
		{"down", model.HostDown, 0, model.ConditionDown, model.LevelCritical},
		{"paused", model.HostPaused, 0, model.ConditionPaused, model.LevelUnknown},
		{"frozen", model.HostUp, 200 * time.Second, model.ConditionLost, model.LevelUnknown},
		{"frozen for long", model.HostUp, 241 * time.Second, model.ConditionLost, model.LevelCritical},
	} {
		h := world(&model.HostFacts{Uptime: &up})
		h.Status, h.Reachable, h.ObservedAt = tt.status, tt.status == model.HostUp, now.Add(-tt.age)
		got := build(t, h, "", Extra{}, now)
		if len(got) != 1 || got[0].Name != "Town hall" || got[0].Art != "town-hall" || got[0].Condition != tt.cond || got[0].Level != tt.level {
			t.Errorf("%s: %+v", tt.name, got)
		}
		if (got[0].UptimeSeconds != nil) != (tt.name == "up") {
			t.Errorf("%s: uptime %v", tt.name, got[0].UptimeSeconds)
		}
	}
}

func TestPlacesAndMistakes(t *testing.T) {
	const s = `"source":{"path":"/a"}`
	got := build(t, world(nil), `{"type":"storage","name":"A","neighborhood":"one",`+s+`},{"type":"storage","name":"B","neighborhood":"1",`+s+`,"position":{"slot":1}},
		{"type":"host","name":"Tower","neighborhood":"one","art":"lighthouse","position":{"side":"right"}},{"type":"storage","name":"C","neighborhood":"two",`+s+`}`, Extra{}, time.Now())
	places := ""
	for _, m := range got {
		places += m.Name + " " + m.Side + " " + string(rune('0'+m.Slot)) + ", "
	}
	if places != "Tower right 1, A left 2, B left 1, " {
		t.Error(places)
	}
	for bad, want := range map[string]string{
		`{"type":"moat","name":"A","neighborhood":"x"}`:                                               "type must be",
		`{"type":"host","name":"A"}`:                                                                  "neighborhood",
		`{"type":"host","name":"A","neighborhood":"x",` + s + `}`:                                     "needs no source",
		`{"type":"storage","name":"A","neighborhood":"x"}`:                                            "source needs",
		`{"type":"storage","name":"A","neighborhood":"x","source":{"path":"nas"}}`:                    "begin with /",
		`{"type":"storage","name":"A","neighborhood":"x","source":{"path":"/a","filesystem":"z"}}`:    "nfs, not",
		`{"type":"host","name":"A","neighborhood":"x","position":{"side":"up"}}`:                      "left or right",
		`{"type":"host","name":"A","neighborhood":"x","position":{"slot":11}}`:                        "1 to 10",
		`{"type":"host","name":"A","neighborhood":"x"},{"type":"host","name":"B","neighborhood":"x"}`: "already has",
		`{"type":"host","name":"A","neighborhood":"x","position":{"slot":2}},{"type":"storage","name":"B","neighborhood":"x",` + s + `,"position":{"side":"left","slot":2}}`: "already stands",
		`{"type":"storage","name":"B","neighborhood":"x",` + s + `},{"type":"storage","name":"B","neighborhood":"x",` + s + `}`:                                              "used twice",
	} {
		if _, err := ParseConfig([]byte(`{"landmarks": [` + bad + `]}`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", bad, err)
		}
	}
	cfg, _ := ParseConfig([]byte(`{"landmarks": [{"type":"host","name":"Tower","neighborhood":"tow"}]}`))
	if got := Strangers(cfg, []model.HostObservation{world(nil)}); len(got) != 1 || !strings.Contains(got[0], "tow") {
		t.Errorf("%v", got)
	}
}

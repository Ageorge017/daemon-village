package server

import (
	"context"
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"daemon-village/internal/adapter/demo"
	"daemon-village/internal/model"
)

func TestForceLandmarks(t *testing.T) {
	s := newServer(t, true)
	for _, tt := range []struct {
		name  string
		level model.Level
		cond  model.Condition
	}{
		{"NAS", model.LevelNormal, model.ConditionInUse}, {"NAS", model.LevelWarning, model.ConditionInUse}, {"NAS", model.LevelHigh, model.ConditionInUse},
		{"NAS", model.LevelCritical, model.ConditionInUse}, {"NAS", model.LevelUnknown, model.ConditionBoarded},
		{"Town hall", model.LevelNormal, model.ConditionUp}, {"Town hall", model.LevelCritical, model.ConditionDown}, {"Town hall", model.LevelUnknown, model.ConditionPaused},
	} {
		w := get(s, "GET", "/api/v1/state?force="+url.QueryEscape("demo/landmark/"+tt.name+":"+string(tt.level)))
		var snap model.Snapshot
		if err := json.Unmarshal(w.Body.Bytes(), &snap); err != nil {
			t.Fatalf("%s %s: %d %s", tt.name, tt.level, w.Code, w.Body)
		}
		for _, m := range snap.Villages[0].Landmarks {
			if m.Name == tt.name && (m.Level != tt.level || m.Condition != tt.cond) {
				t.Errorf("%s forced %s: got %s, %s", tt.name, tt.level, m.Level, m.Condition)
			}
		}
	}
	if w := get(s, "GET", "/api/v1/state?force=demo/landmark/NAS:fainting"); w.Code != 400 {
		t.Errorf("got %d", w.Code)
	}
}

// A silent source: one miss is nothing, two are fog, a minute is an alarm.
func TestSilence(t *testing.T) {
	s := newServer(t, false)
	start := s.Now()
	at := func(d time.Duration) model.Village {
		s.Now = func() time.Time { return start.Add(d) }
		s.Poll(context.Background())
		return s.current().Villages[0]
	}
	s.Adapter = broken{}
	if v := at(15 * time.Second); v.Stale || v.Landmarks[0].Level != model.LevelNormal {
		t.Errorf("one miss: %+v", v.Landmarks[0])
	}
	if v := at(30 * time.Second); !v.Stale || v.Landmarks[0].Level != model.LevelUnknown || v.Landmarks[1].Condition != model.ConditionLost {
		t.Errorf("two misses: %+v", v.Landmarks)
	}
	if v := at(59 * time.Second); v.Landmarks[0].Level != model.LevelUnknown {
		t.Errorf("59 s: %+v", v.Landmarks[0])
	}
	if v := at(60 * time.Second); v.Landmarks[0].Level != model.LevelCritical || v.Landmarks[0].Condition != model.ConditionLost {
		t.Errorf("60 s: %+v", v.Landmarks[0])
	}
	s.Adapter = demo.New(func() time.Time { return start.Add(75 * time.Second) })
	if v := at(75 * time.Second); v.Stale || v.Landmarks[0].Level != model.LevelNormal {
		t.Errorf("back: %+v", v.Landmarks[0])
	}
	// The source being the host itself makes silence certain trouble.
	s.hosts[0].Direct, s.Adapter = true, broken{}
	at(90 * time.Second)
	if v := at(105 * time.Second); v.Landmarks[0].Condition != model.ConditionDown || v.Landmarks[0].Level != model.LevelCritical {
		t.Errorf("direct: %+v", v.Landmarks[0])
	}
}

package questlog

import (
	"testing"
	"time"

	"daemon-village/internal/model"
)

func (w *world) hall(c model.Condition, uptime time.Duration) {
	s := int64(uptime.Seconds())
	w.v.Stale = c != model.ConditionUp
	w.v.Paused = c == model.ConditionPaused
	w.v.Landmarks = []model.Landmark{{Type: model.LandmarkHost, Name: "Town hall", Condition: c, Reason: "r", UptimeSeconds: &s}}
}

func (w *world) nas(l model.Level, c model.Condition) {
	w.v.Landmarks = []model.Landmark{{Type: model.LandmarkStorage, Name: "NAS", Level: l, Condition: c, Reason: "r"}}
}

func TestHostNews(t *testing.T) {
	dir := t.TempDir()
	w := newWorld(t, dir)
	w.hall(model.ConditionUp, time.Hour)
	w.expect(w.look(0))
	w.hall(model.ConditionUp, 2*time.Hour+time.Minute) // a little off
	w.expect(w.look(time.Hour))
	w.hall(model.ConditionPaused, 0)
	w.expect(w.look(time.Hour))
	w.hall(model.ConditionUp, 4*time.Hour)
	w.expect(w.look(time.Hour))
	w.hall(model.ConditionDown, 0)
	w.expect(w.look(time.Minute), model.EventDown)
	w.expect(w.look(time.Hour))
	w.l = Open(dir, testPack) // it remembers across a restart
	w.expect(w.look(time.Minute))
	w.hall(model.ConditionUp, time.Minute)
	w.expect(w.look(time.Minute), model.EventUp, model.EventRebooted)
	w.hall(model.ConditionLost, 0)
	w.expect(w.look(time.Hour), model.EventFog)
	w.hall(model.ConditionUp, 2*time.Hour)
	w.expect(w.look(time.Hour), model.EventClear)
}

func TestStorageNews(t *testing.T) {
	w := newWorld(t, "")
	in := model.ConditionInUse
	w.nas(model.LevelWarning, in)
	w.expect(w.look(0), model.EventFilling)
	w.expect(w.look(time.Hour))
	w.nas(model.LevelCritical, in)
	w.expect(w.look(time.Hour), model.EventFull)
	w.nas(model.LevelUnknown, model.ConditionLost)
	w.expect(w.look(time.Hour))
	w.nas(model.LevelHigh, in)
	w.expect(w.look(time.Hour), model.EventRoom)
	w.nas(model.LevelUnknown, model.ConditionBoarded)
	w.expect(w.look(time.Hour), model.EventBoarded)
	w.nas(model.LevelHigh, in)
	w.expect(w.look(time.Hour), model.EventReopened, model.EventHigh)
	w.nas(model.LevelNormal, in)
	w.expect(w.look(time.Hour), model.EventRoom)
}

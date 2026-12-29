package questlog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"daemon-village/internal/model"
	"daemon-village/internal/pack"
)

var testPack = &pack.Pack{Characters: map[string]pack.Character{
	"owl": {Title: "Watch Owl", Phrases: map[model.EventKind][]string{model.EventFainting: {"{title} lost its glasses and fainted."}}},
}}

type world struct {
	t   *testing.T
	l   *Log
	now time.Time
	v   model.Village
}

func newWorld(t *testing.T, dir string) *world {
	w := &world{t: t, l: Open(dir, testPack), now: time.UnixMilli(1_800_000_000_000)}
	w.v = model.Village{HostID: "h", Name: "Home"}
	w.set("frigate", model.StateIdle)
	return w
}

func (w *world) set(name string, s model.State) *model.Villager {
	for i := range w.v.Villagers {
		if w.v.Villagers[i].Name == name {
			w.v.Villagers[i].State = s
			w.v.Villagers[i].Reason = "because " + string(s)
			return &w.v.Villagers[i]
		}
	}
	w.v.Villagers = append(w.v.Villagers, model.Villager{Name: name, Character: "owl", State: s, Reason: "because " + string(s)})
	return &w.v.Villagers[len(w.v.Villagers)-1]
}

// look records the village after some time and returns only the new entries.
func (w *world) look(after time.Duration) []model.Event {
	w.now = w.now.Add(after)
	last := w.l.Latest()
	w.v.ObservedAtMs = w.now.UnixMilli()
	w.l.Record([]model.Village{w.v}, w.now)
	return w.l.After(last)
}

func (w *world) expect(got []model.Event, want ...model.EventKind) {
	w.t.Helper()
	var kinds []model.EventKind
	for _, e := range got {
		kinds = append(kinds, e.Kind)
		if e.Text == "" || e.Detail == "" || e.Name == "" || strings.Contains(e.Text, "{") {
			w.t.Errorf("incomplete entry %+v", e)
		}
	}
	if fmt.Sprint(kinds) != fmt.Sprint(want) {
		w.t.Errorf("got %v, want %v", kinds, want)
	}
}

func yes(b bool) *bool { return &b }

func TestFirstLookIsNotNews(t *testing.T) {
	w := newWorld(t, "")
	w.set("frigate", model.StateFainting).UpdateAvailable = yes(true)
	w.expect(w.look(0))
	w.expect(w.look(time.Minute))
}

func TestEveryChange(t *testing.T) {
	w := newWorld(t, "")
	w.look(0)
	for _, step := range []struct {
		state model.State
		want  []model.EventKind
	}{
		{model.StateBusy, nil},
		{model.StateIdle, nil},
		{model.StateHeavy, []model.EventKind{model.EventHeavy}},
		{model.StateBusy, []model.EventKind{model.EventEased}},
		{model.StateAsleep, []model.EventKind{model.EventAsleep}},
		{model.StateIdle, []model.EventKind{model.EventWoke}},
		{model.StateSick, []model.EventKind{model.EventSick}},
		{model.StateHeavy, []model.EventKind{model.EventRecovered, model.EventHeavy}},
		{model.StateDizzy, []model.EventKind{model.EventDizzy}},
		{model.StateFainting, []model.EventKind{model.EventFainting}},
		{model.StateBlocked, []model.EventKind{model.EventBlocked}},
		{model.StateBusy, []model.EventKind{model.EventRecovered}},
		{model.StateBlocked, []model.EventKind{model.EventBlocked}},
		{model.StateSick, []model.EventKind{model.EventSick}},
		{model.StateAsleep, []model.EventKind{model.EventAsleep}},
	} {
		w.set("frigate", step.state)
		w.expect(w.look(time.Hour), step.want...)
	}
	v := w.set("frigate", model.StateAsleep)
	v.Missing = true
	w.expect(w.look(time.Hour), model.EventMissing)
	v.Missing, v.State = false, model.StateIdle
	w.expect(w.look(time.Hour), model.EventWoke)
	v.UpdateAvailable = yes(false)
	w.expect(w.look(time.Hour))
	v.UpdateAvailable = yes(true)
	w.expect(w.look(time.Hour), model.EventUpdate)
	v.UpdateAvailable = nil
	w.expect(w.look(time.Hour))
	v.UpdateAvailable = yes(false)
	w.expect(w.look(time.Hour), model.EventUpdated)
	w.set("newcomer", model.StateFainting)
	w.expect(w.look(time.Hour), model.EventArrived, model.EventFainting)
	w.v.Villagers = w.v.Villagers[:1]
	w.expect(w.look(time.Hour), model.EventLeft)
}

func TestStoryAndFacts(t *testing.T) {
	w := newWorld(t, "")
	w.look(0)
	w.set("frigate", model.StateFainting)
	e := w.look(time.Minute)[0]
	if e.Text != "The Watch Owl lost its glasses and fainted." || e.Detail != "because fainting" || e.Name != "frigate" {
		t.Errorf("got %+v", e)
	}
}

func TestRecoveryCoversTheWholeTrouble(t *testing.T) {
	w := newWorld(t, "")
	w.look(0)
	w.set("frigate", model.StateDizzy)
	w.look(time.Minute)
	w.set("frigate", model.StateFainting)
	w.look(5 * time.Minute)
	w.set("frigate", model.StateBusy)
	if e := w.look(7 * time.Minute); len(e) != 1 || !strings.Contains(e[0].Detail, "12m") {
		t.Errorf("got %+v", e)
	}
}

func TestRepeatsFold(t *testing.T) {
	w := newWorld(t, "")
	w.look(0)
	for range 5 {
		w.set("frigate", model.StateDizzy)
		w.look(time.Minute)
		w.set("frigate", model.StateIdle)
		w.look(time.Minute)
	}
	all := w.l.After(0)
	if len(all) != 2 || all[0].Count != 5 || all[1].Count != 5 || all[0].AtMs-all[0].FirstMs != (8*time.Minute).Milliseconds() {
		t.Errorf("got %+v", all)
	}
	w.set("frigate", model.StateDizzy)
	if e := w.look(31 * time.Minute); len(e) != 1 || e[0].Count != 1 {
		t.Errorf("folded after a long gap: %+v", e)
	}
}

func TestFogHidesVillagerNews(t *testing.T) {
	w := newWorld(t, "")
	w.look(0)
	w.v.Stale = true
	w.set("frigate", model.StateFainting)
	w.expect(w.look(time.Hour), model.EventFog)
	w.expect(w.look(time.Hour))
	w.v.Stale = false
	w.expect(w.look(time.Hour), model.EventClear, model.EventFainting)
}

func TestRestart(t *testing.T) {
	dir := t.TempDir()
	w := newWorld(t, dir)
	w.look(0)
	w.set("frigate", model.StateFainting)
	w.look(time.Minute)

	w.l = Open(dir, testPack)
	if len(w.l.After(0)) != 1 {
		t.Fatal("history was lost")
	}
	w.expect(w.look(time.Minute)) // nothing changed while it was off
	w.l = Open(dir, testPack)
	w.set("frigate", model.StateIdle)
	w.expect(w.look(time.Hour), model.EventRecovered)
	files, _ := os.ReadDir(dir)
	if len(files) != 1 {
		t.Errorf("left files behind: %v", files)
	}
}

func TestWritesOnlyOnChange(t *testing.T) {
	dir := t.TempDir()
	w := newWorld(t, dir)
	w.look(0)
	path := filepath.Join(dir, fileName)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	w.set("frigate", model.StateBusy)
	w.look(time.Minute)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("wrote the file although nothing worth logging changed")
	}
}

func quiet(t *testing.T) *bytes.Buffer {
	var b bytes.Buffer
	log.SetOutput(&b)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &b
}

func TestDamagedFileIsKept(t *testing.T) {
	said := quiet(t)
	for _, bad := range []string{"{half", `{"format":99}`, "null"} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, fileName), []byte(bad), 0o600)
		w := newWorld(t, dir)
		w.look(0)
		kept, _ := filepath.Glob(filepath.Join(dir, "*.damaged-*"))
		b, _ := os.ReadFile(filepath.Join(dir, fileName))
		if len(kept) != 1 || !json.Valid(b) || !strings.Contains(said.String(), "unreadable") {
			t.Errorf("%s: kept %v, new file %q", bad, kept, b)
		}
	}
}

func TestUnwritableFolder(t *testing.T) {
	said := quiet(t)
	file := filepath.Join(t.TempDir(), "not-a-folder")
	os.WriteFile(file, nil, 0o600)
	w := newWorld(t, file)
	w.look(0)
	w.set("frigate", model.StateFainting)
	w.expect(w.look(time.Minute), model.EventFainting)
	if n := strings.Count(said.String(), "cannot save"); n > 1 || said.Len() == 0 {
		t.Errorf("said it %d times: %s", n, said)
	}
}

func TestLimits(t *testing.T) {
	w := newWorld(t, "")
	w.look(0)
	for range 400 {
		w.set("frigate", model.StateAsleep)
		w.look(31 * time.Minute)
		w.set("frigate", model.StateIdle)
		w.look(31 * time.Minute)
	}
	if n := len(w.l.After(0)); n != maxEvents {
		t.Errorf("kept %d", n)
	}
	w.look(31 * 24 * time.Hour)
	if n := len(w.l.After(0)); n != 0 {
		t.Errorf("kept %d old entries", n)
	}
}

func TestErrandsNeverPushOutTrouble(t *testing.T) {
	l := Open(t.TempDir(), nil)
	now := time.Unix(1_800_000_000, 0)
	l.write("h", "owl", model.EventFainting, "a", "b", now)
	for range maxErrands + 50 {
		l.Tell([]model.Event{{Kind: model.EventErrand, Text: "x"}}, now)
	}
	got := l.After(0)
	if len(got) != maxErrands+1 || got[0].Kind != model.EventFainting {
		t.Errorf("%d entries, the first is %s", len(got), got[0].Kind)
	}
	for i := 1; i < len(got); i++ {
		if got[i].ID <= got[i-1].ID {
			t.Fatal("IDs do not grow")
		}
	}
}

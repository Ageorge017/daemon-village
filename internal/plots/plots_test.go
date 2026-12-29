package plots

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"daemon-village/internal/model"
)

var start = time.Unix(1_800_000_000, 0)

func look(p *Plots, at time.Time, names ...string) map[string]int {
	v := model.Village{HostID: "h"}
	for _, n := range names {
		missing := n[0] == '?'
		if missing {
			n = n[1:]
		}
		v.Villagers = append(v.Villagers, model.Villager{ID: "h/" + n, Name: n, Missing: missing})
	}
	p.Assign([]model.Village{v}, at)
	got := map[string]int{}
	for _, x := range v.Villagers {
		got[x.Name] = x.Plot
	}
	return got
}

func TestNobodyMoves(t *testing.T) {
	p := Open("")
	day := 24 * time.Hour
	look(p, start, "a", "b", "c")
	if got := look(p, start.Add(time.Minute), "0new", "a", "c"); got["a"] != 0 || got["c"] != 2 || got["0new"] != 3 {
		t.Errorf("b left, one came: %v", got)
	}
	if got := look(p, start.Add(6*day), "a", "b", "c"); got["b"] != 1 {
		t.Errorf("b came back within a week: %v", got)
	}
	look(p, start.Add(7*day), "a", "c")
	look(p, start.Add(15*day), "a", "c")
	if got := look(p, start.Add(15*day), "a", "c", "d"); got["d"] != 1 {
		t.Errorf("b's plot should be free after a week: %v", got)
	}
	look(p, start.Add(16*day), "a", "?c")
	if got := look(p, start.Add(60*day), "a", "?c"); got["c"] != 2 {
		t.Errorf("a missing villager still shown keeps its plot: %v", got)
	}
	if known, recent := p.Remembers("h", "c", start.Add(60*day)); !known || recent {
		t.Errorf("known %v, recent %v", known, recent)
	}
}

func TestSurvivesRestartAndDamage(t *testing.T) {
	dir := t.TempDir()
	look(Open(dir), start, "a", "b", "c")
	if got := look(Open(dir), start, "c", "b", "z"); got["c"] != 2 || got["b"] != 1 || got["z"] != 3 {
		t.Errorf("after a restart: %v", got)
	}
	for _, bad := range []string{`{`, `{"format":9,"hosts":{}}`, `{"format":1}`, `{"format":1,"hosts":{"h":null}}`,
		`{"format":1,"hosts":{"h":{"a":null}}}`, `{"format":1,"hosts":{"h":{"a":{"plot":1},"b":{"plot":1}}}}`, `{"format":1,"hosts":{"h":{"a":{"plot":-1}}}}`} {
		if err := os.WriteFile(filepath.Join(dir, fileName), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := look(Open(dir), start, "a", "b"); got["a"] != 0 || got["b"] != 1 {
			t.Errorf("%s: %v", bad, got)
		}
	}
	if kept, _ := filepath.Glob(filepath.Join(dir, "*.damaged-*")); len(kept) == 0 {
		t.Error("the damaged file was not kept")
	}
}

func TestNoSharedPlots(t *testing.T) {
	p := Open("")
	v := model.Village{HostID: "h", Villagers: []model.Villager{{ID: "1", Name: "same"}, {ID: "2", Name: "same"}, {ID: "3", Name: "x"}}}
	p.Assign([]model.Village{v}, start)
	seen := map[int]bool{}
	for _, x := range v.Villagers {
		if seen[x.Plot] {
			t.Errorf("plot %d is shared", x.Plot)
		}
		seen[x.Plot] = true
	}
}

package village

import (
	"strings"
	"testing"
	"time"

	"daemon-village/internal/model"
	"daemon-village/internal/pack"
)

func ptr[T any](v T) *T { return &v }

type classifyCase struct {
	name string
	o    model.Observation
	vc   VillagerConfig
	want model.State
}

// The host in these cases has 1000 bytes of RAM.
var moreStates = []classifyCase{
	{"restarting", model.Observation{Phase: model.PhaseRestarting}, VillagerConfig{}, model.StateDizzy},
	{"crash loop beats dizzy", model.Observation{Phase: model.PhaseRestarting, RecentRestarts: ptr(3)}, VillagerConfig{}, model.StateFainting},
	{"unhealthy beats heavy and busy", model.Observation{Phase: model.PhaseRunning, Health: model.HealthUnhealthy, MemUsed: ptr(uint64(990)), CPUPercent: ptr(50.0)}, VillagerConfig{}, model.StateSick},
	{"still starting", model.Observation{Phase: model.PhaseRunning, Health: model.HealthStarting}, VillagerConfig{}, model.StateIdle},
	{"memory just below", model.Observation{Phase: model.PhaseRunning, MemUsed: ptr(uint64(849))}, VillagerConfig{}, model.StateIdle},
	{"memory at threshold beats busy", model.Observation{Phase: model.PhaseRunning, MemUsed: ptr(uint64(850)), CPUPercent: ptr(50.0)}, VillagerConfig{}, model.StateHeavy},
	{"limit is used before host", model.Observation{Phase: model.PhaseRunning, MemUsed: ptr(uint64(90)), MemLimit: ptr(uint64(100))}, VillagerConfig{}, model.StateHeavy},
	{"missing", model.Observation{Phase: model.PhaseMissing}, VillagerConfig{}, model.StateAsleep},
}

func TestNamedButNeverReported(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Villagers = map[string]VillagerConfig{"here": {}, "absent": {Character: "owl"}}
	host := model.HostObservation{Containers: []model.Observation{{Name: "here", Phase: model.PhaseRunning}}}
	one := BuildAll([]model.HostObservation{host}, cfg, testPack(), nil, time.Now())
	if v := one[0].Villagers; len(v) != 2 || !v[1].Missing || v[1].Name != "absent" || v[1].State != model.StateAsleep {
		t.Errorf("got %+v", v)
	}
}

func TestMissingShowsOnlyWhenNamed(t *testing.T) {
	h := model.HostObservation{Containers: []model.Observation{{Name: "named", Phase: model.PhaseMissing}, {Name: "other", Phase: model.PhaseMissing}}}
	cfg := DefaultConfig()
	cfg.Villagers = map[string]VillagerConfig{"named": {}}
	if v := Build(h, cfg, testPack(), time.Now()).Villagers; len(v) != 1 || v[0].Name != "named" {
		t.Errorf("got %+v", v)
	}
}

func TestClassify(t *testing.T) {
	run := model.PhaseRunning
	tests := []classifyCase{
		{"nothing known", model.Observation{Phase: run}, VillagerConfig{}, model.StateIdle},
		{"cpu just below", model.Observation{Phase: run, CPUPercent: ptr(4.99)}, VillagerConfig{}, model.StateIdle},
		{"cpu at threshold", model.Observation{Phase: run, CPUPercent: ptr(5.0)}, VillagerConfig{}, model.StateBusy},
		{"net just below", model.Observation{Phase: run, NetBytesPerSec: ptr(uint64(499_999))}, VillagerConfig{}, model.StateIdle},
		{"net at threshold", model.Observation{Phase: run, NetBytesPerSec: ptr(uint64(500_000))}, VillagerConfig{}, model.StateBusy},
		{"two restarts", model.Observation{Phase: run, RecentRestarts: ptr(2)}, VillagerConfig{}, model.StateIdle},
		{"three restarts beats busy", model.Observation{Phase: run, RecentRestarts: ptr(3), CPUPercent: ptr(50.0)}, VillagerConfig{}, model.StateFainting},
		{"clean stop", model.Observation{Phase: model.PhaseExited, ExitCode: ptr(0)}, VillagerConfig{}, model.StateAsleep},
		{"sigterm stop", model.Observation{Phase: model.PhaseExited, ExitCode: ptr(143)}, VillagerConfig{}, model.StateAsleep},
		{"unknown exit code", model.Observation{Phase: model.PhaseExited}, VillagerConfig{}, model.StateAsleep},
		{"crashed and stayed down", model.Observation{Phase: model.PhaseExited, ExitCode: ptr(137)}, VillagerConfig{}, model.StateFainting},
		{"ignored exit code", model.Observation{Phase: model.PhaseExited, ExitCode: ptr(137)}, VillagerConfig{IgnoreExitCodes: []int{137}}, model.StateAsleep},
		{"paused", model.Observation{Phase: model.PhasePaused}, VillagerConfig{}, model.StateAsleep},
		{"created", model.Observation{Phase: model.PhaseCreated}, VillagerConfig{}, model.StateAsleep},
		{"dead", model.Observation{Phase: model.PhaseDead}, VillagerConfig{}, model.StateFainting},
	}
	for _, tt := range append(tests, moreStates...) {
		t.Run(tt.name, func(t *testing.T) {
			got, reason, conditions := Classify(tt.o, DefaultConfig().Thresholds, tt.vc, ptr(uint64(1000)))
			if got != tt.want || reason == "" || conditions[0] != got {
				t.Errorf("got %s %q %v, want %s", got, reason, conditions, tt.want)
			}
		})
	}
}

func TestMemoryBasis(t *testing.T) {
	const mb = 1 << 20
	used, limit, host := ptr(uint64(256*mb)), ptr(uint64(512*mb)), ptr(uint64(1024*mb))
	tests := []struct {
		name string
		o    model.Observation
		vc   VillagerConfig
		host *uint64
		left *float64
		text string
	}{
		{"limit first", model.Observation{MemUsed: used, MemLimit: limit}, VillagerConfig{MemoryBudgetMB: 300}, host, ptr(50.0), "limit"},
		{"then budget", model.Observation{MemUsed: used}, VillagerConfig{MemoryBudgetMB: 320}, host, ptr(20.0), "budget"},
		{"then host", model.Observation{MemUsed: used}, VillagerConfig{}, host, ptr(75.0), "host"},
		{"over budget stops at zero", model.Observation{MemUsed: used}, VillagerConfig{MemoryBudgetMB: 100}, host, ptr(0.0), "budget"},
		{"no basis is unknown", model.Observation{MemUsed: used}, VillagerConfig{}, nil, nil, "256 MB used"},
		{"no reading is unknown", model.Observation{}, VillagerConfig{}, host, nil, "—"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := mp(tt.o, tt.vc, tt.host)
			if (g.Left == nil) != (tt.left == nil) || (g.Left != nil && *g.Left != *tt.left) || !strings.Contains(g.Text, tt.text) {
				t.Errorf("got %v %q", g.Left, g.Text)
			}
		})
	}
}

func testPack() *pack.Pack {
	return &pack.Pack{
		Name:              "test",
		Characters:        map[string]pack.Character{"owl": {DefaultHome: "tower"}, "cat": {DefaultHome: "hut"}},
		GenericCharacters: []string{"cat"},
		Homes:             map[string]pack.Home{"tower": {}, "hut": {}, "cottage": {}},
	}
}

func TestAssign(t *testing.T) {
	label := map[string]string{labelCharacter: "owl", labelHome: "hut"}
	tests := []struct {
		name            string
		labels          map[string]string
		vc              VillagerConfig
		character, home string
	}{
		{"generic", nil, VillagerConfig{}, "cat", "hut"},
		{"labels", label, VillagerConfig{}, "owl", "hut"},
		{"config beats labels", label, VillagerConfig{Character: "cat", Home: "tower"}, "cat", "tower"},
		{"unknown labels are ignored", map[string]string{labelCharacter: "ghost", labelHome: "moon"}, VillagerConfig{}, "cat", "hut"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, h := assign(model.Observation{Name: "x", Labels: tt.labels}, tt.vc, testPack())
			if c != tt.character || h != tt.home {
				t.Errorf("got %s at %s", c, h)
			}
		})
	}
}

func TestDaylight(t *testing.T) {
	for in, want := range map[string]string{
		`{}`:                              "07:00 19:00",
		`{"daylight":{"sunset":"21:30"}}`: "07:00 21:30",
		`{"daylight":{"off":true}}`:       "always day",
	} {
		c, err := ParseConfig([]byte(in))
		got := "always day"
		if l := c.Light(); l != nil {
			got = l.Sunrise + " " + l.Sunset
		}
		if err != nil || got != want {
			t.Errorf("%s: got %s, %v", in, got, err)
		}
	}
}

type memory map[string]bool // "host/name": left recently

func (m memory) Remembers(hostID, name string, _ time.Time) (known, recent bool) {
	recent, known = m[hostID+"/"+name]
	return known, recent
}

func TestMissingOnTheRightHost(t *testing.T) {
	run := func(names ...string) (out []model.Observation) {
		for _, n := range names {
			out = append(out, model.Observation{Name: n, Phase: model.PhaseRunning})
		}
		return out
	}
	hosts := []model.HostObservation{{ID: "1", Name: "one", Containers: run("agent", "moved-long-ago", "moved-today")}, {ID: "2", Name: "two"}}
	cfg := DefaultConfig()
	cfg.Villagers = map[string]VillagerConfig{"agent": {}, "lost": {}, "never-seen": {}, "two/plex": {}, "moved-long-ago": {}, "moved-today": {}}
	got := BuildAll(hosts, cfg, testPack(), memory{"2/lost": false, "2/moved-long-ago": false, "2/moved-today": true}, time.Now())
	names := func(v model.Village) (s string) {
		for _, x := range v.Villagers {
			if x.Missing {
				s += x.Name + " "
			}
		}
		return s
	}
	if a, b := names(got[0]), names(got[1]); a != "never-seen " || b != "lost moved-today plex " {
		t.Errorf("one misses %q, two misses %q", a, b)
	}
}

func TestSettingsForOneSystem(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Villagers = map[string]VillagerConfig{"agent": {Character: "owl"}, "two/agent": {Character: "cat", Home: "square"}}
	hosts := []model.HostObservation{{ID: "1", Name: "one", Containers: []model.Observation{{Name: "agent"}}}, {ID: "2", Name: "two", Containers: []model.Observation{{Name: "agent"}}}}
	got := BuildAll(hosts, cfg, testPack(), nil, time.Now())
	if a, b := got[0].Villagers[0], got[1].Villagers[0]; a.Character != "owl" || b.Character != "cat" || b.Home != "cottage" {
		t.Errorf("got %s, and %s in %s", a.Character, b.Character, b.Home)
	}
}

func TestStale(t *testing.T) {
	now := time.Unix(1000, 0)
	build := func(reachable bool, age time.Duration) bool {
		h := model.HostObservation{Reachable: reachable, ObservedAt: now.Add(-age)}
		return Build(h, DefaultConfig(), testPack(), now).Stale
	}
	if build(true, 180*time.Second) || !build(true, 181*time.Second) || !build(false, 0) {
		t.Error("stale should mean unreachable, or older than 180 seconds")
	}
}

func TestParseConfig(t *testing.T) {
	c, err := ParseConfig([]byte(`{"thresholds":{"busyCPUPercent":9}}`))
	if err != nil || c.Thresholds.BusyCPUPercent != 9 || c.Thresholds.BusyNetKBps != 500 {
		t.Errorf("defaults not kept: %+v, %v", c, err)
	}
	for _, bad := range []string{
		`{"password":"x"}`, `{"villagers":{"a":{"token":"x"}}}`, `{} {}`, `{"staleAfterSeconds":0}`,
		`{"daylight":{"sunrise":"7:00"}}`, `{"daylight":{"sunrise":"20:00"}}`, `{"daylight":{"sunset":"08:00"}}`,
		`{"kiosk":{"dimFrom":"22","dimTo":"07:00","dimPercent":25}}`, `{"kiosk":{"dimFrom":"25:00","dimTo":"07:00","dimPercent":25}}`,
		`{"kiosk":{"dimFrom":"7:00","dimTo":"08:00","dimPercent":25}}`, `{"kiosk":{"dimFrom":"07:00","dimTo":"07:00","dimPercent":25}}`,
		`{"kiosk":{"dimFrom":"22:00","dimTo":"07:00"}}`, `{`,
	} {
		if _, err := ParseConfig([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	c.Villagers = map[string]VillagerConfig{"a": {Character: "ghost"}}
	if c.CheckAgainst(testPack()) == nil {
		t.Error("accepted an unknown character")
	}
	c.Villagers = map[string]VillagerConfig{"a": {Home: "moon"}}
	if c.CheckAgainst(testPack()) == nil {
		t.Error("accepted an unknown home")
	}
}

func TestNeedsMustNameOthers(t *testing.T) {
	for text, ok := range map[string]bool{`["vpn"]`: true, `["home/vpn"]`: true, `[""]`: false, `["sab"]`: false, `"vpn"`: false} {
		if _, err := ParseConfig([]byte(`{"villagers":{"sab":{"needs":` + text + `}}}`)); (err == nil) != ok {
			t.Errorf("%s: %v", text, err)
		}
	}
}

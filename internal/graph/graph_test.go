package graph

import (
	"slices"
	"strings"
	"testing"

	"daemon-village/internal/model"
)

type town struct {
	hosts    []model.HostObservation
	villages []model.Village
	needs    map[string][]string
	met      [][2]string
}

// build reads "name:state" words, all on one host.
func build(words string) *town {
	t := &town{needs: map[string][]string{}}
	h, v := model.HostObservation{ID: "h", Name: "home"}, model.Village{HostID: "h", Name: "home"}
	for _, w := range strings.Fields(words) {
		name, state, _ := strings.Cut(w, ":")
		h.Containers = append(h.Containers, model.Observation{ID: "id-" + name, Name: name, Project: "p", Service: name})
		v.Villagers = append(v.Villagers, model.Villager{ID: "h/id-" + name, Name: name, State: model.State(state), Reason: "own " + state, Conditions: []model.State{model.State(state)}})
	}
	t.hosts, t.villages = []model.HostObservation{h}, []model.Village{v}
	return t
}

func (t *town) connect() ([]string, map[string]model.Villager) {
	unknown := Connect(t.villages, t.hosts, func(_ model.HostObservation, name string) []string { return t.needs[name] }, t.met)
	out := map[string]model.Villager{}
	for _, v := range t.villages {
		for _, x := range v.Villagers {
			out[x.Name] = x
		}
	}
	return unknown, out
}

func TestBlocked(t *testing.T) {
	for name, c := range map[string]struct {
		town  string
		needs map[string][]string
		want  string // who waits for whom
	}{
		"all well":                      {"a:idle b:busy", map[string][]string{"a": {"b"}}, ""},
		"unhealthy":                     {"a:idle b:sick", map[string][]string{"a": {"b"}}, "a<b"},
		"restarting":                    {"a:busy b:dizzy", map[string][]string{"a": {"b"}}, "a<b"},
		"stopped on purpose":            {"a:idle b:asleep", map[string][]string{"a": {"b"}}, "a<b"},
		"its own trouble gives way":     {"a:fainting b:fainting", map[string][]string{"a": {"b"}}, "a<b"},
		"asleep needs nothing":          {"a:asleep b:fainting", map[string][]string{"a": {"b"}}, ""},
		"heavy is not down":             {"a:idle b:heavy", map[string][]string{"a": {"b"}}, ""},
		"trouble of its own":            {"a:sick b:idle", map[string][]string{"a": {"b"}}, ""},
		"a chain names the first cause": {"a:sick b:sick c:fainting", map[string][]string{"a": {"b"}, "b": {"c"}}, "a<c b<c"},
		"a healthy link in a chain":     {"a:idle b:idle c:fainting", map[string][]string{"a": {"b"}, "b": {"c"}}, "a<c b<c"},
		"a sleeping link in a chain":    {"a:idle b:asleep c:fainting", map[string][]string{"a": {"b"}, "b": {"c"}}, "a<c"},
		"a circle keeps one in trouble": {"a:sick b:sick c:sick", map[string][]string{"a": {"b"}, "b": {"c"}, "c": {"a"}}, "b<a c<a"},
		"one sick in a circle":          {"a:idle b:sick", map[string][]string{"a": {"b"}, "b": {"a"}}, "a<b"},
		"a circle with a cause outside": {"a:sick b:sick z:fainting", map[string][]string{"a": {"b"}, "b": {"a", "z"}}, "a<z b<z"},
		"needing itself":                {"a:sick", map[string][]string{"a": {"a"}}, ""},
		"by system":                     {"a:idle b:sick", map[string][]string{"a": {"home/b"}}, "a<b"},
	} {
		w := build(c.town)
		w.needs = c.needs
		_, got := w.connect()
		var waits []string
		for who, v := range got {
			if (v.State == model.StateBlocked) != (v.BlockedBy != "") {
				t.Errorf("%s: %+v", name, v)
			}
			if v.BlockedBy != "" {
				waits = append(waits, who+"<"+strings.TrimPrefix(v.BlockedBy, "h/id-"))
			}
		}
		slices.Sort(waits)
		if s := strings.Join(waits, " "); s != c.want {
			t.Errorf("%s: %q, want %q", name, s, c.want)
		}
	}
}

func TestOwnTroubleIsStillTold(t *testing.T) {
	w := build("sab:sick vpn:fainting")
	w.needs["sab"] = []string{"vpn"}
	_, got := w.connect()
	if s := got["sab"]; s.Reason != "Waiting for vpn: own fainting" || !slices.Equal(s.Conditions, []model.State{model.StateBlocked, model.StateSick}) {
		t.Errorf("%+v", s)
	}
	// Trouble that remains once the cause is well shows again.
	w = build("sab:sick vpn:idle")
	w.needs["sab"] = []string{"vpn"}
	if _, got = w.connect(); got["sab"].State != model.StateSick {
		t.Errorf("%+v", got["sab"])
	}
}

func TestSharedNetwork(t *testing.T) {
	long := strings.Repeat("0123456789abcdef", 4)
	for _, ref := range []string{long, "vpn"} {
		w := build("sab:idle vpn:asleep other:idle")
		w.hosts[0].Containers[1].ID, w.villages[0].Villagers[1].ID = long[:12], "h/"+long[:12] // as Beszel knows it
		w.hosts[0].Containers[0].NetworkOf = ref
		if _, got := w.connect(); got["sab"].BlockedBy != "h/"+long[:12] || got["other"].BlockedBy != "" {
			t.Errorf("%s: %+v", ref, got)
		}
	}
	w := build("sab:idle vpn:asleep")
	w.hosts[0].Containers[0].NetworkOf = strings.Repeat("f", 64) // of a container that was replaced
	if _, got := w.connect(); got["sab"].State != model.StateIdle {
		t.Error("blocked by nobody")
	}
}

func TestWeakLinksDoNotBlock(t *testing.T) {
	w := build("a:idle b:fainting c:fainting")
	w.hosts[0].Containers[0].StartsAfter = []string{"b"}
	w.met = [][2]string{{"h/a", "h/c"}, {"h/a", "h/gone"}}
	_, got := w.connect()
	if a := got["a"]; a.State != model.StateIdle || !slices.Equal(a.Links, []string{"h/id-b", "h/id-c"}) || !slices.Equal(a.Near, []string{"h/id-b"}) {
		t.Errorf("%+v", a)
	}
	if !slices.Equal(got["c"].Links, []string{"h/id-a"}) || got["c"].Near != nil {
		t.Errorf("%+v", got["c"])
	}
	w = build("a:idle b:idle")
	w.hosts[0].Containers[0].StartsAfter, w.hosts[0].Containers[1].Project = []string{"b"}, "another"
	if _, got = w.connect(); len(got["a"].Links) > 0 {
		t.Error("linked across two Compose projects")
	}
}

func TestOldNewsBlamesNobody(t *testing.T) {
	w := build("a:idle b:sick")
	w.needs["a"] = []string{"b", "nobody"}
	w.villages[0].Stale = true
	unknown, got := w.connect()
	if got["a"].State != model.StateIdle || !slices.Equal(unknown, []string{"nobody"}) {
		t.Errorf("%v %+v", unknown, got["a"])
	}
}

// Package village turns raw observations into villagers. It is the only place
// that decides a state.
package village

import (
	"fmt"
	"hash/fnv"
	"maps"
	"slices"
	"strings"
	"time"

	"daemon-village/internal/model"
	"daemon-village/internal/pack"
	"daemon-village/internal/roles"
)

const (
	labelCharacter = "daemonvillage.character"
	labelHome      = "daemonvillage.home"
	labelRoles     = "daemonvillage.roles"
)

// Build turns one host's observation into a village.
func Build(h model.HostObservation, cfg Config, p *pack.Pack, now time.Time) model.Village {
	v := model.Village{
		HostID:       h.ID,
		Name:         h.Name,
		Stale:        !h.Reachable || now.Sub(h.ObservedAt) > time.Duration(cfg.StaleAfterSeconds)*time.Second,
		ObservedAtMs: h.ObservedAt.UnixMilli(),
		Villagers:    []model.Villager{},
	}
	for _, o := range h.Containers {
		vc, named := cfg.For(h, o.Name)
		if o.Phase == model.PhaseMissing && !named {
			continue // removed for good, as far as anyone knows
		}
		state, reason, conditions := Classify(o, cfg.Thresholds, vc, h.MemTotal)
		character, home := assign(o, vc, p)
		v.Villagers = append(v.Villagers, model.Villager{
			ID: h.ID + "/" + o.ID, Name: o.Name, Character: character, Home: home,
			Missing: o.Phase == model.PhaseMissing,
			State:   state, Reason: reason, Conditions: conditions,
			UpdateAvailable: o.UpdateAvailable, Roles: playing(o, vc),
			Sheet: sheet(o, state, vc, h.MemTotal, h.ObservedAt),
		})
	}
	return v
}

// playing resolves the roles: config, then labels, then the catalog.
func playing(o model.Observation, vc VillagerConfig) []roles.Role {
	if vc.Roles != nil {
		return vc.Roles
	}
	if l, ok := o.Labels[labelRoles]; ok {
		return append([]roles.Role{}, roles.Parse(l)...)
	}
	return append([]roles.Role{}, roles.Of(o.Image)...)
}

// Memory knows which host a container was last seen on.
type Memory interface {
	Remembers(hostID, name string, now time.Time) (known, recent bool)
}

// BuildAll builds every village. A container that village.json names but no
// host reports is shown as missing on the host where it last was.
func BuildAll(hosts []model.HostObservation, cfg Config, p *pack.Pack, memory Memory, now time.Time) []model.Village {
	reported := map[string]int{} // on how many hosts
	seen := make([]map[string]bool, len(hosts))
	for i, h := range hosts {
		seen[i] = map[string]bool{}
		for _, o := range h.Containers {
			if !seen[i][o.Name] && o.Phase != model.PhaseMissing {
				reported[o.Name]++
			}
			seen[i][o.Name] = true
		}
	}
	lost := make([][]string, len(hosts))
	for _, key := range slices.Sorted(maps.Keys(cfg.Villagers)) {
		system, name, one := strings.Cut(key, "/")
		if !one {
			system, name = "", key
		}
		placed := reported[name] > 0
		for i, h := range hosts {
			if one && system != h.Name && system != h.ID || seen[i][name] {
				continue
			}
			known, recent := false, false
			if memory != nil {
				known, recent = memory.Remembers(h.ID, name, now)
			}
			// One that now runs elsewhere has moved, unless it left only lately.
			if one || known && (recent || !placed) {
				lost[i] = append(lost[i], name)
				seen[i][name], placed = true, true
			}
		}
		if !one && !placed && len(hosts) > 0 && !seen[0][name] {
			lost[0] = append(lost[0], name)
			seen[0][name] = true
		}
	}
	villages := []model.Village{}
	for i, h := range hosts {
		h.Containers = slices.Clone(h.Containers)
		for _, name := range lost[i] {
			h.Containers = append(h.Containers, model.Observation{ID: "named-" + name, Name: name, Phase: model.PhaseMissing})
		}
		villages = append(villages, Build(h, cfg, p, now))
	}
	return villages
}

// Classify picks the first matching state and lists every condition that holds.
// The order of the rules is the priority: problems come before everything else.
func Classify(o model.Observation, t Thresholds, vc VillagerConfig, hostMem *uint64) (model.State, string, []model.State) {
	type match struct {
		state  model.State
		reason string
	}
	var found []match
	add := func(s model.State, format string, args ...any) {
		found = append(found, match{s, fmt.Sprintf(format, args...)})
	}

	if o.RecentRestarts != nil && *o.RecentRestarts >= t.CrashLoopRestarts {
		add(model.StateFainting, "Crash loop: %d restarts in 10 minutes", *o.RecentRestarts)
	}
	switch o.Phase {
	case model.PhaseRestarting:
		add(model.StateDizzy, "Restarting")
	case model.PhaseMissing:
		add(model.StateAsleep, "Not reported by the data source")
	case model.PhaseDead:
		add(model.StateFainting, "Docker reports the container as dead")
	case model.PhaseExited:
		switch {
		case o.ExitCode == nil:
			add(model.StateAsleep, "Stopped, exit code unknown")
		case *o.ExitCode == 0 || *o.ExitCode == 143 || slices.Contains(vc.IgnoreExitCodes, *o.ExitCode):
			add(model.StateAsleep, "Stopped normally")
		default:
			add(model.StateFainting, "Crashed with exit code %d", *o.ExitCode)
		}
	case model.PhasePaused:
		add(model.StateAsleep, "Paused")
	case model.PhaseCreated:
		add(model.StateAsleep, "Created but never started")
	case model.PhaseRunning:
		if o.Health == model.HealthUnhealthy {
			add(model.StateSick, "Failing its health check")
		}
		if total, basis := memoryBasis(o, vc, hostMem); total > 0 && o.MemUsed != nil {
			if used := 100 * float64(*o.MemUsed) / float64(total); used >= t.HeavyMemoryPercent {
				add(model.StateHeavy, "Memory at %.0f%% of its %s", used, basis)
			}
		}
		if o.CPUPercent != nil && *o.CPUPercent >= t.BusyCPUPercent {
			add(model.StateBusy, "Working: CPU at %.0f%%", *o.CPUPercent)
		} else if o.NetBytesPerSec != nil && float64(*o.NetBytesPerSec) >= t.BusyNetKBps*1000 {
			add(model.StateBusy, "Working: moving data")
		}
	}
	if len(found) == 0 {
		add(model.StateIdle, "Running quietly")
	}

	var conditions []model.State
	for _, m := range found {
		if !slices.Contains(conditions, m.state) {
			conditions = append(conditions, m.state)
		}
	}
	return found[0].state, found[0].reason, conditions
}

// assign resolves character and home: config, then labels, then a generic
// villager picked by name so it survives container re-creation.
func assign(o model.Observation, vc VillagerConfig, p *pack.Pack) (character, home string) {
	character = vc.Character
	if character == "" {
		if _, ok := p.Characters[o.Labels[labelCharacter]]; ok {
			character = o.Labels[labelCharacter]
		}
	}
	if character == "" {
		h := fnv.New32a()
		h.Write([]byte(o.Name))
		character = p.GenericCharacters[h.Sum32()%uint32(len(p.GenericCharacters))]
	}
	home = currentHome(vc.Home)
	if label := currentHome(o.Labels[labelHome]); home == "" && p.HasHome(label) {
		home = label
	}
	if home == "" {
		home = p.Characters[character].DefaultHome
	}
	return character, home
}

func sheet(o model.Observation, state model.State, vc VillagerConfig, hostMem *uint64, at time.Time) model.Sheet {
	s := model.Sheet{
		HP: hp(o, state), MP: mp(o, vc, hostMem),
		SP:             model.Gauge{Text: "—"},
		NetBytesPerSec: o.NetBytesPerSec, Image: o.Image,
	}
	if o.CPUPercent != nil {
		s.SP = gauge(100-*o.CPUPercent, fmt.Sprintf("%.1f%% used", *o.CPUPercent))
	}
	if o.StartedAt != nil && o.Phase == model.PhaseRunning {
		up := int64(max(0, at.Sub(*o.StartedAt)).Seconds())
		s.UptimeSeconds = &up
	}
	return s
}

func hp(o model.Observation, state model.State) model.Gauge {
	switch {
	case state == model.StateFainting:
		return gauge(0, "crashed")
	case o.Phase != model.PhaseRunning:
		return model.Gauge{Text: string(o.Phase)}
	}
	switch o.Health {
	case model.HealthHealthy:
		return gauge(100, "healthy")
	case model.HealthStarting:
		return gauge(50, "starting")
	case model.HealthUnhealthy:
		return gauge(25, "unhealthy")
	}
	return gauge(100, "no healthcheck")
}

// memoryBasis is what memory is measured against: the container's limit, then
// the configured budget, then the host's RAM. Zero means unknown.
func memoryBasis(o model.Observation, vc VillagerConfig, hostMem *uint64) (total uint64, basis string) {
	switch {
	case o.MemLimit != nil && *o.MemLimit > 0:
		return *o.MemLimit, "limit"
	case vc.MemoryBudgetMB > 0:
		return vc.MemoryBudgetMB << 20, "budget"
	case hostMem != nil && *hostMem > 0:
		return *hostMem, "host"
	}
	return 0, ""
}

func mp(o model.Observation, vc VillagerConfig, hostMem *uint64) model.Gauge {
	const mb = 1 << 20
	if o.MemUsed == nil {
		return model.Gauge{Text: "—"}
	}
	used := *o.MemUsed
	total, basis := memoryBasis(o, vc, hostMem)
	if total == 0 {
		return model.Gauge{Text: fmt.Sprintf("%d MB used", used/mb)}
	}
	return gauge(100-100*float64(used)/float64(total),
		fmt.Sprintf("%d / %d MB %s", used/mb, total/mb, basis))
}

func gauge(left float64, text string) model.Gauge {
	left = min(100, max(0, left))
	return model.Gauge{Left: &left, Text: text}
}

// currentHome renames the one home that no longer exists: villagers used to
// share a square, and now have a cottage each.
func currentHome(id string) string {
	if id == "square" {
		return "cottage"
	}
	return id
}

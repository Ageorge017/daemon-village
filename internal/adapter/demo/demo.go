// Package demo invents a small homelab so the village runs with no setup.
package demo

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"daemon-village/internal/model"
	"daemon-village/internal/village"
)

const mb = 1 << 20

type step struct {
	state model.State
	lasts time.Duration
}

type container struct {
	name, image string
	character   string
	health      model.Health
	memLimit    *uint64
	memMB       float64
	busyCPU     float64
	busyNet     float64
	update      bool
	networkOf   string
	after       []string
	script      []step
}

var containers = []container{
	{
		name: "sabnzbd", image: "lscr.io/linuxserver/sabnzbd:latest", character: "puppy",
		health: model.HealthNone, memLimit: ptr(uint64(1024 * mb)), memMB: 410, busyCPU: 14, busyNet: 38e6, networkOf: "gluetun",
		script: []step{{model.StateBusy, 90 * time.Second}, {model.StateIdle, 60 * time.Second}},
	},
	{
		name: "jellyfin", image: "jellyfin/jellyfin:latest", character: "projectionist",
		health: model.HealthHealthy, memMB: 890, busyCPU: 31, busyNet: 2.4e6,
		script: []step{{model.StateIdle, 45 * time.Second}, {model.StateBusy, 120 * time.Second}, {model.StateAsleep, 45 * time.Second}},
	},
	{
		name: "frigate", image: "ghcr.io/blakeblackshear/frigate:stable", character: "owl",
		health: model.HealthHealthy, memLimit: ptr(uint64(4096 * mb)), memMB: 2300, busyCPU: 22, busyNet: 5.1e6,
		script: []step{{model.StateIdle, 60 * time.Second}, {model.StateBusy, 90 * time.Second}, {model.StateFainting, 45 * time.Second}},
	},
	{
		name: "recyclarr", image: "ghcr.io/recyclarr/recyclarr:latest", character: "robot",
		health: model.HealthNone, memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5,
		script: []step{{model.StateAsleep, 150 * time.Second}, {model.StateBusy, 30 * time.Second}},
	},
	{
		name: "homeassistant", image: "ghcr.io/home-assistant/home-assistant:latest", character: "butler",
		health: model.HealthNone, memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5,
		script: []step{{model.StateIdle, 200 * time.Second}, {model.StateDizzy, 20 * time.Second}, {model.StateBusy, 40 * time.Second}},
	},
	{
		name: "sonarr", image: "lscr.io/linuxserver/sonarr:latest", character: "radio-operator",
		health: model.HealthNone, memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5, update: true,
		script: []step{{model.StateBusy, 40 * time.Second}, {model.StateIdle, 120 * time.Second}},
	},
	{
		name: "radarr", image: "lscr.io/linuxserver/radarr:latest", character: "librarian",
		health: model.HealthNone, memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5,
		script: []step{{model.StateIdle, 100 * time.Second}, {model.StateBusy, 50 * time.Second}},
	},
	{
		name: "prowlarr", image: "lscr.io/linuxserver/prowlarr:latest", character: "cat",
		health: model.HealthNone, memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5,
		script: []step{{model.StateIdle, 70 * time.Second}, {model.StateHeavy, 60 * time.Second}, {model.StateBusy, 30 * time.Second}},
	},
	{
		name: "seerr", image: "ghcr.io/seerr-team/seerr:latest", character: "fortune-teller",
		health: model.HealthHealthy, memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5, after: []string{"radarr", "sonarr"},
		script: []step{{model.StateIdle, 300 * time.Second}, {model.StateSick, 45 * time.Second}},
	},
	{
		name: "mosquitto", image: "eclipse-mosquitto:latest", character: "mosquito",
		health: model.HealthNone, memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5, update: true,
		script: []step{{model.StateBusy, 60 * time.Second}, {model.StateIdle, 45 * time.Second}},
	},
	{
		name: "gluetun", image: "qmcgaw/gluetun:latest", character: "mole",
		health: model.HealthHealthy, memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5,
		script: []step{{model.StateBusy, 200 * time.Second}, {model.StateIdle, 30 * time.Second}},
	},
	{
		name: "wireguard", image: "lscr.io/linuxserver/wireguard:latest", character: "gate-guard",
		health: model.HealthNone, memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5, update: true,
		script: []step{{model.StateIdle, 90 * time.Second}, {model.StateBusy, 40 * time.Second}},
	},
	{
		name: "cloudflare-ddns", image: "favonia/cloudflare-ddns:latest", character: "painter",
		health: model.HealthNone, memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5,
		script: []step{{model.StateIdle, 240 * time.Second}, {model.StateBusy, 20 * time.Second}},
	},
	{
		name: "beszel", image: "henrygd/beszel:latest", character: "doctor",
		health: model.HealthNone, memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5,
		script: []step{{model.StateIdle, 50 * time.Second}, {model.StateBusy, 30 * time.Second}},
	},
	{
		name: "beszel-agent", image: "henrygd/beszel-agent:latest", character: "assistant",
		health: model.HealthNone, memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5,
		script: []step{{model.StateIdle, 80 * time.Second}, {model.StateBusy, 20 * time.Second}},
	},
}

type system struct {
	name       string
	containers []container
}

type Adapter struct {
	now     func() time.Time
	start   time.Time
	systems []system
}

// New invents one system per size. The default is one with the 15 above.
func New(now func() time.Time, sizes ...int) *Adapter {
	a := &Adapter{now: now, start: now()}
	if len(sizes) == 0 {
		sizes = []int{len(containers)}
	}
	names := []string{"Demo Village", "Demo Harbor"}
	for i, size := range sizes {
		s := system{name: fmt.Sprintf("Demo System %d", i+1)}
		if i < len(names) {
			s.name = names[i]
		}
		for n := range size {
			if i == 0 && n < len(containers) {
				s.containers = append(s.containers, containers[n])
				continue
			}
			c := container{
				name: fmt.Sprintf("app-%d", n+1), image: "example/app:latest",
				memLimit: ptr(uint64(512 * mb)), memMB: 180, busyCPU: 9, busyNet: 8e5, health: model.HealthNone,
				script: []step{{model.StateIdle, time.Duration(60+n*7%90) * time.Second}, {model.StateBusy, 40 * time.Second}},
			}
			if i > 0 {
				c.name = fmt.Sprintf("sys%d-%s", i+1, c.name)
			}
			s.containers = append(s.containers, c)
		}
		a.systems = append(a.systems, s)
	}
	return a
}

func (a *Adapter) Name() string { return "demo" }

func (a *Adapter) Observe(ctx context.Context) ([]model.HostObservation, error) {
	return a.ObserveForced(ctx, nil)
}

func (a *Adapter) ObserveForced(_ context.Context, forced map[string]model.State) ([]model.HostObservation, error) {
	now := a.now()
	known := 0
	var hosts []model.HostObservation
	for n, sys := range a.systems {
		host := model.HostObservation{
			ID: "demo", Name: sys.name, Reachable: true, Status: model.HostUp,
			MemTotal: ptr(uint64(16384 * mb)), ObservedAt: now,
		}
		if n > 0 {
			host.ID = fmt.Sprintf("demo-%d", n+1)
		}
		known += a.machine(&host, n, forced)
		for i, c := range sys.containers {
			state, since := c.at(now.Sub(a.start))
			startedAt := a.start.Add(since)
			if want, ok := forced[c.name]; ok {
				state, startedAt = want, a.start.Add(-3*time.Hour)
				known++
			}
			obs, err := c.observe(state, startedAt, now, float64(i))
			if err != nil {
				return nil, err
			}
			host.Containers = append(host.Containers, obs)
		}
		hosts = append(hosts, host)
	}
	if known != len(forced) {
		return nil, fmt.Errorf("demo: unknown container in forced states")
	}
	return hosts, nil
}

// Landmarks are the demo's own, for when village.json names none.
func (a *Adapter) Landmarks() []village.LandmarkConfig {
	nas := village.LandmarkConfig{Type: model.LandmarkStorage, Name: "NAS", Neighborhood: "Demo Village"}
	nas.Source.Beszel = "NAS"
	nas.Position.Side, nas.Position.Bank = "right", "far"
	out := []village.LandmarkConfig{nas}
	if len(a.systems) > 1 {
		out = append(out, village.LandmarkConfig{Type: model.LandmarkHost, Name: "Lighthouse", Neighborhood: "Demo Harbor", Art: "lighthouse"})
	}
	return out
}

// machine invents facts about a host. It returns how many forced states it used.
func (a *Adapter) machine(h *model.HostObservation, n int, forced map[string]model.State) (used int) {
	now := h.ObservedAt
	wave := math.Sin(float64(now.Unix())/40 + float64(n))
	up := now.Sub(a.start) + time.Duration(23-n*9)*24*time.Hour
	const gb = 1 << 30
	h.Facts = &model.HostFacts{
		CPUPercent: ptr(18 + 9*wave), MemPercent: ptr(61 + 2*wave), Uptime: &up,
		Disk: &model.Disk{Used: 143 * gb, Total: 468 * gb}, Disks: map[string]model.Disk{},
	}
	percent := 62.0
	for key, want := range forced {
		name, ok := strings.CutPrefix(key, h.ID+"/landmark/")
		if !ok {
			continue
		}
		used++
		if name != "NAS" {
			switch model.Level(want) {
			case model.LevelCritical:
				h.Reachable, h.Status = false, model.HostDown
			case model.LevelUnknown:
				h.Reachable, h.Status = false, model.HostPaused
			}
			continue
		}
		percent = map[model.Level]float64{model.LevelNormal: 62, model.LevelWarning: 84, model.LevelHigh: 92, model.LevelCritical: 97}[model.Level(want)]
	}
	if n == 0 && percent > 0 {
		total := 16000.0 * gb
		h.Facts.Disks["NAS"] = model.Disk{Used: uint64(total * percent / 100), Total: uint64(total), Then: uint64(total * (percent - 4) / 100), Days: 30}
	}
	return used
}

// at returns the scripted state after elapsed time, and when the container
// last started (as an offset from the adapter's start).
func (c container) at(elapsed time.Duration) (model.State, time.Duration) {
	var total time.Duration
	for _, s := range c.script {
		total += s.lasts
	}
	started := -3 * time.Hour
	loop := elapsed / total * total
	// Look back one loop to find the last time it was not running.
	for _, base := range []time.Duration{loop - total, loop} {
		t := base
		for _, s := range c.script {
			if t > elapsed {
				break
			}
			if t >= 0 && !running(s.state) && t+s.lasts <= elapsed {
				started = t + s.lasts
			}
			if base == loop && elapsed < t+s.lasts {
				return s.state, started
			}
			t += s.lasts
		}
	}
	return c.script[0].state, started
}

func running(s model.State) bool {
	switch s {
	case model.StateIdle, model.StateBusy, model.StateHeavy, model.StateSick:
		return true
	}
	return false
}

func (c container) observe(state model.State, startedAt, now time.Time, seed float64) (model.Observation, error) {
	// A slow wobble between 0.85 and 1.15 keeps the numbers alive.
	wobble := 1 + 0.15*math.Sin(float64(now.Unix())/17+seed)
	o := model.Observation{
		ID: "demo-" + c.name, Name: c.name, Image: c.image,
		Health: c.health, MemLimit: c.memLimit,
		RecentRestarts: ptr(0), UpdateAvailable: ptr(c.update),
		Labels: map[string]string{}, NetworkOf: c.networkOf, Project: "demo", Service: c.name, StartsAfter: c.after,
	}
	if c.character != "" {
		o.Labels["daemonvillage.character"] = c.character
	}
	switch state {
	case model.StateIdle, model.StateBusy, model.StateHeavy, model.StateSick:
		cpu, net, mem := 0.6, 4000.0, c.memMB*0.7
		if state == model.StateBusy {
			cpu, net, mem = c.busyCPU, c.busyNet, c.memMB
		}
		o.Phase = model.PhaseRunning
		o.CPUPercent = ptr(cpu * wobble)
		o.NetBytesPerSec = ptr(uint64(net * wobble))
		o.MemUsed = ptr(uint64(mem * wobble * mb))
		o.StartedAt = &startedAt
		if state == model.StateHeavy {
			limit := uint64(float64(*o.MemUsed) / 0.93)
			o.MemLimit = &limit
		}
		if state == model.StateSick {
			o.Health = model.HealthUnhealthy
		}
	case model.StateDizzy:
		o.Phase, o.Health, o.RecentRestarts = model.PhaseRestarting, model.HealthNone, ptr(1)
	case model.StateAsleep:
		o.Phase, o.ExitCode, o.Health = model.PhaseExited, ptr(0), model.HealthNone
	case model.StateFainting:
		o.Phase, o.ExitCode, o.Health = model.PhaseRestarting, ptr(1), model.HealthNone
		o.RecentRestarts = ptr(5)
	default:
		return o, fmt.Errorf("demo: cannot act out state %q", state)
	}
	return o, nil
}

func ptr[T any](v T) *T { return &v }

// Package inspect reads the small part of Docker's own description of a
// container that Daemon Village needs. Everything else, such as environment
// variables and foreign labels, is dropped while decoding: it can hold secrets.
package inspect

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"daemon-village/internal/model"
)

const (
	restartWindow = 10 * time.Minute
	labelPrefix   = "daemonvillage."
)

// Detail is what is kept of "docker inspect".
type Detail struct {
	State struct {
		Status    string
		ExitCode  int
		StartedAt time.Time
		Health    *struct{ Status string }
	}
	RestartCount int
	HostConfig   struct {
		Memory      uint64
		NetworkMode networkMode
	}
	Config  struct{ Labels Labels }
	Compose compose `json:"-"`
}

// Parse never repeats the input in its error.
func Parse(b []byte) (*Detail, error) {
	d := &Detail{}
	if err := json.Unmarshal(b, d); err != nil || d.State.Status == "" {
		return nil, errors.New("container details: unreadable answer")
	}
	var c struct{ Config struct{ Labels compose } }
	if json.Unmarshal(b, &c) == nil {
		d.Compose = c.Config.Labels
	}
	return d, nil
}

// compose holds the few labels of Docker Compose that say what belongs together.
type compose struct {
	Project string  `json:"com.docker.compose.project"`
	Service string  `json:"com.docker.compose.service"`
	After   depends `json:"com.docker.compose.depends_on"`
}

// depends reads "vpn:service_started:false,db:service_healthy:true".
type depends []string

func (d *depends) UnmarshalJSON(b []byte) error {
	var list string
	if json.Unmarshal(b, &list) != nil {
		return nil
	}
	for _, one := range strings.Split(list, ",") {
		if name, _, _ := strings.Cut(one, ":"); name != "" {
			*d = append(*d, name)
		}
	}
	return nil
}

// networkMode keeps only the container whose network is used. The names of
// other networks are nobody's business.
type networkMode string

func (n *networkMode) UnmarshalJSON(b []byte) error {
	var mode string
	if json.Unmarshal(b, &mode) != nil {
		return nil
	}
	if id, ok := strings.CutPrefix(mode, "container:"); ok {
		*n = networkMode(id)
	}
	return nil
}

// Describe fills in the facts that change rarely.
func (d *Detail) Describe(o *model.Observation) {
	o.Labels = d.Config.Labels
	o.NetworkOf = string(d.HostConfig.NetworkMode)
	o.Project, o.Service, o.StartsAfter = d.Compose.Project, d.Compose.Service, d.Compose.After
	if d.HostConfig.Memory > 0 {
		o.MemLimit = &d.HostConfig.Memory
	}
	if !d.State.StartedAt.IsZero() {
		o.StartedAt = &d.State.StartedAt
	}
}

// DescribeState fills in the facts that must be fresh.
func (d *Detail) DescribeState(o *model.Observation) {
	o.Phase = Phase(d.State.Status)
	if d.State.Health != nil {
		o.Health = Health(d.State.Health.Status)
	}
	if o.Phase == model.PhaseExited || o.Phase == model.PhaseDead {
		o.ExitCode = &d.State.ExitCode
	}
}

// Labels drops every label that is not ours.
type Labels map[string]string

func (l *Labels) UnmarshalJSON(b []byte) error {
	var all map[string]string
	if err := json.Unmarshal(b, &all); err != nil {
		return errors.New("labels are not text")
	}
	*l = Labels{}
	for k, v := range all {
		if strings.HasPrefix(k, labelPrefix) {
			(*l)[k] = v
		}
	}
	return nil
}

func Phase(s string) model.Phase {
	switch p := model.Phase(s); p {
	case model.PhaseRunning, model.PhaseRestarting, model.PhasePaused, model.PhaseDead, model.PhaseCreated:
		return p
	}
	return model.PhaseExited // "exited" and "removing"
}

func Health(s string) model.Health {
	switch h := model.Health(s); h {
	case model.HealthStarting, model.HealthHealthy, model.HealthUnhealthy:
		return h
	}
	return model.HealthNone
}

type sample struct {
	at    time.Time
	count int
}

// Restarts turns Docker's total into the number of recent restarts.
type Restarts struct{ samples []sample }

// Count keeps samples for the window, plus one older as a baseline.
func (r *Restarts) Count(total int, now time.Time) {
	if k := len(r.samples); k > 0 && total < r.samples[k-1].count {
		r.samples = nil // Docker resets the count on a manual start
	}
	r.samples = append(r.samples, sample{now, total})
	for len(r.samples) > 1 && now.Sub(r.samples[1].at) >= restartWindow {
		r.samples = r.samples[1:]
	}
}

// Recent is nil until there are two samples to compare.
func (r *Restarts) Recent() *int {
	n := len(r.samples)
	if n < 2 {
		return nil
	}
	recent := r.samples[n-1].count - r.samples[0].count
	return &recent
}

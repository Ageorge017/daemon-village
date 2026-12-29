// Package beszel reads container facts from a Beszel hub. It was written
// against Beszel 0.21.2.
//
// Beszel lists running containers only. A container that stops leaves its last
// row behind, so this adapter spots rows that lag behind their host and asks
// the hub for Docker's own details about them.
package beszel

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"daemon-village/internal/adapter"
	"daemon-village/internal/adapter/inspect"
	"daemon-village/internal/model"
)

const (
	testedVersion  = "0.21."
	detailWorkers  = 4
	detailBudget   = 6 * time.Second
	missesUntilOut = 2
	missesUntilEnd = 10 // then stop asking about a removed container
	pbTime         = "2006-01-02 15:04:05.999Z07:00"

	// All rows of one refresh carry the same time, so a small lag behind a
	// sibling is enough. With no sibling left, compare with the host itself,
	// which can also be saved between refreshes.
	siblingLag = 10 * time.Second
	hostLag    = 90 * time.Second
)

type systemRow struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Updated string `json:"updated"`
	Info    struct {
		Uptime uint64   `json:"u"`
		CPU    *float64 `json:"cpu"`
		Memory *float64 `json:"mp"`
	} `json:"info"`
}

type memoryRow struct {
	System string `json:"system"`
	Memory uint64 `json:"memory"` // bytes
}

type containerRow struct {
	ID        string  `json:"id"`
	System    string  `json:"system"`
	Name      string  `json:"name"`
	Image     string  `json:"image"`
	Status    string  `json:"status"`
	Health    int     `json:"health"`
	CPU       float64 `json:"cpu"`
	Memory    float64 `json:"memory"` // MB
	Net       float64 `json:"net"`    // bytes per second
	Updatable bool    `json:"updatable"`
	Updated   int64   `json:"updated"` // Unix milliseconds
}

// tracked is what the adapter remembers about one container between polls.
type tracked struct {
	row      containerRow
	gone     bool // no longer in Beszel's running list
	lost     bool // gone, and details are unavailable
	detail   *inspect.Detail
	detailAt string // the host refresh the detail belongs to
	misses   int
	restarts inspect.Restarts
}

type host struct {
	row        systemRow
	mem        *uint64
	observedAt time.Time
	containers map[string]*tracked
	disks      disks
}

type Adapter struct {
	mu        sync.Mutex
	c         *client
	version   string
	hosts     map[string]*host
	noDetails bool
}

// New prepares the adapter. It does not contact the hub.
func New(address, email, password string, now func() time.Time) (*Adapter, error) {
	c, err := newClient(address, email, password, now)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(c.base, "http://") {
		log.Print("beszel: the address uses http, so the password crosses the network unencrypted")
	}
	return &Adapter{c: c, hosts: map[string]*host{}}, nil
}

func (a *Adapter) Name() string { return "beszel" }

func (a *Adapter) Observe(ctx context.Context) ([]model.HostObservation, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	version, err := a.c.connect(ctx)
	if err != nil {
		return nil, err
	}
	if version != a.version {
		a.version = version
		if !strings.HasPrefix(version, testedVersion) {
			log.Printf("beszel: hub is version %s; this adapter was tested with %sx", version, testedVersion)
		}
	}
	systems, err := list[systemRow](ctx, a.c, "systems", "id,name,status,updated,info")
	if err != nil {
		return nil, err
	}
	if len(systems) == 0 {
		return nil, errors.New("no systems visible: assign this user to them in Beszel")
	}
	rows, err := list[containerRow](ctx, a.c, "containers",
		"id,system,name,image,status,health,cpu,memory,net,updatable,updated")
	if err != nil {
		return nil, err
	}
	memory, err := list[memoryRow](ctx, a.c, "system_details", "system,memory")
	if err != nil {
		log.Printf("beszel: host memory is unknown: %v", err)
	}
	if err := a.merge(systems, rows, memory); err != nil {
		return nil, err
	}
	a.fetchDisks(ctx)
	a.fetchDetails(ctx)

	var out []model.HostObservation
	for _, s := range systems {
		out = append(out, a.observation(a.hosts[s.ID]))
	}
	slices.SortFunc(out, func(x, y model.HostObservation) int { return cmp.Compare(x.Name, y.Name) })
	return out, nil
}

// merge updates what is remembered, and marks containers that stopped being
// reported.
func (a *Adapter) merge(systems []systemRow, rows []containerRow, memory []memoryRow) error {
	seen := map[string]bool{}
	for _, s := range systems {
		at, err := time.Parse(pbTime, s.Updated)
		if err != nil {
			return errors.New("systems: unreadable time")
		}
		h := a.hosts[s.ID]
		if h == nil {
			h = &host{containers: map[string]*tracked{}}
			a.hosts[s.ID] = h
		}
		// A host that goes down is saved again, so only "up" proves fresh data.
		if s.Status == "up" || h.observedAt.IsZero() {
			h.observedAt = at
		}
		h.row = s
		seen[s.ID] = true
	}
	for id := range a.hosts {
		if !seen[id] {
			delete(a.hosts, id)
		}
	}
	for _, m := range memory {
		if h := a.hosts[m.System]; h != nil && m.Memory > 0 {
			h.mem = &m.Memory
		}
	}
	for _, r := range rows {
		h := a.hosts[r.System]
		if h == nil {
			continue
		}
		if t := h.containers[r.ID]; t != nil {
			t.row = r
		} else {
			h.containers[r.ID] = &tracked{row: r}
		}
	}
	for _, h := range a.hosts {
		if h.row.Status == "up" {
			h.markGone()
		}
	}
	return nil
}

func (h *host) markGone() {
	var newest int64
	for _, t := range h.containers {
		newest = max(newest, t.row.Updated)
	}
	running := map[string]bool{}
	for _, t := range h.containers {
		wasGone := t.gone
		t.gone = newest-t.row.Updated > siblingLag.Milliseconds() ||
			h.observedAt.UnixMilli()-t.row.Updated > hostLag.Milliseconds()
		if t.gone != wasGone {
			t.misses, t.lost, t.detailAt = 0, false, ""
		}
		if !t.gone {
			running[t.row.Name] = true
		}
	}
	for id, t := range h.containers {
		if t.gone && running[t.row.Name] { // recreated under a new ID
			delete(h.containers, id)
		}
	}
}

// fetchDetails asks once per host refresh for each container. Failures are
// tolerated: the village then shows less, not nothing.
func (a *Adapter) fetchDetails(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, detailBudget)
	defer cancel()

	type job struct {
		h   *host
		t   *tracked
		d   *inspect.Detail
		err error
	}
	var jobs []*job
	for _, h := range a.hosts {
		if h.row.Status != "up" {
			continue
		}
		for _, t := range h.containers {
			if t.detailAt != h.row.Updated && t.misses < missesUntilEnd {
				jobs = append(jobs, &job{h: h, t: t})
			}
		}
	}
	// Stopped containers first: their state depends on the answer.
	slices.SortStableFunc(jobs, func(x, y *job) int {
		if x.t.gone == y.t.gone {
			return 0
		} else if x.t.gone {
			return -1
		}
		return 1
	})

	queue := make(chan *job)
	var wg sync.WaitGroup
	for range detailWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range queue {
				j.d, j.err = a.c.detail(ctx, j.h.row.ID, j.t.row.ID)
			}
		}()
	}
	for _, j := range jobs {
		queue <- j
	}
	close(queue)
	wg.Wait()

	off := len(jobs) > 0
	for _, j := range jobs {
		off = off && hasStatus(j.err, http.StatusNotFound)
	}
	if off && !a.noDetails {
		log.Print("beszel: container details are off (CONTAINER_DETAILS=false?); labels, limits and exit codes are unknown")
	}
	if len(jobs) > 0 {
		a.noDetails = off
	}
	now := a.c.now()
	for _, j := range jobs {
		switch {
		case j.err == nil:
			j.t.detail, j.t.detailAt, j.t.misses, j.t.lost = j.d, j.h.row.Updated, 0, false
			j.t.restarts.Count(j.d.RestartCount, now)
		case errors.Is(j.err, context.DeadlineExceeded), errors.Is(j.err, context.Canceled):
			// Out of time says nothing about the container. Try again next poll.
		default:
			if j.t.gone {
				j.t.misses++
			}
			j.t.lost = j.t.gone && (off || j.t.misses >= missesUntilOut)
		}
	}
}

func (c *client) detail(ctx context.Context, system, container string) (*inspect.Detail, error) {
	var out struct {
		Info string `json:"info"`
	}
	q := url.Values{"system": {system}, "container": {container}}
	if err := c.get(ctx, "container details", "/api/beszel/containers/info", q, &out); err != nil {
		return nil, err
	}
	return inspect.Parse([]byte(out.Info))
}

func (a *Adapter) observation(h *host) model.HostObservation {
	out := model.HostObservation{
		ID: h.row.ID, Name: h.row.Name, Reachable: h.row.Status == "up",
		MemTotal: h.mem, ObservedAt: h.observedAt.Add(a.c.skew), Status: model.HostPaused, Facts: h.facts(),
	}
	switch h.row.Status {
	case "up":
		out.Status = model.HostUp
	case "down":
		out.Status = model.HostDown
	}
	for _, t := range h.containers {
		out.Containers = append(out.Containers, t.observation(h.row.Updated))
	}
	slices.SortFunc(out.Containers, func(x, y model.Observation) int {
		return cmp.Or(cmp.Compare(x.Name, y.Name), cmp.Compare(x.ID, y.ID))
	})
	return out
}

func (t *tracked) observation(refresh string) model.Observation {
	r, d := t.row, t.detail
	o := model.Observation{
		ID: r.ID, Name: r.Name, Image: r.Image,
		Phase: phaseFromText(r.Status), Health: healthFromCode(r.Health),
		UpdateAvailable: &r.Updatable,
	}
	if d != nil {
		d.Describe(&o)
		if t.detailAt == refresh { // newer than the row
			d.DescribeState(&o)
		}
		o.RecentRestarts = t.restarts.Recent()
	}
	if t.lost {
		o.Phase, o.Health, o.ExitCode, o.RecentRestarts = model.PhaseMissing, model.HealthNone, nil, nil
	}
	if o.Phase == model.PhaseRunning && !t.gone {
		mem, net := uint64(max(0, r.Memory)*(1<<20)), uint64(max(0, r.Net))
		o.CPUPercent, o.MemUsed, o.NetBytesPerSec = &r.CPU, &mem, &net
	}
	return o
}

func phaseFromText(s string) model.Phase {
	switch {
	case strings.HasSuffix(s, "(Paused)"):
		return model.PhasePaused
	case strings.HasPrefix(s, "Restarting"):
		return model.PhaseRestarting
	case strings.HasPrefix(s, "Exited"):
		return model.PhaseExited
	case strings.HasPrefix(s, "Dead"):
		return model.PhaseDead
	}
	return model.PhaseRunning // Beszel lists running containers only
}

func healthFromCode(n int) model.Health {
	switch n {
	case 1:
		return model.HealthStarting
	case 2:
		return model.HealthHealthy
	case 3:
		return model.HealthUnhealthy
	}
	return model.HealthNone
}

// Check connects once and describes what this user can see. It prints names
// and states only.
func (a *Adapter) Check(ctx context.Context, w io.Writer) error {
	hosts, err := a.Observe(ctx)
	if err != nil {
		return err
	}
	note := "tested"
	if !strings.HasPrefix(a.version, testedVersion) {
		note = "NOT tested; this adapter expects " + testedVersion + "x"
	}
	fmt.Fprintf(w, "Beszel %s (%s)\n", a.version, note)
	fmt.Fprintf(w, "User role: %s\n", cmp.Or(a.c.role, "unknown"))
	if a.c.role != "readonly" {
		fmt.Fprintln(w, "  Tip: Daemon Village only needs the \"readonly\" role.")
	}
	if a.noDetails {
		fmt.Fprintln(w, "Container details: OFF. Remove CONTAINER_DETAILS=false from the hub to see limits, labels and exit codes.")
	}
	adapter.Report(w, hosts, "None visible. Can the Beszel agent on this host reach Docker?")
	return nil
}

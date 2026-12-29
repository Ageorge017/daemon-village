// Package docker reads container facts straight from one Docker engine,
// preferably through a proxy that only lets reads pass. See docs/docker.md.
package docker

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"daemon-village/internal/adapter"
	"daemon-village/internal/adapter/inspect"
	"daemon-village/internal/hostinfo"
	"daemon-village/internal/model"
)

const (
	hostID  = "docker"
	workers = 6
	budget  = 7 * time.Second // for the details of all containers
)

// row is what is kept of the container list. Its labels and commands can hold
// secrets, so they are not even decoded.
type row struct {
	ID     string `json:"Id"`
	Names  []string
	Image  string
	State  string
	Status string
}

type stats struct {
	CPU struct {
		Usage struct {
			Total uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		System uint64 `json:"system_cpu_usage"` // all processors together
	} `json:"cpu_stats"`
	Memory struct {
		Usage uint64 `json:"usage"`
		Limit uint64 `json:"limit"`
		Stats struct {
			InactiveV1 *uint64 `json:"total_inactive_file"`
			InactiveV2 uint64  `json:"inactive_file"`
		} `json:"stats"`
	} `json:"memory_stats"`
	Networks map[string]struct {
		Rx uint64 `json:"rx_bytes"`
		Tx uint64 `json:"tx_bytes"`
	} `json:"networks"`
}

// used leaves out file cache that can be freed, as "docker stats" does.
func (s *stats) used() uint64 {
	cache := s.Memory.Stats.InactiveV2
	if s.Memory.Stats.InactiveV1 != nil {
		cache = *s.Memory.Stats.InactiveV1
	}
	if cache < s.Memory.Usage {
		return s.Memory.Usage - cache
	}
	return s.Memory.Usage
}

func (s *stats) traffic() (total uint64) {
	for _, n := range s.Networks {
		total += n.Rx + n.Tx
	}
	return total
}

// tracked is what the adapter remembers about one container between polls.
type tracked struct {
	restarts inspect.Restarts
	last     *stats
	lastAt   time.Time
}

type Adapter struct {
	mu      sync.Mutex
	c       *client
	name    string
	now     func() time.Time
	known   map[string]*tracked
	mem     *uint64 // of the host
	warned  string
	machine *hostinfo.Reader
}

// New prepares the adapter. It does not contact Docker.
func New(address, name string, now func() time.Time) (*Adapter, error) {
	c, err := newClient(address)
	if err != nil {
		return nil, err
	}
	if c.raw {
		log.Print("docker: WARNING: using the Docker socket directly. Whoever takes over this program could then take over the whole machine, and mounting the socket read-only does not prevent that. Put a proxy in between: see docs/docker.md")
	}
	return &Adapter{c: c, name: cmp.Or(name, "Docker"), now: now, known: map[string]*tracked{}, machine: hostinfo.New()}, nil
}

func (a *Adapter) Name() string { return "docker" }

// RawSocket reports that no proxy guards the Docker socket.
func (a *Adapter) RawSocket() bool { return a.c.raw }

// look is the answer about one container.
type look struct {
	row      row
	detail   *inspect.Detail
	stats    *stats
	statsAt  time.Time
	gone     bool
	err      error
	statsErr error
}

func (a *Adapter) Observe(ctx context.Context) ([]model.HostObservation, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	b, err := a.c.get(ctx, "containers", "/containers/json", listQuery)
	if err != nil {
		return nil, err
	}
	var rows []row
	if err := decode("containers", b, &rows); err != nil {
		return nil, err
	}
	looks := a.lookAt(ctx, rows)

	host := model.HostObservation{ID: hostID, Name: a.name, Reachable: true, Status: model.HostUp, Direct: true, ObservedAt: a.now()}
	here := map[string]bool{}
	for _, l := range looks {
		if l.gone {
			continue
		}
		here[l.row.ID] = true
		host.Containers = append(host.Containers, a.observation(l))
	}
	for id := range a.known {
		if !here[id] {
			delete(a.known, id)
		}
	}
	host.MemTotal, host.Facts = a.mem, a.machine.Read(a.mem)
	a.warn(looks)
	slices.SortFunc(host.Containers, func(x, y model.Observation) int {
		return cmp.Or(cmp.Compare(x.Name, y.Name), cmp.Compare(x.ID, y.ID))
	})
	return []model.HostObservation{host}, nil
}

// lookAt asks about every container. Failures are tolerated: the village then
// shows less, not nothing.
func (a *Adapter) lookAt(ctx context.Context, rows []row) []*look {
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	looks := make([]*look, len(rows))
	queue := make(chan *look)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for l := range queue {
				a.ask(ctx, l)
			}
		}()
	}
	for i, r := range rows {
		looks[i] = &look{row: r}
		queue <- looks[i]
	}
	close(queue)
	wg.Wait()
	return looks
}

func (a *Adapter) ask(ctx context.Context, l *look) {
	path := "/containers/" + l.row.ID
	b, err := a.c.get(ctx, "container details", path+"/json", "")
	if hasStatus(err, http.StatusNotFound) {
		l.gone = true // removed since the list was made
		return
	}
	if err == nil {
		l.detail, err = inspect.Parse(b)
	}
	l.err = err
	if l.row.State != string(model.PhaseRunning) {
		return
	}
	b, err = a.c.get(ctx, "container statistics", path+"/stats", statsQuery)
	if err == nil {
		s := &stats{}
		if err = decode("container statistics", b, s); err == nil && s.Memory.Limit > 0 { // zero: it just stopped
			l.stats, l.statsAt = s, a.now()
		}
	}
	// Docker has no statistics for a container whose shared network is gone.
	orphan := hasStatus(err, http.StatusBadRequest) && l.detail != nil && l.detail.HostConfig.NetworkMode != ""
	if !orphan && !hasStatus(err, http.StatusNotFound) {
		l.statsErr = err
	}
}

func (a *Adapter) observation(l *look) model.Observation {
	t := a.known[l.row.ID]
	if t == nil {
		t = &tracked{}
		a.known[l.row.ID] = t
	}
	o := model.Observation{
		ID: l.row.ID[:min(12, len(l.row.ID))], Name: nameOf(l.row), Image: l.row.Image,
		Phase: inspect.Phase(l.row.State), Health: healthFromText(l.row.Status),
	}
	if l.detail != nil {
		l.detail.Describe(&o)
		l.detail.DescribeState(&o)
		t.restarts.Count(l.detail.RestartCount, a.now())
	}
	o.RecentRestarts = t.restarts.Recent()
	s := l.stats
	if s == nil || o.Phase != model.PhaseRunning {
		t.last = nil
		return o
	}
	used := s.used()
	o.MemUsed = &used
	if l.detail != nil && l.detail.HostConfig.Memory == 0 {
		a.mem = &s.Memory.Limit // without a limit, Docker reports the host's memory
	}
	if was := t.last; was != nil {
		if s.CPU.Usage.Total >= was.CPU.Usage.Total && s.CPU.System > was.CPU.System {
			share := float64(s.CPU.Usage.Total-was.CPU.Usage.Total) / float64(s.CPU.System-was.CPU.System) * 100
			o.CPUPercent = &share
		}
		seconds := l.statsAt.Sub(t.lastAt).Seconds()
		now, before := s.traffic(), was.traffic()
		// Nothing is reported for a container on another one's network.
		if len(s.Networks) > 0 && seconds > 0 && now >= before {
			rate := uint64(float64(now-before) / seconds)
			o.NetBytesPerSec = &rate
		}
	}
	t.last, t.lastAt = s, l.statsAt
	return o
}

// warn logs a failure once, not at every poll.
func (a *Adapter) warn(looks []*look) {
	msg := ""
	for _, l := range looks {
		if err := cmp.Or(l.err, l.statsErr); err != nil && !l.gone {
			msg = err.Error()
			break
		}
	}
	if msg != "" && msg != a.warned {
		log.Printf("docker: some facts are unknown: %s", msg)
	}
	a.warned = msg
}

// nameOf skips names that other containers gave it through old-style links.
func nameOf(r row) string {
	for _, n := range r.Names {
		if n = strings.TrimPrefix(n, "/"); n != "" && !strings.Contains(n, "/") {
			return n
		}
	}
	return r.ID[:min(12, len(r.ID))]
}

func healthFromText(s string) model.Health {
	switch {
	case strings.HasSuffix(s, "(unhealthy)"):
		return model.HealthUnhealthy
	case strings.HasSuffix(s, "(healthy)"):
		return model.HealthHealthy
	case strings.HasSuffix(s, "(health: starting)"):
		return model.HealthStarting
	}
	return model.HealthNone
}

// Check connects once and describes what can be seen. It prints names and
// states only.
func (a *Adapter) Check(ctx context.Context, w io.Writer) error {
	hosts, err := a.Observe(ctx)
	if err != nil {
		return err
	}
	if len(hosts) == 0 {
		return errors.New("docker: no answer")
	}
	how := "through a proxy or network address"
	if a.c.raw {
		how = "through the socket itself. This is risky: see docs/docker.md"
	}
	fmt.Fprintf(w, "Docker, %s\n", how)
	adapter.Report(w, hosts, "None found.")
	return nil
}

package beszel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"daemon-village/internal/model"
)

const (
	email    = "village@example.com"
	password = "hunter2-secret"
	secret   = "label-secret"
)

type hub struct {
	*httptest.Server
	t          *testing.T
	now        time.Time
	token      string
	signIns    int
	refuse     int // status for sign-in, if set
	noDetails  bool
	systems    []map[string]any
	containers []map[string]any
	details    map[string]map[string]any
	stats      map[string]any   // the latest statistics; nil: none
	history    []map[string]any // oldest first
}

func newHub(t *testing.T) *hub {
	h := &hub{t: t, now: time.Now().Truncate(time.Second), details: map[string]map[string]any{}}
	h.systems = []map[string]any{{"id": "sys1", "name": "my-server", "status": "up"}}
	h.Server = httptest.NewServer(h)
	t.Cleanup(h.Close)
	h.tick(0)
	return h
}

// tick moves time on and refreshes the host and the named containers.
func (h *hub) tick(d time.Duration, names ...string) {
	h.now = h.now.Add(d)
	h.systems[0]["updated"] = h.now.UTC().Format("2006-01-02 15:04:05.000Z")
	for _, n := range names {
		h.row(n)["updated"] = h.now.UnixMilli()
	}
}

func (h *hub) row(name string) map[string]any {
	for _, c := range h.containers {
		if c["name"] == name {
			return c
		}
	}
	h.t.Fatalf("no row %s", name)
	return nil
}

func (h *hub) add(id, name string) {
	h.containers = append(h.containers, map[string]any{
		"id": id, "system": "sys1", "name": name, "image": "img", "status": "Up 2 hours",
		"health": 2, "cpu": 12.5, "memory": 256.0, "net": 1000, "updatable": true, "updated": h.now.UnixMilli(),
	})
	h.docker(id, "running", 0, 0)
}

func (h *hub) docker(id, status string, exit, restarts int) {
	h.details[id] = map[string]any{
		"State":        map[string]any{"Status": status, "ExitCode": exit, "StartedAt": h.now.Add(-time.Hour)},
		"RestartCount": restarts,
		"HostConfig":   map[string]any{"Memory": 512 << 20},
		"Config":       map[string]any{"Labels": map[string]string{"daemonvillage.character": "owl", "db.password": secret}},
	}
}

func (h *hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Date", h.now.UTC().Format(http.TimeFormat))
	reply := func(v any) { json.NewEncoder(w).Encode(v) }
	if r.URL.Path == "/api/collections/users/auth-with-password" {
		h.signIns++
		if h.refuse != 0 {
			http.Error(w, "no: "+password, h.refuse)
			return
		}
		h.token = fmt.Sprintf("token-%d", h.signIns)
		reply(map[string]any{"token": h.token, "record": map[string]any{"role": "readonly"}})
		return
	}
	if r.Method != http.MethodGet {
		h.t.Errorf("sent %s %s", r.Method, r.URL.Path)
	}
	authed := h.token != "" && r.Header.Get("Authorization") == h.token
	if strings.HasPrefix(r.URL.Path, "/api/beszel/") && !authed {
		http.Error(w, "", http.StatusUnauthorized)
		return
	}
	items := func(rows []map[string]any) {
		if !authed { // what PocketBase really does
			rows = nil
		}
		reply(map[string]any{"items": rows})
	}
	switch r.URL.Path {
	case "/api/beszel/info":
		reply(map[string]any{"v": "0.21.2", "key": "k"})
	case "/api/collections/systems/records":
		items(h.systems)
	case "/api/collections/containers/records":
		items(h.containers)
	case "/api/collections/system_details/records":
		items([]map[string]any{{"system": "sys1", "memory": uint64(16) << 30}})
	case "/api/collections/system_stats/records":
		rows := []map[string]any{h.stats}
		if h.stats == nil {
			rows = nil
		}
		if q := r.URL.Query(); q.Get("filter") == "system='sys1' && type='480m'" && q.Get("sort") == "created" {
			rows = h.history
		} else if q.Get("filter") != "system='sys1' && type='1m'" || q.Get("sort") != "-created" {
			h.t.Errorf("unexpected query %v", q)
		}
		items(rows)
	case "/api/beszel/containers/info":
		d, ok := h.details[r.URL.Query().Get("container")]
		if h.noDetails {
			http.NotFound(w, r)
		} else if !ok {
			http.Error(w, "gone", http.StatusInternalServerError)
		} else {
			b, _ := json.Marshal(d)
			reply(map[string]string{"info": string(b)})
		}
	default:
		h.t.Errorf("unexpected request for %s", r.URL.Path)
	}
}

func (h *hub) adapter() *Adapter {
	a, err := New(h.URL, email, password, func() time.Time { return h.now })
	if err != nil {
		h.t.Fatal(err)
	}
	return a
}

func look(t *testing.T, a *Adapter) model.HostObservation {
	t.Helper()
	hosts, err := a.Observe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 1 {
		t.Fatalf("got %d hosts", len(hosts))
	}
	return hosts[0]
}

func only(t *testing.T, a *Adapter) model.Observation {
	t.Helper()
	c := look(t, a).Containers
	if len(c) != 1 {
		t.Fatalf("got %d containers: %+v", len(c), c)
	}
	return c[0]
}

func TestRunningContainer(t *testing.T) {
	h := newHub(t)
	h.add("aaa", "frigate")
	host := look(t, h.adapter())
	o := host.Containers[0]
	if !host.Reachable || *host.MemTotal != 16<<30 || o.Phase != model.PhaseRunning || o.Health != model.HealthHealthy ||
		*o.CPUPercent != 12.5 || *o.MemUsed != 256<<20 || *o.MemLimit != 512<<20 || *o.NetBytesPerSec != 1000 ||
		!*o.UpdateAvailable || o.RecentRestarts != nil || o.StartedAt == nil {
		t.Errorf("got %+v", o)
	}
	if len(o.Labels) != 1 || o.Labels["daemonvillage.character"] != "owl" {
		t.Errorf("labels: %v", o.Labels)
	}
}

func TestStopping(t *testing.T) {
	for _, tt := range []struct {
		status string
		exit   int
	}{{"exited", 0}, {"exited", 137}} {
		h := newHub(t)
		h.add("aaa", "frigate")
		h.add("bbb", "other")
		a := h.adapter()
		look(t, a)
		h.docker("aaa", tt.status, tt.exit, 0)
		h.tick(time.Minute, "other")
		o := look(t, a).Containers[0]
		if o.Phase != model.PhaseExited || o.ExitCode == nil || *o.ExitCode != tt.exit || o.CPUPercent != nil || o.MemUsed != nil {
			t.Errorf("exit %d: got %+v", tt.exit, o)
		}
		// Beszel's cleanup removes the row; the container must stay known.
		h.containers = h.containers[1:]
		h.tick(time.Hour, "other")
		if o := look(t, a).Containers[0]; o.Name != "frigate" || o.Phase != model.PhaseExited {
			t.Errorf("after cleanup: %+v", o)
		}
		h.add("aaa", "frigate")
		if o := look(t, a).Containers[0]; o.Phase != model.PhaseRunning || o.CPUPercent == nil {
			t.Errorf("after restart: %+v", o)
		}
	}
}

func TestLastContainerStops(t *testing.T) {
	h := newHub(t)
	h.add("aaa", "frigate")
	a := h.adapter()
	look(t, a)
	h.docker("aaa", "exited", 0, 0)
	h.tick(time.Minute)
	h.tick(time.Minute)
	if o := only(t, a); o.Phase != model.PhaseExited || o.CPUPercent != nil {
		t.Errorf("got %+v", o)
	}
}

func TestRecreatedKeepsOnlyTheNewOne(t *testing.T) {
	h := newHub(t)
	h.add("aaa", "frigate")
	a := h.adapter()
	look(t, a)
	h.tick(time.Minute)
	h.add("ccc", "frigate")
	if o := only(t, a); o.ID != "ccc" {
		t.Errorf("got %s", o.ID)
	}
}

func TestVanished(t *testing.T) {
	h := newHub(t)
	h.add("aaa", "frigate")
	h.add("bbb", "other")
	a := h.adapter()
	look(t, a)
	delete(h.details, "aaa")
	h.tick(time.Minute, "other")
	look(t, a)
	if o := look(t, a).Containers[0]; o.Phase != model.PhaseMissing {
		t.Errorf("got %+v", o)
	}
}

func TestDetailsOff(t *testing.T) {
	h := newHub(t)
	h.noDetails = true
	h.add("aaa", "frigate")
	h.add("bbb", "other")
	a := h.adapter()
	if o := look(t, a).Containers[0]; o.Phase != model.PhaseRunning || o.MemLimit != nil || o.CPUPercent == nil {
		t.Errorf("got %+v", o)
	}
	h.tick(time.Minute, "other")
	if o := look(t, a).Containers[0]; o.Phase != model.PhaseMissing || o.ExitCode != nil {
		t.Errorf("got %+v", o)
	}
}

func TestRestartCounting(t *testing.T) {
	h := newHub(t)
	h.add("aaa", "frigate")
	h.docker("aaa", "running", 0, 40)
	a := h.adapter()
	if o := only(t, a); o.RecentRestarts != nil {
		t.Error("an old count was treated as recent")
	}
	step := func(d time.Duration, count, want int) {
		t.Helper()
		h.tick(d, "frigate")
		h.docker("aaa", "restarting", 1, count)
		if o := only(t, a); o.RecentRestarts == nil || *o.RecentRestarts != want || o.Phase != model.PhaseRestarting {
			t.Errorf("count %d: got %v, want %d", count, o.RecentRestarts, want)
		}
	}
	step(time.Minute, 42, 2)
	step(time.Minute, 43, 3)
	for range 9 {
		h.tick(time.Minute, "frigate")
		look(t, a)
	}
	step(time.Minute, 43, 0) // the burst is now more than 10 minutes old
	h.tick(time.Minute, "frigate")
	h.docker("aaa", "running", 0, 0)
	if o := only(t, a); o.RecentRestarts != nil {
		t.Errorf("a reset count gave %d", *o.RecentRestarts)
	}
}

func TestHostDownKeepsLastVillagers(t *testing.T) {
	h := newHub(t)
	h.add("aaa", "frigate")
	a := h.adapter()
	seen := look(t, a).ObservedAt
	h.systems[0]["status"] = "down"
	h.containers = nil
	h.tick(time.Hour)
	host := look(t, a)
	if host.Reachable || len(host.Containers) != 1 || !host.ObservedAt.Equal(seen) {
		t.Errorf("got %+v", host)
	}
}

func TestExpiredTokenSignsInAgain(t *testing.T) {
	h := newHub(t)
	h.add("aaa", "frigate")
	a := h.adapter()
	look(t, a)
	look(t, a)
	if h.signIns != 1 {
		t.Fatalf("signed in %d times", h.signIns)
	}
	h.token = "expired-elsewhere"
	if len(look(t, a).Containers) != 1 || h.signIns != 2 {
		t.Error("an expired token emptied the village")
	}
}

func TestSignInBacksOff(t *testing.T) {
	h := newHub(t)
	h.refuse = http.StatusBadRequest
	a := h.adapter()
	for range 5 {
		if _, err := a.Observe(context.Background()); err == nil {
			t.Fatal("no error")
		}
	}
	if h.signIns != 1 {
		t.Errorf("tried %d times at once", h.signIns)
	}
	h.refuse = 0
	h.add("aaa", "frigate")
	h.tick(31*time.Second, "frigate")
	only(t, a)
}

func TestNoSystemsIsAnError(t *testing.T) {
	h := newHub(t)
	a := h.adapter()
	h.systems = nil
	if _, err := a.Observe(context.Background()); err == nil || !strings.Contains(err.Error(), "no systems visible") {
		t.Errorf("got %v", err)
	}
}

func TestClockDifference(t *testing.T) {
	h := newHub(t)
	h.add("aaa", "frigate")
	a, _ := New(h.URL, email, password, func() time.Time { return h.now.Add(time.Hour) })
	if got := look(t, a).ObservedAt; !got.Equal(h.now.Add(time.Hour)) {
		t.Errorf("off by %v", h.now.Add(time.Hour).Sub(got))
	}
}

func TestNoSecretsLeak(t *testing.T) {
	var logs, out bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	h := newHub(t)
	h.add("aaa", "frigate")
	a := h.adapter()
	if err := a.Check(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(&out, "%+v", look(t, a))
	h.token, h.refuse = "changed", http.StatusBadRequest
	_, err := a.Observe(context.Background())
	fmt.Fprint(&out, err)
	h.Close()
	_, err = h.adapter().Observe(context.Background())
	fmt.Fprint(&out, err)
	all := logs.String() + out.String()
	for _, s := range []string{password, secret, email, "token-1"} {
		if strings.Contains(all, s) {
			t.Errorf("%q leaked in:\n%s", s, all)
		}
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	hit := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer other.Close()
	first := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer first.Close()
	a, _ := New(first.URL, email, password, time.Now)
	if _, err := a.Observe(context.Background()); err == nil || hit {
		t.Errorf("err %v, followed %v", err, hit)
	}
}

func TestBadAddress(t *testing.T) {
	for _, u := range []string{"", "beszel.local", "ftp://x", "https://me:pw@x"} {
		if _, err := New(u, email, password, time.Now); err == nil || strings.Contains(err.Error(), "pw") {
			t.Errorf("%q: %v", u, err)
		}
	}
}

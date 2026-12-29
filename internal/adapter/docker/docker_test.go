package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"daemon-village/internal/model"
	"daemon-village/internal/pack"
	"daemon-village/internal/plots"
	"daemon-village/internal/questlog"
	"daemon-village/internal/server"
	"daemon-village/internal/village"
)

const secret = "hunter2-do-not-leak"

func id(n int) string { return fmt.Sprintf("%064x", n+1) }

// box is one container in the fake Docker.
type box struct {
	name, state, status, health string
	exit, restarts              int
	limit, usage                uint64
	cpu, net                    uint64
	v1, noNet, vanished         bool
	network                     string
	statsCode                   int
}

type engine struct {
	mu     sync.Mutex
	boxes  []*box
	system uint64
	seen   []string
	code   int           // answers everything with this, if set
	delay  time.Duration // of every statistic
}

const hostMem = 8 << 30

func (e *engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.seen = append(e.seen, r.Method+" "+r.URL.String())
	if e.code != 0 {
		http.Error(w, secret, e.code)
		return
	}
	if r.URL.Path == "/containers/json" {
		list := []any{}
		for i, b := range e.boxes {
			list = append(list, map[string]any{"Id": id(i), "Names": []string{"/other/link", "/" + b.name}, "Image": "img", "State": b.state,
				"Status": b.status, "Command": "run --password " + secret, "Labels": map[string]string{"token": secret}})
		}
		json.NewEncoder(w).Encode(list)
		return
	}
	for i, b := range e.boxes {
		if !strings.Contains(r.URL.Path, id(i)) {
			continue
		}
		if b.vanished {
			http.Error(w, "gone", 404)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/json") {
			state := map[string]any{"Status": b.state, "ExitCode": b.exit, "StartedAt": "2026-12-24T10:00:00Z"}
			if b.health != "" {
				state["Health"] = map[string]any{"Status": b.health, "Log": []any{map[string]any{"Output": secret}}}
			}
			json.NewEncoder(w).Encode(map[string]any{"State": state, "RestartCount": b.restarts, "HostConfig": map[string]any{"Memory": b.limit, "NetworkMode": b.network},
				"Config": map[string]any{"Env": []string{"PASSWORD=" + secret}, "Labels": map[string]string{"api.key": secret, "daemonvillage.character": "owl"}}})
			return
		}
		if b.statsCode != 0 {
			http.Error(w, secret, b.statsCode)
			return
		}
		if e.delay > 0 {
			e.mu.Unlock()
			select {
			case <-time.After(e.delay):
			case <-r.Context().Done():
			}
			e.mu.Lock()
		}
		limit := b.limit
		if limit == 0 {
			limit = hostMem
		}
		files := map[string]uint64{"inactive_file": 100}
		if b.v1 {
			files = map[string]uint64{"inactive_file": 7, "total_inactive_file": 100}
		}
		s := map[string]any{
			"cpu_stats":    map[string]any{"cpu_usage": map[string]any{"total_usage": b.cpu}, "system_cpu_usage": e.system},
			"memory_stats": map[string]any{"usage": b.usage, "limit": limit, "stats": files},
		}
		if !b.noNet {
			s["networks"] = map[string]any{"eth0": map[string]uint64{"rx_bytes": b.net, "tx_bytes": b.net}}
		}
		json.NewEncoder(w).Encode(s)
		return
	}
	http.NotFound(w, r)
}

func start(t *testing.T, e *engine) (*Adapter, *time.Time) {
	t.Helper()
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	a, err := New("tcp://"+strings.TrimPrefix(srv.URL, "http://"), "Home", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	return a, &now
}

func observe(t *testing.T, a *Adapter) map[string]model.Observation {
	t.Helper()
	hosts, err := a.Observe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]model.Observation{}
	for _, c := range hosts[0].Containers {
		out[c.Name] = c
	}
	return out
}

func TestFacts(t *testing.T) {
	e := &engine{system: 1000, boxes: []*box{
		{name: "web", state: "running", status: "Up 2 hours (healthy)", health: "healthy", limit: 1000, usage: 600, cpu: 10, net: 50},
		{name: "old", state: "running", status: "Up 2 hours", v1: true, usage: 600},
		{name: "vpn", state: "running", noNet: true, usage: 600},
		{name: "ill", state: "running", status: "Up (unhealthy)", health: "unhealthy"},
		{name: "off", state: "exited", exit: 137},
		{name: "loop", state: "restarting", restarts: 2, exit: 1},
		{name: "ghost", state: "running", vanished: true},
	}}
	a, now := start(t, e)
	first := observe(t, a)
	if len(first) != 6 {
		t.Errorf("a container that vanished during the poll should be left out: %d", len(first))
	}
	if w := first["web"]; w.CPUPercent != nil || w.NetBytesPerSec != nil || w.RecentRestarts != nil {
		t.Error("rates need two readings")
	}
	*now = now.Add(10 * time.Second)
	e.system, e.boxes[0].cpu, e.boxes[0].net, e.boxes[5].restarts = 2000, 260, 1050, 6
	got := observe(t, a)
	w := got["web"]
	if *w.CPUPercent != 25 || *w.NetBytesPerSec != 200 || *w.MemUsed != 500 || *w.MemLimit != 1000 || w.Health != model.HealthHealthy || w.Labels["daemonvillage.character"] != "owl" || len(w.Labels) != 1 {
		t.Errorf("web: %+v", w)
	}
	if *got["old"].MemUsed != 500 || got["old"].MemLimit != nil || *a.mem != hostMem {
		t.Errorf("old: %+v, host %d", got["old"], *a.mem)
	}
	if got["vpn"].NetBytesPerSec != nil || got["vpn"].CPUPercent == nil || got["ill"].Health != model.HealthUnhealthy {
		t.Error("vpn or ill")
	}
	if o := got["off"]; o.Phase != model.PhaseExited || *o.ExitCode != 137 || o.CPUPercent != nil || o.MemUsed != nil {
		t.Errorf("off: %+v", o)
	}
	if o := got["loop"]; o.Phase != model.PhaseRestarting || *o.RecentRestarts != 4 || o.UpdateAvailable != nil {
		t.Errorf("loop: %+v", o)
	}
	e.boxes[0].cpu, e.boxes[0].net = 1, 1 // restarted: the counters began again
	*now = now.Add(10 * time.Second)
	e.system = 3000
	if o := observe(t, a)["web"]; o.CPUPercent != nil || o.NetBytesPerSec != nil {
		t.Error("counters that went back must give no rate")
	}
}

func TestSlowStatisticsKeepTheRest(t *testing.T) {
	e := &engine{delay: time.Minute, boxes: []*box{{name: "a", state: "running", health: "unhealthy"}}}
	a, _ := start(t, e)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	hosts, err := a.Observe(ctx)
	if err != nil || hosts[0].Containers[0].Health != model.HealthUnhealthy || hosts[0].Containers[0].MemUsed != nil {
		t.Errorf("%v %+v", err, hosts)
	}
}

// Seen in Docker 29: whoever shares the network of a stopped container has no
// statistics. That is expected, while the same answer for others is news.
func TestSharedNetworkIsGone(t *testing.T) {
	for network, noise := range map[string]bool{"container:" + id(1): false, "bridge": true} {
		var logged bytes.Buffer
		log.SetOutput(&logged)
		a, _ := start(t, &engine{boxes: []*box{{name: "rider", state: "running", network: network, statsCode: 400}, {name: "vpn", state: "exited"}}})
		got := observe(t, a)["rider"]
		log.SetOutput(os.Stderr)
		if got.Phase != model.PhaseRunning || got.MemUsed != nil || got.CPUPercent != nil {
			t.Errorf("%s: %+v", network, got)
		}
		if (logged.Len() > 0) != noise {
			t.Errorf("%s: logged %q", network, logged.String())
		}
	}
}

func TestFailuresAreErrorsNotEmptyVillages(t *testing.T) {
	e := &engine{code: 403}
	a, _ := start(t, e)
	if _, err := a.Observe(context.Background()); err == nil || strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "proxy") {
		t.Errorf("got %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	b, _ := New("tcp://127.0.0.1:1", "", time.Now)
	if _, err := b.Observe(ctx); err == nil {
		t.Error("no Docker, no error")
	}
}

// Docker's answers are full of secrets. None may reach the API, log or files.
func TestSecretsAreDropped(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	e := &engine{system: 5, boxes: []*box{{name: "web", state: "running", health: "healthy", usage: 500}, {name: "gone", state: "exited", exit: 1}}}
	a, now := start(t, e)
	p, err := pack.Load(os.DirFS("../../../packs/default"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s := &server.Server{Adapter: a, Config: village.DefaultConfig(), Pack: p, Now: func() time.Time { return *now }, Log: questlog.Open(dir, p), Plots: plots.Open(dir)}
	s.Poll(context.Background())
	e.boxes[0].health = "unhealthy"
	*now = now.Add(time.Minute)
	s.Poll(context.Background())
	e.code = 500
	s.Poll(context.Background())

	all := logged.String()
	for _, u := range []string{"/api/v1/state", "/api/v1/events"} {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("GET", u, nil))
		all += w.Body.String()
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		all += string(b)
	}
	if !strings.Contains(all, "web") || len(files) < 2 {
		t.Fatalf("the test looked at nothing: %d files", len(files))
	}
	if strings.Contains(all, secret) || strings.Contains(all, "PASSWORD") {
		t.Error("a secret leaked")
	}
}

func TestGateRefusesEverythingElse(t *testing.T) {
	e := &engine{boxes: []*box{{name: "a", state: "running"}}}
	srv := httptest.NewServer(e)
	defer srv.Close()
	c, err := newClient("tcp://" + strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	one := "/containers/" + id(0)
	try := func(method, url string, body io.Reader, change func(*http.Request)) {
		t.Helper()
		req, err := http.NewRequest(method, url, body)
		if err != nil {
			return // cannot even be written down
		}
		if change != nil {
			change(req)
		}
		if res, err := c.http.Do(req); !errors.Is(err, errRefused) {
			if res != nil {
				res.Body.Close()
			}
			t.Errorf("%s %s was not refused: %v", method, url, err)
		}
	}
	for _, m := range []string{"POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS", "CONNECT", "get"} {
		for _, p := range []string{"/containers/json?all=1", one + "/json", one + "/stop", one + "/exec", "/containers/create", "/images/create"} {
			try(m, c.base+p, nil, nil)
		}
	}
	for _, p := range []string{"/", "/info", "/version", "/_ping", "/events", "/images/json", "/volumes", "/networks", "/secrets", "/exec/" + id(0) + "/json",
		"/containers/json", "/containers/json?all=1&size=1", "/containers/web/json", one, one + "/logs?stdout=1", one + "/archive?path=/etc", one + "/export", one + "/top",
		one + "/json?size=1", one + "/stats", one + "/stats?stream=true", one + "/json/", one + "/json/../../../images/json", "//containers/json?all=1",
		one + "%2Fjson", "/containers/%6Ason?all=1", "/v1.44/containers/json?all=1", "/containers/json%0A?all=1"} {
		try("GET", c.base+p, nil, nil)
	}
	good := c.base + "/containers/json?all=1"
	try("GET", good, strings.NewReader("x"), nil)
	try("GET", good, nil, func(r *http.Request) { r.Header.Set("Upgrade", "tcp") })
	try("GET", good, nil, func(r *http.Request) { r.Header.Set("X-HTTP-Method-Override", "POST") })
	try("GET", good, nil, func(r *http.Request) { r.Host = "elsewhere" })
	try("GET", "http://elsewhere.invalid/containers/json?all=1", nil, nil)
	if len(e.seen) > 0 {
		t.Errorf("Docker was reached: %v", e.seen)
	}
	for _, x := range [][2]string{{"/containers/json", listQuery}, {one + "/json", ""}, {one + "/stats", statsQuery}} {
		if _, err := c.get(context.Background(), "x", x[0], x[1]); err != nil {
			t.Errorf("%s: %v", x[0], err)
		}
	}
	for _, s := range e.seen {
		if !strings.HasPrefix(s, "GET ") {
			t.Errorf("sent %s", s)
		}
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Redirect(w, r, "/containers/json?all=1", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	a, _ := New(srv.URL, "", time.Now)
	if _, err := a.Observe(context.Background()); err == nil || hits != 1 {
		t.Errorf("err %v, %d requests", err, hits)
	}
}

func TestAddresses(t *testing.T) {
	for _, bad := range []string{"", "docker-proxy:2375", "tcp://", "unix://var/run/docker.sock", "ssh://host", "tcp://user:pw@host:1", "tcp://host:1/path", "tcp://host:1?x=1"} {
		if _, err := New(bad, "", time.Now); err == nil || strings.Contains(err.Error(), "pw") {
			t.Errorf("%q: %v", bad, err)
		}
	}
	for address, raw := range map[string]bool{"tcp://docker-proxy:2375": false, "http://docker-proxy:2375/": false, "unix:///var/run/docker.sock": true} {
		if a, err := New(address, "", time.Now); err != nil || a.RawSocket() != raw {
			t.Errorf("%s: %v", address, err)
		}
	}
}

func TestSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.sock")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: &engine{boxes: []*box{{name: "a", state: "running", usage: 500}}}}
	go srv.Serve(l)
	defer srv.Close()
	a, err := New("unix://"+path, "", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if got := observe(t, a); *got["a"].MemUsed != 400 {
		t.Errorf("%+v", got)
	}
	var out bytes.Buffer
	if err := a.Check(context.Background(), &out); err != nil || !strings.Contains(out.String(), "risky") {
		t.Errorf("%v %s", err, out.String())
	}
}

// The proxy must allow exactly what the gate does, and the example must keep
// the settings that make it safe.
func TestComposeExample(t *testing.T) {
	b, err := os.ReadFile("../../../compose.docker.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	rules := regexp.MustCompile(`"-allow([A-Zb-z]\w*)=([^"]*)"`).FindAllStringSubmatch(text, -1)
	if len(rules) != 2 || rules[0][1] != "from" || rules[0][2] != "daemon-village" || rules[1][1] != "GET" || rules[1][2] != allowedPath {
		t.Errorf("rules: %q", rules)
	}
	village, proxy, ok := strings.Cut(text, "\n  docker-proxy:\n    image:")
	proxy, _, ok2 := strings.Cut(proxy, "\nnetworks:\n")
	if !ok || !ok2 || strings.Contains(proxy, "ports:") || !strings.Contains(proxy, "networks: [docker-proxy]") || !strings.Contains(proxy, "docker.sock:ro") {
		t.Error("the proxy must have no ports and only its own network")
	}
	if strings.Contains(village, "- /var/run/docker.sock") || !strings.Contains(text, "  docker-proxy:\n    internal: true") {
		t.Error("only the proxy may hold the socket, on an internal network")
	}
}

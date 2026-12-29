// Package server polls an adapter and serves the result. Every route is GET:
// nothing here can change a container.
package server

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"daemon-village/internal/activity"
	"daemon-village/internal/adapter"
	"daemon-village/internal/errand"
	"daemon-village/internal/graph"
	"daemon-village/internal/model"
	"daemon-village/internal/pack"
	"daemon-village/internal/plots"
	"daemon-village/internal/questlog"
	"daemon-village/internal/storage"
	"daemon-village/internal/village"
)

type Server struct {
	Adapter adapter.Adapter
	Config  village.Config
	Pack    *pack.Pack
	Web     fs.FS
	Dev     bool
	Now     func() time.Time
	Log     *questlog.Log
	Plots   *plots.Plots
	Build   string
	// Events and Director are nil without a source of events.
	Events   *activity.Store
	Director *errand.Director

	// Downloader is nil if no queue is read. DownloaderAt is its container.
	Downloader   adapter.Downloader
	DownloaderAt string

	mu    sync.RWMutex
	hosts []model.HostObservation
	paths map[string]storage.Reading
	// failures counts polls in a row without an answer, since lastGood.
	failures int
	lastGood time.Time

	levels    village.Levels
	checker   *storage.Checker
	strangers string
	// met lists who acted together lately, and nobody the needs that fit no one.
	met    [][2]string
	nobody string
	// downloads is the last answer of the downloader, and queueError what it said.
	downloads  model.Downloads
	queueError string
}

// Poll fetches once and records what changed. On failure the old data stays and
// ages into "stale", which is recorded too.
func (s *Server) Poll(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // so that a slow app never holds up the news about containers
		defer wg.Done()
		s.lookAtQueue(ctx)
	}()
	s.fetch(ctx)
	wg.Wait()
	s.measure(ctx)
	villages := s.current().Villages
	s.Log.Record(villages, s.Now())
	if s.Director != nil {
		met := s.Director.Met(s.Events.Recent(s.Now()), villages)
		s.mu.Lock()
		s.met = met
		s.mu.Unlock()
	}
}

func (s *Server) fetch(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	hosts, err := s.Adapter.Observe(ctx)
	if err != nil {
		log.Printf("adapter %s: %v", s.Adapter.Name(), err)
		s.mu.Lock()
		s.failures++
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	s.hosts, s.failures, s.lastGood = hosts, 0, s.Now()
	s.mu.Unlock()
	s.mu.RLock()
	_, unknown := s.snapshot(hosts, nil)
	s.mu.RUnlock()
	if nobody := strings.Join(unknown, ", "); nobody != s.nobody {
		s.nobody = nobody
		if nobody != "" {
			log.Printf("config: \"needs\" names a container that is not there: %s", nobody)
		}
	}
	if lost := strings.Join(village.Strangers(s.Config, hosts), ", "); lost != s.strangers {
		s.strangers = lost
		if lost != "" {
			var names []string
			for _, h := range hosts {
				names = append(names, h.Name)
			}
			log.Printf("config: no such neighborhood for the landmark %s. There is: %s", lost, strings.Join(names, ", "))
		}
	}
}

// lookAtQueue asks the downloader. Without an answer its numbers are unknown,
// never the old ones. Only changes are logged, and never a title.
func (s *Server) lookAtQueue(ctx context.Context) {
	if s.Downloader == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	d, err := s.Downloader.Downloads(ctx)
	said := "reading the queue"
	if err != nil {
		d, said = model.Downloads{}, fmt.Sprintf("cannot read the queue: %v", err)
	}
	if said != s.queueError && s.Adapter.Name() != "demo" { // which invents its queue
		s.queueError = said
		log.Printf("%s: %s", s.Downloader.Name(), said)
	}
	if d.Key != "" && s.Events != nil { // the proper title, if another app ordered it
		order, ok := s.Events.Find(func(e activity.Event) bool { return e.Type == activity.DownloadGrabbed && e.Item.Key == d.Key })
		if ok && order.Item.Title != "" {
			d.Title = order.Item.Title
		}
	}
	if s.Config.HideTitles {
		d.Title = ""
	}
	s.mu.Lock()
	s.downloads = d
	s.mu.Unlock()
}

// showQueue puts the queue on the sheet of its container.
func (s *Server) showQueue(villages []model.Village) {
	if s.Downloader == nil {
		return
	}
	id, ok := errand.Find(villages, cmp.Or(s.DownloaderAt, s.Downloader.Name()), s.Downloader.Name())
	if !ok {
		return
	}
	for i := range villages {
		for j := range villages[i].Villagers {
			if v := &villages[i].Villagers[j]; v.ID == id {
				d := s.downloads
				v.Sheet.Downloads = &d
			}
		}
	}
}

// measure looks at the folders of storage landmarks.
func (s *Server) measure(ctx context.Context) {
	if s.checker == nil {
		s.checker = storage.New()
	}
	paths := map[string]storage.Reading{}
	for _, l := range s.Config.Landmarks {
		if l.Source.Path != "" {
			paths[l.PathKey()] = s.checker.Check(ctx, l.Source.Path, l.Source.Filesystem)
		}
	}
	s.mu.Lock()
	s.paths = paths
	s.mu.Unlock()
}

// silent is how long the source has been gone. One missed poll is not news.
func (s *Server) silent() time.Duration {
	if s.failures < 2 || s.lastGood.IsZero() {
		return 0
	}
	return max(1, s.Now().Sub(s.lastGood))
}

// Happen takes in an event from an app.
func (s *Server) Happen(e activity.Event) {
	now := s.Now()
	s.Director.Add(s.Events.Add(s.Events.Recognize(e), now), now)
}

// Act turns the events that are ready into errands and log entries.
func (s *Server) Act(all bool) {
	var entries []model.Event
	for _, scene := range s.Director.Direct(s.current().Villages, s.Now(), all) {
		if s.Config.HideTitles {
			scene.Event = scene.Event.Hide(true)
		}
		entries = append(entries, scene.Event)
	}
	s.Log.Tell(entries, s.Now())
}

// Direct acts until the context ends, and then once more for what is left.
func (s *Server) Direct(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			s.Act(true)
			return
		case <-t.C:
			if s.Director.Busy() {
				s.Act(false)
			}
		}
	}
}

// Run polls until the context ends.
func (s *Server) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Poll(ctx)
		}
	}
}

func (s *Server) snapshot(hosts []model.HostObservation, levels *village.Levels) (snap model.Snapshot, unknown []string) {
	now := s.Now()
	risky, ok := s.Adapter.(adapter.Risky)
	villages := village.BuildAll(hosts, s.Config, s.Pack, s.Plots, now)
	s.Plots.Assign(villages, now)
	village.AddLandmarks(villages, hosts, s.Config, village.Extra{Paths: s.paths, Levels: levels, Silent: s.silent(), Source: s.sourceName()}, now)
	needs := func(h model.HostObservation, name string) []string {
		vc, _ := s.Config.For(h, name)
		return vc.Needs
	}
	unknown = graph.Connect(villages, hosts, needs, s.met)
	s.showQueue(villages)
	errands := []model.Errand{}
	if s.Director != nil {
		errands = s.Director.Recent(now)
	}
	return model.Snapshot{
		Errands: errands,
		Source:  s.Adapter.Name(), Dev: s.Dev, Build: s.Build, RawSocket: ok && risky.RawSocket(),
		LatestEventID: s.Log.Latest(), Kiosk: s.Config.Kiosk, Daylight: s.Config.Light(),
		Villages: villages,
	}, unknown
}

func (s *Server) sourceName() string {
	name := s.Adapter.Name()
	return strings.ToUpper(name[:1]) + name[1:]
}

func (s *Server) current() model.Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snap, _ := s.snapshot(s.hosts, &s.levels)
	return snap
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/state", s.handleState)
	mux.HandleFunc("GET /api/v1/events", s.handleEvents)
	mux.HandleFunc("GET /pack/{file...}", s.handlePack)
	if !s.Dev { // the art gallery is for pack authors
		mux.HandleFunc("GET /gallery.html", http.NotFound)
		mux.HandleFunc("GET /gallery.js", http.NotFound)
	}
	mux.Handle("GET /", http.FileServerFS(s.Web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-cache")
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	snap := s.current()
	if forced := r.URL.Query()["force"]; len(forced) > 0 {
		forcer, ok := s.Adapter.(adapter.Forcer)
		if !s.Dev || !ok {
			http.Error(w, "force needs --dev and the demo adapter", http.StatusForbidden)
			return
		}
		want, ok := parseForce(forced, snap)
		if !ok {
			http.Error(w, "force must look like owl:fainting", http.StatusBadRequest)
			return
		}
		hosts, err := forcer.ObserveForced(r.Context(), want)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.mu.RLock()
		snap, _ = s.snapshot(hosts, nil)
		s.mu.RUnlock()
	}
	if try := r.URL.Query().Get("errand"); try != "" {
		name, many, _ := strings.Cut(try, ":")
		count, err := strconv.Atoi(cmp.Or(many, "1"))
		if !s.Dev || s.Director == nil {
			http.Error(w, "errand needs --dev", http.StatusForbidden)
			return
		}
		if !activity.Type(name).Valid() || err != nil || count < 1 || count > 100 {
			http.Error(w, "errand must look like import.completed:10", http.StatusBadRequest)
			return
		}
		if e := s.Director.Try(activity.Type(name), count, snap.Villages, s.Now()); e != nil {
			snap.Errands = append(snap.Errands, *e)
		}
	}
	if r.URL.Query().Get("titles") == "hide" {
		for _, v := range snap.Villages {
			for _, x := range v.Villagers {
				if x.Sheet.Downloads != nil {
					x.Sheet.Downloads.Title = ""
				}
			}
		}
	}
	writeJSON(w, snap)
}

// handleEvents returns the quest log, or only the part after a known event.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	var after int64
	if v := r.URL.Query().Get("after"); v != "" {
		var err error
		if after, err = strconv.ParseInt(v, 10, 64); err != nil {
			http.Error(w, "after must be an event id", http.StatusBadRequest)
			return
		}
	}
	hide := s.Config.HideTitles || r.URL.Query().Get("titles") == "hide"
	events := s.Log.After(after)
	for i := range events {
		events[i] = events[i].Hide(hide)
	}
	writeJSON(w, model.Events{Events: events})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write answer: %v", err)
	}
}

// parseForce accepts a container name or a character, so both
// "frigate:fainting" and "owl:fainting" work. Landmarks go by ID and level.
func parseForce(values []string, snap model.Snapshot) (map[string]model.State, bool) {
	want := map[string]model.State{}
	for _, v := range values {
		at := strings.LastIndex(v, ":")
		if at < 0 {
			return nil, false
		}
		who, state := v[:at], v[at+1:]
		name := ""
		for _, vil := range snap.Villages {
			for _, m := range vil.Landmarks {
				if m.ID == who && slices.Contains([]model.Level{model.LevelNormal, model.LevelWarning, model.LevelHigh, model.LevelCritical, model.LevelUnknown}, model.Level(state)) {
					name = m.ID
				}
			}
			if !model.State(state).Valid() {
				continue
			}
			for _, x := range vil.Villagers {
				if x.Name == who || (name == "" && x.Character == who) {
					name = x.Name
				}
			}
		}
		if name == "" {
			return nil, false
		}
		want[name] = model.State(state)
	}
	return want, true
}

func (s *Server) handlePack(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	b, ok := s.Pack.File(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	ct := "image/png"
	if path.Ext(name) == ".json" {
		ct = "application/json"
	}
	w.Header().Set("Content-Type", ct)
	w.Write(b)
}

// Package questlog notices what changed in the village between two looks and
// remembers it. The server keeps one log, so every screen tells one story.
package questlog

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"daemon-village/internal/keep"
	"daemon-village/internal/model"
	"daemon-village/internal/pack"
)

const (
	fileName   = "questlog.json"
	fileFormat = 1
	maxEvents  = 500
	maxAge     = 30 * 24 * time.Hour
	maxErrands = 200 // so that they never push out trouble
	foldWithin = 30 * time.Minute
	// bootSlack is how far two estimates of the same boot may lie apart.
	bootSlack = 3 * time.Minute
)

// resting is the condition of a villager with nothing to report. Idle and busy
// both count, since they change too often to be news.
const resting model.EventKind = ""

// remembered is what the log knew about a villager at the last look.
type remembered struct {
	Condition    model.EventKind `json:"condition"`
	SinceMs      int64           `json:"sinceMs"`
	TroubleSince int64           `json:"troubleSinceMs"`
	Character    string          `json:"character"`
	Update       *bool           `json:"update"`
}

type host struct {
	Fog      bool  `json:"fog"`
	Down     bool  `json:"down,omitempty"`
	BootedMs int64 `json:"bootedMs,omitempty"`
	// Stores holds the last news about each storage, by name.
	Stores    map[string]model.EventKind `json:"stores,omitempty"`
	Villagers map[string]remembered      `json:"villagers"`
}

type book struct {
	Format int              `json:"format"`
	Events []model.Event    `json:"events"` // oldest first
	Hosts  map[string]*host `json:"hosts"`
}

type Log struct {
	pack *pack.Pack
	path string // empty: memory only

	mu       sync.RWMutex
	book     book
	unsaved  bool
	saveFail bool
}

// Open reads the log kept in dir. An empty dir keeps it in memory only. It
// never fails: a village without its history is better than no village.
func Open(dir string, p *pack.Pack) *Log {
	l := &Log{pack: p, book: book{Format: fileFormat, Hosts: map[string]*host{}}}
	if dir == "" {
		return l
	}
	l.path = filepath.Join(dir, fileName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("quest log: %v", err)
	}
	b, err := os.ReadFile(l.path)
	if os.IsNotExist(err) {
		l.unsaved = true
		l.save() // finds out now, not at the first event, if it cannot write
		return l
	}
	if err != nil {
		log.Printf("quest log: starting empty: %v", err)
		return l
	}
	var old book
	if err := json.Unmarshal(b, &old); err != nil || old.Format != fileFormat || old.Hosts == nil {
		aside := fmt.Sprintf("%s.damaged-%d", l.path, time.Now().Unix())
		log.Printf("quest log: unreadable, starting a new one; the old file is kept as %s", aside)
		if err := os.Rename(l.path, aside); err != nil {
			log.Printf("quest log: %v", err)
		}
		return l
	}
	for id, h := range old.Hosts {
		if h == nil {
			delete(old.Hosts, id)
		} else if h.Villagers == nil {
			h.Villagers = map[string]remembered{}
		}
	}
	l.book = old
	return l
}

// Latest is the newest event's ID, or 0.
func (l *Log) Latest() int64 {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.latest()
}

func (l *Log) latest() int64 {
	if n := len(l.book.Events); n > 0 {
		return l.book.Events[n-1].ID
	}
	return 0
}

// After returns the events newer than id, oldest first.
func (l *Log) After(id int64) []model.Event {
	l.mu.RLock()
	defer l.mu.RUnlock()
	i := len(l.book.Events)
	for i > 0 && l.book.Events[i-1].ID > id {
		i--
	}
	return append([]model.Event{}, l.book.Events[i:]...)
}

// Tell writes down what the apps did.
func (l *Log) Tell(entries []model.Event, now time.Time) {
	if len(entries) == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range entries {
		e.ID = max(now.UnixMilli(), l.latest()+1)
		e.FirstMs, e.AtMs, e.Count = now.UnixMilli(), now.UnixMilli(), 1
		l.book.Events = append(l.book.Events, e)
	}
	l.unsaved = true
	l.forget(now)
	l.save()
}

// Record compares the villages with the last look and writes down the news.
func (l *Log) Record(villages []model.Village, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, v := range villages {
		l.village(v, now)
	}
	l.forget(now)
	l.save()
}

func (l *Log) village(v model.Village, now time.Time) {
	if v.Paused {
		return // on purpose, so it is not news
	}
	h, known := l.book.Hosts[v.HostID]
	if !known {
		if v.Stale {
			return // wait for a first clear look
		}
		h = &host{Villagers: map[string]remembered{}}
		l.book.Hosts[v.HostID] = h
		l.unsaved = true
	}
	if l.hall(h, v, now) {
		return
	}
	if v.Stale != h.Fog {
		h.Fog = v.Stale
		kind, detail := model.EventClear, "Data is arriving again"
		if v.Stale {
			kind = model.EventFog
			detail = "No data since " + time.UnixMilli(v.ObservedAtMs).UTC().Format("2006-01-02 15:04 UTC")
		}
		l.add(v.HostID, v.Name, "", kind, detail, now)
	}
	if v.Stale {
		return // old data is not news
	}

	l.stores(h, v, now)

	present := map[string]bool{}
	for _, x := range v.Villagers {
		present[x.Name] = true
		old, met := h.Villagers[x.Name]
		cur := remembered{Condition: condition(x), SinceMs: now.UnixMilli(), Character: x.Character, Update: x.UpdateAvailable}
		say := func(kind model.EventKind, detail string) {
			l.add(v.HostID, x.Name, x.Character, kind, detail, now)
		}
		switch {
		case !met && known:
			if cur.Condition != model.EventMissing {
				say(model.EventArrived, "New container")
			}
			if isTrouble(cur.Condition) {
				say(cur.Condition, x.Reason)
			}
		case met:
			if cur.Update == nil {
				cur.Update = old.Update
			}
			if cur.Condition == old.Condition {
				cur.SinceMs, cur.TroubleSince = old.SinceMs, old.TroubleSince
			} else {
				if isTrouble(old.Condition) {
					cur.TroubleSince = old.TroubleSince
				}
				l.change(old, cur, x.Reason, now, say)
			}
			if old.Update != nil && cur.Update != nil && *old.Update != *cur.Update {
				if *cur.Update {
					say(model.EventUpdate, "Image update available")
				} else {
					say(model.EventUpdated, "Image is up to date")
				}
			}
		}
		if !isTrouble(cur.Condition) {
			cur.TroubleSince = 0
		} else if cur.TroubleSince == 0 {
			cur.TroubleSince = now.UnixMilli()
		}
		if !met || !same(old, cur) {
			h.Villagers[x.Name] = cur
			l.unsaved = true
		}
	}
	var gone []string
	for name := range h.Villagers {
		if !present[name] {
			gone = append(gone, name)
		}
	}
	slices.Sort(gone)
	for _, name := range gone {
		l.add(v.HostID, name, h.Villagers[name].Character, model.EventLeft, "Container removed", now)
		delete(h.Villagers, name)
	}
}

// hall writes down what happened to the machine itself. It returns true while
// the machine is down, which says more than fog.
func (l *Log) hall(h *host, v model.Village, now time.Time) (down bool) {
	for _, m := range v.Landmarks {
		if m.Type != model.LandmarkHost {
			continue
		}
		say := func(kind model.EventKind, detail string) {
			l.write(v.HostID, m.Name, kind, tellAbout(m.Name, kind, l.latest()), detail, now)
		}
		switch m.Condition {
		case model.ConditionDown:
			if !h.Down {
				h.Down, h.Fog = true, true
				say(model.EventDown, m.Reason)
			}
			return true
		case model.ConditionUp:
			if h.Down {
				h.Down, h.Fog = false, false
				say(model.EventUp, "The host is up again")
			}
			if m.UptimeSeconds == nil {
				return false
			}
			booted := now.UnixMilli() - *m.UptimeSeconds*1000
			moved := booted - h.BootedMs
			if h.BootedMs != 0 && moved > bootSlack.Milliseconds() {
				say(model.EventRebooted, "The host restarted "+duration(time.Duration(*m.UptimeSeconds)*time.Second)+" ago")
			}
			if moved > bootSlack.Milliseconds() || moved < -bootSlack.Milliseconds() {
				h.BootedMs, l.unsaved = booted, true
			}
		}
	}
	return false
}

// severity orders the news about a storage.
var severity = map[model.EventKind]int{resting: 0, model.EventFilling: 1, model.EventHigh: 2, model.EventFull: 3}

func (l *Log) stores(h *host, v model.Village, now time.Time) {
	for _, m := range v.Landmarks {
		if m.Type != model.LandmarkStorage || m.Condition == model.ConditionLost {
			continue
		}
		cur := map[model.Level]model.EventKind{
			model.LevelWarning: model.EventFilling, model.LevelHigh: model.EventHigh, model.LevelCritical: model.EventFull,
		}[m.Level]
		if m.Condition == model.ConditionBoarded {
			cur = model.EventBoarded
		}
		old := h.Stores[m.Name]
		if cur == old {
			continue
		}
		say := func(kind model.EventKind) {
			l.write(v.HostID, m.Name, kind, tellAbout(m.Name, kind, l.latest()), m.Reason, now)
		}
		switch {
		case cur == model.EventBoarded:
			say(cur)
		case old == model.EventBoarded:
			say(model.EventReopened)
			if cur != resting {
				say(cur)
			}
		case severity[cur] > severity[old]:
			say(cur)
		default:
			say(model.EventRoom)
		}
		if h.Stores == nil {
			h.Stores = map[string]model.EventKind{}
		}
		h.Stores[m.Name] = cur
	}
}

func (l *Log) change(old, cur remembered, reason string, now time.Time, say func(model.EventKind, string)) {
	lasted := func(since int64) string { return duration(now.Sub(time.UnixMilli(since))) }
	awake := cur.Condition == resting || cur.Condition == model.EventHeavy
	switch {
	case isTrouble(old.Condition) && awake:
		say(model.EventRecovered, "Running normally after "+lasted(old.TroubleSince)+" of trouble")
	case (old.Condition == model.EventAsleep || old.Condition == model.EventMissing) && awake:
		say(model.EventWoke, "Running again after "+lasted(old.SinceMs))
	case old.Condition == model.EventBlocked && awake:
		say(model.EventRecovered, "Can work again after "+lasted(old.SinceMs))
	case old.Condition == model.EventHeavy && cur.Condition == resting:
		say(model.EventEased, "Memory back to normal after "+lasted(old.SinceMs))
	}
	if cur.Condition != resting {
		say(cur.Condition, reason)
	}
}

func condition(v model.Villager) model.EventKind {
	if v.Missing {
		return model.EventMissing
	}
	switch v.State {
	case model.StateFainting, model.StateDizzy, model.StateSick, model.StateHeavy, model.StateAsleep, model.StateBlocked:
		return model.EventKind(v.State)
	}
	return resting
}

func isTrouble(k model.EventKind) bool {
	return k == model.EventFainting || k == model.EventDizzy || k == model.EventSick
}

func same(a, b remembered) bool {
	sameUpdate := (a.Update == nil) == (b.Update == nil) && (a.Update == nil || *a.Update == *b.Update)
	return sameUpdate && a.Condition == b.Condition && a.SinceMs == b.SinceMs &&
		a.TroubleSince == b.TroubleSince && a.Character == b.Character
}

// add writes an entry, or folds it into a recent one of the same kind.
func (l *Log) add(hostID, name, character string, kind model.EventKind, detail string, now time.Time) {
	l.write(hostID, name, kind, tell(l.pack, character, kind, max(now.UnixMilli(), l.latest()+1)), detail, now)
}

func (l *Log) write(hostID, name string, kind model.EventKind, text, detail string, now time.Time) {
	e := model.Event{
		// Based on the clock, so IDs keep growing even if the file is lost.
		ID:      max(now.UnixMilli(), l.latest()+1),
		FirstMs: now.UnixMilli(), AtMs: now.UnixMilli(), Count: 1,
		HostID: hostID, Name: name, Kind: kind, Text: text, Detail: detail,
	}
	for i := len(l.book.Events) - 1; i >= 0; i-- {
		old := l.book.Events[i]
		if now.UnixMilli()-old.AtMs > foldWithin.Milliseconds() {
			break
		}
		if old.HostID == hostID && old.Name == name && old.Kind == kind {
			e.FirstMs, e.Count = old.FirstMs, old.Count+1
			l.book.Events = slices.Delete(l.book.Events, i, i+1)
			break
		}
	}
	l.book.Events = append(l.book.Events, e)
	l.unsaved = true
}

func (l *Log) forget(now time.Time) {
	about := func(e model.Event) bool { return e.Kind == model.EventErrand || e.Kind == model.EventSetback }
	errands := 0
	for _, e := range l.book.Events {
		if about(e) {
			errands++
		}
	}
	l.book.Events = slices.DeleteFunc(l.book.Events, func(e model.Event) bool {
		if errands <= maxErrands || !about(e) {
			return false
		}
		errands--
		return true
	})
	keep := max(0, len(l.book.Events)-maxEvents)
	for keep < len(l.book.Events) && now.UnixMilli()-l.book.Events[keep].AtMs > maxAge.Milliseconds() {
		keep++
	}
	if keep > 0 {
		l.book.Events = slices.Clone(l.book.Events[keep:])
		l.unsaved = true
	}
}

func (l *Log) save() {
	if l.path == "" || !l.unsaved {
		return
	}
	err := func() error {
		b, err := json.Marshal(l.book)
		if err != nil {
			return err
		}
		return keep.Write(l.path, b)
	}()
	if err != nil {
		if !l.saveFail {
			log.Printf("quest log: cannot save, so it will be lost on restart: %v", err)
		}
		l.saveFail = true
		return
	}
	if l.saveFail {
		log.Print("quest log: saving works again")
	}
	l.unsaved, l.saveFail = false, false
}

func duration(d time.Duration) string {
	m := int(d.Round(time.Minute).Minutes())
	switch {
	case m < 1:
		return "less than a minute"
	case m < 60:
		return fmt.Sprintf("%dm", m)
	case m < 48*60:
		return fmt.Sprintf("%dh %dm", m/60, m%60)
	}
	return fmt.Sprintf("%dd %dh", m/1440, m/60%24)
}

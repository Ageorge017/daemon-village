package activity

import (
	"cmp"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"daemon-village/internal/keep"
	"daemon-village/internal/roles"
)

const (
	fileName   = "activity.json"
	fileFormat = 1
	maxEvents  = 500
	maxAge     = 30 * 24 * time.Hour
)

type book struct {
	Format int     `json:"format"`
	Events []Event `json:"events"` // oldest first
}

// Store remembers recent events, so that later ones can be matched with them.
type Store struct {
	path string // empty: memory only
	// HideTitles keeps titles out of everything, the file included.
	HideTitles bool

	mu       sync.Mutex
	events   []Event
	saveFail bool
}

// Open reads the events kept in dir. Like the quest log, it never fails.
func Open(dir string) *Store {
	s := &Store{}
	if dir == "" {
		return s
	}
	s.path = filepath.Join(dir, fileName)
	b, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return s
	}
	if err != nil {
		log.Printf("activity: starting empty: %v", err)
		return s
	}
	var old book
	if err := json.Unmarshal(b, &old); err != nil || old.Format != fileFormat {
		aside := fmt.Sprintf("%s.damaged-%d", s.path, time.Now().Unix())
		log.Printf("activity: unreadable, starting empty; the old file is kept as %s", aside)
		if err := os.Rename(s.path, aside); err != nil {
			log.Printf("activity: %v", err)
		}
		return s
	}
	s.events = old.Events
	return s
}

// Add numbers an event, remembers it and returns it.
func (s *Store) Add(e Event, now time.Time) Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	e.AtMs = now.UnixMilli()
	e.ID = e.AtMs // based on the clock, so IDs keep growing if the file is lost
	if n := len(s.events); n > 0 {
		e.ID = max(e.ID, s.events[n-1].ID+1)
	}
	if s.HideTitles {
		e.Item.Title, e.Item.Series = "", ""
	}
	s.events = append(s.events, e)
	from := max(0, len(s.events)-maxEvents)
	for from < len(s.events) && now.UnixMilli()-s.events[from].AtMs > maxAge.Milliseconds() {
		from++
	}
	s.events = slices.Clone(s.events[from:])
	s.save()
	return e
}

// Recognize completes an event of an app that knows only the name of a release,
// if another app ordered that release. It then has a proper title, and whoever
// ordered it is known.
func (s *Store) Recognize(e Event) Event {
	if e.Item.Key == "" || e.Type == DownloadGrabbed {
		return e
	}
	order, ok := s.Find(func(o Event) bool {
		return o.Type == DownloadGrabbed && o.Source != e.Source && o.Item.Key == e.Item.Key
	})
	if !ok || e.IDs != (IDs{}) {
		return e
	}
	e.IDs, e.Item.Kind = order.IDs, order.Item.Kind
	e.Item.Title, e.Item.Series = cmp.Or(order.Item.Title, e.Item.Title), order.Item.Series
	e.Item.Count = cmp.Or(e.Item.Count, order.Item.Count)
	e.Item.Bytes = cmp.Or(e.Item.Bytes, order.Item.Bytes)
	hints := map[string][]string{string(roles.MediaManager): {order.Actor}}
	maps.Copy(hints, e.Hints)
	e.Hints = hints
	return e
}

// Recent returns what is remembered, oldest first.
func (s *Store) Recent(now time.Time) []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.events), func(e Event) bool { return now.Sub(e.At()) > maxAge })
}

// Find returns the newest event that fits.
func (s *Store) Find(fits func(Event) bool) (Event, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.events) - 1; i >= 0; i-- {
		if fits(s.events[i]) {
			return s.events[i], true
		}
	}
	return Event{}, false
}

func (s *Store) save() {
	if s.path == "" {
		return
	}
	b, err := json.Marshal(book{fileFormat, s.events})
	if err == nil {
		err = keep.Write(s.path, b)
	}
	if err != nil && !s.saveFail {
		log.Printf("activity: cannot save, so it will be lost on restart: %v", err)
	}
	s.saveFail = err != nil
}

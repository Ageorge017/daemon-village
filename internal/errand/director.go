package errand

import (
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"daemon-village/internal/activity"
	"daemon-village/internal/model"
	"daemon-village/internal/roles"
)

const (
	quiet   = 10 * time.Second // after the last event before a batch is done
	longest = time.Minute      // the longest a batch may wait
	fresh   = 5 * time.Minute  // how long displays are told about an errand
)

// App is what village.json says about a source.
type App struct {
	Name string // of its image, such as "radarr"
	Cast map[roles.Role]string
}

// Director collects events and decides who acts them out.
type Director struct {
	sets []map[string]Def
	cast map[roles.Role]string
	apps map[string]App
	// Title names a character.
	Title func(character string) string

	mu        sync.Mutex
	waiting   []*batch
	recent    []model.Errand
	lastID    int64
	strangers map[string]bool
}

type batch struct {
	event       activity.Event
	first, last time.Time
	mixed       bool // more than one title
}

// NewDirector takes sets of errands. The first set with one that can be acted
// out wins, and the built-in ones come last. cast says who plays a role.
func NewDirector(cast map[roles.Role]string, apps map[string]App, sets ...map[string]Def) *Director {
	return &Director{sets: append(sets, builtIn), cast: cast, apps: apps, strangers: map[string]bool{}}
}

// Add takes an event. Similar ones that follow quickly become one errand, if
// the same others take part.
func (d *Director) Add(e activity.Event, now time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	e.Item.Count = max(1, e.Item.Count)
	for _, b := range d.waiting {
		o := &b.event
		if o.Type != e.Type || o.Source != e.Source || o.Actor != e.Actor || !maps.EqualFunc(o.Hints, e.Hints, slices.Equal) {
			continue
		}
		b.last = now
		b.mixed = b.mixed || o.Item.Title != e.Item.Title
		o.Item.Count += e.Item.Count
		o.Item.Bytes += e.Item.Bytes
		if o.Item.Series != e.Item.Series {
			o.Item.Series = ""
		}
		if o.Item.Kind != e.Item.Kind {
			o.Item.Kind = ""
		}
		return
	}
	d.waiting = append(d.waiting, &batch{event: e, first: now, last: now})
}

// Busy is true while events wait to be acted out.
func (d *Director) Busy() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.waiting) > 0
}

// Scene is an errand with its entry for the quest log.
type Scene struct {
	Errand *model.Errand // nil if there is nobody to act
	Event  model.Event
}

// Direct returns the scenes whose batches are complete, or all of them.
func (d *Director) Direct(villages []model.Village, now time.Time, all bool) []Scene {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []Scene
	d.waiting = slices.DeleteFunc(d.waiting, func(b *batch) bool {
		if !all && b.event.Type != activity.Test && now.Sub(b.last) < quiet && now.Sub(b.first) < longest {
			return false
		}
		if b.mixed {
			b.event.Item.Title = b.event.Item.Series
		}
		s := d.scene(b.event, villages, now)
		if s.Errand != nil {
			d.recent = append(d.recent, *s.Errand)
		}
		out = append(out, s)
		return true
	})
	return out
}

// usual says who an event is mostly about, for trying it out.
var usual = map[activity.Type]roles.Role{
	activity.RequestCreated: roles.Requester, activity.RequestApproved: roles.Requester,
	activity.RequestDeclined: roles.Requester, activity.RequestFailed: roles.Requester,
	activity.SearchStarted: roles.MediaManager, activity.DownloadGrabbed: roles.MediaManager,
	activity.DownloadCompleted: roles.Downloader, activity.DownloadFailed: roles.Downloader,
	activity.ImportCompleted: roles.MediaManager, activity.ImportFailed: roles.MediaManager,
	activity.MediaAvailable: roles.Player, activity.PlaybackStarted: roles.Player,
	activity.PlaybackStopped: roles.Player, activity.Test: roles.MediaManager,
}

// Try stages an event for one display only. Nothing is remembered.
func (d *Director) Try(t activity.Type, count int, villages []model.Village, now time.Time) *model.Errand {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, p := range (stage{villages, d.Title}).everyone() {
		if slices.Contains(p.roles, usual[t]) {
			return d.scene(activity.Event{Type: t, Source: p.app, Actor: p.host + "/" + p.name, Item: activity.Item{Count: count}}, villages, now).Errand
		}
	}
	return nil
}

// Recent returns the errands that displays may still need to act out.
func (d *Director) Recent(now time.Time) []model.Errand {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.recent = slices.DeleteFunc(d.recent, func(e model.Errand) bool { return now.Sub(time.UnixMilli(e.AtMs)) > fresh })
	out := make([]model.Errand, len(d.recent))
	for i, e := range d.recent {
		e.AgeMs = max(0, now.UnixMilli()-e.AtMs)
		out[i] = e
	}
	return out
}

func (d *Director) scene(e activity.Event, villages []model.Village, now time.Time) Scene {
	s := stage{villages: villages, title: d.Title}
	actor, ok := s.actor(e, d.apps[e.Source].Name)
	entry := model.Event{Name: e.Actor, Kind: model.EventErrand}
	if e.Type.Trouble() {
		entry.Kind = model.EventSetback
	}
	d.lastID = max(d.lastID+1, now.UnixMilli())
	act := &model.Errand{ID: d.lastID, AtMs: now.UnixMilli(), Count: e.Item.Count, Trouble: e.Type.Trouble()}
	plan := fallbacks[e.Type]
	phrases, called := plan.Phrases, map[string]string{"{actor}": capital(e.Source)}
	if ok {
		entry.HostID, entry.Name = actor.host, actor.name
		called["{actor}"] = actor.called
		act.Steps = []model.ErrandStep{{Do: "emote", Who: actor.id, Item: plan.Item}}
		if def, parts := d.choose(e, actor, s); def != nil {
			phrases, act.Steps = def.Phrases, def.play(parts)
			for r, p := range parts {
				called["{"+string(r)+"}"] = p.called
			}
		}
	} else {
		act = nil
		if !d.strangers[e.Source] {
			d.strangers[e.Source] = true
			log.Printf("errands: %s reports events, but there is no container %q; name it under \"apps\" in village.json", e.Source, e.Actor)
		}
	}
	line := phrases[d.lastID%int64(len(phrases))]
	tell := func(item string) string {
		called["{item}"] = item
		text := token.ReplaceAllStringFunc(line, func(t string) string { return called[t] })
		return capital(text)
	}
	entry.Text, entry.Detail = tell(describe(e.Item, true)), facts(e, true)
	entry.PlainText, entry.PlainDetail = tell(describe(e.Item, false)), facts(e, false)
	return Scene{act, entry}
}

// choose finds the first errand for which everybody needed is there.
func (d *Director) choose(e activity.Event, actor player, s stage) (*Def, map[roles.Role]player) {
	for _, set := range d.sets {
	next:
		for _, id := range slices.Sorted(maps.Keys(set)) {
			def := set[id]
			if def.On != e.Type {
				continue
			}
			// Two apps may report the same event, such as "available".
			if len(actor.roles) > 0 && !slices.Contains(actor.roles, def.Actor) {
				continue
			}
			parts := map[roles.Role]player{def.Actor: actor}
			for _, r := range slices.Concat(def.Needs, def.Optional) {
				p, ok := s.find(r, e.Hints[string(r)], []string{d.apps[e.Source].Cast[r], d.cast[r]}, actor, slices.Collect(maps.Values(parts))...)
				if ok && p.id != actor.id {
					parts[r] = p
				} else if slices.Contains(def.Needs, r) {
					continue next
				}
			}
			return &def, parts
		}
	}
	return nil, nil
}

// Met lists who acted together in these events, as pairs of "host ID/name".
func (d *Director) Met(events []activity.Event, villages []model.Village) (out [][2]string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, done := stage{villages: villages, title: d.Title}, map[string]bool{}
	for _, e := range events {
		key := fmt.Sprint(e.Type, e.Source, e.Actor, e.Hints)
		if done[key] {
			continue
		}
		done[key] = true
		actor, ok := s.actor(e, d.apps[e.Source].Name)
		if !ok {
			continue
		}
		_, parts := d.choose(e, actor, s)
		for _, p := range parts {
			pair := [2]string{actor.host + "/" + actor.name, p.host + "/" + p.name}
			if p.id != actor.id && !slices.Contains(p.roles, roles.Storage) && !slices.Contains(out, pair) {
				out = append(out, pair)
			}
		}
	}
	slices.SortFunc(out, func(a, b [2]string) int { return strings.Compare(a[0]+a[1], b[0]+b[1]) })
	return out
}

// play turns roles into villagers, and leaves out steps that nobody can do.
func (def Def) play(parts map[roles.Role]player) []model.ErrandStep {
	var out []model.ErrandStep
	for _, s := range def.Steps {
		who, ok := parts[s.Who]
		if !ok {
			continue
		}
		to := s.To
		if to != "" && to != home && to != away {
			if p, ok := parts[roles.Role(to)]; ok {
				to = p.id
			} else if to = s.Else; to == "" {
				continue
			}
		}
		out = append(out, model.ErrandStep{Do: s.Do, Who: who.id, To: to, Item: s.Item, Seconds: s.Seconds})
	}
	return out
}

func capital(s string) string {
	if s == "" {
		return s
	}
	_, n := utf8.DecodeRuneInString(s)
	return strings.ToUpper(s[:n]) + s[n:]
}

func describe(i activity.Item, titles bool) string {
	one, many := "a parcel", "parcels"
	if i.Kind != "" {
		one, many = "a reel", "reels"
	}
	stack := fmt.Sprintf("a stack of %d %s", i.Count, many)
	switch {
	case titles && i.Title != "" && i.Count > 1:
		return fmt.Sprintf("%s (%s)", stack, i.Title)
	case titles && i.Title != "":
		return `"` + i.Title + `"`
	case i.Count > 1:
		return stack
	}
	return one
}

var plainly = map[activity.Type]string{
	activity.RequestCreated: "New request", activity.RequestApproved: "Request approved",
	activity.RequestDeclined: "Request declined", activity.RequestFailed: "Request failed",
	activity.SearchStarted: "Search started", activity.DownloadGrabbed: "Download started",
	activity.DownloadCompleted: "Download finished", activity.DownloadFailed: "Download failed",
	activity.ImportCompleted: "Added to the library", activity.ImportFailed: "Import needs your help",
	activity.MediaAvailable: "Ready to watch", activity.PlaybackStarted: "Playback started",
	activity.PlaybackStopped: "Playback stopped", activity.Test: "Test message",
}

// facts says what happened without any story.
func facts(e activity.Event, titles bool) string {
	if e.Type == activity.Test {
		return plainly[e.Type] + " from " + e.Source
	}
	words := map[activity.Kind][2]string{activity.Movie: {"1 film", "films"}, activity.Episode: {"1 episode", "episodes"}, "": {"1 item", "items"}}[e.Item.Kind]
	if e.Item.Kind == activity.Episode && strings.HasPrefix(string(e.Type), "request.") {
		words = [2]string{"1 series", "series"} // nobody asks for a single episode
	}
	what := words[0]
	if e.Item.Count > 1 {
		what = fmt.Sprintf("%d %s", e.Item.Count, words[1])
	}
	if titles && e.Item.Title != "" {
		what = e.Item.Title + ", " + what
	}
	if e.Item.Bytes > 0 {
		what += ", " + size(e.Item.Bytes)
	}
	return plainly[e.Type] + ": " + what
}

func size(b uint64) string {
	f, units := float64(b), []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for f >= 1000 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if f < 10 && i > 0 {
		return fmt.Sprintf("%.1f %s", f, units[i])
	}
	return fmt.Sprintf("%.0f %s", f, units[i])
}

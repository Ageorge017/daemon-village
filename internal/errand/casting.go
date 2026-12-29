package errand

import (
	"slices"
	"strings"

	"daemon-village/internal/activity"
	"daemon-village/internal/model"
	"daemon-village/internal/roles"
)

// player is a villager or landmark that can take part.
type player struct {
	id, host, system, name string
	called                 string // in the story
	app                    string // the last part of its image's name
	roles                  []roles.Role
	near                   []string // IDs of those its settings name
}

// stage is the village at the moment of casting.
type stage struct {
	villages []model.Village
	title    func(string) string
}

func (s stage) everyone() (out []player) {
	for _, v := range s.villages {
		for _, x := range v.Villagers {
			if x.Missing {
				continue
			}
			out = append(out, player{
				id: x.ID, host: v.HostID, system: v.Name, name: x.Name, called: "the " + s.title(x.Character),
				app: roles.App(x.Sheet.Image), roles: x.Roles, near: x.Near,
			})
		}
		for _, l := range v.Landmarks {
			if l.Type != model.LandmarkStorage {
				continue
			}
			called := l.Name
			if !strings.HasPrefix(strings.ToLower(called), "the ") {
				called = "the " + called
			}
			out = append(out, player{id: l.ID, host: v.HostID, system: v.Name, name: l.Name, called: called, roles: []roles.Role{roles.Storage}})
		}
	}
	return out
}

// only returns the single player that fits, if there is exactly one.
func only(all []player, fits func(player) bool) (player, bool) {
	i := slices.IndexFunc(all, fits)
	if i < 0 || slices.ContainsFunc(all[i+1:], fits) {
		return player{}, false
	}
	return all[i], true
}

// named finds a player by "name" or "system/name".
func named(all []player, want string) (player, bool) {
	return only(all, func(p player) bool {
		return p.name == want || p.system+"/"+p.name == want || p.host+"/"+p.name == want
	})
}

// Find returns the ID of the villager that an app's events are about.
func Find(villages []model.Village, container, app string) (string, bool) {
	s := stage{villages: villages, title: func(c string) string { return c }}
	p, ok := s.actor(activity.Event{Actor: container}, app)
	return p.id, ok
}

// actor finds the container an event is about, by its name or else its app.
func (s stage) actor(e activity.Event, app string) (player, bool) {
	all := s.everyone()
	if p, ok := named(all, e.Actor); ok {
		return p, true
	}
	return only(all, func(p player) bool { return app != "" && p.app == app })
}

// find decides who plays a role: a hint in the event, then the settings, then
// the only one who belongs to those already chosen, then the only one there is.
// If two could play it, nobody is guessed.
func (s stage) find(r roles.Role, hints, settings []string, actor player, others ...player) (player, bool) {
	all := s.everyone()
	for _, h := range hints {
		if p, ok := named(all, h); ok {
			return p, true
		}
	}
	for _, h := range hints {
		plain := roles.Plain(h)
		if p, ok := only(all, func(p player) bool { return roles.Plain(p.name) == plain || roles.Plain(p.app) == plain }); ok {
			return p, true
		}
	}
	for _, want := range settings {
		if want == "" {
			continue
		}
		return named(all, want) // the person decided, so nobody else will do
	}
	for _, h := range hints {
		if roles.Known(h) && !slices.ContainsFunc(all, func(p player) bool { return roles.Plain(p.app) == roles.Plain(h) }) {
			return player{}, false // it is an app that does not live here
		}
	}
	can := func(p player) bool { return slices.Contains(p.roles, r) }
	belongs := func(p player) bool {
		return slices.ContainsFunc(append(others, actor), func(o player) bool { return slices.Contains(o.near, p.id) })
	}
	if p, ok := only(all, func(p player) bool { return can(p) && belongs(p) }); ok {
		return p, true
	}
	if p, ok := only(all, func(p player) bool { return can(p) && p.host == actor.host }); ok {
		return p, true
	}
	return only(all, can)
}

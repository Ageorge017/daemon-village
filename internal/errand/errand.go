// Package errand turns events into things that villagers act out. Errands are
// data: who takes part, by role, and what they do. No app is named here.
package errand

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"daemon-village/internal/activity"
	"daemon-village/internal/roles"
)

const (
	maxSteps   = 30
	maxSeconds = 20
	maxPhrase  = 200

	home = "home" // where someone lives
	away = "away" // out of the village and back
)

// Items are the things that can be carried or shown in a speech bubble.
var Items = []string{"order", "parcel", "reel", "wish", "nothing", "question", "hello"}

var doings = []string{"walk", "run", "give", "take", "drop", "wait", "emote", "hide", "show"}

// Def describes one errand.
type Def struct {
	On activity.Type `json:"on"`
	// Actor is the part played by whoever the event is about.
	Actor    roles.Role   `json:"actor"`
	Needs    []roles.Role `json:"needs"`
	Optional []roles.Role `json:"optional"`
	Steps    []Step       `json:"steps"`
	Phrases  []string     `json:"phrases"`
}

// Step is one thing that one of them does. They happen one after the other.
type Step struct {
	Do   string     `json:"do"`
	Who  roles.Role `json:"who"`
	To   string     `json:"to,omitempty"`   // a role, "home" or "away"
	Else string     `json:"else,omitempty"` // "home" or "away", if nobody plays To
	Item string     `json:"item,omitempty"`
	// Seconds is for wait and emote.
	Seconds float64 `json:"seconds,omitempty"`
}

type fallback struct {
	Item    string   `json:"item"`
	Phrases []string `json:"phrases"`
}

//go:embed errands.json
var builtInFile []byte

var builtIn, fallbacks = func() (map[string]Def, map[activity.Type]fallback) {
	var f struct {
		Errands   map[string]Def             `json:"errands"`
		Fallbacks map[activity.Type]fallback `json:"fallbacks"`
	}
	dec := json.NewDecoder(bytes.NewReader(builtInFile))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		panic("errands.json: " + err.Error())
	}
	return f.Errands, f.Fallbacks
}()

// Check lists everything that is wrong with a set of errands.
func Check(defs map[string]Def) error {
	var problems []error
	for _, id := range slices.Sorted(maps.Keys(defs)) {
		for _, p := range defs[id].problems() {
			problems = append(problems, fmt.Errorf("errands.%s: %s", id, p))
		}
	}
	return errors.Join(problems...)
}

var token = regexp.MustCompile(`\{[^}]*\}`)

func (d Def) problems() (out []string) {
	at := ""
	bad := func(format string, args ...any) { out = append(out, at+fmt.Sprintf(format, args...)) }
	if !d.On.Valid() {
		bad("on: there is no event %q", d.On)
	}
	cast := append(slices.Concat(d.Needs, d.Optional), d.Actor)
	for i, r := range cast {
		if !r.Valid() {
			bad("there is no role %q", r)
		} else if slices.Contains(cast[:i], r) {
			bad("the role %q is listed twice", r)
		}
	}
	if len(d.Steps) == 0 || len(d.Steps) > maxSteps {
		bad("steps: 1 to %d are needed", maxSteps)
	}
	for i, s := range d.Steps {
		at = fmt.Sprintf("steps[%d]: ", i)
		if !slices.Contains(doings, s.Do) {
			bad("do must be one of %s, not %q", strings.Join(doings, ", "), s.Do)
		}
		if !slices.Contains(cast, s.Who) {
			bad("%q does not take part", s.Who)
		}
		role := slices.Contains(cast, roles.Role(s.To))
		switch s.Do {
		case "walk", "run":
			if !role && s.To != home && s.To != away {
				bad("to must be home, away or a role that takes part")
			}
		case "give":
			if !role {
				bad("to must be a role that takes part")
			}
		default:
			if s.To != "" {
				bad("%s has no \"to\"", s.Do)
			}
		}
		if s.Else != "" && (s.Else != home && s.Else != away || s.Do != "walk" && s.Do != "run") {
			bad("else must be home or away, and is for walk and run")
		}
		needsItem := s.Do == "take" || s.Do == "emote"
		if needsItem != (s.Item != "") || needsItem && !slices.Contains(Items, s.Item) {
			bad("take and emote, and only they, need an item: %s", strings.Join(Items, ", "))
		}
		if s.Seconds < 0 || s.Seconds > maxSeconds {
			bad("seconds must be 0 to %d", maxSeconds)
		}
	}
	at = ""
	if len(d.Phrases) == 0 {
		bad("phrases: at least one is required")
	}
	for i, p := range d.Phrases {
		if strings.TrimSpace(p) == "" || len(p) > maxPhrase {
			bad("phrases[%d]: must have 1 to %d bytes", i, maxPhrase)
		}
		for _, t := range token.FindAllString(p, -1) {
			r := roles.Role(strings.Trim(t, "{}"))
			if t == "{item}" || r == d.Actor || slices.Contains(d.Needs, r) {
				continue
			}
			bad("phrases[%d]: %s must be {item}, the actor or a needed role", i, t)
		}
	}
	return out
}

// Package pack loads and validates asset packs. A pack is data and PNG images
// only; it never contains code.
package pack

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"daemon-village/internal/errand"
	"daemon-village/internal/model"
)

const (
	formatVersion = 2
	minPlot       = 48
	maxPlot       = 256
	maxSide       = 4096
	maxPhrase     = 160
	maxFrame      = 128
)

// Walk is an optional animation beside the states, used while moving.
const Walk model.State = "walk"

type Pack struct {
	Format            int                  `json:"format"`
	Name              string               `json:"name"`
	License           string               `json:"license"`
	Authors           []string             `json:"authors"`
	Characters        map[string]Character `json:"characters"`
	GenericCharacters []string             `json:"genericCharacters"`
	Plot              [2]int               `json:"plot"` // the size of every home's land
	Homes             map[string]Home      `json:"homes"`
	Landmarks         map[string]Landmark  `json:"landmarks,omitempty"`
	Land              Land                 `json:"land"`
	// Errands replace built-in ones for the same event.
	Errands map[string]errand.Def `json:"errands,omitempty"`

	files map[string][]byte
}

type Character struct {
	Title       string                    `json:"title"`
	Sheet       string                    `json:"sheet"`
	Frame       [2]int                    `json:"frame"`
	Anchor      [2]int                    `json:"anchor"`
	DefaultHome string                    `json:"defaultHome"`
	Animations  map[model.State]Animation `json:"animations"`
	// Phrases tell quest log events in this character's own words. {title}
	// becomes "the Watch Owl".
	Phrases map[model.EventKind][]string `json:"phrases,omitempty"`
}

type Animation struct {
	Frames []int `json:"frames"`
	FPS    int   `json:"fps"`
	Loop   *bool `json:"loop,omitempty"` // defaults to true
}

// Moving is a sheet of frames played in a loop.
type Moving struct {
	Sheet  string `json:"sheet"`
	Frame  [2]int `json:"frame"`
	Frames []int  `json:"frames"`
	FPS    int    `json:"fps"`
}

// Land is what lies around the homes. Only Ground is required.
type Land struct {
	Ground string   `json:"ground"`           // repeats in every direction
	Street string   `json:"street,omitempty"` // repeats sideways, below each row of homes
	Lane   string   `json:"lane,omitempty"`   // repeats downwards, joining the streets
	River  *Moving  `json:"river,omitempty"`  // repeats downwards, between two systems
	Bridge string   `json:"bridge,omitempty"` // laid over the river
	Trees  []Moving `json:"trees,omitempty"`
}

// Home is one plot of land. Every position is measured from its top left
// corner, and those for villagers are where their feet go.
type Home struct {
	Picture string `json:"picture"` // as large as the plot
	// Lights is laid over the plot at night. The more opaque a pixel, the more
	// brightly it is lit.
	Lights  string    `json:"lights,omitempty"`
	Work    [2]int    `json:"work"`
	Sleep   [2]int    `json:"sleep"`
	Wander  [4]int    `json:"wander"` // x, y, width, height
	Scenery []Scenery `json:"scenery,omitempty"`
	// Trees are spots where a tree may stand, at the foot of the trunk.
	Trees [][2]int `json:"trees,omitempty"`
}

// Scenery is a moving part of a home. It moves while the villager is busy, and
// otherwise shows its first frame, unless Always is set.
type Scenery struct {
	Moving
	At     [2]int `json:"at"` // top left corner
	Always bool   `json:"always,omitempty"`
}

// Landmark is a building for a machine or its storage. Its frames are as large
// as a plot. The program adds lamps, signs and boards itself.
type Landmark struct {
	Sheet  string               `json:"sheet"`
	States map[string]Animation `json:"states"` // normal is required
	Lights string               `json:"lights,omitempty"`
	// Fill shows how full a storage is: one frame per step, from empty to full.
	Fill *Fill `json:"fill,omitempty"`
}

type Fill struct {
	Sheet string `json:"sheet"`
	Frame [2]int `json:"frame"`
	At    [2]int `json:"at"`
}

func (p *Pack) HasHome(name string) bool {
	_, ok := p.Homes[name]
	return ok
}

// File returns pack.json or an image the manifest names. Anything else in the
// folder stays private.
func (p *Pack) File(name string) ([]byte, bool) {
	b, ok := p.files[name]
	return b, ok
}

// Load reads a pack. If anything is wrong, the error lists every problem, one
// per line, each naming its field.
func Load(fsys fs.FS) (*Pack, error) {
	raw, err := fs.ReadFile(fsys, "pack.json")
	if err != nil {
		return nil, fmt.Errorf("pack: %w", err)
	}
	p := &Pack{files: map[string][]byte{"pack.json": raw}}
	var made struct {
		Format int `json:"format"`
	}
	if json.Unmarshal(raw, &made) == nil && made.Format == 1 {
		return nil, errors.New("pack.json: format: 1 is from before homes had plots of their own; docs/asset-packs.md describes format 2")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(p); err != nil {
		return nil, fmt.Errorf("pack.json: %w", err)
	}
	c := &checker{p: p, fsys: fsys}
	c.pack()
	return p, errors.Join(c.problems...)
}

// checker collects problems, so an author can fix them all in one go.
type checker struct {
	p        *Pack
	fsys     fs.FS
	problems []error
}

func (c *checker) bad(field, format string, args ...any) {
	c.problems = append(c.problems, fmt.Errorf("pack.json: %s: %s", field, fmt.Sprintf(format, args...)))
}

func sorted[K cmp.Ordered, V any](m map[K]V) []K { return slices.Sorted(maps.Keys(m)) }

func (c *checker) pack() {
	p := c.p
	if p.Format != formatVersion {
		c.bad("format", "want %d, got %d", formatVersion, p.Format)
	}
	if p.Name == "" {
		c.bad("name", "required")
	}
	if p.License == "" {
		c.bad("license", "required")
	}
	if p.Plot[0] < minPlot || p.Plot[1] < minPlot || p.Plot[0] > maxPlot || p.Plot[1] > maxPlot {
		c.bad("plot", "sides must be %d to %d", minPlot, maxPlot)
	}
	c.land(p.Land)
	if len(p.Homes) == 0 {
		c.bad("homes", "at least one is required")
	}
	for _, id := range sorted(p.Homes) {
		c.home("homes."+id, p.Homes[id])
	}
	for _, id := range sorted(p.Landmarks) {
		c.landmark("landmarks."+id, p.Landmarks[id])
	}
	if len(p.Characters) == 0 {
		c.bad("characters", "at least one is required")
	}
	for _, id := range sorted(p.Characters) {
		c.character("characters."+id, p.Characters[id])
	}
	if len(p.GenericCharacters) == 0 {
		c.bad("genericCharacters", "at least one is required")
	}
	if err := errand.Check(p.Errands); err != nil {
		c.problems = append(c.problems, fmt.Errorf("pack.json: %w", err))
	}
	for _, id := range p.GenericCharacters {
		if _, ok := p.Characters[id]; !ok {
			c.bad("genericCharacters", "no character named %q", id)
		}
	}
}

func (c *checker) land(l Land) {
	c.image("land.ground", l.Ground)
	extra := map[string]string{"street": l.Street, "lane": l.Lane, "bridge": l.Bridge}
	for _, name := range sorted(extra) {
		if extra[name] != "" {
			c.image("land."+name, extra[name])
		}
	}
	if l.River != nil {
		c.moving("land.river", *l.River)
	}
	for i, t := range l.Trees {
		c.moving(fmt.Sprintf("land.trees[%d]", i), t)
	}
}

func (c *checker) home(at string, h Home) {
	w, d := c.p.Plot[0], c.p.Plot[1]
	covers := func(field, file string) {
		if iw, ih, ok := c.image(field, file); ok && (iw != w || ih != d) {
			c.bad(field, "image is %dx%d, but a plot is %dx%d", iw, ih, w, d)
		}
	}
	covers(at+".picture", h.Picture)
	if h.Lights != "" {
		covers(at+".lights", h.Lights)
	}
	inside := func(x, y int) bool { return x >= 0 && y >= 0 && x < w && y < d }
	spot := func(field string, s [2]int) {
		if !inside(s[0], s[1]) {
			c.bad(at+field, "outside the plot")
		}
	}
	spot(".work", h.Work)
	spot(".sleep", h.Sleep)
	r := h.Wander
	if r[2] < 1 || r[3] < 1 || r[2] > w || r[3] > d || !inside(r[0], r[1]) || !inside(r[0]+r[2]-1, r[1]+r[3]-1) {
		c.bad(at+".wander", "outside the plot")
	}
	for i, x := range h.Scenery {
		name := fmt.Sprintf(".scenery[%d]", i)
		c.moving(at+name, x.Moving)
		spot(name+".at", x.At)
	}
	for i, t := range h.Trees {
		spot(fmt.Sprintf(".trees[%d]", i), t)
	}
}

func (c *checker) landmark(at string, l Landmark) {
	n := c.sheet(at, l.Sheet, c.p.Plot)
	if _, ok := l.States["normal"]; !ok {
		c.bad(at+".states.normal", "is required")
	}
	for _, name := range sorted(l.States) {
		field := at + ".states." + name
		switch name {
		case "normal", "warning", "critical", "unknown":
			c.frames(field, l.States[name].Frames, l.States[name].FPS, n)
		default:
			c.bad(field, "is not normal, warning, critical or unknown")
		}
	}
	if l.Lights != "" {
		if w, h, ok := c.image(at+".lights", l.Lights); ok && (w != c.p.Plot[0] || h != c.p.Plot[1]) {
			c.bad(at+".lights", "must be as large as a plot")
		}
	}
	if f := l.Fill; f != nil {
		c.sheet(at+".fill", f.Sheet, f.Frame)
		if f.At[0] < 0 || f.At[1] < 0 || f.At[0] >= c.p.Plot[0] || f.At[1] >= c.p.Plot[1] {
			c.bad(at+".fill.at", "outside the plot")
		}
	}
}

func (c *checker) moving(at string, m Moving) {
	c.frames(at, m.Frames, m.FPS, c.sheet(at, m.Sheet, m.Frame))
}

func (c *checker) character(at string, x Character) {
	if x.Title == "" {
		c.bad(at+".title", "required")
	}
	if x.Anchor[0] < 0 || x.Anchor[1] < 0 || x.Anchor[0] >= x.Frame[0] || x.Anchor[1] >= x.Frame[1] {
		c.bad(at+".anchor", "outside the frame")
	}
	if !c.p.HasHome(x.DefaultHome) {
		c.bad(at+".defaultHome", "no home named %q", x.DefaultHome)
	}
	for _, kind := range sorted(x.Phrases) {
		name := at + ".phrases." + string(kind)
		if !kind.Valid() {
			c.bad(name, "not a known event")
		}
		if len(x.Phrases[kind]) == 0 {
			c.bad(name, "at least one is required")
		}
		for _, l := range x.Phrases[kind] {
			if strings.TrimSpace(l) == "" || len(l) > maxPhrase {
				c.bad(name, "each must be 1 to %d bytes", maxPhrase)
			}
		}
	}
	count := c.sheet(at, x.Sheet, x.Frame)
	if _, ok := x.Animations[model.StateIdle]; !ok {
		c.bad(at+".animations.idle", "required")
	}
	for _, state := range sorted(x.Animations) {
		name := at + ".animations." + string(state)
		if !state.Valid() && state != Walk {
			c.bad(name, "not a known state")
		}
		c.frames(name, x.Animations[state].Frames, x.Animations[state].FPS, count)
	}
}

// sheet checks an image cut into equal frames and returns how many it has, or
// -1 if that is unknown.
func (c *checker) sheet(at, file string, frame [2]int) int {
	w, h, ok := c.image(at+".sheet", file)
	if frame[0] < 1 || frame[1] < 1 || frame[0] > maxFrame || frame[1] > maxFrame {
		c.bad(at+".frame", "sides must be 1 to %d", maxFrame)
		return -1
	}
	if !ok {
		return -1
	}
	if w%frame[0] != 0 || h%frame[1] != 0 {
		c.bad(at+".sheet", "%dx%d does not divide into %dx%d frames", w, h, frame[0], frame[1])
		return -1
	}
	return (w / frame[0]) * (h / frame[1])
}

func (c *checker) frames(at string, frames []int, fps, count int) {
	if fps < 1 || fps > 12 {
		c.bad(at+".fps", "must be 1 to 12")
	}
	if len(frames) == 0 {
		c.bad(at+".frames", "at least one is required")
	}
	for _, f := range frames {
		if f < 0 || (count >= 0 && f >= count) {
			c.bad(at+".frames", "%d is outside the sheet's %d frames", f, count)
		}
	}
}

func (c *checker) image(at, name string) (w, h int, ok bool) {
	w, h, err := c.p.addImage(c.fsys, name)
	if err != nil {
		c.bad(at, "%v", err)
	}
	return w, h, err == nil
}

func (p *Pack) addImage(fsys fs.FS, name string) (w, h int, err error) {
	if !fs.ValidPath(name) || strings.Contains(name, `\`) || path.Ext(name) != ".png" {
		return 0, 0, fmt.Errorf("%q must be a .png path inside the pack", name)
	}
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return 0, 0, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return 0, 0, fmt.Errorf("%s: %w", name, err)
	}
	if cfg.Width > maxSide || cfg.Height > maxSide {
		return 0, 0, fmt.Errorf("%s: larger than %d pixels", name, maxSide)
	}
	p.files[name] = b
	return cfg.Width, cfg.Height, nil
}

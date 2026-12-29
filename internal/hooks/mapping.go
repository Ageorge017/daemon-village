// Package hooks receives webhooks from apps and turns them into events. What a
// message means is written in mapping files, so a new app needs no code.
package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"daemon-village/internal/activity"
)

const mappingFormat = 1

// Mapping turns the messages of one app into events. The first rule that fits
// a message decides.
type Mapping struct {
	Format int    `json:"format"`
	Rules  []Rule `json:"rules"`
}

type Rule struct {
	// When lists fields and the values they must have. All must fit.
	When  map[string]Words `json:"when"`
	Event activity.Type    `json:"event"`
	Item  ItemPaths        `json:"item"`
	Hints map[string]Words `json:"hints"`
	IDs   IDPaths          `json:"ids"`
}

type ItemPaths struct {
	Title   Words `json:"title"`
	Series  Words `json:"series"` // what several episodes have in common
	Kind    Words `json:"kind"`
	Bytes   Words `json:"bytes"`
	Count   Words `json:"count"`
	Release Words `json:"release"` // compared with other apps, never shown
}

type IDPaths struct {
	Download Words `json:"download"`
	Request  Words `json:"request"`
	TMDB     Words `json:"tmdb"`
	TVDB     Words `json:"tvdb"`
	IMDB     Words `json:"imdb"`
	Media    Words `json:"media"`
}

// Words is one text or a list of them.
type Words []string

func (w *Words) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*w = Words{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return errors.New("must be a text or a list of texts")
	}
	*w = many
	return nil
}

func ParseMapping(b []byte) (*Mapping, error) {
	m := &Mapping{}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(m); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected content after the closing brace")
	}
	if m.Format != mappingFormat {
		return nil, fmt.Errorf("format must be %d", mappingFormat)
	}
	if len(m.Rules) == 0 {
		return nil, errors.New("there are no rules")
	}
	for i, r := range m.Rules {
		if !r.Event.Valid() {
			return nil, fmt.Errorf("rule %d: there is no event %q", i+1, r.Event)
		}
		if len(r.When) == 0 {
			return nil, fmt.Errorf("rule %d: \"when\" is empty", i+1)
		}
	}
	return m, nil
}

// LoadMapping looks in the person's own folder first, which may be nil.
func LoadMapping(name string, own, builtIn fs.FS) (*Mapping, error) {
	for _, dir := range []fs.FS{own, builtIn} {
		if dir == nil {
			continue
		}
		b, err := fs.ReadFile(dir, name+".json")
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		m, err := ParseMapping(b)
		if err != nil {
			return nil, fmt.Errorf("mapping %s.json: %w", name, err)
		}
		return m, nil
	}
	return nil, fmt.Errorf("there is no mapping %q", name)
}

// Read finds the first rule for a message. ok is false if none fits.
func (m *Mapping) Read(body []byte) (e activity.Event, ok bool, err error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var msg any
	if dec.Decode(&msg) != nil {
		return e, false, errors.New("not JSON")
	}
	if _, isObject := msg.(map[string]any); !isObject {
		return e, false, errors.New("not a JSON object")
	}
	for _, r := range m.Rules {
		if r.fits(msg) {
			return r.event(msg), true, nil
		}
	}
	return e, false, nil
}

func (r Rule) fits(msg any) bool {
	for path, want := range r.When {
		if !slices.Contains(want, look(msg, path)) {
			return false
		}
	}
	return true
}

func (r Rule) event(msg any) activity.Event {
	first := func(paths Words) string {
		for _, p := range paths {
			if s := activity.Clean(look(msg, p)); s != "" {
				return s
			}
		}
		return ""
	}
	number := func(paths Words) uint64 {
		n, err := strconv.ParseUint(first(paths), 10, 63)
		if err != nil {
			return 0
		}
		return n
	}
	id := func(paths Words) string {
		if s := first(paths); s != "0" { // how some apps say that there is none
			return s
		}
		return ""
	}
	e := activity.Event{
		Type: r.Event,
		Item: activity.Item{
			Title: first(r.Item.Title), Series: first(r.Item.Series), Bytes: number(r.Item.Bytes),
			Count: int(min(number(r.Item.Count), 10_000)),
		},
		IDs: activity.IDs{
			Download: id(r.IDs.Download), Request: id(r.IDs.Request), TMDB: id(r.IDs.TMDB),
			TVDB: id(r.IDs.TVDB), IMDB: id(r.IDs.IMDB), Media: id(r.IDs.Media),
		},
	}
	if e.Item.Count > 1 && e.Item.Series != "" {
		e.Item.Title = e.Item.Series // not just the first episode
	}
	for _, p := range r.Item.Release {
		if e.Item.Key = activity.KeyOf(look(msg, p)); e.Item.Key != "" {
			break
		}
	}
	switch k := activity.Kind(strings.ToLower(first(r.Item.Kind))); k {
	case activity.Movie, activity.Episode:
		e.Item.Kind = k
	case "tv", "series", "season":
		e.Item.Kind = activity.Episode
	}
	for role, paths := range r.Hints {
		// All of them, since people may rename one of the two.
		var words []string
		for _, p := range paths {
			if s := activity.Clean(look(msg, p)); s != "" && !slices.Contains(words, s) {
				words = append(words, s)
			}
		}
		if len(words) > 0 {
			if e.Hints == nil {
				e.Hints = map[string][]string{}
			}
			e.Hints[role] = words
		}
	}
	return e
}

var blank = regexp.MustCompile(`\{[^{}:]+(:[1-9])?\}`)

// look finds a value by its path, such as "movie.title", "episodes.0.title" or
// "episodes.#" for how many there are. "=movie" is the word itself. Paths in
// braces are filled in, "{season:2}" with two digits, or all of it is empty.
func look(msg any, path string) string {
	if word, fixed := strings.CutPrefix(path, "="); fixed {
		return word
	}
	if strings.Contains(path, "{") {
		whole := true
		text := blank.ReplaceAllStringFunc(path, func(b string) string {
			inner, width, _ := strings.Cut(strings.Trim(b, "{}"), ":")
			value := look(msg, inner)
			whole = whole && value != ""
			n, _ := strconv.Atoi(width)
			return strings.Repeat("0", max(0, n-len(value))) + value
		})
		if !whole {
			return ""
		}
		return text
	}
	at := msg
	for _, step := range strings.Split(path, ".") {
		switch v := at.(type) {
		case map[string]any:
			at = v[step]
		case []any:
			if step == "#" {
				return strconv.Itoa(len(v))
			}
			i, err := strconv.Atoi(step)
			if err != nil || i < 0 || i >= len(v) {
				return ""
			}
			at = v[i]
		default:
			return ""
		}
	}
	switch v := at.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

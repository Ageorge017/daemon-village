package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A rule turns one value into something that may be published, or refuses it.
type rule interface{}

type (
	// object keeps the listed fields and drops all others.
	object map[string]rule
	// each applies one rule to every value of a map, and replaces its keys.
	each struct {
		kind string
		rule rule
	}
	number struct{}
	truth  struct{}
	alias  string         // replaced by the kind and a number
	word   []string       // one of these, exactly
	like   *regexp.Regexp // text of a harmless form
	moment string         // a time in this format, moved to a fixed date
	millis struct{}       // the same, as a number
)

const beszelTime = "2006-01-02 15:04:05.000Z07:00"

var (
	version = like(regexp.MustCompile(`^\d{1,3}\.\d{1,3}\.\d{1,3}(-(alpha|beta|rc)\.?\d{0,2})?$`))
	// Beszel leaves out Docker's "About", so "Up an hour" is normal.
	uptime = like(regexp.MustCompile(`^(Up|Exited|Created|Restarting|Paused|Dead)( \(\d{1,3}\))?` +
		`( (Less than a|About an?|an?|\d{1,3}) (second|minute|hour|day|week|month|year)s?)?( ago)?( \((healthy|unhealthy|health: starting|Paused)\))?$`))

	infoRule   = object{"v": version}
	systemRule = object{
		"id": alias("system"), "name": alias("host"), "status": word{"up", "down", "paused", "pending"}, "updated": moment(beszelTime),
		"info": object{"u": number{}, "cpu": number{}, "mp": number{}, "dp": number{}},
	}
	memoryRule    = object{"system": alias("system"), "memory": number{}}
	containerRule = object{
		"id": alias("container"), "system": alias("system"), "name": alias("app"), "image": alias("image"), "status": uptime,
		"health": number{}, "cpu": number{}, "memory": number{}, "net": number{}, "updatable": truth{}, "updated": millis{},
	}
	detailRule = object{
		"State": object{
			"Status":   word{"running", "exited", "restarting", "paused", "created", "dead", "removing"},
			"ExitCode": number{}, "StartedAt": moment(time.RFC3339Nano),
			"Health": object{"Status": word{"none", "starting", "healthy", "unhealthy"}},
		},
		"RestartCount": number{},
		"HostConfig":   object{"Memory": number{}},
	}
	statsRule = object{"created": moment(beszelTime), "stats": object{
		"cpu": number{}, "m": number{}, "mu": number{}, "mp": number{}, "d": number{}, "du": number{}, "dp": number{},
		"efs": each{"disk", object{"d": number{}, "du": number{}}},
	}}
)

type scrubber struct {
	aliases map[string]map[string]string // by kind, then original
	private []string
	shift   time.Duration
}

func newScrubber() *scrubber { return &scrubber{aliases: map[string]map[string]string{}} }

// secret is a text that must not appear in the result.
func (s *scrubber) secret(v string) {
	if v != "" && !slices.Contains(s.private, v) {
		s.private = append(s.private, v)
	}
}

func (s *scrubber) alias(kind, v string) string {
	known := s.aliases[kind]
	if known == nil {
		known = map[string]string{}
		s.aliases[kind] = known
	}
	if known[v] == "" {
		s.secret(v)
		n := len(known) + 1
		switch kind {
		case "system":
			known[v] = fmt.Sprintf("system%09d", n) // as long as a real one
		case "container":
			known[v] = fmt.Sprintf("%012x", n)
		case "image":
			known[v] = fmt.Sprintf("example/image-%d:latest", n)
		default:
			known[v] = fmt.Sprintf("%s-%d", kind, n)
		}
	}
	return known[v]
}

// newest moves all times so that the last refresh was at a fixed moment.
func (s *scrubber) newest(systems []map[string]any) error {
	var last time.Time
	for _, row := range systems {
		text, _ := row["updated"].(string)
		t, err := time.Parse(beszelTime, text)
		if err != nil {
			return errors.New("systems.updated: not a time")
		}
		if t.After(last) {
			last = t
		}
	}
	s.shift = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC).Sub(last)
	return nil
}

func (s *scrubber) apply(at string, v any, r rule) (any, error) {
	refuse := func(why string) (any, error) { return nil, fmt.Errorf("%s: %s", at, why) }
	if v == nil {
		return nil, nil
	}
	text, isText := v.(string)
	n, isNumber := v.(json.Number)
	m, isMap := v.(map[string]any)
	switch r := r.(type) {
	case object:
		if !isMap {
			return refuse("not an object")
		}
		out := map[string]any{}
		for k, sub := range r {
			if _, ok := m[k]; !ok {
				continue
			}
			c, err := s.apply(at+"."+k, m[k], sub)
			if err != nil {
				return nil, err
			}
			out[k] = c
		}
		return out, nil
	case each:
		if !isMap {
			return refuse("not an object")
		}
		out := map[string]any{}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			name := s.alias(r.kind, k)
			c, err := s.apply(at+"."+name, m[k], r.rule)
			if err != nil {
				return nil, err
			}
			out[name] = c
		}
		return out, nil
	case number:
		if !isNumber {
			return refuse("not a number")
		}
		return n, nil
	case truth:
		if _, ok := v.(bool); !ok {
			return refuse("not true or false")
		}
		return v, nil
	case millis:
		ms, err := n.Int64()
		if !isNumber || err != nil {
			return refuse("not a time")
		}
		return ms + s.shift.Milliseconds(), nil
	}
	if !isText {
		return refuse("not text")
	}
	switch r := r.(type) {
	case alias:
		return s.alias(string(r), text), nil
	case word:
		if text == "" || slices.Contains(r, text) {
			return text, nil
		}
		return refuse("an unexpected word")
	case like:
		if (*regexp.Regexp)(r).MatchString(text) {
			return text, nil
		}
		return refuse("text of an unexpected form")
	case moment:
		t, err := time.Parse(string(r), text)
		if err != nil {
			return refuse("not a time")
		}
		if t.Year() < 2000 { // Docker's "never"
			return text, nil
		}
		return t.Add(s.shift).UTC().Format(string(r)), nil
	}
	return refuse("no rule")
}

// check looks through the finished result once more for anything original.
func (s *scrubber) check(rec *recording, b []byte) error {
	d, err := decode(strings.NewReader(string(b)), "result")
	if err != nil {
		return err
	}
	var values []string
	collect(d, &values)
	all := strings.ToLower(string(b))
	for _, p := range s.private {
		// A short name such as "npm" may be part of a harmless word.
		if slices.Contains(values, p) || len(p) > 4 && strings.Contains(all, strings.ToLower(p)) {
			return errors.New("something private is left in the result")
		}
	}
	return nil
}

func collect(v any, to *[]string) {
	switch v := v.(type) {
	case string:
		*to = append(*to, v)
	case map[string]any:
		for k, x := range v {
			*to = append(*to, k)
			collect(x, to)
		}
	case []any:
		for _, x := range v {
			collect(x, to)
		}
	}
}

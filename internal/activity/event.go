// Package activity holds what happened inside the apps, in words that every
// app shares. Nothing here knows the name of an app.
package activity

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Type string

const (
	RequestCreated    Type = "request.created"
	RequestApproved   Type = "request.approved"
	RequestDeclined   Type = "request.declined"
	RequestFailed     Type = "request.failed"
	SearchStarted     Type = "search.started"
	DownloadGrabbed   Type = "download.grabbed"
	DownloadCompleted Type = "download.completed"
	DownloadFailed    Type = "download.failed"
	ImportCompleted   Type = "import.completed"
	ImportFailed      Type = "import.failed"
	MediaAvailable    Type = "media.available"
	PlaybackStarted   Type = "playback.started"
	PlaybackStopped   Type = "playback.stopped"
	// Test is what an app sends when someone presses its test button.
	Test Type = "test"
)

// Types lists the whole vocabulary.
var Types = []Type{
	RequestCreated, RequestApproved, RequestDeclined, RequestFailed, SearchStarted,
	DownloadGrabbed, DownloadCompleted, DownloadFailed, ImportCompleted, ImportFailed,
	MediaAvailable, PlaybackStarted, PlaybackStopped, Test,
}

func (t Type) Valid() bool { return slices.Contains(Types, t) }

// Trouble is true for events that someone should look at.
func (t Type) Trouble() bool {
	return t == DownloadFailed || t == ImportFailed || t == RequestFailed
}

type Kind string

const (
	Movie   Kind = "movie"
	Episode Kind = "episode"
)

// Event is one thing that happened in an app. It never holds the names of
// people, their addresses, or paths of files.
type Event struct {
	ID     int64  `json:"id"` // grows with every event
	Type   Type   `json:"type"`
	Source string `json:"source"`
	// Actor is the container that did it, by name or as "system/name".
	Actor string `json:"actor"`
	AtMs  int64  `json:"atMs"`
	Item  Item   `json:"item"`
	// Hints say who else took part, by role, in the app's own words.
	Hints map[string][]string `json:"hints,omitempty"`
	// IDs lead to the same item in other apps.
	IDs IDs `json:"ids"`
}

type Item struct {
	Title string `json:"title,omitempty"`
	// Series is what the episodes of one series have in common.
	Series string `json:"series,omitempty"`
	Kind   Kind   `json:"kind,omitempty"`
	Bytes  uint64 `json:"bytes,omitempty"`
	Count  int    `json:"count,omitempty"` // 0 means unknown, so one
	// Key recognises the same release where an app gives no ID. See KeyOf.
	Key string `json:"key,omitempty"`
}

type IDs struct {
	Download string `json:"download,omitempty"`
	Request  string `json:"request,omitempty"`
	TMDB     string `json:"tmdb,omitempty"`
	TVDB     string `json:"tvdb,omitempty"`
	IMDB     string `json:"imdb,omitempty"`
	Media    string `json:"media,omitempty"`
}

// KeyOf turns the name of a release into something that can be compared but not
// read. Apps change its punctuation and case, so neither counts.
func KeyOf(release string) string {
	plain := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, release)
	if plain == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:12])
}

const longest = 120

// Clean makes text from an app safe to show: one short line, without
// characters that are invisible or turn the writing around.
func Clean(s string) string {
	if len(s) > longest*16 {
		s = s[:longest*16]
	}
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case r == utf8.RuneError, unicode.Is(unicode.C, r):
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if runes := []rune(s); len(runes) > longest {
		s = strings.TrimSpace(string(runes[:longest-1])) + "…"
	}
	return s
}

func (e Event) At() time.Time { return time.UnixMilli(e.AtMs) }

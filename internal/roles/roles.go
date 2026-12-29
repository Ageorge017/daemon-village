// Package roles says what part a container plays in the village. Errands are
// written for roles, so they work with any app that can play the part.
package roles

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
)

type Role string

const (
	Requester    Role = "requester"     // people ask it for something
	MediaManager Role = "media-manager" // looks for things and files them
	Indexer      Role = "indexer"       // knows where things are
	Downloader   Role = "downloader"
	Tunnel       Role = "tunnel" // the way to the outside
	Storage      Role = "storage"
	Player       Role = "player"
)

var All = []Role{Requester, MediaManager, Indexer, Downloader, Tunnel, Storage, Player}

func (r Role) Valid() bool { return slices.Contains(All, r) }

//go:embed catalog.json
var catalogFile []byte

// catalog holds the roles of well-known apps, by the last part of the image's name.
var catalog = func() (c map[string][]Role) {
	if err := json.Unmarshal(catalogFile, &c); err != nil {
		panic("roles: catalog.json: " + err.Error())
	}
	return c
}()

// App is the last part of an image's name: "radarr" for
// "lscr.io/linuxserver/radarr:latest".
func App(image string) string {
	image, _, _ = strings.Cut(image, "@")
	image = image[strings.LastIndex(image, "/")+1:]
	image, _, _ = strings.Cut(image, ":")
	return strings.ToLower(image)
}

// Of returns what the catalog knows about an image.
func Of(image string) []Role { return catalog[App(image)] }

// Known is true for apps in the catalog.
func Known(app string) bool {
	for name := range catalog {
		if Plain(name) == Plain(app) {
			return true
		}
	}
	return false
}

// Parse reads a list such as "downloader, tunnel" and drops what is not a role.
func Parse(list string) (out []Role) {
	for _, s := range strings.Split(list, ",") {
		if r := Role(strings.ToLower(strings.TrimSpace(s))); r.Valid() && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// Plain makes names comparable: "My SAB-nzbd" and "mysabnzbd" are the same.
func Plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

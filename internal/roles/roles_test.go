package roles

import (
	"slices"
	"testing"
)

func TestCatalog(t *testing.T) {
	for app, rs := range catalog {
		if App(app) != app || len(rs) == 0 {
			t.Errorf("%q is not the last part of an image's name, or has no roles", app)
		}
		for _, r := range rs {
			if !r.Valid() {
				t.Errorf("%s: no role %q", app, r)
			}
		}
	}
	for image, want := range map[string]Role{
		"lscr.io/linuxserver/radarr:latest": MediaManager, "qmcgaw/gluetun:v3": Tunnel, "Jellyfin/Jellyfin@sha256:0123": Player,
		"localhost:5000/sabnzbd": Downloader,
	} {
		if !slices.Contains(Of(image), want) {
			t.Errorf("%s is not a %s", image, want)
		}
	}
	if Of("example/unknown") != nil || !Known("SABnzbd") || Known("something") {
		t.Error("the catalog knows too much or too little")
	}
	if got := Parse(" Downloader,tunnel, nonsense,downloader"); !slices.Equal(got, []Role{Downloader, Tunnel}) {
		t.Errorf("%v", got)
	}
}

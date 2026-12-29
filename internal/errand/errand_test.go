package errand

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"daemon-village/internal/activity"
	"daemon-village/internal/model"
	"daemon-village/internal/roles"
)

var noon = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

func villager(host, name, image string) model.Villager {
	return model.Villager{ID: host + "/" + name, Name: name, Character: name, Sheet: model.Sheet{Image: image}, Roles: roles.Of(image)}
}

func home1() []model.Village {
	return []model.Village{{
		HostID: "h1", Name: "my-server",
		Villagers: []model.Villager{
			villager("h1", "radarr", "linuxserver/radarr"), villager("h1", "sonarr", "linuxserver/sonarr"),
			villager("h1", "sabnzbd", "linuxserver/sabnzbd"), villager("h1", "gluetun", "qmcgaw/gluetun"),
		},
		Landmarks: []model.Landmark{{ID: "h1/landmark/hall", Type: model.LandmarkHost, Name: "Town hall"}, {ID: "h1/landmark/NAS", Type: model.LandmarkStorage, Name: "NAS"}},
	}}
}

func event(t activity.Type) activity.Event {
	return activity.Event{Type: t, Source: "radarr", Actor: "radarr", Item: activity.Item{Title: "Big Buck Bunny", Kind: activity.Movie, Bytes: 4 << 30}}
}

func director(cast map[roles.Role]string, sets ...map[string]Def) *Director {
	d := NewDirector(cast, map[string]App{"radarr": {Name: "radarr"}}, sets...)
	d.Title = func(c string) string { return strings.ToUpper(c) }
	return d
}

func act(t *testing.T, d *Director, v []model.Village, es ...activity.Event) Scene {
	t.Helper()
	for _, e := range es {
		d.Add(e, noon)
	}
	got := d.Direct(v, noon.Add(quiet), false)
	if len(got) != 1 {
		t.Fatalf("%d scenes", len(got))
	}
	return got[0]
}

func script(e *model.Errand) string {
	var out []string
	for _, s := range e.Steps {
		out = append(out, strings.TrimSpace(strings.Join([]string{s.Do, strings.TrimPrefix(s.Who, "h1/"), strings.TrimPrefix(s.To, "h1/"), s.Item}, " ")))
	}
	return strings.Join(out, "; ")
}

func TestBuiltInErrandsAreSound(t *testing.T) {
	if err := Check(builtIn); err != nil {
		t.Error(err)
	}
	for _, e := range activity.Types {
		f, ok := fallbacks[e]
		if !ok || !slices.Contains(Items, f.Item) || len(f.Phrases) == 0 || plainly[e] == "" {
			t.Errorf("%s has no complete fallback", e)
		}
	}
	if len(fallbacks) != len(activity.Types) {
		t.Error("there is a fallback for an event that does not exist")
	}
}

func TestGrab(t *testing.T) {
	s := act(t, director(nil), home1(), event(activity.DownloadGrabbed))
	if got := script(s.Errand); !strings.HasPrefix(got, "take radarr  order; walk radarr sabnzbd; give radarr sabnzbd; run sabnzbd gluetun; hide sabnzbd") {
		t.Error(got)
	}
	e := s.Event
	if e.HostID != "h1" || e.Name != "radarr" || e.Kind != model.EventErrand || !strings.Contains(e.Text, `"Big Buck Bunny"`) || !strings.Contains(e.Text, "the SABNZBD") ||
		e.Detail != "Download started: Big Buck Bunny, 1 film, 4.0 GB" {
		t.Errorf("%+v", e)
	}
	plain := e.Hide(true)
	if strings.Contains(plain.Text+plain.Detail+plain.PlainText, "Bunny") || !strings.Contains(plain.Text, "a reel") || plain.Detail != "Download started: 1 film, 4.0 GB" {
		t.Errorf("%+v", plain)
	}
}

func TestImport(t *testing.T) {
	got := script(act(t, director(nil), home1(), event(activity.ImportCompleted)).Errand)
	if !strings.Contains(got, "give sabnzbd radarr; take radarr  parcel; walk radarr landmark/NAS; give radarr landmark/NAS") {
		t.Error(got)
	}
}

func TestNoTunnelMeansAway(t *testing.T) {
	v := home1()
	v[0].Villagers = v[0].Villagers[:3]
	if got := script(act(t, director(nil), v, event(activity.DownloadGrabbed)).Errand); !strings.Contains(got, "run sabnzbd away") {
		t.Error(got)
	}
}

// Whoever is missing, every event leads to a log entry, and to an errand if the
// container it is about exists.
func TestEveryEventIsSeen(t *testing.T) {
	for _, kind := range activity.Types {
		for gone := -1; gone < 4; gone++ {
			for _, storage := range []bool{true, false} {
				v := home1()
				if gone >= 0 {
					v[0].Villagers = slices.Delete(v[0].Villagers, gone, gone+1)
				}
				if !storage {
					v[0].Landmarks = nil
				}
				e := event(kind)
				if kind == activity.DownloadFailed {
					e.Source, e.Actor = "sabnzbd", "sabnzbd"
				}
				s := act(t, director(nil), v, e)
				at := fmt.Sprintf("%s without %d, storage %v", kind, gone, storage)
				if s.Event.Text == "" || strings.ContainsAny(s.Event.Text+s.Event.PlainText, "{}") || s.Event.Detail == "" {
					t.Errorf("%s: %+v", at, s.Event)
				}
				there := slices.ContainsFunc(v[0].Villagers, func(x model.Villager) bool { return x.Name == e.Actor })
				if (s.Errand != nil) != there || there && len(s.Errand.Steps) == 0 {
					t.Errorf("%s: %+v", at, s.Errand)
				}
				if trouble := s.Event.Kind == model.EventSetback; trouble != kind.Trouble() {
					t.Errorf("%s: %s", at, s.Event.Kind)
				}
			}
		}
	}
}

func TestCasting(t *testing.T) {
	two := home1()
	two[0].Villagers = append(two[0].Villagers, villager("h1", "nzbget", "nzbget/nzbget"))
	other := append(home1(), model.Village{HostID: "h2", Name: "lighthouse", Villagers: []model.Villager{villager("h2", "nzbget", "nzbget/nzbget")}})
	renamed := home1()
	renamed[0].Villagers[2].Name = "fetcher"
	for name, c := range map[string]struct {
		villages []model.Village
		hints    []string
		cast     map[roles.Role]string
		want     string
	}{
		"the only one":                {home1(), nil, nil, "h1/sabnzbd"},
		"two and no hint":             {two, nil, nil, ""},
		"a hint":                      {two, []string{"SABnzbd"}, nil, "h1/sabnzbd"},
		"a hint beats settings":       {two, []string{"SABnzbd"}, map[roles.Role]string{"downloader": "nzbget"}, "h1/sabnzbd"},
		"settings":                    {two, []string{"My client"}, map[roles.Role]string{"downloader": "my-server/nzbget"}, "h1/nzbget"},
		"settings that fit nobody":    {home1(), nil, map[roles.Role]string{"downloader": "nobody"}, ""},
		"the hint is the kind":        {renamed, []string{"My client", "Sabnzbd"}, nil, "h1/sabnzbd"},
		"an app that is not here":     {home1(), []string{"qBittorrent"}, nil, ""},
		"an unknown name":             {home1(), []string{"My client"}, nil, "h1/sabnzbd"},
		"the same system comes first": {other, nil, nil, "h1/sabnzbd"},
	} {
		s := stage{c.villages, func(s string) string { return s }}
		actor, _ := s.actor(event(activity.DownloadGrabbed), "radarr")
		p, _ := s.find(roles.Downloader, c.hints, []string{"", c.cast[roles.Downloader]}, actor)
		if p.id != c.want {
			t.Errorf("%s: %q, want %q", name, p.id, c.want)
		}
	}
}

func TestActorByApp(t *testing.T) {
	v := home1()
	v[0].Villagers[0].Name = "films"
	if s := act(t, director(nil), v, event(activity.Test)); s.Errand == nil || s.Event.Name != "films" {
		t.Errorf("%+v", s)
	}
	v[0].Villagers[0].Missing = true
	if s := act(t, director(nil), v, event(activity.Test)); s.Errand != nil || s.Event.Name != "radarr" {
		t.Errorf("a missing container acted: %+v", s)
	}
}

func TestBursts(t *testing.T) {
	d := director(nil)
	for i := range 10 {
		e := event(activity.ImportCompleted)
		e.Item.Title = fmt.Sprint("Film ", i)
		d.Add(e, noon.Add(time.Duration(i)*time.Second))
	}
	d.Add(event(activity.DownloadGrabbed), noon.Add(9*time.Second))
	if got := d.Direct(home1(), noon.Add(12*time.Second), false); len(got) != 0 {
		t.Fatal("did not wait for the end of the burst")
	}
	got := d.Direct(home1(), noon.Add(19*time.Second), false)
	if len(got) != 2 || got[0].Errand.Count != 10 || !strings.Contains(got[0].Event.Text, "a stack of 10 reels") || strings.Contains(got[0].Event.Text, "Film") ||
		got[0].Event.Detail != "Added to the library: 10 films, 40 GB" {
		t.Fatalf("%+v", got)
	}
	if got[0].Errand.ID >= got[1].Errand.ID {
		t.Error("two errands share an ID")
	}

	// Events that never stop are still shown once a minute.
	shown := 0
	for i := range 120 {
		now := noon.Add(time.Hour + time.Duration(i)*time.Second)
		d.Add(event(activity.ImportCompleted), now)
		shown += len(d.Direct(home1(), now, false))
	}
	if shown != 1 {
		t.Errorf("shown %d times", shown)
	}
}

func TestRecent(t *testing.T) {
	d := director(nil)
	act(t, d, home1(), event(activity.Test))
	if got := d.Recent(noon.Add(quiet + time.Minute)); len(got) != 1 || got[0].AgeMs != time.Minute.Milliseconds() {
		t.Errorf("%+v", got)
	}
	if got := d.Recent(noon.Add(quiet + fresh + time.Second)); len(got) != 0 {
		t.Error("old errands are still told")
	}
}

func TestOwnErrandsComeFirst(t *testing.T) {
	own := map[string]Def{"mine": {
		On: activity.DownloadGrabbed, Actor: roles.MediaManager, Needs: []roles.Role{roles.Player},
		Steps: []Step{{Do: "emote", Who: roles.Player, Item: "reel"}}, Phrases: []string{"{player} is happy."},
	}}
	if err := Check(own); err != nil {
		t.Fatal(err)
	}
	if s := act(t, director(nil, own), home1(), event(activity.DownloadGrabbed)); strings.Contains(s.Event.Text, "happy") {
		t.Error("an errand was acted out without everybody it needs")
	}
	v := home1()
	v[0].Villagers = append(v[0].Villagers, villager("h1", "jellyfin", "jellyfin/jellyfin"))
	if s := act(t, director(nil, own), v, event(activity.DownloadGrabbed)); s.Event.Text != "The JELLYFIN is happy." {
		t.Error(s.Event.Text)
	}
}

func TestCheckFindsMistakes(t *testing.T) {
	good := Step{Do: "walk", Who: "downloader", To: "home"}
	for want, d := range map[string]Def{
		"no event":           {On: "radarr.grab"},
		"no role":            {Actor: "puppy"},
		"listed twice":       {Optional: []roles.Role{"downloader"}},
		"do must be":         {Steps: []Step{{Do: "fly", Who: "downloader"}}},
		"does not take part": {Steps: []Step{{Do: "hide", Who: "tunnel"}}},
		"to must be home":    {Steps: []Step{{Do: "walk", Who: "downloader", To: "moon"}}},
		"has no \"to\"":      {Steps: []Step{{Do: "wait", Who: "downloader", To: "home"}}},
		"need an item":       {Steps: []Step{{Do: "take", Who: "downloader", Item: "gold"}}},
		"else must be":       {Steps: []Step{{Do: "walk", Who: "downloader", To: "home", Else: "moon"}}},
		"seconds must":       {Steps: []Step{{Do: "wait", Who: "downloader", Seconds: 1e6}}},
		"1 to 30":            {Steps: slices.Repeat([]Step{good}, 31)},
		"or a needed role":   {Phrases: []string{"{tunnel}"}},
		"must have 1 to":     {Phrases: []string{" "}},
	} {
		if d.On == "" {
			d.On = activity.DownloadFailed
		}
		if d.Actor == "" {
			d.Actor = "downloader"
		}
		if d.Steps == nil {
			d.Steps = []Step{good}
		}
		if d.Phrases == nil {
			d.Phrases = []string{"x"}
		}
		if err := Check(map[string]Def{"x": d}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

func TestFailureGoesToWhoeverOrdered(t *testing.T) {
	failed := func(by string) activity.Event {
		e := event(activity.DownloadFailed)
		e.Source, e.Actor = "sabnzbd", "sabnzbd"
		if by != "" {
			e.Hints = map[string][]string{"media-manager": {by}}
		}
		return e
	}
	for by, want := range map[string]string{"radarr": "walk sabnzbd radarr", "sonarr": "walk sabnzbd sonarr", "": "walk sabnzbd home"} {
		if got := script(act(t, director(nil), home1(), failed(by)).Errand); !strings.Contains(got, want) {
			t.Errorf("ordered by %q: %s", by, got)
		}
	}
	d := director(nil)
	d.Add(failed("radarr"), noon)
	d.Add(failed("sonarr"), noon)
	d.Add(failed("radarr"), noon)
	if got := d.Direct(home1(), noon.Add(quiet), false); len(got) != 2 || got[0].Errand.Count != 2 {
		t.Errorf("two orderers became %d scenes", len(got))
	}
}

func TestEpisodesOfOneSeriesKeepItsName(t *testing.T) {
	part := func(n int, series string) activity.Event {
		e := event(activity.ImportCompleted)
		e.Item = activity.Item{Title: fmt.Sprint(series, " S01E0", n), Series: series, Kind: activity.Episode}
		return e
	}
	if s := act(t, director(nil), home1(), part(1, "Night Gallery"), part(2, "Night Gallery")); !strings.Contains(s.Event.Text, "a stack of 2 reels (Night Gallery)") {
		t.Error(s.Event.Text)
	}
	if s := act(t, director(nil), home1(), part(1, "Night Gallery"), part(2, "Another")); strings.Contains(s.Event.Text, "Gallery") {
		t.Error(s.Event.Text)
	}
}

func TestWishesAndPremieres(t *testing.T) {
	v := home1()
	v[0].Villagers = append(v[0].Villagers, villager("h1", "seerr", "seerr/seerr"), villager("h1", "jellyfin", "jellyfin/jellyfin"))
	from := func(app string, kind activity.Type, manager string) activity.Event {
		e := event(kind)
		e.Source, e.Actor = app, app
		if manager != "" {
			e.Hints = map[string][]string{"media-manager": {manager}}
		}
		return e
	}
	for want, e := range map[string]activity.Event{
		"take seerr  wish; walk seerr sonarr; give seerr sonarr":                                   from("seerr", activity.RequestApproved, "sonarr"),
		"walk jellyfin landmark/NAS; take jellyfin  reel; run jellyfin home; emote jellyfin  reel": from("jellyfin", activity.MediaAvailable, ""),
		"emote seerr  reel": from("seerr", activity.MediaAvailable, ""), // announces it, but shows no films
	} {
		if got := script(act(t, director(nil), v, e).Errand); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

func TestARequestIsForASeries(t *testing.T) {
	e := event(activity.RequestApproved)
	e.Item = activity.Item{Title: "Night Gallery", Kind: activity.Episode}
	if s := act(t, director(nil), home1(), e); s.Event.Detail != "Request approved: Night Gallery, 1 series" {
		t.Error(s.Event.Detail)
	}
}

func TestTheOneThatBelongsComesFirst(t *testing.T) {
	v := home1()
	v[0].Villagers = append(v[0].Villagers, villager("h1", "vpn2", "qmcgaw/gluetun"))
	if got := script(act(t, director(nil), v, event(activity.DownloadGrabbed)).Errand); !strings.Contains(got, "run sabnzbd away") {
		t.Errorf("guessed between two tunnels: %s", got)
	}
	v[0].Villagers[2].Near = []string{"h1/vpn2"} // the downloader uses its network
	v[0].Villagers[2].Links = []string{"h1/vpn2", "h1/gluetun"}
	if got := script(act(t, director(nil), v, event(activity.DownloadGrabbed)).Errand); !strings.Contains(got, "run sabnzbd vpn2") {
		t.Error(got)
	}
}

func TestMet(t *testing.T) {
	d := director(nil)
	got := d.Met([]activity.Event{event(activity.DownloadGrabbed), event(activity.DownloadGrabbed), event(activity.ImportCompleted), event(activity.Test)}, home1())
	if fmt.Sprint(got) != "[[h1/radarr h1/gluetun] [h1/radarr h1/sabnzbd]]" {
		t.Error(got)
	}
}

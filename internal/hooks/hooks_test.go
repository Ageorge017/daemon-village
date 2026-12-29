package hooks

import (
	"bytes"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"daemon-village/internal/activity"
	"daemon-village/mappings"
)

const token = "0123456789abcdef0123456789abcdef"

// Hand-written after Radarr's source code, version 6.
const grab = `{"eventType":"Grab","instanceName":"Radarr","applicationUrl":"http://private.example",
 "movie":{"id":1,"title":"Big Buck\u202e Bunny","year":2008,"folderPath":"/private/path","tmdbId":10378,"imdbId":"tt1254207"},
 "release":{"quality":"Bluray-1080p","releaseTitle":"Big.Buck.Bunny.2008.1080p-GROUP","indexer":"private-indexer","size":4294967296},
 "downloadClient":"My SAB","downloadClientType":"SABnzbd","downloadId":"SABnzbd_nzo_abc"}`

type rig struct {
	h   http.Handler
	got []activity.Event
	now time.Time
	log bytes.Buffer
}

func setup(t *testing.T) *rig {
	t.Helper()
	m, err := LoadMapping("radarr", nil, mappings.FS)
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{now: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	r.h = New([]Source{{Name: "radarr", Actor: "my-server/radarr", Token: token, Mapping: m}},
		func(e activity.Event) { r.got = append(r.got, e) }, func() time.Time { return r.now }).Handler()
	before := log.Writer()
	log.SetOutput(&r.log)
	t.Cleanup(func() { log.SetOutput(before) })
	return r
}

func (r *rig) send(path, body string, sign func(*http.Request)) int {
	q := httptest.NewRequest("POST", path, strings.NewReader(body))
	if sign != nil {
		sign(q)
	}
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, q)
	return w.Code
}

func password(p string) func(*http.Request) {
	return func(q *http.Request) { q.SetBasicAuth("radarr", p) }
}

func header(key, value string) func(*http.Request) {
	return func(q *http.Request) { q.Header.Set(key, value) }
}

func TestGrab(t *testing.T) {
	r := setup(t)
	if code := r.send("/hooks/radarr", grab, password(token)); code != http.StatusNoContent || len(r.got) != 1 {
		t.Fatalf("status %d, %d events", code, len(r.got))
	}
	e := r.got[0]
	if e.Type != activity.DownloadGrabbed || e.Source != "radarr" || e.Actor != "my-server/radarr" ||
		e.Item.Title != "Big Buck Bunny" || e.Item.Kind != activity.Movie || e.Item.Bytes != 4294967296 ||
		e.Item.Key != activity.KeyOf("big buck bunny 2008 1080p group") ||
		e.IDs.Download != "SABnzbd_nzo_abc" || e.IDs.TMDB != "10378" || strings.Join(e.Hints["downloader"], "|") != "My SAB|SABnzbd" {
		t.Errorf("%+v", e)
	}
	for _, secret := range []string{"Bunny", token, "private", "nzo"} {
		if strings.Contains(r.log.String(), secret) {
			t.Errorf("the log contains %q", secret)
		}
	}
}

func TestRadarrEvents(t *testing.T) {
	r := setup(t)
	for sent, want := range map[string]activity.Type{
		"Test": activity.Test, "Download": activity.ImportCompleted, "ManualInteractionRequired": activity.ImportFailed,
	} {
		r.got = nil
		r.send("/hooks/radarr", strings.Replace(grab, `"Grab"`, `"`+sent+`"`, 1), password(token))
		if len(r.got) != 1 || r.got[0].Type != want {
			t.Errorf("%s became %+v", sent, r.got)
		}
	}
	r.got = nil
	if code := r.send("/hooks/radarr", `{"eventType":"Health"}`, password(token)); code != http.StatusNoContent || len(r.got) > 0 {
		t.Errorf("an event without a rule: %d %+v", code, r.got)
	}
}

func TestTokens(t *testing.T) {
	for name, c := range map[string]struct {
		path string
		sign func(*http.Request)
		want int
	}{
		"none":           {"/hooks/radarr", nil, 401},
		"empty":          {"/hooks/radarr", password(""), 401},
		"wrong":          {"/hooks/radarr", password(token + "x"), 401},
		"in the address": {"/hooks/radarr?token=" + token, nil, 401},
		"other source":   {"/hooks/sonarr", password(token), 401},
		"password":       {"/hooks/radarr", password(token), 204},
		"own header":     {"/hooks/radarr", header("X-Daemon-Village-Token", token), 204},
		"bearer":         {"/hooks/radarr", header("Authorization", "Bearer "+token), 204},
		"bare":           {"/hooks/radarr", header("Authorization", token), 204},
	} {
		r := setup(t)
		if got := r.send(c.path, grab, c.sign); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
		if strings.Contains(r.log.String(), token) {
			t.Errorf("%s: the token is in the log", name)
		}
	}
}

func TestGuessingMakesYouWait(t *testing.T) {
	r := setup(t)
	for range wrongGoes {
		r.send("/hooks/radarr", grab, password("guess"))
	}
	if r.send("/hooks/radarr", grab, password(token)) != 401 {
		t.Error("the brake does not hold")
	}
	r.now = r.now.Add(waitAfter)
	if r.send("/hooks/radarr", grab, password(token)) != 204 {
		t.Error("the brake never lets go")
	}
}

func TestOnlyPostToHooks(t *testing.T) {
	r := setup(t)
	for _, method := range []string{"GET", "PUT", "DELETE", "HEAD"} {
		w := httptest.NewRecorder()
		r.h.ServeHTTP(w, httptest.NewRequest(method, "/hooks/radarr", nil))
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", method, w.Code)
		}
	}
	if r.send("/api/v1/state", "", password(token)) != 404 {
		t.Error("it serves more than webhooks")
	}
}

func TestLimits(t *testing.T) {
	r := setup(t)
	if code := r.send("/hooks/radarr", `{"a":"`+strings.Repeat("x", maxBody)+`"}`, password(token)); code != 413 {
		t.Errorf("too large: %d", code)
	}
	for _, bad := range []string{"", "{", "[]", `"text"`, "null", strings.Repeat("[", 100_000)} {
		if code := r.send("/hooks/radarr", bad, password(token)); code != 400 {
			t.Errorf("%.10q: %d", bad, code)
		}
	}
	r = setup(t)
	for i := range perMinute {
		if code := r.send("/hooks/radarr", grab, password(token)); code != 204 {
			t.Fatalf("message %d: %d", i, code)
		}
	}
	if r.send("/hooks/radarr", grab, password(token)) != 429 {
		t.Error("a flood is let in")
	}
	r.now = r.now.Add(time.Second)
	if r.send("/hooks/radarr", grab, password(token)) != 204 {
		t.Error("nothing is let in after a flood")
	}
}

func TestLook(t *testing.T) {
	m, err := ParseMapping([]byte(`{"format":1,"rules":[{"when":{"a.b":["x","y"],"ok":"true"},"event":"import.completed",
		"item":{"title":["none","list.1.name"],"count":"list.#","bytes":"minus","kind":"kind"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	e, ok, err := m.Read([]byte(`{"a":{"b":"y"},"ok":true,"list":[1,{"name":"Two"}],"minus":-5,"kind":"tv"}`))
	if !ok || err != nil || e.Item.Title != "Two" || e.Item.Count != 2 || e.Item.Bytes != 0 || e.Item.Kind != activity.Episode {
		t.Errorf("%+v %v %v", e, ok, err)
	}
}

func TestBadMappings(t *testing.T) {
	for _, bad := range []string{
		`{}`, `{"format":1}`, `{"format":2,"rules":[{"when":{"a":"b"},"event":"test"}]}`,
		`{"format":1,"rules":[{"when":{"a":"b"},"event":"radarr.grab"}]}`,
		`{"format":1,"rules":[{"event":"test"}]}`,
		`{"format":1,"rules":[{"when":{"a":"b"},"event":"test","titel":"x"}]}`,
	} {
		if _, err := ParseMapping([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestOwnMappingWins(t *testing.T) {
	own := fstest.MapFS{"radarr.json": {Data: []byte(`{"format":1,"rules":[{"when":{"x":"y"},"event":"test"}]}`)}}
	m, err := LoadMapping("radarr", own, mappings.FS)
	if err != nil || len(m.Rules) != 1 {
		t.Errorf("%v %v", m, err)
	}
	if _, err := LoadMapping("nobody", own, mappings.FS); err == nil {
		t.Error("found a mapping that does not exist")
	}
	files, _ := fs.Glob(mappings.FS, "*.json")
	for _, f := range files {
		if _, err := LoadMapping(strings.TrimSuffix(f, ".json"), nil, mappings.FS); err != nil {
			t.Error(err)
		}
	}
}

// As Apprise 1.12.0 sends it for SABnzbd 5.1.3, with ":event" in the address.
// The title is in SABnzbd's language, so no rule may depend on it.
const job = `{"version":"1.0","title":"Download fehlgeschlagen","message":"Big.Buck.Bunny.2008.1080p-GROUP","attachments":[],"type":"failure","event":"job.failed"}`

func TestSabnzbd(t *testing.T) {
	m, err := LoadMapping("sabnzbd", nil, mappings.FS)
	if err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]activity.Type{
		job: activity.DownloadFailed,
		strings.Replace(job, "job.failed", "job.finished", 1):                             activity.DownloadCompleted,
		`{"version":"1.0","title":"SABnzbd","message":"Test Notification","type":"info"}`: activity.Test,
		// These reach the general address if someone leaves them switched on.
		`{"version":"1.0","title":"SABnzbd","message":"Queue finished","type":"info"}`:                             "",
		`{"version":"1.0","title":"User logged in","message":"User logged in to the web interface","type":"info"}`: "",
		`{"version":"1.0","title":"Download Failed","message":"Big.Buck.Bunny.2008.1080p-GROUP","type":"failure"}`: "",
	} {
		e, ok, err := m.Read([]byte(body))
		if err != nil || ok != (want != "") || e.Type != want {
			t.Errorf("%s: %v %v %v", body, e.Type, ok, err)
		}
		if want != "" && want != activity.Test && (e.Item.Title != "Big.Buck.Bunny.2008.1080p-GROUP" || e.Item.Key != activity.KeyOf("big buck bunny 2008 1080p group")) {
			t.Errorf("%+v", e.Item)
		}
	}
}

func read(t *testing.T, app, body string) (activity.Event, bool) {
	t.Helper()
	m, err := LoadMapping(app, nil, mappings.FS)
	if err != nil {
		t.Fatal(err)
	}
	e, ok, err := m.Read([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	return e, ok
}

// Hand-written after Sonarr's source code, version 4.0.20.
const episode = `{"eventType":"Grab","instanceName":"Sonarr","series":{"id":1,"title":"Night Gallery","path":"/private/path","tvdbId":70382,"tmdbId":0,"imdbId":"tt0065327"},
 "episodes":[{"id":7,"episodeNumber":3,"seasonNumber":1,"title":"The House"}],
 "release":{"releaseTitle":"Night.Gallery.S01E03.1080p-GRP","indexer":"private","size":2000},"downloadClient":"SABnzbd","downloadClientType":"SABnzbd","downloadId":"nzo_9"}`

func TestSonarr(t *testing.T) {
	e, _ := read(t, "sonarr", episode)
	if e.Type != activity.DownloadGrabbed || e.Item != (activity.Item{Title: "Night Gallery S01E03", Series: "Night Gallery", Kind: activity.Episode, Bytes: 2000, Count: 1, Key: activity.KeyOf("Night.Gallery.S01E03.1080p-GRP")}) ||
		e.IDs != (activity.IDs{Download: "nzo_9", TVDB: "70382", IMDB: "tt0065327"}) || e.Hints["downloader"][0] != "SABnzbd" {
		t.Errorf("%+v", e)
	}
	// On Import Complete sends one message for a whole download.
	season := strings.Replace(strings.Replace(episode, `"Grab"`, `"Download"`, 1), `"episodes":[`, `"fileCount":2,"episodeFiles":[{"size":900},{"size":1100}],"episodes":[{"episodeNumber":2,"seasonNumber":1},`, 1)
	if e, _ = read(t, "sonarr", season); e.Type != activity.ImportCompleted || e.Item.Title != "Night Gallery" || e.Item.Count != 2 || e.Item.Bytes != 2000 {
		t.Errorf("%+v", e)
	}
	for sent, want := range map[string]activity.Type{"Test": activity.Test, "ManualInteractionRequired": activity.ImportFailed, "Health": "", "Rename": ""} {
		if e, ok := read(t, "sonarr", strings.Replace(episode, `"Grab"`, `"`+sent+`"`, 1)); e.Type != want || ok != (want != "") {
			t.Errorf("%s became %q", sent, e.Type)
		}
	}
}

// Seerr 3.5.0's default message.
const wish = `{"notification_type":"MEDIA_APPROVED","event":"Movie Request Approved","subject":"The Kid (1921)","message":"private overview","image":"https://private.example",
 "media":{"media_type":"movie","imdbId":"","tmdbId":"10098","tvdbId":"","jellyfinMediaId":"","status":"PENDING","status4k":"UNKNOWN"},
 "request":{"request_id":"12","requestedBy_email":"someone@private.example","requestedBy_username":"private-person"},"issue":null,"comment":null,"extra":[]}`

func TestSeerr(t *testing.T) {
	for sent, want := range map[string]activity.Type{
		"MEDIA_PENDING": activity.RequestCreated, "MEDIA_APPROVED": activity.RequestApproved, "MEDIA_AUTO_APPROVED": activity.RequestApproved,
		"MEDIA_DECLINED": activity.RequestDeclined, "MEDIA_FAILED": activity.RequestFailed, "MEDIA_AVAILABLE": activity.MediaAvailable,
		"TEST_NOTIFICATION": activity.Test, "ISSUE_CREATED": "", "MEDIA_AUTO_REQUESTED": "",
	} {
		e, ok := read(t, "seerr", strings.Replace(wish, "MEDIA_APPROVED", sent, 1))
		if e.Type != want || ok != (want != "") {
			t.Errorf("%s became %q", sent, e.Type)
		}
		if ok && want != activity.Test && (e.Item.Title != "The Kid (1921)" || e.Item.Kind != activity.Movie || e.IDs != (activity.IDs{Request: "12", TMDB: "10098"})) {
			t.Errorf("%s: %+v", sent, e)
		}
		if strings.Contains(fmt.Sprintf("%+v", e), "private") {
			t.Errorf("%s: something private was read: %+v", sent, e)
		}
	}
	film, _ := read(t, "seerr", wish)
	series, _ := read(t, "seerr", strings.Replace(wish, `"movie"`, `"tv"`, 1))
	if film.Hints["media-manager"][0] != "radarr" || series.Hints["media-manager"][0] != "sonarr" || series.Item.Kind != activity.Episode {
		t.Errorf("%+v %+v", film, series)
	}
}

func TestJellyfin(t *testing.T) {
	const film = `{"NotificationType":"PlaybackStart","ItemType":"Movie","ItemId":"abc","Name":"The \"Kid\"","SeriesName":"","SeasonNumber":"","EpisodeNumber":"","Provider_tmdb":"10098","Provider_tvdb":"","Provider_imdb":""}`
	if e, _ := read(t, "jellyfin", film); e.Type != activity.PlaybackStarted || e.Item != (activity.Item{Title: `The "Kid"`, Kind: activity.Movie}) || e.IDs != (activity.IDs{TMDB: "10098", Media: "abc"}) {
		t.Errorf("%+v", e)
	}
	// The same with "Send All Properties", where numbers are numbers.
	const all = `{"NotificationType":"ItemAdded","ItemType":"Episode","Name":"The House","SeriesName":"Night Gallery","SeasonNumber":1,"EpisodeNumber":13,"NotificationUsername":"private-person","DeviceName":"private-device"}`
	if e, _ := read(t, "jellyfin", all); e.Type != activity.MediaAvailable || e.Item.Title != "Night Gallery S01E13" || e.Item.Series != "Night Gallery" || strings.Contains(fmt.Sprintf("%+v", e), "private") {
		t.Errorf("%+v", e)
	}
	if _, ok := read(t, "jellyfin", strings.Replace(all, `"Episode"`, `"Season"`, 1)); ok {
		t.Error("a season would be told twice")
	}
}

// The template in the guide must keep giving JSON that the mapping understands.
func TestJellyfinTemplateInTheGuide(t *testing.T) {
	b, err := os.ReadFile("../../docs/adapters.md")
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(string(b), "```handlebars\n")
	template, _, ok := strings.Cut(after, "```")
	if !ok {
		t.Fatal("the guide has no template")
	}
	values := map[string]string{"NotificationType": "PlaybackStop", "ItemType": "Episode", "Name": `The \"House\"`, "SeriesName": "Night Gallery", "SeasonNumber": "1", "EpisodeNumber": "3"}
	body := regexp.MustCompile(`\{{2,3}(\w+)\}{2,3}`).ReplaceAllStringFunc(template, func(v string) string { return values[strings.Trim(v, "{}")] })
	if e, _ := read(t, "jellyfin", body); e.Type != activity.PlaybackStopped || e.Item.Title != "Night Gallery S01E03" {
		t.Errorf("%+v from %s", e, body)
	}
}

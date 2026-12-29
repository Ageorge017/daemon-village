package activity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"  Big \n\tBuck\u2028Bunny ":       "Big Buck Bunny",
		"evil\u202egnp.exe\u200b\x00\x1b[": "evilgnp.exe[",
		"<b>bold</b>":                      "<b>bold</b>", // pages insert it as plain text
		"bad\xffbyte":                      "badbyte",
		"千と千尋":                             "千と千尋",
	} {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
	if got := []rune(Clean(strings.Repeat("ä", 1e6))); len(got) != longest {
		t.Errorf("a long title keeps %d characters", len(got))
	}
}

func TestKeyIgnoresPunctuation(t *testing.T) {
	a := KeyOf("Big.Buck.Bunny.2008.1080p-GROUP")
	if a == "" || a != KeyOf("big buck bunny (2008) 1080p GROUP") {
		t.Error("the same release has two keys")
	}
	if a == KeyOf("Big.Buck.Bunny.2008.720p-GROUP") || KeyOf("...") != "" {
		t.Error("different releases share a key")
	}
}

func TestStore(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	s := Open(dir)
	a := s.Add(Event{Type: DownloadGrabbed, Item: Item{Title: "Old"}}, now.Add(-31*24*time.Hour))
	b := s.Add(Event{Type: DownloadGrabbed, Item: Item{Title: "One"}}, now)
	c := s.Add(Event{Type: ImportCompleted, Item: Item{Title: "Two"}}, now)
	if !(a.ID < b.ID && b.ID < c.ID) {
		t.Error("IDs do not grow")
	}
	s = Open(dir)
	if _, ok := s.Find(func(e Event) bool { return e.Item.Title == "Old" }); ok {
		t.Error("an old event is still there")
	}
	if e, ok := s.Find(func(e Event) bool { return e.Type == DownloadGrabbed }); !ok || e.ID != b.ID {
		t.Error("an event got lost on the way through the file")
	}
	for range maxEvents + 5 {
		s.Add(Event{}, now)
	}
	if len(s.events) != maxEvents {
		t.Errorf("keeps %d events", len(s.events))
	}
}

func TestHiddenTitlesAreNotSaved(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	s.HideTitles = true
	s.Add(Event{Type: DownloadGrabbed, Item: Item{Title: "Secret", Series: "Secret", Key: KeyOf("Secret")}}, time.Now())
	b, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil || strings.Contains(string(b), "Secret") {
		t.Errorf("%v %s", err, b)
	}
}

func TestDamagedFileIsKept(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, fileName), []byte("{"), 0o600)
	Open(dir)
	if kept, _ := filepath.Glob(filepath.Join(dir, "*.damaged-*")); len(kept) != 1 {
		t.Error("the damaged file is gone")
	}
}

func TestRecognize(t *testing.T) {
	s, now := Open(""), time.Now()
	key := KeyOf("Big.Buck.Bunny.2008-GROUP")
	s.Add(Event{Type: DownloadGrabbed, Source: "radarr", Actor: "my-server/radarr", IDs: IDs{Download: "nzo_1", TMDB: "10378"},
		Item: Item{Title: "Big Buck Bunny", Kind: Movie, Bytes: 5, Key: key}}, now)
	job := Event{Type: DownloadFailed, Source: "sabnzbd", Item: Item{Title: "Big Buck Bunny 2008-GROUP", Key: key}}
	got := s.Recognize(job)
	if got.Type != DownloadFailed || got.Source != "sabnzbd" || got.Item != (Item{Title: "Big Buck Bunny", Kind: Movie, Bytes: 5, Key: key}) ||
		got.IDs.Download != "nzo_1" || got.IDs.TMDB != "10378" || len(got.Hints["media-manager"]) != 1 || got.Hints["media-manager"][0] != "my-server/radarr" {
		t.Errorf("%+v", got)
	}
	for name, change := range map[string]func(*Event){
		"another release": func(e *Event) { e.Item.Key = KeyOf("something else") },
		"no name":         func(e *Event) { e.Item.Key = "" },
		"its own id":      func(e *Event) { e.IDs.Download = "nzo_2" },
	} {
		e := job
		change(&e)
		if got := s.Recognize(e); got.Item != e.Item || got.IDs != e.IDs || got.Hints != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// Without titles the match still works, and nothing brings a title back.
	s = Open("")
	s.HideTitles = true
	s.Add(Event{Type: DownloadGrabbed, Source: "radarr", Actor: "radarr", Item: Item{Title: "Secret", Key: key}}, now)
	if got := s.Add(s.Recognize(job), now); got.Item.Title != "" || got.Hints == nil {
		t.Errorf("hidden: %+v", got)
	}
}

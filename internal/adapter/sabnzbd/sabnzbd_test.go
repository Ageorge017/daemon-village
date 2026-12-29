package sabnzbd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"daemon-village/internal/model"
)

const key = "0123456789abcdef0123456789abcdef"

// Written after build_queue in SABnzbd 5.1.3.
const running = `{"queue":{"version":"5.1.3","paused":false,"kbpersec":"10240.00","noofslots_total":3,"status":"Downloading","slots":[
	{"status":"Paused","filename":"Held","mb":"10.00","mbleft":"10.00","password":"hunter2"},
	{"status":"Downloading","filename":"Some.Film.2160p\u202e-GRP","mb":"1000.00","mbleft":"250.00","password":"hunter2","percentage":"75","timeleft":"0:00:25"}]}}`

func TestParse(t *testing.T) {
	d, err := parse([]byte(running))
	if err != nil || !d.Known || d.Status != model.DownloadsRunning || d.Title != "Some.Film.2160p-GRP" || d.Key == "" ||
		*d.Percent != 75 || *d.SecondsLeft != 25 || *d.BytesPerSec != 10240*1024 || *d.Waiting != 2 {
		t.Errorf("%+v %v", d, err)
	}
	for name, c := range map[string]struct{ text, status string }{
		"empty":          {`{"queue":{"paused":false,"kbpersec":"0.00","noofslots_total":0,"slots":[]}}`, model.DownloadsIdle},
		"paused, empty":  {`{"queue":{"paused":true,"kbpersec":"0.00","noofslots_total":0,"slots":[]}}`, model.DownloadsPaused},
		"paused":         {`{"queue":{"paused":true,"kbpersec":"0.00","slots":[{"status":"Downloading","mb":"10","mbleft":"5"}]}}`, model.DownloadsPaused},
		"no speed yet":   {`{"queue":{"kbpersec":"0.00","slots":[{"status":"Downloading","mb":"10","mbleft":"5"}]}}`, model.DownloadsWaiting},
		"fetching":       {`{"queue":{"kbpersec":"9","slots":[{"status":"Grabbing","mb":"0","mbleft":"0"}]}}`, model.DownloadsWaiting},
		"broken numbers": {`{"queue":{"kbpersec":"NaN","noofslots_total":"-1","slots":[{"status":"Downloading","mb":"Inf","mbleft":null}]}}`, model.DownloadsWaiting},
	} {
		d, err := parse([]byte(c.text))
		if err != nil || d.Status != c.status || d.SecondsLeft != nil {
			t.Errorf("%s: %+v %v", name, d, err)
		}
		if name == "broken numbers" && (d.Percent != nil || d.BytesPerSec != nil) {
			t.Errorf("invented numbers: %+v", d)
		}
	}
	for _, bad := range []string{``, `[]`, `{"status":false,"error":"API Key Incorrect"}`, `<html>`} {
		if _, err := parse([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestOnlyOneQuestion(t *testing.T) {
	var asked []string
	code, body := 200, running
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.String())
		if code == 302 {
			http.Redirect(w, r, "/api?mode=shutdown", 302)
			return
		}
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	r, err := New(srv.URL+"/sabnzbd/", key)
	if err != nil {
		t.Fatal(err)
	}
	if d, err := r.Downloads(context.Background()); err != nil || !d.Known {
		t.Fatalf("%+v %v", d, err)
	}
	want := "GET /sabnzbd/api?" + question + key
	if len(asked) != 1 || asked[0] != want {
		t.Fatalf("asked %v", asked)
	}

	good := srv.URL + "/sabnzbd/api?" + question + key
	for _, c := range [][2]string{
		{"POST", good}, {"DELETE", good}, {"GET", good + "&name=delete&value=all"}, {"GET", strings.Replace(good, "queue", "shutdown", 1)},
		{"GET", srv.URL + "/api?" + question + key}, {"GET", strings.Replace(good, "127.0.0.1", "localhost", 1)}, {"GET", good + "#x"},
	} {
		req, _ := http.NewRequest(c[0], c[1], nil)
		if _, err := r.http.Transport.RoundTrip(req); err != errRefused {
			t.Errorf("%s %s: %v", c[0], strings.ReplaceAll(c[1], key, "KEY"), err)
		}
	}
	req, _ := http.NewRequest("GET", good, strings.NewReader("mode=shutdown"))
	if _, err := r.http.Transport.RoundTrip(req); err != errRefused {
		t.Error("a body passed the gate")
	}
	if len(asked) != 1 {
		t.Errorf("a refused request was sent: %v", asked)
	}

	// Nothing that goes wrong may tell the key.
	safe := func(what string, err error) {
		t.Helper()
		if err == nil || strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "apikey") {
			t.Errorf("%s: %v", what, err)
		}
	}
	for _, code = range []int{302, 403, 500} {
		_, err := r.Downloads(context.Background())
		safe(http.StatusText(code), err)
	}
	if len(asked) != 4 {
		t.Errorf("followed a redirect: %v", asked)
	}
	code, body = 200, `{"error":"`+key+`"}`
	_, err = r.Downloads(context.Background())
	safe("an error with the key", err)
	srv.Close()
	_, err = r.Downloads(context.Background())
	safe("no connection", err)
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = r.Downloads(gone)
	safe("cancelled", err)
}

func TestNew(t *testing.T) {
	for _, address := range []string{"", "sab:8080", "ftp://sab", "http://", "http://u:p@sab", "http://sab?apikey=x", "http://sab#x", "http://%zz"} {
		if _, err := New(address, key); err == nil || strings.Contains(err.Error(), key) {
			t.Errorf("%q: %v", address, err)
		}
	}
	for _, k := range []string{"", "short", key + "&mode=shutdown", key + " "} {
		if _, err := New("http://sab:8080", k); err == nil || k != "" && strings.Contains(err.Error(), k) {
			t.Errorf("%q: %v", k, err)
		}
	}
	if _, err := url.Parse("http://sab:8080/api?" + question + key); err != nil {
		t.Error(err)
	}
}

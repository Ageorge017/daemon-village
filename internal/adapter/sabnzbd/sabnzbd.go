// Package sabnzbd reads the download queue of SABnzbd. Its API key could do far
// more, so a gate lets one fixed request pass and nothing else.
package sabnzbd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"daemon-village/internal/activity"
	"daemon-village/internal/model"
)

const (
	maxBody = 4 << 20
	// The only question. The key follows it.
	question = "mode=queue&output=json&start=0&limit=10&apikey="
)

var (
	// errRefused means a request never left this program.
	errRefused = errors.New("refused: Daemon Village only reads SABnzbd's queue")
	keyShape   = regexp.MustCompile(`^[0-9A-Za-z]{16,128}$`)
)

// gate is the only way to SABnzbd. It stops anything but the one question
// before a connection is made.
type gate struct {
	only url.URL
	next http.RoundTripper
}

func (g gate) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet || r.Body != nil && r.Body != http.NoBody || len(r.Header) > 0 || len(r.Trailer) > 0 ||
		r.Host != "" && r.Host != g.only.Host || *r.URL != g.only {
		if r.Body != nil {
			r.Body.Close()
		}
		return nil, errRefused
	}
	return g.next.RoundTrip(r)
}

// Reader asks one SABnzbd.
type Reader struct {
	address string // holds the key, so it must never be in an error
	http    *http.Client
	// Plain means that the key crosses the network unencrypted.
	Plain bool
}

// New takes the address that opens SABnzbd in a browser.
func New(address, key string) (*Reader, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" {
		return nil, errors.New("sabnzbd: the address must look like http://192.168.1.10:8080, without a key or sign-in in it")
	}
	if !keyShape.MatchString(key) {
		return nil, errors.New("sabnzbd: that is not an API key; copy it from Config, General in SABnzbd")
	}
	only := url.URL{Scheme: u.Scheme, Host: u.Host, Path: strings.TrimRight(u.Path, "/") + "/api", RawQuery: question + key}
	return &Reader{
		address: only.String(), Plain: u.Scheme == "http",
		http: &http.Client{
			// No proxy from the environment and no redirects: either could carry
			// the key somewhere else.
			Transport:     gate{only, &http.Transport{MaxIdleConnsPerHost: 1, DisableCompression: true}},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Timeout:       5 * time.Second,
		},
	}, nil
}

func (r *Reader) Name() string { return "sabnzbd" }

// Downloads asks how the queue is getting on.
func (r *Reader) Downloads(ctx context.Context) (model.Downloads, error) {
	none := model.Downloads{}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.address, nil)
	if err != nil {
		return none, errors.New("bad request")
	}
	res, err := r.http.Do(req)
	if err != nil {
		var ue *url.Error // its text has the address, and so the key
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return none, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusForbidden:
		return none, errors.New("HTTP 403: SABnzbd refuses the key, or the name in the address; use an IP address, or add the name to host_whitelist in Config, Special")
	case res.StatusCode != http.StatusOK:
		return none, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return none, errors.New("the answer broke off")
	}
	return parse(b)
}

// number reads SABnzbd's numbers, which are texts. Nil means unknown.
type number struct{ v *float64 }

func (n *number) UnmarshalJSON(b []byte) error {
	f, err := strconv.ParseFloat(strings.Trim(string(b), `"`), 64)
	if err == nil && f >= 0 && f < 1e15 { // which NaN is not
		n.v = &f
	}
	return nil
}

func parse(b []byte) (model.Downloads, error) {
	// The answer also holds the passwords of archives, which stay unread.
	var in struct {
		Queue *struct {
			Paused  bool   `json:"paused"`
			KBPerS  number `json:"kbpersec"`
			Waiting number `json:"noofslots_total"`
			Slots   []struct {
				Name   string `json:"filename"`
				Status string `json:"status"`
				MB     number `json:"mb"`
				Left   number `json:"mbleft"`
			} `json:"slots"`
		} `json:"queue"`
	}
	if json.Unmarshal(b, &in) != nil || in.Queue == nil {
		return model.Downloads{}, errors.New("unreadable answer; is the key right?")
	}
	q := in.Queue
	out := model.Downloads{Known: true, Status: model.DownloadsIdle}
	if q.KBPerS.v != nil {
		speed := uint64(*q.KBPerS.v * 1024)
		out.BytesPerSec = &speed
	}
	total := len(q.Slots)
	if q.Waiting.v != nil {
		total = max(total, int(*q.Waiting.v))
	}
	waiting := max(0, total-1)
	out.Waiting = &waiting
	if len(q.Slots) == 0 {
		if q.Paused {
			out.Status = model.DownloadsPaused
		}
		return out, nil
	}
	now := q.Slots[0]
	for _, s := range q.Slots {
		if s.Status == "Downloading" {
			now = s
			break
		}
	}
	out.Title, out.Key = activity.Clean(now.Name), activity.KeyOf(now.Name)
	moving := out.BytesPerSec != nil && *out.BytesPerSec > 0
	switch {
	case q.Paused || now.Status == "Paused":
		out.Status = model.DownloadsPaused
	case moving && now.Status == "Downloading":
		out.Status = model.DownloadsRunning
	default:
		out.Status = model.DownloadsWaiting
	}
	if now.MB.v != nil && now.Left.v != nil && *now.MB.v > 0 {
		done := math.Min(100, math.Max(0, 100*(1 - *now.Left.v / *now.MB.v)))
		out.Percent = &done
		if out.Status == model.DownloadsRunning {
			left := int64(*now.Left.v * (1 << 20) / float64(*out.BytesPerSec))
			out.SecondsLeft = &left
		}
	}
	return out, nil
}

// Command record saves answers of a real Beszel hub as test data, without
// anything private in them.
//
//	go run ./tools/record
//
// It reads the sign-in from .env itself. Only fields listed in scrub.go are
// kept, and every name, address and ID is replaced in memory before anything is
// written. It never prints an answer, and errors name fields, not their values.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func main() {
	env := flag.String("env", ".env", "file with the DAEMONVILLAGE_BESZEL_ settings")
	out := flag.String("out", "internal/adapter/beszel/testdata/recorded.json", "file to write")
	flag.Parse()
	if err := run(*env, *out); err != nil {
		fmt.Fprintln(os.Stderr, "record:", err, "(nothing was written)")
		os.Exit(1)
	}
	fmt.Println("Wrote", *out, "- please read it before you commit it.")
}

func run(env, out string) error {
	set, err := settings(env)
	if err != nil {
		return err
	}
	h := &hub{base: strings.TrimRight(set["URL"], "/"), http: &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	s := newScrubber()
	for _, v := range set {
		s.secret(v)
	}
	if u, err := url.Parse(h.base); err == nil {
		s.secret(u.Hostname())
	}
	if user, domain, ok := strings.Cut(set["EMAIL"], "@"); ok {
		s.secret(user)
		s.secret(domain)
	}
	if err := h.signIn(set["EMAIL"], set["PASSWORD"]); err != nil {
		return err
	}
	s.secret(h.token)
	rec, err := record(h, s)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		return errors.New("cannot encode the result")
	}
	if err := s.check(rec, b); err != nil {
		return err
	}
	if err := os.MkdirAll(out[:max(0, strings.LastIndex(out, "/"))]+"/", 0o755); err != nil {
		return err
	}
	return os.WriteFile(out, append(b, '\n'), 0o644)
}

// settings reads KEY=value lines, as a shell would.
func settings(path string) (map[string]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("cannot read the settings file")
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "export "), "=")
		if name, ours := strings.CutPrefix(k, "DAEMONVILLAGE_BESZEL_"); ok && ours {
			v = strings.TrimSpace(v)
			if len(v) > 1 && (v[0] == '\'' || v[0] == '"') && v[len(v)-1] == v[0] {
				v = v[1 : len(v)-1]
			}
			out[name] = v
		}
	}
	for _, k := range []string{"URL", "EMAIL", "PASSWORD"} {
		if out[k] == "" {
			return nil, fmt.Errorf("the settings file has no DAEMONVILLAGE_BESZEL_%s", k)
		}
	}
	return out, nil
}

// hub sends one POST, to sign in, and otherwise only GET.
type hub struct {
	base, token string
	http        *http.Client
}

func (h *hub) signIn(email, password string) error {
	body, _ := json.Marshal(map[string]string{"identity": email, "password": password})
	req, err := http.NewRequest(http.MethodPost, h.base+"/api/collections/users/auth-with-password", bytes.NewReader(body))
	if err != nil {
		return errors.New("sign-in: the address is not valid")
	}
	req.Header.Set("Content-Type", "application/json")
	m, err := h.do(req, "sign-in")
	if err != nil {
		return err
	}
	h.token, _ = m["token"].(string)
	if h.token == "" {
		return errors.New("sign-in: no token in the answer")
	}
	return nil
}

func (h *hub) get(what, path string, q url.Values) (map[string]any, error) {
	req, err := http.NewRequest(http.MethodGet, h.base+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("%s: the address is not valid", what)
	}
	req.Header.Set("Authorization", h.token)
	return h.do(req, what)
}

func (h *hub) do(req *http.Request, what string) (map[string]any, error) {
	res, err := h.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: no answer", what) // the error itself holds the address
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", what, res.StatusCode)
	}
	return decode(io.LimitReader(res.Body, 16<<20), what)
}

func decode(r io.Reader, what string) (map[string]any, error) {
	d := json.NewDecoder(r)
	d.UseNumber() // keep numbers exactly as they were sent
	var m map[string]any
	if err := d.Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: unreadable answer", what)
	}
	return m, nil
}

func (h *hub) items(collection string, q url.Values) ([]map[string]any, error) {
	m, err := h.get(collection, "/api/collections/"+collection+"/records", q)
	if err != nil {
		return nil, err
	}
	rows, _ := m["items"].([]any)
	var out []map[string]any
	for _, r := range rows {
		if row, ok := r.(map[string]any); ok {
			out = append(out, row)
		}
	}
	return out, nil
}

// recording is what the replay test reads.
type recording struct {
	Info       any   `json:"info"`
	Systems    []any `json:"systems"`
	Memory     []any `json:"system_details"`
	Containers []any `json:"containers"`
	// By container ID. The hub sends them as text inside its answer.
	Details map[string]any `json:"details"`
	// By system ID, then by span, in the order that was asked for.
	Stats map[string]map[string][]any `json:"system_stats"`
}

func record(h *hub, s *scrubber) (*recording, error) {
	rec := &recording{Details: map[string]any{}, Stats: map[string]map[string][]any{}}
	info, err := h.get("hub info", "/api/beszel/info", nil)
	if err != nil {
		return nil, err
	}
	raw := map[string][]map[string]any{}
	for _, name := range []string{"systems", "system_details", "containers"} {
		if raw[name], err = h.items(name, url.Values{"perPage": {"200"}, "sort": {"id"}}); err != nil {
			return nil, err
		}
	}
	if len(raw["systems"]) == 0 {
		return nil, errors.New("this user sees no systems")
	}
	if err := s.newest(raw["systems"]); err != nil {
		return nil, err
	}
	keep := func(to *[]any, what string, rows []map[string]any, r object) error {
		for _, row := range rows {
			v, err := s.apply(what, row, r)
			if err != nil {
				return err
			}
			*to = append(*to, v)
		}
		return nil
	}
	if rec.Info, err = s.apply("info", info, infoRule); err != nil {
		return nil, err
	}
	if err := errors.Join(
		keep(&rec.Systems, "systems", raw["systems"], systemRule),
		keep(&rec.Memory, "system_details", raw["system_details"], memoryRule),
		keep(&rec.Containers, "containers", raw["containers"], containerRule),
	); err != nil {
		return nil, err
	}
	for i, row := range raw["containers"] {
		id, _ := row["id"].(string)
		system, _ := row["system"].(string)
		m, err := h.get("container details", "/api/beszel/containers/info", url.Values{"system": {system}, "container": {id}})
		if err != nil {
			return nil, err
		}
		text, _ := m["info"].(string)
		d, err := decode(strings.NewReader(text), "container details")
		if err != nil {
			return nil, err
		}
		v, err := s.apply("details", d, detailRule)
		if err != nil {
			return nil, err
		}
		rec.Details[rec.Containers[i].(map[string]any)["id"].(string)] = v
	}
	for i, row := range raw["systems"] {
		id, _ := row["id"].(string)
		spans := map[string][]any{}
		for span, ask := range map[string][2]string{"1m": {"-created", "1"}, "480m": {"created", "3"}} {
			rows, err := h.items("system_stats", url.Values{
				"perPage": {ask[1]}, "sort": {ask[0]}, "filter": {"system='" + id + "' && type='" + span + "'"},
			})
			if err != nil {
				return nil, err
			}
			list := []any{}
			if err := keep(&list, "system_stats", rows, statsRule); err != nil {
				return nil, err
			}
			spans[span] = list
		}
		rec.Stats[rec.Systems[i].(map[string]any)["id"].(string)] = spans
	}
	return rec, nil
}

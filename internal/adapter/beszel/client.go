package beszel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxBody = 8 << 20

// statusError carries only a path and a code. Response bodies are never put in
// errors, because errors are logged.
type statusError struct {
	what string
	code int
}

func (e *statusError) Error() string { return fmt.Sprintf("%s: HTTP %d", e.what, e.code) }

func hasStatus(err error, code int) bool {
	var s *statusError
	return errors.As(err, &s) && s.code == code
}

// client talks to a Beszel hub. Sign-in is its only POST; all else is GET.
type client struct {
	base            string
	email, password string
	http            *http.Client
	now             func() time.Time

	token    string
	role     string
	retryAt  time.Time
	failures int
	// skew is how far our clock is ahead of the hub's, from its Date header.
	skew time.Duration
}

func newClient(rawURL, email, password string, now func() time.Time) (*client, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("beszel: the address must look like https://beszel.example.com")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("beszel: the address must not contain a sign-in, query or fragment")
	}
	if email == "" || password == "" {
		return nil, errors.New("beszel: email and password are required")
	}
	return &client{
		base: strings.TrimRight(u.String(), "/"), email: email, password: password, now: now,
		http: &http.Client{
			// Following a redirect could send the password or token elsewhere.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (c *client) do(req *http.Request, what string, out any) error {
	res, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("%s: %w", what, err)
	}
	defer res.Body.Close()
	if what == "hub info" {
		if at, err := http.ParseTime(res.Header.Get("Date")); err == nil {
			c.skew = c.now().Sub(at)
		}
	}
	if res.StatusCode != http.StatusOK {
		return &statusError{what, res.StatusCode}
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(out); err != nil {
		return fmt.Errorf("%s: unreadable answer", what)
	}
	return nil
}

func (c *client) signIn(ctx context.Context) error {
	if wait := c.retryAt.Sub(c.now()); wait > 0 {
		return fmt.Errorf("sign-in failed earlier; next try in %s", wait.Round(time.Second))
	}
	body, err := json.Marshal(map[string]string{"identity": c.email, "password": c.password})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.base+"/api/collections/users/auth-with-password", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	var out struct {
		Token  string `json:"token"`
		Record struct {
			Role string `json:"role"`
		} `json:"record"`
	}
	err = c.do(req, "sign-in", &out)
	if err == nil && out.Token == "" {
		err = errors.New("sign-in: no token in the answer")
	}
	if err != nil {
		// Beszel allows 10 sign-ins a minute, shared by everyone at this address.
		c.failures++
		c.retryAt = c.now().Add(min(10*time.Minute, 30*time.Second<<min(c.failures-1, 5)))
		switch {
		case hasStatus(err, http.StatusBadRequest):
			return fmt.Errorf("%w (wrong email or password?)", err)
		case hasStatus(err, http.StatusUnauthorized):
			return fmt.Errorf("%w (does this user need a second factor?)", err)
		case hasStatus(err, http.StatusForbidden):
			return fmt.Errorf("%w (is password sign-in turned off?)", err)
		}
		return err
	}
	c.token, c.role, c.failures, c.retryAt = out.Token, out.Record.Role, 0, time.Time{}
	return nil
}

func (c *client) get(ctx context.Context, what, path string, query url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", c.token)
	return c.do(req, what, out)
}

// connect makes sure the token works and returns the hub's version.
//
// PocketBase answers list requests with an empty list, not an error, when a
// token has expired. Asking this protected route first is what stops an
// expired token from looking like a homelab with no containers.
func (c *client) connect(ctx context.Context) (version string, err error) {
	var out struct {
		Version string `json:"v"`
	}
	ask := func() error { return c.get(ctx, "hub info", "/api/beszel/info", nil, &out) }
	if c.token != "" {
		if err = ask(); err == nil || !hasStatus(err, http.StatusUnauthorized) {
			return out.Version, err
		}
		c.token = ""
	}
	if err = c.signIn(ctx); err != nil {
		return "", err
	}
	err = ask()
	return out.Version, err
}

// list reads every page of a collection.
func list[T any](ctx context.Context, c *client, collection, fields string) ([]T, error) {
	const perPage = 200
	var all []T
	for page := 1; ; page++ {
		var out struct {
			Items []T `json:"items"`
		}
		q := url.Values{
			"page": {fmt.Sprint(page)}, "perPage": {fmt.Sprint(perPage)},
			"skipTotal": {"1"}, "sort": {"id"}, "fields": {fields},
		}
		if err := c.get(ctx, collection, "/api/collections/"+collection+"/records", q, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Items...)
		if len(out.Items) < perPage {
			return all, nil
		}
	}
}

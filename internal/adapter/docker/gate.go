package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const maxBody = 16 << 20

// The only requests this program can send to Docker. The proxy in
// compose.docker.example.yaml allows the same paths; a test compares them.
const allowedPath = `/containers/(json|[0-9a-f]{64}/(json|stats))`

var allowed = regexp.MustCompile(`^` + allowedPath + `$`)

const (
	listQuery  = "all=1"
	statsQuery = "stream=false&one-shot=true"
)

// errRefused means a request never left this program.
var errRefused = errors.New("refused: Daemon Village only reads from Docker")

// gate is the only way to Docker. Whatever the rest of the program asks for,
// anything but the reads above stops here, before a connection is made.
type gate struct {
	host string
	next http.RoundTripper
}

func (g gate) RoundTrip(r *http.Request) (*http.Response, error) {
	if !g.permits(r) {
		if r.Body != nil {
			r.Body.Close()
		}
		return nil, errRefused
	}
	return g.next.RoundTrip(r)
}

func (g gate) permits(r *http.Request) bool {
	u := r.URL
	if r.Method != http.MethodGet || r.Body != nil && r.Body != http.NoBody || len(r.Header) > 0 || len(r.Trailer) > 0 {
		return false
	}
	if u.Host != g.host || r.Host != "" && r.Host != g.host || u.Opaque != "" || u.RawPath != "" || u.User != nil || !allowed.MatchString(u.Path) {
		return false
	}
	switch {
	case u.Path == "/containers/json":
		return u.RawQuery == listQuery
	case strings.HasSuffix(u.Path, "/stats"):
		return u.RawQuery == statsQuery
	}
	return u.RawQuery == ""
}

type statusError struct {
	what string
	code int
}

func (e *statusError) Error() string {
	hint := ""
	if e.code == http.StatusForbidden || e.code == http.StatusMethodNotAllowed {
		hint = " (blocked by the proxy; compare its rules with compose.docker.example.yaml)"
	}
	return fmt.Sprintf("%s: HTTP %d%s", e.what, e.code, hint)
}

func hasStatus(err error, code int) bool {
	var s *statusError
	return errors.As(err, &s) && s.code == code
}

type client struct {
	base string
	raw  bool // a socket, with no proxy in between
	http *http.Client
}

func newClient(address string) (*client, error) {
	bad := errors.New("docker: the address must look like tcp://docker-proxy:2375 or unix:///var/run/docker.sock")
	u, err := url.Parse(address)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, bad
	}
	c := &client{}
	// No proxy settings from the environment, and no redirects: either could
	// carry requests somewhere else.
	t := &http.Transport{MaxIdleConnsPerHost: workers, DisableCompression: true}
	scheme, host := "http", u.Host
	switch u.Scheme {
	case "unix":
		if u.Host != "" || !strings.HasPrefix(u.Path, "/") {
			return nil, bad
		}
		path := u.Path
		t.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", path)
		}
		c.raw, host = true, "docker"
	case "tcp", "http", "https":
		if u.Host == "" || strings.Trim(u.Path, "/") != "" {
			return nil, bad
		}
		if u.Scheme == "https" {
			scheme = "https"
		}
	default:
		return nil, bad
	}
	c.base = scheme + "://" + host
	c.http = &http.Client{
		Transport:     gate{host, t},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c, nil
}

// get never puts Docker's answer in an error, because errors are logged.
func (c *client) get(ctx context.Context, what, path, query string) ([]byte, error) {
	if query != "" {
		path += "?" + query
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: bad request", what)
	}
	res, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, &statusError{what, res.StatusCode}
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return b, nil
}

func decode(what string, b []byte, out any) error {
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("%s: unreadable answer", what)
	}
	return nil
}

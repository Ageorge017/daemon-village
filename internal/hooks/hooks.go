package hooks

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"daemon-village/internal/activity"
)

const (
	MinToken   = 32
	maxBody    = 512 << 10
	perMinute  = 60 // messages from one source
	wrongGoes  = 10 // wrong tokens from one address before it has to wait
	waitAfter  = time.Minute
	maxCallers = 1000
)

// Source is an app that may send messages.
type Source struct {
	Name    string
	Actor   string // its container
	Token   string
	Mapping *Mapping
}

// Receiver is the web server for webhooks. It has a port of its own, so that a
// reverse proxy in front of the village never reaches it.
type Receiver struct {
	sources map[string]*source
	emit    func(activity.Event)
	now     func() time.Time

	mu      sync.Mutex
	callers map[string]*caller
}

type source struct {
	Source
	token    [32]byte // hashed, so comparing takes the same time for any length
	left     float64
	filled   time.Time
	puzzled  bool // it sent something that no rule fits
	flooding bool
}

type caller struct {
	wrong int
	since time.Time
}

func New(sources []Source, emit func(activity.Event), now func() time.Time) *Receiver {
	r := &Receiver{sources: map[string]*source{}, emit: emit, now: now, callers: map[string]*caller{}}
	for _, s := range sources {
		r.sources[s.Name] = &source{Source: s, token: sha256.Sum256([]byte(s.Token)), left: perMinute, filled: now()}
	}
	return r
}

func (r *Receiver) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /hooks/{source}", r.receive)
	return mux
}

// receive answers in few words, and the log never repeats what was sent.
func (r *Receiver) receive(w http.ResponseWriter, q *http.Request) {
	from, _, err := net.SplitHostPort(q.RemoteAddr)
	if err != nil {
		from = q.RemoteAddr
	}
	s := r.sources[q.PathValue("source")]
	if !r.admit(s, from, tokenOf(q)) {
		http.Error(w, "wrong source or token", http.StatusUnauthorized)
		return
	}
	if !r.allow(s) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "too many messages", http.StatusTooManyRequests)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, q.Body, maxBody))
	if err != nil {
		if big := new(http.MaxBytesError); errors.As(err, &big) {
			log.Printf("hooks: %s sent a message that is too large", s.Name)
			http.Error(w, "too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "unreadable", http.StatusBadRequest)
		return
	}
	e, known, err := s.Mapping.Read(body)
	if err != nil {
		log.Printf("hooks: %s sent something that is %v", s.Name, err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
	if !known {
		r.mu.Lock()
		first := !s.puzzled
		s.puzzled = true
		r.mu.Unlock()
		if first {
			log.Printf("hooks: %s sends messages that its mapping has no rule for; they are ignored", s.Name)
		}
		return
	}
	e.Source, e.Actor = s.Name, s.Actor
	log.Printf("hooks: %s reports %s", s.Name, e.Type)
	r.emit(e)
}

// admit checks the token. An address that keeps guessing has to wait, even if
// it then guesses right.
func (r *Receiver) admit(s *source, from, token string) bool {
	given := sha256.Sum256([]byte(token))
	want := given
	if s != nil {
		want = s.token
	}
	right := subtle.ConstantTimeCompare(given[:], want[:]) == 1 && s != nil && token != ""

	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	c := r.callers[from]
	if c != nil && now.Sub(c.since) >= waitAfter {
		delete(r.callers, from)
		c = nil
	}
	if c != nil && c.wrong >= wrongGoes {
		return false
	}
	if right {
		return true
	}
	if c == nil {
		if len(r.callers) >= maxCallers {
			clear(r.callers)
		}
		c = &caller{since: now}
		r.callers[from] = c
		log.Printf("hooks: refused a message from %s: wrong source or token", from)
	}
	c.wrong++
	if c.wrong == wrongGoes {
		c.since = now
		log.Printf("hooks: %s sent %d wrong tokens and has to wait a minute", from, wrongGoes)
	}
	return false
}

func (r *Receiver) allow(s *source) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	s.left = min(perMinute, s.left+now.Sub(s.filled).Seconds()*perMinute/60)
	s.filled = now
	if s.left < 1 {
		if !s.flooding {
			log.Printf("hooks: %s sends more than %d messages a minute; the rest is refused", s.Name, perMinute)
		}
		s.flooding = true
		return false
	}
	s.flooding = false
	s.left--
	return true
}

// tokenOf reads the token from a password or a header. It is never accepted in
// the address, because addresses end up in logs.
func tokenOf(q *http.Request) string {
	if _, password, ok := q.BasicAuth(); ok {
		return password
	}
	if t := q.Header.Get("X-Daemon-Village-Token"); t != "" {
		return t
	}
	h := strings.TrimSpace(q.Header.Get("Authorization"))
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return h // some apps send the header just as it was typed
}

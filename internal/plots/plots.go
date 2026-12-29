// Package plots remembers which plot of land each villager lives on, so that
// nobody moves when a container is added, updated or removed.
package plots

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"daemon-village/internal/keep"
	"daemon-village/internal/model"
)

const (
	fileName   = "plots.json"
	fileFormat = 1
	// A plot stays reserved this long, so updating a container keeps its home.
	reserved = 7 * 24 * time.Hour
)

type resident struct {
	Plot   int   `json:"plot"`
	GoneMs int64 `json:"goneMs,omitempty"` // when it was last lost; 0 while it is there
}

type register struct {
	Format int                             `json:"format"`
	Hosts  map[string]map[string]*resident `json:"hosts"` // by host ID, then name
}

type Plots struct {
	path string // empty: memory only

	mu       sync.Mutex
	reg      register
	saveFail bool
}

// Open reads the register kept in dir. Like the quest log, it never fails.
func Open(dir string) *Plots {
	p := &Plots{reg: register{Format: fileFormat, Hosts: map[string]map[string]*resident{}}}
	if dir == "" {
		return p
	}
	p.path = filepath.Join(dir, fileName)
	b, err := os.ReadFile(p.path)
	if os.IsNotExist(err) {
		return p
	}
	if err != nil {
		log.Printf("plots: starting empty: %v", err)
		return p
	}
	var old register
	if err := json.Unmarshal(b, &old); err != nil || !old.sound() {
		aside := fmt.Sprintf("%s.damaged-%d", p.path, time.Now().Unix())
		log.Printf("plots: unreadable, so villagers may move; the old file is kept as %s", aside)
		if err := os.Rename(p.path, aside); err != nil {
			log.Printf("plots: %v", err)
		}
		return p
	}
	p.reg = old
	return p
}

// sound is false if two villagers share a plot or an entry makes no sense.
func (r register) sound() bool {
	if r.Format != fileFormat || r.Hosts == nil {
		return false
	}
	for _, h := range r.Hosts {
		taken := map[int]bool{}
		for _, x := range h {
			if x == nil || x.Plot < 0 || x.Plot > 100_000 || taken[x.Plot] {
				return false
			}
			taken[x.Plot] = true
		}
		if h == nil {
			return false
		}
	}
	return true
}

// Remembers says if a container lived on a host, and if it was there recently.
func (p *Plots) Remembers(hostID, name string, now time.Time) (known, recent bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	x := p.reg.Hosts[hostID][name]
	if x == nil {
		return false, false
	}
	return true, x.GoneMs == 0 || now.UnixMilli()-x.GoneMs < reserved.Milliseconds()
}

// Assign gives every villager its plot: the one it had, or the first free one.
func (p *Plots) Assign(villages []model.Village, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	changed := false
	for _, v := range villages {
		h := p.reg.Hosts[v.HostID]
		if h == nil {
			h = map[string]*resident{}
			p.reg.Hosts[v.HostID] = h
		}
		taken := map[int]bool{}
		for _, x := range h {
			taken[x.Plot] = true
		}
		free := 0
		here := map[string]bool{}
		for i := range v.Villagers {
			x := &v.Villagers[i]
			key := x.Name
			if here[key] {
				key = x.ID // two containers with one name
			}
			here[key] = true
			r := h[key]
			if r == nil {
				for taken[free] {
					free++
				}
				r = &resident{Plot: free}
				taken[free] = true
				h[key] = r
				changed = true
			}
			if x.Missing && r.GoneMs == 0 {
				r.GoneMs = now.UnixMilli()
				changed = true
			} else if !x.Missing && r.GoneMs != 0 {
				r.GoneMs = 0
				changed = true
			}
			x.Plot = r.Plot
		}
		for name, r := range h {
			switch {
			case here[name]:
			case r.GoneMs == 0:
				r.GoneMs = now.UnixMilli()
				changed = true
			case now.UnixMilli()-r.GoneMs >= reserved.Milliseconds():
				delete(h, name)
				changed = true
			}
		}
	}
	if changed && p.path != "" {
		p.save()
	}
}

func (p *Plots) save() {
	b, err := json.Marshal(p.reg)
	if err == nil {
		err = keep.Write(p.path, b)
	}
	if err != nil && !p.saveFail {
		log.Printf("plots: cannot save, so villagers may move after a restart: %v", err)
	}
	p.saveFail = err != nil
}

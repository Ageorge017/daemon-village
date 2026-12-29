package beszel

import (
	"context"
	"errors"
	"log"
	"net/url"
	"time"

	"daemon-village/internal/model"
)

const (
	gib         = 1 << 30
	diskBudget  = 3 * time.Second
	historyFrom = 24 * time.Hour // a shorter history says little
	historyLife = 6 * time.Hour  // before asking again
)

// usage is one filesystem in Beszel's statistics, in GiB.
type usage struct {
	Total float64 `json:"d"`
	Used  float64 `json:"du"`
}

type statsRow struct {
	Created string `json:"created"`
	Stats   struct {
		usage
		Extra map[string]usage `json:"efs"`
	} `json:"stats"`
}

// disks is what the adapter remembers about the filesystems of one host.
type disks struct {
	now     *statsRow  // nil: unknown
	at      string     // the host refresh it belongs to
	history []statsRow // oldest first
	askedAt time.Time
	failed  bool
}

// fetchDisks asks once per host refresh. Failures are tolerated.
func (a *Adapter) fetchDisks(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, diskBudget)
	defer cancel()
	for _, h := range a.hosts {
		if h.row.Status != "up" || h.disks.at == h.row.Updated {
			continue
		}
		rows, err := a.statistics(ctx, h.row.ID, "1m", "-created", "1")
		if err != nil {
			h.disks.now = nil
			if !h.disks.failed {
				log.Printf("beszel: disks are unknown: %v", err)
			}
			h.disks.failed = true
			continue
		}
		h.disks.now, h.disks.at, h.disks.failed = &rows[0], h.row.Updated, false
		if len(rows[0].Stats.Extra) > 0 && a.c.now().Sub(h.disks.askedAt) > historyLife {
			// Beszel keeps three of these a day for 30 days.
			if old, err := a.statistics(ctx, h.row.ID, "480m", "created", "100"); err == nil {
				h.disks.history = old
			}
			h.disks.askedAt = a.c.now()
		}
	}
}

func (a *Adapter) statistics(ctx context.Context, system, span, sort, count string) ([]statsRow, error) {
	for _, c := range system {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return nil, errors.New("system statistics: unexpected system id")
		}
	}
	var out struct {
		Items []statsRow `json:"items"`
	}
	q := url.Values{
		"perPage": {count}, "skipTotal": {"1"}, "sort": {sort}, "fields": {"created,stats"},
		"filter": {"system='" + system + "' && type='" + span + "'"},
	}
	if err := a.c.get(ctx, "system statistics", "/api/collections/system_stats/records", q, &out); err != nil {
		return nil, err
	}
	if len(out.Items) == 0 {
		return nil, errors.New("system statistics: none yet")
	}
	return out.Items, nil
}

func (h *host) facts() *model.HostFacts {
	f := &model.HostFacts{CPUPercent: h.row.Info.CPU, MemPercent: h.row.Info.Memory}
	if s := h.row.Info.Uptime; s > 0 {
		up := time.Duration(s) * time.Second
		f.Uptime = &up
	}
	now := h.disks.now
	if now == nil {
		return f
	}
	bytes := func(u usage) model.Disk {
		return model.Disk{Used: uint64(max(0, u.Used) * gib), Total: uint64(max(0, u.Total) * gib)}
	}
	if now.Stats.Total > 0 {
		d := bytes(now.Stats.usage)
		f.Disk = &d
	}
	f.Disks = map[string]model.Disk{}
	for name, u := range now.Stats.Extra {
		d := bytes(u)
		for _, old := range h.disks.history {
			was := old.Stats.Extra[name]
			if was.Total <= 0 {
				continue // not there yet
			}
			from, err1 := time.Parse(pbTime, old.Created)
			to, err2 := time.Parse(pbTime, now.Created)
			if err1 == nil && err2 == nil && to.Sub(from) >= historyFrom {
				d.Then, d.Days = bytes(was).Used, int(to.Sub(from).Hours()/24+.5)
			}
			break
		}
		f.Disks[name] = d
	}
	return f
}

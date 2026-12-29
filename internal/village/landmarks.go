package village

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"daemon-village/internal/model"
	"daemon-village/internal/storage"
)

const (
	hallName = "Town hall"
	// AlarmAfter is how long silence may last before it counts as trouble. The
	// browser uses the same time when it loses this server.
	AlarmAfter = time.Minute
	margin     = 2.0 // points below a threshold before a level ends
	maxSlots   = 10
)

var (
	thresholds = []float64{80, 90, 95}
	levels     = []model.Level{model.LevelNormal, model.LevelWarning, model.LevelHigh, model.LevelCritical}
)

// LandmarkConfig is one entry of "landmarks" in village.json.
type LandmarkConfig struct {
	Type         model.LandmarkType `json:"type"`
	Name         string             `json:"name"`
	Neighborhood string             `json:"neighborhood"` // the system's name
	Art          string             `json:"art"`
	Source       struct {
		Beszel     string `json:"beszel"`
		Path       string `json:"path"`
		Filesystem string `json:"filesystem"`
	} `json:"source"`
	Position struct {
		Side string `json:"side"`
		Slot int    `json:"slot"`
		Bank string `json:"bank"` // "far" puts it across a river
	} `json:"position"`
}

// PathKey tells apart two landmarks that expect different things of one folder.
func (l LandmarkConfig) PathKey() string {
	return l.Source.Path + "\n" + cmp.Or(l.Source.Filesystem, storage.Network)
}

func checkLandmarks(all []LandmarkConfig) error {
	taken := map[string]bool{}
	for i, l := range all {
		bad := func(format string, args ...any) error {
			return fmt.Errorf("config: landmarks[%d]: %s", i, fmt.Sprintf(format, args...))
		}
		switch l.Type {
		case model.LandmarkHost:
			if l.Source.Beszel != "" || l.Source.Path != "" || l.Source.Filesystem != "" {
				return bad("a host needs no source")
			}
			if taken[l.Neighborhood+"\nhost"] {
				return bad("%s already has a host landmark", l.Neighborhood)
			}
			taken[l.Neighborhood+"\nhost"] = true
		case model.LandmarkStorage:
			if l.Source.Beszel == "" && l.Source.Path == "" {
				return bad("source needs beszel, path or both")
			}
			if p := l.Source.Path; p != "" && !strings.HasPrefix(p, "/") {
				return bad("source.path must begin with /")
			}
			if f := l.Source.Filesystem; f != "" && !storage.KnownFilesystem(f) {
				return bad("source.filesystem must be network, disk or a type such as nfs, not %q", f)
			}
		default:
			return bad("type must be host or storage, not %q", l.Type)
		}
		if l.Name == "" || l.Neighborhood == "" {
			return bad("name and neighborhood are required")
		}
		if taken[l.Neighborhood+"\nname "+l.Name] {
			return bad("the name %q is used twice in %s", l.Name, l.Neighborhood)
		}
		taken[l.Neighborhood+"\nname "+l.Name] = true
		p := l.Position
		if p.Side != "" && p.Side != "left" && p.Side != "right" {
			return bad("position.side must be left or right, not %q", p.Side)
		}
		if p.Bank != "" && p.Bank != "near" && p.Bank != "far" {
			return bad("position.bank must be near or far, not %q", p.Bank)
		}
		if p.Slot < 0 || p.Slot > maxSlots {
			return bad("position.slot must be 1 to %d", maxSlots)
		}
		if p.Slot > 0 {
			at := fmt.Sprintf("%s\n%s %s %d", l.Neighborhood, cmp.Or(p.Side, "left"), cmp.Or(p.Bank, "near"), p.Slot)
			if taken[at] {
				return bad("position: another landmark already stands there")
			}
			taken[at] = true
		}
	}
	return nil
}

// Levels remembers the last level of each storage, so that one which hovers
// around a threshold does not flicker.
type Levels struct {
	mu   sync.Mutex
	last map[string]int
}

func (l *Levels) level(id string, percent float64) model.Level {
	n := 0
	for n < len(thresholds) && percent >= thresholds[n] {
		n++
	}
	if l == nil {
		return levels[n]
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = map[string]int{}
	}
	for was := l.last[id]; was > n; was-- {
		if percent >= thresholds[was-1]-margin {
			n = was
			break
		}
	}
	l.last[id] = n
	return levels[n]
}

// Extra is what landmarks need to know besides the hosts.
type Extra struct {
	Paths  map[string]storage.Reading // by PathKey
	Levels *Levels
	// Silent is how long the source has failed to answer, or zero.
	Silent time.Duration
	Source string // its name
}

// AddLandmarks puts the buildings into villages, which come from hosts in the
// same order. It also marks villages stale when the source is silent.
func AddLandmarks(villages []model.Village, hosts []model.HostObservation, cfg Config, x Extra, now time.Time) {
	for i, h := range hosts {
		v := &villages[i]
		if x.Silent > 0 {
			v.Stale = true
		}
		v.Paused = h.Status == model.HostPaused && x.Silent == 0
		var mine []LandmarkConfig
		hall := LandmarkConfig{Type: model.LandmarkHost, Name: hallName}
		for _, l := range cfg.Landmarks {
			if l.Neighborhood != h.Name && l.Neighborhood != h.ID {
				continue
			}
			if l.Type == model.LandmarkHost {
				hall = l
			} else {
				mine = append(mine, l)
			}
		}
		mine = append([]LandmarkConfig{hall}, mine...)
		settle(mine)
		v.Landmarks = []model.Landmark{}
		for _, l := range mine {
			m := model.Landmark{ID: h.ID + "/landmark/" + l.Name, Type: l.Type, Name: l.Name, Art: l.Art, Side: l.Position.Side, Bank: l.Position.Bank, Slot: l.Position.Slot}
			if l.Type == model.LandmarkHost {
				m.Art = cmp.Or(m.Art, "town-hall")
				describeHost(&m, h, v.Stale, cfg, x, now)
			} else {
				m.Art = cmp.Or(m.Art, "warehouse")
				describeStorage(&m, l, h, v.Stale, x)
			}
			v.Landmarks = append(v.Landmarks, m)
		}
	}
}

// settle gives a place to landmarks that did not choose one.
func settle(all []LandmarkConfig) {
	taken := map[string]bool{}
	at := func(l LandmarkConfig) string { return fmt.Sprint(l.Position.Side, l.Position.Bank, l.Position.Slot) }
	for i := range all {
		all[i].Position.Side = cmp.Or(all[i].Position.Side, "left")
		all[i].Position.Bank = cmp.Or(all[i].Position.Bank, "near")
		if all[i].Position.Slot > 0 {
			taken[at(all[i])] = true
		}
	}
	for i := range all {
		if all[i].Position.Slot > 0 {
			continue
		}
		for all[i].Position.Slot = 1; taken[at(all[i])]; {
			all[i].Position.Slot++
		}
		taken[at(all[i])] = true
	}
}

func describeHost(m *model.Landmark, h model.HostObservation, stale bool, cfg Config, x Extra, now time.Time) {
	m.Source = x.Source
	age := now.Sub(h.ObservedAt)
	late := age - time.Duration(cfg.StaleAfterSeconds)*time.Second
	switch {
	case x.Silent > 0 && h.Direct:
		m.Condition, m.Level, m.Reason = model.ConditionDown, model.LevelCritical, "Docker does not answer"
	case x.Silent > 0:
		m.Condition, m.Level = model.ConditionLost, model.LevelUnknown
		m.Reason = "No news from " + x.Source + ", so this host may be down"
		if x.Silent >= AlarmAfter {
			m.Level = model.LevelCritical
		}
	case h.Status == model.HostPaused:
		m.Condition, m.Level, m.Reason = model.ConditionPaused, model.LevelUnknown, "Not being watched at the moment"
	case !h.Reachable:
		m.Condition, m.Level, m.Reason = model.ConditionDown, model.LevelCritical, "The host is down"
	case stale:
		m.Condition, m.Level, m.Reason = model.ConditionLost, model.LevelUnknown, "No fresh data from this host"
		if late >= AlarmAfter {
			m.Level = model.LevelCritical
		}
	default:
		m.Condition, m.Level, m.Reason = model.ConditionUp, model.LevelNormal, "The host is up"
	}
	f := h.Facts
	if f == nil {
		return
	}
	if f.Disk != nil && f.Disk.Total > 0 {
		fill(m, *f.Disk)
	}
	if m.Condition == model.ConditionUp {
		m.CPUPercent, m.MemoryPercent = f.CPUPercent, f.MemPercent
		if f.Uptime != nil {
			s := int64((*f.Uptime + max(0, age)).Seconds())
			m.UptimeSeconds = &s
		}
	}
}

func describeStorage(m *model.Landmark, l LandmarkConfig, h model.HostObservation, stale bool, x Extra) {
	m.Condition, m.Level = model.ConditionBoarded, model.LevelUnknown
	if want := l.Source.Beszel; want != "" {
		m.Source = fmt.Sprintf("Beszel disk %q", want)
		if stale || h.Facts == nil || h.Facts.Disks == nil {
			m.Condition, m.Reason = model.ConditionLost, "No news about this storage"
		} else if d, problem := findDisk(h.Facts, want); problem != "" {
			m.Reason = problem
			m.Hint = "Mount the share on the host, then restart the Beszel agent."
		} else {
			fill(m, d)
			judge(m, x.Levels)
			return
		}
	}
	if l.Source.Path == "" {
		return
	}
	r, ok := x.Paths[l.PathKey()]
	switch {
	case !ok && m.Reason == "":
		m.Condition, m.Reason = model.ConditionLost, "Not measured yet"
	case ok && r.Problem == "":
		m.Source, m.Hint = "Folder "+l.Source.Path+" ("+r.Type+")", ""
		fill(m, model.Disk{Used: r.Used, Total: r.Total})
		judge(m, x.Levels)
	case ok && l.Source.Beszel == "":
		m.Source, m.Condition, m.Reason = "Folder "+l.Source.Path, model.ConditionBoarded, r.Problem
		m.Hint = "Mount the share on the host, then restart Daemon Village."
	}
}

func fill(m *model.Landmark, d model.Disk) {
	p := float64(d.Used) / float64(d.Total) * 100
	m.Percent, m.UsedBytes, m.TotalBytes = &p, &d.Used, &d.Total
	if d.Days > 0 {
		m.Trend = &model.Trend{ChangeBytes: int64(d.Used) - int64(d.Then), Days: d.Days}
	}
}

func judge(m *model.Landmark, l *Levels) {
	m.Condition, m.Level = model.ConditionInUse, l.level(m.ID, *m.Percent)
	m.Reason = fmt.Sprintf("%.0f%% full", *m.Percent)
}

func findDisk(f *model.HostFacts, want string) (model.Disk, string) {
	for name, d := range f.Disks {
		if !strings.EqualFold(name, want) {
			continue
		}
		if d.Total == 0 {
			return d, "Not mounted? Beszel reports no size"
		}
		if o := f.Disk; o != nil && o.Total > 0 && storage.Same(o.Used, o.Total, d.Used, d.Total) {
			return d, "Not mounted? This is the host's own disk"
		}
		return d, ""
	}
	return model.Disk{}, fmt.Sprintf("Not mounted? Beszel lists no disk called %q", want)
}

// Strangers lists landmarks whose neighborhood does not exist.
func Strangers(cfg Config, hosts []model.HostObservation) (out []string) {
	for _, l := range cfg.Landmarks {
		if !slices.ContainsFunc(hosts, func(h model.HostObservation) bool { return l.Neighborhood == h.Name || l.Neighborhood == h.ID }) {
			out = append(out, fmt.Sprintf("%s (in %q)", l.Name, l.Neighborhood))
		}
	}
	return out
}

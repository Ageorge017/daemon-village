// Package hostinfo reads facts about the machine from /proc. In a container,
// /proc shows the machine and not the container, so no extra rights are needed.
package hostinfo

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"daemon-village/internal/model"
	"daemon-village/internal/storage"
)

type Reader struct {
	dir        string
	idle, busy uint64
}

func New() *Reader { return &Reader{dir: "/proc"} }

// Read returns nil unless this machine has the given amount of memory: a
// Docker engine elsewhere must not be described with facts from here.
func (r *Reader) Read(memTotal *uint64) *model.HostFacts {
	mem := r.fields("meminfo", ":")
	total := first(mem["MemTotal"]) * 1024
	if memTotal == nil || total == 0 || total != *memTotal {
		return nil
	}
	f := &model.HostFacts{}
	if free, ok := mem["MemAvailable"]; ok {
		p := float64(total-min(total, first(free)*1024)) / float64(total) * 100
		f.MemPercent = &p
	}
	if up := strings.Fields(r.file("uptime")); len(up) > 0 {
		if s, err := strconv.ParseFloat(up[0], 64); err == nil {
			d := time.Duration(s) * time.Second
			f.Uptime = &d
		}
	}
	// user nice system idle iowait irq softirq steal
	var idle, busy uint64
	for i, v := range strings.Fields(r.fields("stat", " ")["cpu"]) {
		n, _ := strconv.ParseUint(v, 10, 64)
		if i == 3 || i == 4 {
			idle += n
		} else if i < 8 {
			busy += n
		}
	}
	if r.idle > 0 && idle >= r.idle && busy >= r.busy && idle+busy > r.idle+r.busy {
		p := float64(busy-r.busy) / float64(idle+busy-r.idle-r.busy) * 100
		f.CPUPercent = &p
	}
	r.idle, r.busy = idle, busy
	if used, size, ok := storage.Own(); ok {
		f.Disk = &model.Disk{Used: used, Total: size}
	}
	return f
}

func (r *Reader) file(name string) string {
	b, _ := os.ReadFile(filepath.Join(r.dir, name))
	return string(b)
}

func (r *Reader) fields(name, sep string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(r.file(name), "\n") {
		if k, v, ok := strings.Cut(line, sep); ok {
			out[k] = strings.TrimSpace(v)
		}
	}
	return out
}

func first(s string) uint64 {
	n, _ := strconv.ParseUint(strings.TrimSuffix(s, " kB"), 10, 64)
	return n
}

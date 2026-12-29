// Package adapter defines how container data enters Daemon Village.
package adapter

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"daemon-village/internal/model"
)

// Adapter reads container facts from one source. It must never change
// anything at that source, and must not put credentials in returned errors.
type Adapter interface {
	Name() string
	Observe(ctx context.Context) ([]model.HostObservation, error)
}

// Forcer is implemented by the demo adapter so the dev control can ask for
// facts that lead to a given state. The map is container name to state.
type Forcer interface {
	ObserveForced(ctx context.Context, forced map[string]model.State) ([]model.HostObservation, error)
}

// Downloader is an app whose download queue can be read. Like an adapter, it only
// reads, and never puts credentials in an error.
type Downloader interface {
	Name() string
	Downloads(ctx context.Context) (model.Downloads, error)
}

// Risky is implemented by adapters that can reach their source in an unsafe way.
type Risky interface {
	// RawSocket is true while no proxy guards the Docker socket.
	RawSocket() bool
}

// reportDisks lists the names that a storage landmark can use.
func reportDisks(w io.Writer, f *model.HostFacts) {
	if f == nil || f.Disks == nil {
		return
	}
	names := make([]string, 0, len(f.Disks))
	for n, d := range f.Disks {
		names = append(names, fmt.Sprintf("%q (%d of %d GB)", n, d.Used>>30, d.Total>>30))
	}
	slices.Sort(names)
	if len(names) == 0 {
		names = []string{"none besides the system's own"}
	}
	fmt.Fprintf(w, "  Extra disks: %s\n", strings.Join(names, ", "))
}

// Report prints names and states only, for the --check option.
func Report(w io.Writer, hosts []model.HostObservation, empty string) {
	for _, h := range hosts {
		state := "up"
		if !h.Reachable {
			state = "NOT up; showing the last known containers"
		}
		fmt.Fprintf(w, "\n%s (%s), %d containers\n", h.Name, state, len(h.Containers))
		reportDisks(w, h.Facts)
		if len(h.Containers) == 0 {
			fmt.Fprintln(w, "  "+empty)
		}
		for _, c := range h.Containers {
			facts := []string{string(c.Phase)}
			if c.ExitCode != nil {
				facts = append(facts, fmt.Sprintf("exit code %d", *c.ExitCode))
			}
			if c.Phase == model.PhaseRunning && c.Health != model.HealthNone {
				facts = append(facts, string(c.Health))
			}
			if c.UpdateAvailable != nil && *c.UpdateAvailable {
				facts = append(facts, "update available")
			}
			fmt.Fprintf(w, "  %-28s %s\n", c.Name, strings.Join(facts, ", "))
		}
	}
}

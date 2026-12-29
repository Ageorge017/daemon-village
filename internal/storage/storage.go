// Package storage measures a mounted folder without reading or writing any
// file in it, and notices when the share that belongs there is not mounted.
package storage

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

const patience = 3 * time.Second

// Kinds that village.json can ask for besides an exact type such as "nfs".
const (
	Network = "network"
	Disk    = "disk"
)

var kinds = map[string][]string{
	Network: {"nfs", "smb", "cifs", "fuse", "ceph", "9p", "afs"},
	Disk:    {"ext4", "xfs", "btrfs", "zfs", "f2fs", "bcachefs", "fuse"},
}

// KnownFilesystem reports whether village.json may ask for it.
func KnownFilesystem(name string) bool {
	_, ok := kinds[name]
	return ok || slices.Contains(kinds[Network], name) || slices.Contains(kinds[Disk], name)
}

// Reading is one measurement. If Problem is set, the numbers mean nothing.
type Reading struct {
	Used, Total uint64
	Type        string
	Problem     string
}

// usage is what the system says about a folder.
type usage struct {
	used, total uint64
	kind        string
	device      uint64
}

// Checker measures folders. A share whose server is gone can block a request
// for ever, so each runs on its own and is never started twice.
type Checker struct {
	stat func(path string) (usage, error)
	wait time.Duration
	mu   sync.Mutex
	busy map[string]bool
}

func New() *Checker { return &Checker{stat: stat, wait: patience, busy: map[string]bool{}} }

// Check measures path, which should hold a filesystem of the wanted kind.
func (c *Checker) Check(ctx context.Context, path, want string) Reading {
	c.mu.Lock()
	if c.busy[path] {
		c.mu.Unlock()
		return Reading{Problem: "The storage does not answer"}
	}
	c.busy[path] = true
	c.mu.Unlock()

	done := make(chan Reading, 1)
	go func() {
		r := c.measure(path, want)
		c.mu.Lock()
		delete(c.busy, path)
		c.mu.Unlock()
		done <- r
	}()
	t := time.NewTimer(c.wait)
	defer t.Stop()
	select {
	case r := <-done:
		return r
	case <-t.C:
	case <-ctx.Done():
	}
	return Reading{Problem: "The storage does not answer"}
}

func (c *Checker) measure(path, want string) Reading {
	u, err := c.stat(path)
	if err != nil {
		return Reading{Problem: "The folder " + path + " cannot be read or does not exist"}
	}
	if want == "" {
		want = Network
	}
	ok := kinds[want]
	if ok == nil {
		ok = []string{want}
	}
	if !slices.Contains(ok, u.kind) {
		return Reading{Type: u.kind, Problem: fmt.Sprintf("Not mounted? Found %s, but expected %s", u.kind, describe(want))}
	}
	if u.total == 0 {
		return Reading{Type: u.kind, Problem: "The storage reports no size"}
	}
	if own, err := c.stat("/"); err == nil && (own.device == u.device || Same(own.used, own.total, u.used, u.total)) {
		return Reading{Type: u.kind, Problem: "Not mounted? This is the server's own disk"}
	}
	return Reading{Used: u.used, Total: u.total, Type: u.kind}
}

func describe(want string) string {
	if want == Network {
		return "a network share"
	}
	if want == Disk {
		return "a separate disk"
	}
	return strings.ToUpper(want)
}

// Same tells if two disks are so alike that they must be one and the same.
func Same(usedA, totalA, usedB, totalB uint64) bool {
	near := func(a, b uint64) bool {
		return max(a, b)-min(a, b) <= totalA/500
	}
	return near(totalA, totalB) && near(usedA, usedB)
}

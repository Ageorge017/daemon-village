package storage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const tb = 1 << 40

func TestCheck(t *testing.T) {
	own := usage{used: tb / 4, total: tb, kind: "overlay", device: 1}
	tests := []struct {
		name, want string
		u          usage
		err        error
		problem    string // empty: good
	}{
		{"nfs share", "", usage{3 * tb, 8 * tb, "nfs", 9}, nil, ""},
		{"smb share", Network, usage{3 * tb, 8 * tb, "smb", 9}, nil, ""},
		{"exact type", "nfs", usage{3 * tb, 8 * tb, "nfs", 9}, nil, ""},
		{"other type", "nfs", usage{3 * tb, 8 * tb, "smb", 9}, nil, "expected NFS"},
		{"empty folder on the server", Network, usage{tb / 4, tb, "ext4", 2}, nil, "Found ext4"},
		{"same, asked for a disk", Disk, usage{tb / 4, tb, "ext4", 2}, nil, "own disk"},
		{"same device", Disk, usage{tb / 9, 2 * tb, "ext4", 1}, nil, "own disk"},
		{"separate disk", Disk, usage{tb / 2, tb, "ext4", 3}, nil, ""},
		{"unknown type", Disk, usage{tb / 2, tb, "type 0x1", 3}, nil, "type 0x1"},
		{"no size", Network, usage{0, 0, "nfs", 9}, nil, "no size"},
		{"no folder", Network, usage{}, errors.New("secret reason"), "does not exist"},
	}
	for _, tt := range tests {
		c := New()
		c.stat = func(p string) (usage, error) {
			if p == "/" {
				return own, nil
			}
			return tt.u, tt.err
		}
		r := c.Check(context.Background(), "/nas", tt.want)
		if tt.problem == "" && (r.Problem != "" || r.Total != tt.u.total || r.Used != tt.u.used) {
			t.Errorf("%s: %+v", tt.name, r)
		}
		if tt.problem != "" && (!strings.Contains(r.Problem, tt.problem) || r.Total != 0 || strings.Contains(r.Problem, "secret")) {
			t.Errorf("%s: %+v", tt.name, r)
		}
	}
}

func TestHangingShareRunsOnlyOnce(t *testing.T) {
	calls, release := make(chan bool, 9), make(chan bool)
	c := New()
	c.wait = 20 * time.Millisecond
	c.stat = func(p string) (usage, error) {
		if p == "/nas" {
			calls <- true
			<-release
		}
		return usage{1, uint64(len(p)) * tb, "nfs", uint64(len(p))}, nil
	}
	for range 4 {
		if r := c.Check(context.Background(), "/nas", ""); !strings.Contains(r.Problem, "not answer") {
			t.Errorf("%+v", r)
		}
	}
	if len(calls) != 1 {
		t.Errorf("%d requests pile up", len(calls))
	}
	if r := c.Check(context.Background(), "/other", ""); r.Problem != "" {
		t.Errorf("another share should not wait: %+v", r)
	}
	close(release)
	for i := 0; ; i++ {
		if r := c.Check(context.Background(), "/nas", ""); r.Problem == "" {
			break
		} else if i > 50 {
			t.Fatalf("did not recover: %+v", r)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// The real thing: a plain folder of this machine must never pass for a share.
func TestRealFolder(t *testing.T) {
	if _, _, ok := Own(); !ok {
		t.Skip("not Linux")
	}
	for _, want := range []string{Network, "nfs"} {
		if r := New().Check(context.Background(), t.TempDir(), want); r.Problem == "" {
			t.Errorf("%s: %+v", want, r)
		}
	}
	if r := New().Check(context.Background(), "/", Disk); r.Problem == "" {
		t.Errorf("%+v", r)
	}
}

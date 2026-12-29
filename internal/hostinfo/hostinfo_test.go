package hostinfo

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRead(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("meminfo", "MemTotal:       1000 kB\nMemFree:        100 kB\nMemAvailable:   250 kB\n")
	write("uptime", "90061.50 1234.00\n")
	write("stat", "cpu  100 0 100 700 100 0 0 0 50 0\ncpu0 1 1 1 1\n")
	r := &Reader{dir: dir}
	size, other := uint64(1000*1024), uint64(5)
	if r.Read(nil) != nil || r.Read(&other) != nil {
		t.Error("another machine must not be described")
	}
	f := r.Read(&size)
	if f == nil || *f.MemPercent != 75 || *f.Uptime != 90061*time.Second || f.CPUPercent != nil {
		t.Fatalf("%+v", f)
	}
	write("stat", "cpu  125 0 125 750 200 0 0 0 99 0\n")
	if f := r.Read(&size); *f.CPUPercent != 25 {
		t.Errorf("CPU %v", *f.CPUPercent)
	}
	if (&Reader{dir: "/nowhere"}).Read(&size) != nil {
		t.Error("no /proc, no facts")
	}
}

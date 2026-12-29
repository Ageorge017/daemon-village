package demo

import (
	"context"
	"testing"
	"time"

	"daemon-village/internal/model"
)

func TestScriptRestartsUptime(t *testing.T) {
	jellyfin := containers[1] // idle 45 s, busy 120 s, asleep 45 s
	for _, tt := range []struct {
		at      time.Duration
		state   model.State
		started time.Duration
	}{
		{0, model.StateIdle, -3 * time.Hour},
		{44 * time.Second, model.StateIdle, -3 * time.Hour},
		{45 * time.Second, model.StateBusy, -3 * time.Hour},
		{165 * time.Second, model.StateAsleep, -3 * time.Hour},
		{210 * time.Second, model.StateIdle, 210 * time.Second},
		{430 * time.Second, model.StateIdle, 420 * time.Second},
	} {
		state, started := jellyfin.at(tt.at)
		if state != tt.state || started != tt.started {
			t.Errorf("at %v: got %s since %v, want %s since %v", tt.at, state, started, tt.state, tt.started)
		}
	}
}

func TestStoppedValuesAreUnknown(t *testing.T) {
	hosts, err := New(time.Now).ObserveForced(context.Background(), map[string]model.State{"sabnzbd": model.StateAsleep})
	if err != nil {
		t.Fatal(err)
	}
	if o := hosts[0].Containers[0]; o.CPUPercent != nil || o.MemUsed != nil || o.StartedAt != nil {
		t.Error("a stopped container should not report usage")
	}
}

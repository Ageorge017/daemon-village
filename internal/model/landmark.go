package model

import "time"

// HostStatus is what the source says about a machine.
type HostStatus string

const (
	HostUp     HostStatus = "up"
	HostDown   HostStatus = "down"
	HostPaused HostStatus = "paused" // on purpose, or not connected yet
)

// Disk holds bytes.
type Disk struct {
	Used, Total uint64
	// Then is how much was used Days ago. Zero days means no history.
	Then uint64
	Days int
}

// HostFacts describe a machine. Nil means unknown.
type HostFacts struct {
	CPUPercent, MemPercent *float64
	Uptime                 *time.Duration // when the host was observed
	Disk                   *Disk          // the system's own
	// Disks are the others, by name. Nil means that the source could not say,
	// which is not the same as a disk that is gone.
	Disks map[string]Disk
}

type LandmarkType string

const (
	LandmarkHost    LandmarkType = "host"
	LandmarkStorage LandmarkType = "storage"
)

// Level says how bad things are, for every kind of landmark. Asset packs draw
// four of them; "high" looks like "warning" with a red lamp.
type Level string

const (
	LevelNormal   Level = "normal"
	LevelWarning  Level = "warning"
	LevelHigh     Level = "high"
	LevelCritical Level = "critical"
	LevelUnknown  Level = "unknown"
)

// Condition says what is going on.
type Condition string

const (
	ConditionUp      Condition = "up"
	ConditionDown    Condition = "down"
	ConditionPaused  Condition = "paused"
	ConditionLost    Condition = "lost" // no news, so nobody knows
	ConditionInUse   Condition = "in use"
	ConditionBoarded Condition = "boarded" // its storage is not there
)

// Landmark is a building for a machine or its storage.
type Landmark struct {
	ID        string       `json:"id"`
	Type      LandmarkType `json:"type"`
	Name      string       `json:"name"`
	Art       string       `json:"art"`
	Side      string       `json:"side"` // left or right of the villagers
	Slot      int          `json:"slot"` // from the top, counted from 1
	Bank      string       `json:"bank"` // near, or far: across a river
	Condition Condition    `json:"condition"`
	Level     Level        `json:"level"`
	Reason    string       `json:"reason"`
	Hint      string       `json:"hint"` // what to do about it, or empty
	Source    string       `json:"source"`

	Percent       *float64 `json:"percent"` // of the disk
	UsedBytes     *uint64  `json:"usedBytes"`
	TotalBytes    *uint64  `json:"totalBytes"`
	Trend         *Trend   `json:"trend"`
	CPUPercent    *float64 `json:"cpuPercent"`
	MemoryPercent *float64 `json:"memoryPercent"`
	UptimeSeconds *int64   `json:"uptimeSeconds"`
}

type Trend struct {
	ChangeBytes int64 `json:"changeBytes"`
	Days        int   `json:"days"`
}

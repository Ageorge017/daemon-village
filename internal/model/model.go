// Package model holds the types shared by adapters, the classifier and the API.
package model

import (
	"time"

	"daemon-village/internal/roles"
)

type Phase string

const (
	PhaseRunning    Phase = "running"
	PhaseRestarting Phase = "restarting"
	PhasePaused     Phase = "paused"
	PhaseExited     Phase = "exited"
	PhaseDead       Phase = "dead"
	PhaseCreated    Phase = "created"
	// PhaseMissing means the source stopped reporting it and cannot say why.
	PhaseMissing Phase = "missing"
)

type Health string

const (
	HealthNone      Health = "none"
	HealthStarting  Health = "starting"
	HealthHealthy   Health = "healthy"
	HealthUnhealthy Health = "unhealthy"
)

// State is the vocabulary every character shares.
type State string

const (
	StateIdle     State = "idle"
	StateBusy     State = "busy"
	StateHeavy    State = "heavy"
	StateSick     State = "sick"
	StateDizzy    State = "dizzy"
	StateFainting State = "fainting"
	StateAsleep   State = "asleep"
	// StateBlocked waits for another container that is in trouble.
	StateBlocked State = "blocked"
)

func (s State) Valid() bool {
	switch s {
	case StateIdle, StateBusy, StateHeavy, StateSick, StateDizzy, StateFainting, StateAsleep, StateBlocked:
		return true
	}
	return false
}

// HostObservation is what an adapter saw on one host.
type HostObservation struct {
	ID, Name   string
	Reachable  bool
	Status     HostStatus // empty: only Reachable is known
	Direct     bool       // the source is the host itself, so silence means trouble
	Facts      *HostFacts
	MemTotal   *uint64
	ObservedAt time.Time
	Containers []Observation
}

// Observation holds raw facts about one container. Nil means unknown.
type Observation struct {
	ID, Name, Image string
	Phase           Phase
	Health          Health
	ExitCode        *int
	CPUPercent      *float64 // share of the whole host, 0-100
	MemUsed         *uint64
	MemLimit        *uint64
	NetBytesPerSec  *uint64
	StartedAt       *time.Time
	RecentRestarts  *int // restarts in the last 10 minutes
	UpdateAvailable *bool
	// NetworkOf is the ID or name of the container whose network it uses.
	NetworkOf string
	// Project, Service and StartsAfter are Docker Compose's names.
	Project, Service string
	StartsAfter      []string
	// Labels must contain daemonvillage.* only: other labels can hold secrets.
	Labels map[string]string
}

// The types below are the JSON API. web/src/api.ts mirrors them; the fixture
// test in internal/server fails the TypeScript check if they drift apart.

type Snapshot struct {
	Source string `json:"source"`
	Dev    bool   `json:"dev"`
	// Build changes when the server's files do, so wall displays can reload.
	Build string `json:"build"`
	// RawSocket makes the browser show a lasting warning.
	RawSocket     bool      `json:"rawSocket"`
	LatestEventID int64     `json:"latestEventId"`
	Kiosk         *Kiosk    `json:"kiosk"`
	Daylight      *Daylight `json:"daylight"`
	Villages      []Village `json:"villages"`
	Errands       []Errand  `json:"errands"`
}

type Village struct {
	HostID       string     `json:"hostId"`
	Name         string     `json:"name"`
	Stale        bool       `json:"stale"`
	Paused       bool       `json:"paused"` // stale on purpose
	ObservedAtMs int64      `json:"observedAtMs"`
	Villagers    []Villager `json:"villagers"`
	Landmarks    []Landmark `json:"landmarks"`
}

type Villager struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Character string `json:"character"`
	Home      string `json:"home"`
	// Plot counts from 0. The browser turns it into a place on the map.
	Plot  int   `json:"plot"`
	State State `json:"state"`
	// Missing means the state is only a guess: nothing reports the container.
	Missing    bool    `json:"missing"`
	Reason     string  `json:"reason"`
	Conditions []State `json:"conditions"`
	// Roles are the parts it can play in errands.
	Roles []roles.Role `json:"roles"`
	// BlockedBy is the ID of the first cause, if the state is blocked.
	BlockedBy string `json:"blockedBy"`
	// Links are the IDs of those it works with. Near are the ones that its
	// settings name, which casting may rely on.
	Links           []string `json:"links"`
	Near            []string `json:"-"`
	UpdateAvailable *bool    `json:"updateAvailable"`
	Sheet           Sheet    `json:"sheet"`
}

type Sheet struct {
	HP             Gauge   `json:"hp"`
	MP             Gauge   `json:"mp"`
	SP             Gauge   `json:"sp"`
	NetBytesPerSec *uint64 `json:"netBytesPerSec"`
	UptimeSeconds  *int64  `json:"uptimeSeconds"`
	Image          string  `json:"image"`
	// Downloads is nil if nobody reads the queue of this app.
	Downloads *Downloads `json:"downloads"`
}

// What a download queue is doing.
const (
	DownloadsRunning = "downloading"
	DownloadsPaused  = "paused"
	DownloadsWaiting = "waiting" // something is in the queue, but does not move
	DownloadsIdle    = "idle"
)

// Downloads is the queue of a downloader. Nil means unknown.
type Downloads struct {
	// Known is false while the app does not answer.
	Known  bool   `json:"known"`
	Status string `json:"status"`
	// Title is empty if there is none, or if titles are hidden.
	Title string `json:"title"`
	// Key recognises the release. See activity.KeyOf.
	Key         string   `json:"-"`
	Percent     *float64 `json:"percent"`
	SecondsLeft *int64   `json:"secondsLeft"`
	BytesPerSec *uint64  `json:"bytesPerSec"`
	Waiting     *int     `json:"waiting"` // besides the current one
}

// Gauge shows what is left, so a full bar is always good. Nil means unknown.
type Gauge struct {
	Left *float64 `json:"left"`
	Text string   `json:"text"`
}

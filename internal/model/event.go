package model

// EventKind names something worth writing in the quest log. Asset packs can
// give each kind its own phrases.
type EventKind string

const (
	EventFainting  EventKind = "fainting"
	EventDizzy     EventKind = "dizzy"
	EventSick      EventKind = "sick"
	EventRecovered EventKind = "recovered"
	EventHeavy     EventKind = "heavy"
	EventEased     EventKind = "eased"
	EventAsleep    EventKind = "asleep"
	EventWoke      EventKind = "woke"
	EventMissing   EventKind = "missing"
	EventBlocked   EventKind = "blocked"
	EventUpdate    EventKind = "update"
	EventUpdated   EventKind = "updated"
	EventArrived   EventKind = "arrived"
	EventLeft      EventKind = "left"
	EventFog       EventKind = "fog"
	EventClear     EventKind = "clear"

	// These are about landmarks.
	EventDown     EventKind = "down"
	EventUp       EventKind = "up"
	EventRebooted EventKind = "rebooted"
	EventFilling  EventKind = "filling"
	EventHigh     EventKind = "high"
	EventFull     EventKind = "full"
	EventRoom     EventKind = "room"
	EventBoarded  EventKind = "boarded"
	EventReopened EventKind = "reopened"

	// These are about what the apps do.
	EventErrand  EventKind = "errand"
	EventSetback EventKind = "setback" // an errand that went wrong
)

func (k EventKind) Valid() bool {
	switch k {
	case EventFainting, EventDizzy, EventSick, EventRecovered, EventHeavy, EventEased, EventAsleep, EventWoke,
		EventMissing, EventBlocked, EventUpdate, EventUpdated, EventArrived, EventLeft, EventFog, EventClear:
		return true
	}
	return false
}

// Event is one entry in the quest log. Text is the story and Detail the plain
// facts, so charm never replaces information.
type Event struct {
	// ID grows with every entry. An entry that repeats is given a new ID.
	ID      int64     `json:"id"`
	FirstMs int64     `json:"firstMs"` // when it first happened
	AtMs    int64     `json:"atMs"`    // when it last happened
	Count   int       `json:"count"`
	HostID  string    `json:"hostId"`
	Name    string    `json:"name"`
	Kind    EventKind `json:"kind"`
	Text    string    `json:"text"`
	Detail  string    `json:"detail"`
	// The same without titles. These are kept in the file, and take the place of
	// the others on a display that hides titles.
	PlainText   string `json:"plainText,omitempty"`
	PlainDetail string `json:"plainDetail,omitempty"`
}

// Hide removes the titles from an entry, or the spare text without them.
func (e Event) Hide(titles bool) Event {
	if titles && e.PlainText != "" {
		e.Text, e.Detail = e.PlainText, e.PlainDetail
	}
	e.PlainText, e.PlainDetail = "", ""
	return e
}

type Events struct {
	Events []Event `json:"events"`
}

// Daylight says when the village lights change, on the display's own clock.
type Daylight struct {
	Sunrise string `json:"sunrise"`
	Sunset  string `json:"sunset"`
}

// Kiosk holds the wall display's settings, on the display's own clock.
type Kiosk struct {
	DimFrom    string `json:"dimFrom"` // HH:MM
	DimTo      string `json:"dimTo"`
	DimPercent int    `json:"dimPercent"` // brightness left while dimmed
}

package model

// Errand is something villagers act out because of a real event. It names
// villagers and landmarks by ID, so a display needs to know nothing else.
type Errand struct {
	ID    int64 `json:"id"`
	AtMs  int64 `json:"atMs"`
	AgeMs int64 `json:"ageMs"` // when the answer was sent, whatever the display's clock says
	Count int   `json:"count"` // more than one makes a stack
	// Trouble marks errands that went wrong.
	Trouble bool         `json:"trouble"`
	Steps   []ErrandStep `json:"steps"`
}

type ErrandStep struct {
	Do      string  `json:"do"`
	Who     string  `json:"who"`
	To      string  `json:"to"` // an ID, "home", "away" or empty
	Item    string  `json:"item"`
	Seconds float64 `json:"seconds"` // 0 leaves it to the display
}

package village

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"time"

	"daemon-village/internal/errand"
	"daemon-village/internal/model"
	"daemon-village/internal/pack"
	"daemon-village/internal/roles"
)

// Config is village.json. It never holds credentials: those come from
// environment variables, and unknown keys are rejected.
type Config struct {
	StaleAfterSeconds int                       `json:"staleAfterSeconds"`
	Thresholds        Thresholds                `json:"thresholds"`
	Villagers         map[string]VillagerConfig `json:"villagers"`
	Kiosk             *model.Kiosk              `json:"kiosk"`
	Daylight          Daylight                  `json:"daylight"`
	Landmarks         []LandmarkConfig          `json:"landmarks"`
	Apps              map[string]AppConfig      `json:"apps"`
	// Mappings is a folder of webhook mappings, next to village.json or absolute.
	Mappings   string `json:"mappings"`
	HideTitles bool   `json:"hideTitles"`
	// Cast says who plays a role, where that is not clear.
	Cast    map[roles.Role]string `json:"cast"`
	Errands map[string]errand.Def `json:"errands"`
}

// AppConfig is about an app that sends webhooks. The key is the source's name.
type AppConfig struct {
	Container string `json:"container"` // if it is not named like the source
	Mapping   string `json:"mapping"`   // likewise
	// Cast is only for the errands of this app.
	Cast map[roles.Role]string `json:"cast"`
}

var sourceName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,40}$`)

// Daylight sets the hours of day and night, or keeps it always day.
type Daylight struct {
	model.Daylight
	Off bool `json:"off"`
}

// Light returns the hours of daylight, or nil if it is always day.
func (c Config) Light() *model.Daylight {
	if c.Daylight.Off {
		return nil
	}
	return &c.Daylight.Daylight
}

type Thresholds struct {
	BusyCPUPercent     float64 `json:"busyCPUPercent"`
	BusyNetKBps        float64 `json:"busyNetKBps"`
	HeavyMemoryPercent float64 `json:"heavyMemoryPercent"`
	CrashLoopRestarts  int     `json:"crashLoopRestarts"`
}

type VillagerConfig struct {
	Character       string       `json:"character"`
	Home            string       `json:"home"`
	MemoryBudgetMB  uint64       `json:"memoryBudgetMB"`
	IgnoreExitCodes []int        `json:"ignoreExitCodes"`
	Roles           []roles.Role `json:"roles"`
	// Needs are containers that it cannot work without.
	Needs []string `json:"needs"`
}

func DefaultConfig() Config {
	return Config{
		StaleAfterSeconds: 180,
		Thresholds:        Thresholds{BusyCPUPercent: 5, BusyNetKBps: 500, HeavyMemoryPercent: 85, CrashLoopRestarts: 3},
		Daylight:          Daylight{Daylight: model.Daylight{Sunrise: "07:00", Sunset: "19:00"}},
	}
}

// ParseConfig reads village.json on top of the defaults.
func ParseConfig(data []byte) (Config, error) {
	c := DefaultConfig()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("config: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return c, errors.New("config: unexpected content after the closing brace")
	}
	if c.StaleAfterSeconds <= 0 || c.Thresholds.BusyCPUPercent <= 0 ||
		c.Thresholds.BusyNetKBps <= 0 || c.Thresholds.HeavyMemoryPercent <= 0 || c.Thresholds.CrashLoopRestarts <= 0 {
		return c, errors.New("config: staleAfterSeconds and thresholds must be above zero")
	}
	if k := c.Kiosk; k != nil {
		for _, at := range []string{k.DimFrom, k.DimTo} {
			if _, ok := clock(at); !ok {
				return c, fmt.Errorf("config: kiosk: dimFrom and dimTo must look like 22:00, not %q", at)
			}
		}
		if k.DimFrom == k.DimTo {
			return c, errors.New("config: kiosk: dimFrom and dimTo must differ")
		}
		if k.DimPercent < 5 || k.DimPercent > 100 {
			return c, errors.New("config: kiosk: dimPercent must be 5 to 100")
		}
	}
	if d := c.Daylight; !d.Off {
		rise, ok1 := clock(d.Sunrise)
		set, ok2 := clock(d.Sunset)
		if !ok1 || !ok2 {
			return c, fmt.Errorf("config: daylight: sunrise and sunset must look like 07:00, not %q and %q", d.Sunrise, d.Sunset)
		}
		if length := set.Sub(rise); length < 2*time.Hour || length > 22*time.Hour {
			return c, errors.New("config: daylight: sunset must be 2 to 22 hours after sunrise")
		}
	}
	for name, v := range c.Villagers {
		if slices.Contains(v.Needs, "") || slices.Contains(v.Needs, name) {
			return c, fmt.Errorf("config: villagers.%s.needs: must name other containers", name)
		}
		for _, r := range v.Roles {
			if !r.Valid() {
				return c, fmt.Errorf("config: villagers.%s.roles: there is no role %q", name, r)
			}
		}
	}
	if err := checkCast("cast", c.Cast); err != nil {
		return c, err
	}
	if err := errand.Check(c.Errands); err != nil {
		return c, fmt.Errorf("config: %w", err)
	}
	for name, a := range c.Apps {
		if err := checkCast("apps."+name+".cast", a.Cast); err != nil {
			return c, err
		}
		if !sourceName.MatchString(name) {
			return c, fmt.Errorf("config: apps: %q must be small letters, digits and hyphens", name)
		}
		if a.Mapping != "" && !sourceName.MatchString(a.Mapping) {
			return c, fmt.Errorf("config: apps.%s.mapping: %q must be the name of a mapping, without .json", name, a.Mapping)
		}
	}
	return c, checkLandmarks(c.Landmarks)
}

func checkCast(at string, cast map[roles.Role]string) error {
	for r, who := range cast {
		if !r.Valid() {
			return fmt.Errorf("config: %s: there is no role %q", at, r)
		}
		if who == "" {
			return fmt.Errorf("config: %s.%s: nobody is named", at, r)
		}
	}
	return nil
}

func clock(s string) (time.Time, bool) {
	t, err := time.Parse("15:04", s)
	return t, err == nil && len(s) == 5
}

// For finds the settings of a container. "my-server/plex" means only the one on
// that system, and wins over "plex".
func (c Config) For(h model.HostObservation, name string) (VillagerConfig, bool) {
	for _, key := range []string{h.Name + "/" + name, h.ID + "/" + name, name} {
		if v, ok := c.Villagers[key]; ok {
			return v, true
		}
	}
	return VillagerConfig{}, false
}

// CheckAgainst reports characters or homes the asset pack does not have.
func (c Config) CheckAgainst(p *pack.Pack) error {
	for name, v := range c.Villagers {
		if _, ok := p.Characters[v.Character]; v.Character != "" && !ok {
			return fmt.Errorf("config: villagers.%s.character: pack %q has no %q", name, p.Name, v.Character)
		}
		if v.Home != "" && !p.HasHome(currentHome(v.Home)) {
			return fmt.Errorf("config: villagers.%s.home: pack %q has no %q", name, p.Name, v.Home)
		}
	}
	for _, l := range c.Landmarks {
		if _, ok := p.Landmarks[l.Art]; l.Art != "" && !ok && len(p.Landmarks) > 0 {
			return fmt.Errorf("config: landmark %q: pack %q has no art %q", l.Name, p.Name, l.Art)
		}
	}
	return nil
}

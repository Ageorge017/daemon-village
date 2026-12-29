package questlog

import (
	"strings"

	"daemon-village/internal/model"
	"daemon-village/internal/pack"
)

// fallback is used when a pack has no phrase of its own.
var fallback = map[model.EventKind][]string{
	model.EventFainting:  {"{title} cried out and fainted!", "{title} collapsed in the street!"},
	model.EventDizzy:     {"{title} stumbled, head spinning.", "{title} is seeing stars."},
	model.EventSick:      {"{title} has come down with something.", "{title} looks awfully green."},
	model.EventRecovered: {"{title} is back on their feet!", "{title} shook it off and carried on."},
	model.EventHeavy:     {"{title} is buckling under a huge backpack.", "{title} packed far too much."},
	model.EventEased:     {"{title} set the heavy load down.", "{title} feels lighter again."},
	model.EventAsleep:    {"{title} curled up and fell asleep.", "{title} turned in for a rest."},
	model.EventWoke:      {"{title} woke up, ready for adventure.", "{title} yawned, stretched and got up."},
	model.EventMissing:   {"Nobody has seen {title} lately.", "{title} has wandered out of sight."},
	model.EventBlocked:   {"{title} is stuck and has to wait.", "{title} can only wait for a friend."},
	model.EventUpdate:    {"A parcel of new gear arrived for {title}.", "The merchant has an upgrade for {title}."},
	model.EventUpdated:   {"{title} is wearing brand-new gear.", "{title} tried on the latest equipment."},
	model.EventArrived:   {"A newcomer walked into the village: {title}!"},
	model.EventLeft:      {"{title} packed up and left the village."},
	model.EventFog:       {"A thick fog rolled in. Nothing can be seen."},
	model.EventClear:     {"The fog lifted over the village."},
	model.EventDown:      {"The lights of {title} went out. The whole neighborhood is dark!"},
	model.EventUp:        {"The lights of {title} are burning again."},
	model.EventRebooted:  {"The bells of {title} rang in a fresh start."},
	model.EventFilling:   {"Crates are piling up in {title}.", "{title} is getting crowded."},
	model.EventHigh:      {"The keeper of {title} is running out of floor.", "{title} is nearly full!"},
	model.EventFull:      {"{title} is bursting at the seams!"},
	model.EventRoom:      {"Somebody cleared out {title}.", "There is room again in {title}."},
	model.EventBoarded:   {"{title} is boarded up. Nobody knows what is inside."},
	model.EventReopened:  {"The boards came off {title}."},
}

func tell(p *pack.Pack, character string, kind model.EventKind, id int64) string {
	c := p.Characters[character]
	lines := c.Phrases[kind]
	if len(lines) == 0 {
		lines = fallback[kind]
	}
	return say(lines, "the "+c.Title, id)
}

// tellAbout is for landmarks, which are known by their own names.
func tellAbout(name string, kind model.EventKind, id int64) string {
	if !strings.HasPrefix(strings.ToLower(name), "the ") {
		name = "the " + name
	}
	return say(fallback[kind], name, id)
}

func say(lines []string, title string, id int64) string {
	text := strings.ReplaceAll(lines[id%int64(len(lines))], "{title}", title)
	return strings.ToUpper(text[:1]) + text[1:]
}

package demo

import (
	"context"
	"time"

	"daemon-village/internal/activity"
	"daemon-village/internal/roles"
)

// Old films that belong to everyone.
var films = []string{"A Trip to the Moon", "Nosferatu", "The General", "Metropolis", "The Kid"}

type scripted struct {
	after  time.Duration
	kind   activity.Type
	source string
	count  int
}

var story = []scripted{
	{5 * time.Second, activity.DownloadGrabbed, "radarr", 1},
	{60 * time.Second, activity.ImportCompleted, "radarr", 1},
	{70 * time.Second, activity.MediaAvailable, "jellyfin", 1},
	{60 * time.Second, activity.RequestApproved, "seerr", 1},
	{20 * time.Second, activity.DownloadGrabbed, "radarr", 1},
	{60 * time.Second, activity.DownloadFailed, "sabnzbd", 1},
	{60 * time.Second, activity.ImportCompleted, "radarr", 10},
	{80 * time.Second, activity.ImportFailed, "radarr", 1},
	{60 * time.Second, activity.PlaybackStarted, "jellyfin", 1},
}

func (a *Adapter) Roles() []roles.Role {
	return []roles.Role{roles.MediaManager, roles.Downloader, roles.Player, roles.Requester}
}

func (a *Adapter) Events() (out []activity.Type) {
	for _, s := range story {
		out = append(out, s.kind)
	}
	return out
}

var _ activity.Source = (*Adapter)(nil)

// Run tells the same story again and again.
func (a *Adapter) Run(ctx context.Context, emit func(activity.Event)) error {
	for n := 0; ; n++ {
		s := story[n%len(story)]
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(s.after):
		}
		e := activity.Event{Type: s.kind, Source: s.source, Actor: "Demo Village/" + s.source}
		e.Item = activity.Item{Title: films[n/len(story)%len(films)], Kind: activity.Movie, Bytes: 3 << 30, Count: s.count}
		if s.kind == activity.RequestApproved {
			e.Hints = map[string][]string{string(roles.MediaManager): {"radarr"}}
		}
		if s.count > 1 {
			e.Item.Title, e.Item.Bytes = "", 30<<30
		}
		emit(e)
	}
}

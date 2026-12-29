package demo

import (
	"context"
	"time"

	"daemon-village/internal/model"
)

// queue invents a download that takes four minutes, again and again.
type queue struct{ a *Adapter }

// Queue is the download queue of the demo's sabnzbd.
func (a *Adapter) Queue() queue { return queue{a} }

func (queue) Name() string { return "sabnzbd" }

func (q queue) Downloads(context.Context) (model.Downloads, error) {
	const lasts, size = 4 * time.Minute, 8 << 30
	passed := q.a.now().Sub(q.a.start)
	n, at := int(passed/lasts), passed%lasts
	return model.Downloads{
		Known: true, Status: model.DownloadsRunning, Title: films[n%len(films)],
		Percent: ptr(100 * float64(at) / float64(lasts)), SecondsLeft: ptr(int64((lasts - at).Seconds())),
		BytesPerSec: ptr(uint64(size / lasts.Seconds())), Waiting: ptr(2 - n%3),
	}, nil
}

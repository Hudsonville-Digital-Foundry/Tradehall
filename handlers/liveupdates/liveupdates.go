// Package liveupdates streams the broadcasts an open page follows, as server-sent events, for the
// Inertia live transport in resources/js/lib/live.ts.
package liveupdates

import (
	"strconv"
	"time"

	"go.laravel.com/broadcast"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/live"
	"tradehall/core/models"
)

const (
	// checkEvery is how often a stream looks for new broadcasts. The query reads a small,
	// indexed table, so a second keeps pages feeling instant without much load.
	checkEvery = time.Second
	// streamFor is how long one stream stays open before the page opens a fresh one, so proxies
	// and server timeouts never cut one off part way.
	streamFor = 5 * time.Minute
)

// Show streams the broadcasts on the channels the page asked for that the user may follow. A
// page resumes after the last one it saw with ?after= or the Last-Event-ID header, so a dropped
// stream misses nothing.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	asked := []broadcast.Channel{}
	for _, name := range r.URL.Query()["channel"] {
		var channel broadcast.Channel
		if err := channel.UnmarshalText([]byte(name)); err == nil {
			asked = append(asked, channel)
		}
	}
	channels, err := live.Authorize(r, user, core.RegistryFrom(r).LiveChannels(), asked)
	if err != nil {
		return web.Fail(err)
	}

	after, err := resumeFrom(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.StreamEvents(func(send func(web.Event) error) error {
		ticker := time.NewTicker(checkEvery)
		defer ticker.Stop()
		deadline := time.After(streamFor)

		for {
			select {
			case <-r.Done():
				return nil
			case <-deadline:
				return nil
			case <-ticker.C:
			}

			broadcasts, err := live.Since(r, channels, after)
			if err != nil {
				return err
			}
			for _, b := range broadcasts {
				after = b.ID
				if err := send(web.Event{Name: "live", ID: strconv.FormatInt(b.ID, 10), Data: b}); err != nil {
					return err
				}
			}
		}
	})
}

// resumeFrom is the broadcast the page saw last, or live.Start for a page that just loaded.
func resumeFrom(r *web.Request) (int64, error) {
	for _, given := range []string{r.Header.Get("Last-Event-ID"), r.URL.Query().Get("after")} {
		if id, err := strconv.ParseInt(given, 10, 64); err == nil && id > 0 {
			return id, nil
		}
	}

	return live.Start(r)
}

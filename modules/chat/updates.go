package chat

import (
	"time"

	"go.laravel.com/model"
	"go.laravel.com/web"
)

const (
	// updateEvery is how often an open thread checks for changes.
	updateEvery = 2 * time.Second
	// streamFor is how long one stream stays open before the page opens a fresh one, so proxies
	// and server timeouts never cut one off part way.
	streamFor = 5 * time.Minute
)

// updates streams an event to an open thread whenever it changes: a message, an agent starting or
// finishing, or a decision on a request. The page reloads what it shows when one arrives.
func updates(r *web.Request) *web.Response {
	_, thread, err := membership(r)
	if err != nil {
		return fail(err)
	}

	return web.StreamEvents(func(send func(web.Event) error) error {
		seen := thread.UpdatedAt
		ticker := time.NewTicker(updateEvery)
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

			current, err := model.Find[Thread](r, thread.ID)
			if err != nil {
				return err
			}
			if current.UpdatedAt.Equal(seen) {
				continue
			}
			seen = current.UpdatedAt
			if err := send(web.Event{Data: current.LastMessageID}); err != nil {
				return err
			}
		}
	})
}

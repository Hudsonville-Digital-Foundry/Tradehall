package monitoring

import (
	"context"
	"time"

	"go.laravel.com/broadcast"
	"go.laravel.com/event"

	"tradehall/core/live"
	"tradehall/core/models"
)

var workChannel = broadcast.Private("monitoring")

// refreshEvery is the most often an open monitoring page reloads, since a busy queue records a
// run with every job.
const refreshEvery = 5 * time.Second

// WorkChanged is broadcast when a job or scheduled task starts, finishes or fails, so open
// monitoring pages reload.
type WorkChanged struct{}

func (WorkChanged) BroadcastOn() []broadcast.Channel { return []broadcast.Channel{workChannel} }

func (WorkChanged) BroadcastNow() bool { return true }

func (*Monitoring) LiveChannels() []live.Channel {
	return []live.Channel{{Pattern: "monitoring", Allow: func(ctx context.Context, user *models.User, _ map[string]string) (bool, error) {
		if !user.IsStaff() {
			return false, nil
		}

		return user.Can(ctx, ViewPermission)
	}}}
}

// livePage makes a monitoring page's props follow the work as it happens. The shared props, the
// sources and whether the person may act, stay as they are.
func livePage(props map[string]any) {
	for key, value := range props {
		if key == "sources" || key == "can_manage" {
			continue
		}
		props[key] = live.Prop(value, workChannel, WorkChanged{}).Throttle(refreshEvery)
	}
}

func workChanged(ctx context.Context, err error) error {
	if err != nil {
		return err
	}

	return event.Dispatch(ctx, WorkChanged{})
}

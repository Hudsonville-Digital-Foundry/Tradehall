package monitoring

import (
	"context"

	"tradehall/core/settings"
)

const settingsKey = "monitoring.settings"

// Options are the monitoring settings an owner changes in Settings > Monitoring.
type Options struct {
	// Alerts emails people who can manage monitoring when background work fails.
	Alerts bool `json:"alerts"`
	// BacklogMinutes is how long a job may wait before the queue counts as backed up, which
	// usually means no worker is running.
	BacklogMinutes int `json:"backlog_minutes"`
	// KeepDays is how long job and scheduled task history is kept.
	KeepDays int `json:"keep_days"`
	// FailedKeepDays is how long failed jobs wait to be retried before they're deleted.
	FailedKeepDays int `json:"failed_keep_days"`
	// CheckInURL is pinged after every monitoring:check, for a watchdog such as Healthchecks.io
	// that alerts when the pings stop. Empty sends nothing.
	CheckInURL string `json:"check_in_url"`
}

func defaults() Options {
	return Options{Alerts: true, BacklogMinutes: 15, KeepDays: 30, FailedKeepDays: 30}
}

func current(ctx context.Context) (Options, error) {
	stored, ok, err := settings.Get[Options](ctx, settingsKey)
	if err != nil || !ok {
		return defaults(), err
	}

	return stored, nil
}

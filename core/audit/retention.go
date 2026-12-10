package audit

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/settings"
)

const keepDaysKey = "audit.keep_days"

// DefaultKeepDays is how long the log keeps an entry until an owner chooses otherwise.
const DefaultKeepDays = 365

// Forever keeps every entry.
const Forever = 0

// KeepDayChoices are the retention periods Settings offers. The shortest is 90 days, so nobody can
// empty the log by shortening it to a day.
var KeepDayChoices = []int{90, 180, 365, 730, 1825, Forever}

// KeepDays is how many days the log keeps an entry, or Forever.
func KeepDays(ctx context.Context) (int, error) {
	days, ok, err := settings.Get[int](ctx, keepDaysKey)
	if err != nil || !ok || !slices.Contains(KeepDayChoices, days) {
		return DefaultKeepDays, err
	}

	return days, nil
}

// ErrKeepDays refuses a retention period Settings doesn't offer.
var ErrKeepDays = fmt.Errorf("keep entries for one of %v days, or 0 for forever", KeepDayChoices)

// SetKeepDays changes how long the log keeps entries, and records the change.
func SetKeepDays(ctx context.Context, days int) error {
	if !slices.Contains(KeepDayChoices, days) {
		return ErrKeepDays
	}
	before, err := KeepDays(ctx)
	if err != nil || before == days {
		return err
	}
	if err := settings.Put(ctx, keepDaysKey, days); err != nil {
		return err
	}

	return Record(ctx, Change{
		Action:  "audit.retention_changed",
		Summary: "Changed how long the audit log keeps entries from " + DescribeDays(before) + " to " + DescribeDays(days),
		Details: map[string]any{"from_days": before, "to_days": days},
	})
}

// DescribeDays says a retention period in words, such as "1 year".
func DescribeDays(days int) string {
	switch {
	case days == Forever:
		return "forever"
	case days%365 == 0:
		if days == 365 {
			return "1 year"
		}
		return strconv.Itoa(days/365) + " years"
	default:
		return strconv.Itoa(days) + " days"
	}
}

// Prune deletes entries older than the retention period, and returns how many.
func Prune(ctx context.Context) (int64, error) {
	days, err := KeepDays(ctx)
	if err != nil || days == Forever {
		return 0, err
	}
	before := date.Now(ctx).AddDate(0, 0, -days)
	deleted, err := model.Query[Entry]().Where("created_at", "<", before).Delete(ctx)

	return int64(deleted), err
}

// PruneCommand deletes entries older than the retention period. Core schedules it daily.
type PruneCommand struct{}

func (*PruneCommand) Name() string { return "audit:prune" }
func (*PruneCommand) Description() string {
	return "Delete audit log entries older than the retention period in Settings > Audit log"
}

func (*PruneCommand) Run(ctx context.Context, out *console.Console) error {
	deleted, err := Prune(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Deleted %d audit log entries.", deleted))

	return nil
}

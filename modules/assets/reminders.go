package assets

import (
	"context"
	"fmt"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/catalog"
	"tradehall/core/signals"
)

// warrantyThresholds are the days before a warranty ends that send a reminder, and 0 once it has.
var warrantyThresholds = []int{30, 7, 0}

// due is the smallest threshold days has reached that hasn't been sent, or false when none is due.
// thresholds run largest first.
func due(days int, thresholds []int, sent *int) (int, bool) {
	found, ok := 0, false
	for _, threshold := range thresholds {
		if days <= threshold {
			found, ok = threshold, true
		}
	}
	if !ok || (sent != nil && *sent <= found) {
		return 0, false
	}

	return found, true
}

// Remind sends the warranty reminders due today for assets in use or kept as spares, and returns
// how many it sent. A warranty that ended over a week before Tradehall first saw it sends nothing.
func Remind(ctx context.Context) (int, error) {
	today := date.Today(ctx)
	found, err := model.Query[Asset]().With("site").WhereNotNull("warranty_ends_on").WhereNe("status", string(Retired)).Get(ctx)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, asset := range found {
		left := today.DaysUntil(*asset.WarrantyEndsOn)
		threshold, ok := due(left, warrantyThresholds, asset.WarrantyReminder)
		if !ok {
			continue
		}
		if left < -7 {
			if _, err := db.Table("assets").WhereEq("id", asset.ID).Update(ctx, db.Values{"warranty_reminder": 0}); err != nil {
				return sent, err
			}
			continue
		}
		if err := warrantyEnding(ctx, asset, max(left, 0), threshold); err != nil {
			return sent, err
		}
		sent++
	}

	return sent, nil
}

func warrantyEnding(ctx context.Context, asset Asset, left, threshold int) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("assets").WhereEq("id", asset.ID).Update(ctx, db.Values{"warranty_reminder": threshold}); err != nil {
			return err
		}
		if err := catalog.Publish(ctx, "assets.warranty_ending", &asset.ClientID, map[string]any{"asset": payload(asset), "days_left": left, "threshold": threshold}); err != nil {
			return err
		}
		summary := fmt.Sprintf("The warranty on %s ends in %s, on %s. Renew it or plan a replacement.", asset.Name, days(left), asset.WarrantyEndsOn.Format("January 2, 2006"))
		if threshold == 0 {
			summary = fmt.Sprintf("The warranty on %s ended on %s.", asset.Name, asset.WarrantyEndsOn.Format("January 2, 2006"))
		}

		return signals.Send(ctx, "assets.warranty_ending", &asset.ClientID, summary, map[string]any{"asset_id": asset.ID})
	})
}

func days(n int) string {
	if n == 1 {
		return "1 day"
	}

	return fmt.Sprintf("%d days", n)
}

type remindCommand struct{}

func (*remindCommand) Name() string        { return "assets:remind" }
func (*remindCommand) Description() string { return "Send asset warranty reminders that are due" }

func (*remindCommand) Run(ctx context.Context, out *console.Console) error {
	sent, err := Remind(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Sent %d reminders.", sent))

	return nil
}

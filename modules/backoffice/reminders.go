package backoffice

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

// reminderThresholds are the days before a charge that send a reminder, largest first.
var reminderThresholds = []int{30, 7, 1}

// due is the smallest threshold days has reached that hasn't been sent, or false when none is due.
func due(days int, sent *int) (int, bool) {
	found, ok := 0, false
	for _, threshold := range reminderThresholds {
		if days <= threshold {
			found, ok = threshold, true
		}
	}
	if !ok || (sent != nil && *sent <= found) {
		return 0, false
	}

	return found, true
}

// Remind moves a Running yearly cost whose renewal has gone by to next year's date, then sends
// the reminders due today for yearly and one-time charges still in the budget. It returns how
// many reminders it sent.
func Remind(ctx context.Context) (int, error) {
	today := date.Today(ctx)
	found, err := model.Query[Cost]().With("account").With("client").WhereNotNull("next_charge_on").
		WhereIn("cadence", []any{string(Yearly), string(OneTime)}).
		WhereIn("status", []any{string(Running), string(Proposed), string(Planned)}).Get(ctx)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, cost := range found {
		if cost.Cadence == Yearly && cost.Status == Running && cost.NextChargeOn.Before(today) {
			next := *cost.NextChargeOn
			for next.Before(today) {
				next = next.AddYears(1)
			}
			if _, err := db.Table("backoffice_costs").WhereEq("id", cost.ID).Update(ctx, db.Values{
				"next_charge_on": next, "reminder": nil, "updated_at": date.Now(ctx),
			}); err != nil {
				return sent, err
			}
			cost.NextChargeOn, cost.Reminder = &next, nil
		}
		left := today.DaysUntil(*cost.NextChargeOn)
		if left < 0 {
			continue
		}
		threshold, ok := due(left, cost.Reminder)
		if !ok {
			continue
		}
		if err := chargeComing(ctx, cost, left, threshold); err != nil {
			return sent, err
		}
		sent++
	}

	return sent, nil
}

func chargeComing(ctx context.Context, cost Cost, left, threshold int) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("backoffice_costs").WhereEq("id", cost.ID).Update(ctx, db.Values{"reminder": threshold}); err != nil {
			return err
		}
		if err := catalog.Publish(ctx, "backoffice.charge_coming", nil, map[string]any{"cost": payload(cost), "days_left": left}); err != nil {
			return err
		}
		what := cost.Name
		if cost.Account != nil {
			what = cost.Account.Name + " " + cost.Name
		}
		summary := fmt.Sprintf("%s charges %s in %s, on %s.", what, money(cost.Amount), days(left), cost.NextChargeOn.Format("January 2, 2006"))
		if cost.Cadence == Yearly {
			summary = fmt.Sprintf("%s renews for %s in %s, on %s. Keep it, or cancel it before then.", what, money(cost.Amount), days(left), cost.NextChargeOn.Format("January 2, 2006"))
		}

		return signals.Send(ctx, "backoffice.charge_coming", nil, summary, map[string]any{"cost_id": cost.ID})
	})
}

func days(n int) string {
	if n == 1 {
		return "1 day"
	}

	return fmt.Sprintf("%d days", n)
}

type remindCommand struct{}

func (*remindCommand) Name() string { return "backoffice:remind" }
func (*remindCommand) Description() string {
	return "Send reminders for the business's own renewals and charges"
}

func (*remindCommand) Run(ctx context.Context, out *console.Console) error {
	sent, err := Remind(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Sent %d reminders.", sent))

	return nil
}

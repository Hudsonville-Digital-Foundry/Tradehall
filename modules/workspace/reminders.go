package workspace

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

// renewalThresholds are the days before an annual plan renews that send a reminder: seats can only
// be lowered at renewal, so these are the chances to do it.
var renewalThresholds = []int{30, 7, 1}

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

// Remind sends the renewal reminders that are due today and returns how many it sent.
func Remind(ctx context.Context) (int, error) {
	today := date.Today(ctx)
	sent := 0
	subscriptions, err := model.Query[Subscription]().WhereNotNull("renews_on").WhereEq("plan", string(Annual)).Get(ctx)
	if err != nil {
		return 0, err
	}
	for _, subscription := range subscriptions {
		left := today.DaysUntil(*subscription.RenewsOn)
		threshold, ok := due(left, renewalThresholds, subscription.RenewalReminder)
		if !ok || left < 0 {
			continue
		}
		customer, err := findCustomer(ctx, subscription.CustomerID)
		if err != nil {
			return sent, err
		}
		if err := renewalDue(ctx, customer, subscription, left, threshold); err != nil {
			return sent, err
		}
		sent++
	}

	return sent, nil
}

func renewalDue(ctx context.Context, customer Customer, subscription Subscription, left, threshold int) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("workspace_subscriptions").WhereEq("id", subscription.ID).Update(ctx, db.Values{"renewal_reminder": threshold}); err != nil {
			return err
		}
		data := map[string]any{"customer": payload(customer), "subscription": subscriptionPayload(subscription), "days_left": left, "threshold": threshold}
		if err := catalog.Publish(ctx, "workspace.renewal_due", &customer.ClientID, data); err != nil {
			return err
		}
		summary := fmt.Sprintf("%s for %s renews in %s, on %s, with %d seats. Lower the seats in the Admin console before then if fewer are needed.",
			subscription.Product, customer.Name, days(left), subscription.RenewsOn.Format("January 2, 2006"), subscription.Seats)

		return signals.Send(ctx, "workspace.renewal_due", &customer.ClientID, summary, map[string]any{"customer_id": customer.ID, "subscription_id": subscription.ID})
	})
}

func days(n int) string {
	if n == 1 {
		return "1 day"
	}

	return fmt.Sprintf("%d days", n)
}

type remindCommand struct{}

func (*remindCommand) Name() string { return "workspace:remind" }
func (*remindCommand) Description() string {
	return "Send Google Workspace renewal reminders that are due"
}

func (*remindCommand) Run(ctx context.Context, out *console.Console) error {
	sent, err := Remind(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Sent %d reminders.", sent))

	return nil
}

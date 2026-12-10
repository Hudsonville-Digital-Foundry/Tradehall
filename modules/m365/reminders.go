package m365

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

var (
	// renewalThresholds are the days before a committed term renews that send a reminder: seats can
	// only be lowered at renewal, so these are the chances to do it.
	renewalThresholds = []int{30, 7, 1}
	// gdapThresholds are the days before a GDAP relationship ends that send a reminder, and 0 once
	// it has ended.
	gdapThresholds = []int{30, 7, 1, 0}
)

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

// Remind sends the renewal and GDAP reminders that are due today and returns how many it sent.
func Remind(ctx context.Context) (int, error) {
	today := date.Today(ctx)
	sent := 0

	subscriptions, err := model.Query[Subscription]().WhereNotNull("renews_on").WhereIn("term", []any{string(Annual), string(ThreeYear)}).Get(ctx)
	if err != nil {
		return 0, err
	}
	for _, subscription := range subscriptions {
		left := today.DaysUntil(*subscription.RenewsOn)
		threshold, ok := due(left, renewalThresholds, subscription.RenewalReminder)
		if !ok || left < 0 {
			continue
		}
		tenant, err := findTenant(ctx, subscription.TenantID)
		if err != nil {
			return sent, err
		}
		if err := renewalDue(ctx, tenant, subscription, left, threshold); err != nil {
			return sent, err
		}
		sent++
	}

	tenants, err := model.Query[Tenant]().WhereNotNull("gdap_expires_on").WhereEq("admin_access", string(GDAP)).Get(ctx)
	if err != nil {
		return sent, err
	}
	for _, tenant := range tenants {
		left := today.DaysUntil(*tenant.GDAPExpiresOn)
		threshold, ok := due(left, gdapThresholds, tenant.GDAPReminder)
		if !ok {
			continue
		}
		if err := gdapExpiring(ctx, tenant, max(left, 0), threshold); err != nil {
			return sent, err
		}
		sent++
	}

	return sent, nil
}

func renewalDue(ctx context.Context, tenant Tenant, subscription Subscription, left, threshold int) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("m365_subscriptions").WhereEq("id", subscription.ID).Update(ctx, db.Values{"renewal_reminder": threshold}); err != nil {
			return err
		}
		data := map[string]any{"tenant": payload(tenant), "subscription": subscriptionPayload(subscription), "days_left": left, "threshold": threshold}
		if err := catalog.Publish(ctx, "m365.renewal_due", &tenant.ClientID, data); err != nil {
			return err
		}
		summary := fmt.Sprintf("%s for %s renews in %s, on %s, with %d seats. Lower the seats before then if fewer are needed.",
			subscription.Product, tenant.Name, days(left), subscription.RenewsOn.Format("January 2, 2006"), subscription.Seats)

		return signals.Send(ctx, "m365.renewal_due", &tenant.ClientID, summary, map[string]any{"tenant_id": tenant.ID, "subscription_id": subscription.ID})
	})
}

func gdapExpiring(ctx context.Context, tenant Tenant, left, threshold int) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("m365_tenants").WhereEq("id", tenant.ID).Update(ctx, db.Values{"gdap_reminder": threshold}); err != nil {
			return err
		}
		if err := catalog.Publish(ctx, "m365.gdap_expiring", &tenant.ClientID, map[string]any{"tenant": payload(tenant), "days_left": left, "threshold": threshold}); err != nil {
			return err
		}
		summary := fmt.Sprintf("The GDAP relationship with %s ends in %s. Ask the client to approve a new one in Partner Center.", tenant.Name, days(left))
		if threshold == 0 {
			summary = fmt.Sprintf("The GDAP relationship with %s has ended, so admin access to the tenant is gone until the client approves a new one.", tenant.Name)
		}

		return signals.Send(ctx, "m365.gdap_expiring", &tenant.ClientID, summary, map[string]any{"tenant_id": tenant.ID})
	})
}

func days(n int) string {
	if n == 1 {
		return "1 day"
	}

	return fmt.Sprintf("%d days", n)
}

type remindCommand struct{}

func (*remindCommand) Name() string { return "m365:remind" }
func (*remindCommand) Description() string {
	return "Send Microsoft 365 renewal and GDAP reminders that are due"
}

func (*remindCommand) Run(ctx context.Context, out *console.Console) error {
	sent, err := Remind(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Sent %d reminders.", sent))

	return nil
}

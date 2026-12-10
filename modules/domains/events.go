package domains

import (
	"context"
	"fmt"

	"tradehall/core/activity"
	"tradehall/core/catalog"
	"tradehall/core/signals"
)

// DomainFound is dispatched when a sync finds a domain Tradehall didn't know.
type DomainFound struct {
	Domain Domain
}

// Change is one field a sync saw change.
type Change struct {
	From any `json:"from"`
	To   any `json:"to"`
}

// DomainChanged is dispatched when a sync sees a domain's registration or nameservers change,
// such as auto-renew being turned off or the expiry date moving after a renewal.
type DomainChanged struct {
	Domain  Domain
	Changes map[string]Change
}

// DomainExpiring is dispatched once for each reminder threshold a domain's expiry date crosses.
type DomainExpiring struct {
	Domain    Domain
	DaysLeft  int
	Threshold int
}

// DomainRenewed is dispatched once when a domain's expiry date moves forward, with what was billed.
type DomainRenewed struct {
	Domain  Domain
	Renewal Renewal
}

// DomainExpired is dispatched once when a domain's expiry date passes.
type DomainExpired struct {
	Domain Domain
}

// DomainAssigned is dispatched when staff assign a domain to a client or move it to another.
type DomainAssigned struct {
	Domain   Domain
	By       int64
	Previous *int64
}

// payload is a domain as automations and agents see it: everything but the DNS record list.
func payload(d Domain) map[string]any {
	return map[string]any{
		"id": d.ID, "name": d.Name, "client_id": d.ClientID, "registrar": d.Registrar,
		"status": d.Status, "registered_on": d.RegisteredOn, "expires_on": d.ExpiresOn,
		"auto_renew": d.AutoRenew, "locked": d.Locked, "privacy_mode": d.PrivacyMode,
		"zone_status": d.ZoneStatus, "name_servers": d.NameServers.V, "original_registrar": d.OriginalRegistrar,
		"ssl_mode": d.SSLMode, "dnssec": d.DNSSEC, "dns_record_count": len(d.DNSRecords.V),
		"account_name": d.AccountName, "registrant": d.Registrant, "portal_visible": d.PortalVisible,
		"missing_since": d.MissingSince, "excluded": d.ExcludedAt != nil, "url": fmt.Sprintf("/domains/%d", d.ID),
	}
}

func publishFound(ctx context.Context, e DomainFound) error {
	return catalog.Publish(ctx, "domains.domain_found", e.Domain.ClientID, map[string]any{"domain": payload(e.Domain)})
}

func publishChanged(ctx context.Context, e DomainChanged) error {
	return catalog.Publish(ctx, "domains.domain_changed", e.Domain.ClientID, map[string]any{"domain": payload(e.Domain), "changes": e.Changes})
}

func publishExpiring(ctx context.Context, e DomainExpiring) error {
	return catalog.Publish(ctx, "domains.domain_expiring", e.Domain.ClientID, map[string]any{
		"domain": payload(e.Domain), "days_left": e.DaysLeft, "threshold": e.Threshold,
	})
}

func publishRenewed(ctx context.Context, e DomainRenewed) error {
	return catalog.Publish(ctx, "domains.domain_renewed", e.Domain.ClientID, map[string]any{
		"domain": payload(e.Domain), "from_date": e.Renewal.FromDate, "years": e.Renewal.Years,
		"amount": e.Renewal.Amount, "billed": e.Renewal.BillableID != nil, "skipped": e.Renewal.Skipped,
	})
}

func publishExpired(ctx context.Context, e DomainExpired) error {
	return catalog.Publish(ctx, "domains.domain_expired", e.Domain.ClientID, map[string]any{"domain": payload(e.Domain)})
}

func publishAssigned(ctx context.Context, e DomainAssigned) error {
	return catalog.Publish(ctx, "domains.domain_assigned", e.Domain.ClientID, map[string]any{
		"domain": payload(e.Domain), "previous_client_id": e.Previous,
	})
}

// signalExpiring asks agents to act on a domain that won't renew by itself.
func signalExpiring(ctx context.Context, e DomainExpiring) error {
	if e.Domain.AutoRenew != nil && *e.Domain.AutoRenew {
		return nil
	}
	why := "auto-renew is off"
	if !e.Domain.Registrar.Synced() {
		why = "it's registered with a registrar Tradehall doesn't sync, so Tradehall can't see whether it renews by itself"
	}
	summary := fmt.Sprintf("The domain %s expires in %s, on %s, and %s.", e.Domain.Name, days(e.DaysLeft), e.Domain.ExpiresOn.String(), why)

	return signals.Send(ctx, "domains.domain_expiring", e.Domain.ClientID, summary, map[string]any{"domain_id": e.Domain.ID, "days_left": e.DaysLeft})
}

func signalExpired(ctx context.Context, e DomainExpired) error {
	summary := fmt.Sprintf("The domain %s expired on %s.", e.Domain.Name, e.Domain.ExpiresOn.String())

	return signals.Send(ctx, "domains.domain_expired", e.Domain.ClientID, summary, map[string]any{"domain_id": e.Domain.ID})
}

func recordAssigned(ctx context.Context, e DomainAssigned) error {
	if e.Domain.ClientID == nil {
		return nil
	}
	_, err := activity.Record(ctx, activity.Entry{
		ClientID: *e.Domain.ClientID, UserID: &e.By, Module: "domains",
		Description: "Domain " + e.Domain.Name + " added to the client",
		URL:         fmt.Sprintf("/domains/%d", e.Domain.ID),
	})

	return err
}

func days(n int) string {
	if n == 1 {
		return "1 day"
	}

	return fmt.Sprintf("%d days", n)
}

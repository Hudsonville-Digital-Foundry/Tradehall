package domains

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
)

// NamecheapSync is one run reading the Namecheap account's domains and renewal prices.
type NamecheapSync struct {
	ID          int64             `json:"id"`
	Status      SyncStatus        `json:"status"`
	Trigger     string            `json:"trigger"`
	RequestedBy *int64            `json:"requested_by"`
	Error       *string           `json:"error"`
	Warnings    db.JSON[[]string] `json:"warnings"`
	Found       int               `json:"found"`
	Added       int               `json:"added"`
	// Priced is how many domains got their renewal cost from Namecheap's prices.
	Priced     int        `json:"priced"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (NamecheapSync) TableName() string { return "namecheap_syncs" }

func createNamecheapSyncs(ctx context.Context) error {
	return schema.Create(ctx, "namecheap_syncs", func(table *schema.Blueprint) {
		table.ID()
		table.String("status").Length(16)
		table.String("trigger").Length(16)
		table.ForeignID("requested_by").Nullable().References("users").NullOnDelete()
		table.Text("error").Nullable()
		table.JSON("warnings").Default("[]")
		table.Integer("found").Default(0)
		table.Integer("added").Default(0)
		table.Integer("priced").Default(0)
		table.Timestamp("started_at").Nullable()
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()

		table.Index("status", "created_at")
	})
}

// SyncNamecheap runs one queued Namecheap sync.
type SyncNamecheap struct {
	SyncID int64
}

func (SyncNamecheap) JobName() string { return "domains.namecheap_sync" }

func (SyncNamecheap) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 10 * time.Minute}
}

func (j SyncNamecheap) Handle(ctx context.Context) error {
	run, err := model.Find[NamecheapSync](ctx, j.SyncID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	return RunNamecheapSync(ctx, &run)
}

// NamecheapConnected says whether a Namecheap account is connected.
func NamecheapConnected(ctx context.Context) bool {
	return currentNamecheap(ctx).ready()
}

// QueueNamecheap queues a sync of the Namecheap account. trigger says why: schedule, manual,
// connected, or retry.
func QueueNamecheap(ctx context.Context, trigger string, by *int64) (NamecheapSync, error) {
	run := NamecheapSync{Status: Queued, Trigger: trigger, RequestedBy: by, Warnings: db.NewJSON([]string{})}
	if err := model.Create(ctx, &run); err != nil {
		return run, err
	}
	_, err := queue.Dispatch(ctx, SyncNamecheap{SyncID: run.ID})

	return run, err
}

// queueEverything queues a sync of every Cloudflare connection and, when connected, the Namecheap
// account, and says how many it queued.
func queueEverything(ctx context.Context, trigger string, by *int64) (int, error) {
	queued, err := QueueAll(ctx, trigger, by)
	if err != nil {
		return len(queued), err
	}
	count := len(queued)
	if NamecheapConnected(ctx) {
		if _, err := QueueNamecheap(ctx, trigger, by); err != nil {
			return count, err
		}
		count++
	}

	return count, nil
}

// RunNamecheapSync reads the Namecheap account's domains and saves their registrations and
// renewal costs. A failure is kept on the run rather than returned, so the queue doesn't retry a
// key or address Namecheap refuses.
func RunNamecheapSync(ctx context.Context, run *NamecheapSync) error {
	if run.Status != Queued {
		return nil
	}
	if err := model.Update(ctx, run, db.Values{"status": Running, "started_at": time.Now()}); err != nil {
		return err
	}
	c := currentNamecheap(ctx)
	listed, err := listNamecheap(ctx, c)
	if err != nil {
		return finishNamecheap(ctx, run, namecheapResult{}, err)
	}
	result, err := applyNamecheap(ctx, c, listed)

	return finishNamecheap(ctx, run, result, err)
}

type namecheapResult struct {
	found, added, priced int
	warnings             []string
}

func (r *namecheapResult) warn(message string) {
	if !slices.Contains(r.warnings, message) {
		r.warnings = append(r.warnings, message)
	}
}

func finishNamecheap(ctx context.Context, run *NamecheapSync, result namecheapResult, failure error) error {
	if result.warnings == nil {
		result.warnings = []string{}
	}
	values := db.Values{
		"finished_at": time.Now(), "found": result.found, "added": result.added, "priced": result.priced,
		"warnings": db.NewJSON(result.warnings), "status": Succeeded,
	}
	if failure != nil {
		values["status"], values["error"] = Failed, failure.Error()
	}

	return model.Update(ctx, run, values)
}

// applyNamecheap saves what Namecheap listed. Domains Cloudflare Registrar holds, and ones staff
// excluded, are left alone. Each TLD's renewal price is asked for once per sync.
func applyNamecheap(ctx context.Context, c namecheapConnection, listed []namecheapDomain) (namecheapResult, error) {
	result := namecheapResult{}
	now := time.Now()
	prices := map[string]*NamecheapPrice{}
	priceFor := func(tld string) *NamecheapPrice {
		if price, asked := prices[tld]; asked {
			return price
		}
		prices[tld] = nil
		price, ok, err := renewalPrice(ctx, c, tld)
		switch {
		case err != nil:
			result.warn(fmt.Sprintf("Couldn't read the .%s renewal price: %s", tld, err.Error()))
		case !ok:
			result.warn(fmt.Sprintf("Namecheap lists no yearly renewal price for .%s.", tld))
		case price.Currency != "USD":
			result.warn(fmt.Sprintf("Namecheap prices .%s in %s, so its renewal cost wasn't saved.", tld, price.Currency))
		default:
			prices[tld] = &price
		}
		return prices[tld]
	}

	seen := []any{}
	for _, listing := range listed {
		name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(listing.Name), "."))
		if name == "" {
			continue
		}
		seen = append(seen, name)
		existing, err := model.Query[Domain]().WhereEq("name", name).First(ctx)
		isNew := db.IsNotFound(err)
		if err != nil && !isNew {
			return result, err
		}
		if !isNew && (existing.ExcludedAt != nil || existing.Registrar == Cloudflare) {
			continue
		}

		values := db.Values{
			"registrar": Namecheap, "status": listing.status(), "registered_on": dateOf(namecheapDate(listing.Created)),
			"expires_on": dateOf(namecheapDate(listing.Expires)), "auto_renew": truthy(listing.AutoRenew),
			"privacy_mode": listing.privacy(), "synced_at": now,
		}
		// Namecheap's IsLocked is a registry hold, not the transfer lock, so locked is left unknown.
		values["locked"] = nil
		if isNew || existing.ConnectionID == nil {
			// Cloudflare decides whether a domain with a Cloudflare zone has gone missing.
			values["missing_since"] = nil
		}
		if truthy(listing.IsPremium) {
			result.warn(fmt.Sprintf("%s is a premium domain, whose renewal price isn't the TLD's, so set its cost by hand.", name))
		} else if price := priceFor(tldOf(name)); price != nil {
			values["renewal_cost"] = price.Price
			result.priced++
		}

		if isNew {
			domain := Domain{
				Name: name, Registrar: Namecheap, NameServers: db.NewJSON([]string{}), DNSRecords: db.NewJSON([]Record{}),
				PortalFields: db.NewJSON(defaultPortalFields()),
			}
			if err := model.Create(ctx, &domain); err != nil {
				return result, err
			}
			if err := model.Update(ctx, &domain, values); err != nil {
				return result, err
			}
			domain, err = model.Find[Domain](ctx, domain.ID)
			if err != nil {
				return result, err
			}
			if err := event.Dispatch(ctx, DomainFound{Domain: domain}); err != nil {
				return result, err
			}
			result.added++
			result.found++
			continue
		}

		before := existing
		if err := model.Update(ctx, &existing, values); err != nil {
			return result, err
		}
		updated, err := model.Find[Domain](ctx, existing.ID)
		if err != nil {
			return result, err
		}
		if _, err := Renewed(ctx, updated, before.ExpiresOn); err != nil {
			return result, err
		}
		if changes := changed(before, updated); len(changes) > 0 {
			if err := event.Dispatch(ctx, DomainChanged{Domain: updated, Changes: changes}); err != nil {
				return result, err
			}
		}
		result.found++
	}

	// Domains Namecheap held before that it no longer lists, such as after a transfer out.
	gone := model.Query[Domain]().WhereEq("registrar", string(Namecheap)).WhereNull("excluded_at")
	if len(seen) > 0 {
		gone = gone.WhereNotIn("name", seen)
	}
	left, err := gone.Get(ctx)
	if err != nil {
		return result, err
	}
	for _, domain := range left {
		values := db.Values{
			"registrar": Elsewhere, "status": nil, "auto_renew": nil, "locked": nil, "privacy_mode": nil, "updated_at": now,
		}
		if domain.ConnectionID == nil && domain.MissingSince == nil {
			values["missing_since"] = now
		}
		before := domain
		if err := model.Update(ctx, &domain, values); err != nil {
			return result, err
		}
		updated, err := model.Find[Domain](ctx, domain.ID)
		if err != nil {
			return result, err
		}
		if err := event.Dispatch(ctx, DomainChanged{Domain: updated, Changes: changed(before, updated)}); err != nil {
			return result, err
		}
	}

	return result, nil
}

// NamecheapPrices looks up Namecheap's one-year renewal price for each TLD, for the tool.
func NamecheapPrices(ctx context.Context, tlds []string) ([]NamecheapPrice, []string, error) {
	c := currentNamecheap(ctx)
	if !c.ready() {
		return nil, nil, errNamecheapNotConnected
	}
	found := []NamecheapPrice{}
	missing := []string{}
	asked := map[string]bool{}
	for _, tld := range tlds {
		tld = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(tld), "."))
		if tld == "" || asked[tld] {
			continue
		}
		asked[tld] = true
		price, ok, err := renewalPrice(ctx, c, tld)
		if err != nil {
			return found, missing, err
		}
		if !ok {
			missing = append(missing, tld)
			continue
		}
		found = append(found, price)
	}

	return found, missing, nil
}

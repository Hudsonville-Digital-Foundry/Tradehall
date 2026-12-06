package domains

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/queue"
)

// SyncDomains runs one queued sync.
type SyncDomains struct {
	SyncID int64
}

func (SyncDomains) JobName() string { return "domains.sync" }

func (SyncDomains) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 10 * time.Minute}
}

func (j SyncDomains) Handle(ctx context.Context) error {
	run, err := model.Find[Sync](ctx, j.SyncID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	return RunSync(ctx, &run)
}

// QueueSync queues a sync of one connection. trigger says why: schedule, manual, connected, or
// retry.
func QueueSync(ctx context.Context, connection Connection, trigger string, by *int64) (Sync, error) {
	run := Sync{ConnectionID: connection.ID, Status: Queued, Trigger: trigger, RequestedBy: by, Warnings: db.NewJSON([]string{})}
	if err := model.Create(ctx, &run); err != nil {
		return run, err
	}
	_, err := queue.Dispatch(ctx, SyncDomains{SyncID: run.ID})

	return run, err
}

// QueueAll queues a sync of every connection.
func QueueAll(ctx context.Context, trigger string, by *int64) ([]Sync, error) {
	connections, err := model.Query[Connection]().OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	queued := []Sync{}
	for _, connection := range connections {
		run, err := QueueSync(ctx, connection, trigger, by)
		if err != nil {
			return queued, err
		}
		queued = append(queued, run)
	}

	return queued, nil
}

// RunSync reads a connection's domains from Cloudflare and saves them. A failure is kept on the
// run and the connection rather than returned, so the queue doesn't retry a token Cloudflare
// refuses.
func RunSync(ctx context.Context, run *Sync) error {
	if run.Status != Queued {
		return nil
	}
	started := time.Now()
	if err := model.Update(ctx, run, db.Values{"status": Running, "started_at": started}); err != nil {
		return err
	}
	connection, err := model.Find[Connection](ctx, run.ConnectionID)
	if err != nil {
		return finish(ctx, run, nil, 0, 0, nil, err)
	}

	snapshot, err := read(ctx, connection)
	if err != nil {
		return finish(ctx, run, &connection, 0, 0, nil, err)
	}
	found, added, err := apply(ctx, connection, snapshot)

	return finish(ctx, run, &connection, found, added, snapshot.warnings, err)
}

func finish(ctx context.Context, run *Sync, connection *Connection, found, added int, warnings []string, failure error) error {
	now := time.Now()
	if warnings == nil {
		warnings = []string{}
	}
	values := db.Values{"finished_at": now, "found": found, "added": added, "warnings": db.NewJSON(warnings)}
	if failure != nil {
		message := failure.Error()
		values["status"], values["error"] = Failed, message
	} else {
		values["status"] = Succeeded
	}
	if err := model.Update(ctx, run, values); err != nil {
		return err
	}
	if connection == nil {
		return nil
	}

	update := db.Values{"last_error": nil}
	if failure != nil {
		update["last_error"] = failure.Error()
	} else {
		update["synced_at"] = now
	}

	return model.Update(ctx, connection, update)
}

// seen is what one sync learned about one domain.
type seen struct {
	account      Account
	registration *registration
	zone         *zone
	ssl, dnssec  *string
	records      []Record
	recordsRead  bool
}

type snapshot struct {
	accounts []Account
	domains  map[string]*seen
	// complete holds the accounts whose registrations and zones were both read, so domains
	// missing from them really are gone.
	complete map[string]bool
	// registrationsRead holds the accounts whose registrations were read.
	registrationsRead map[string]bool
	warnings          []string
}

func (s *snapshot) warn(message string) {
	if !slices.Contains(s.warnings, message) {
		s.warnings = append(s.warnings, message)
	}
}

// refusedHint explains a refusal Cloudflare gave, naming the token permission the sync needed.
// It reports false for errors that aren't Cloudflare's answer, such as a network failure.
func refusedHint(err error, permission string) (string, bool) {
	var refused *Refused
	if !errors.As(err, &refused) {
		return "", false
	}
	if refused.Forbidden() {
		return fmt.Sprintf("%s Give the token the %s permission.", strings.TrimSuffix(refused.Message, ".")+".", permission), true
	}

	return refused.Message, true
}

func read(ctx context.Context, connection Connection) (*snapshot, error) {
	cf := cloudflare{token: connection.Token.Value}
	snap := &snapshot{domains: map[string]*seen{}, complete: map[string]bool{}, registrationsRead: map[string]bool{}}

	if connection.AccountID != nil && *connection.AccountID != "" {
		account, err := cf.account(ctx, *connection.AccountID)
		if err != nil {
			if _, refused := refusedHint(err, ""); !refused {
				return nil, err
			}
			account = Account{ID: *connection.AccountID, Name: *connection.AccountID}
		}
		snap.accounts = []Account{account}
	} else {
		accounts, err := cf.accounts(ctx)
		if err != nil {
			if hint, refused := refusedHint(err, "Account Settings Read"); refused {
				return nil, errors.New("Cloudflare refused to list the token's accounts: " + hint)
			}
			return nil, err
		}
		if len(accounts) == 0 {
			return nil, errors.New("this token can't see any Cloudflare account. Give it access to the accounts whose domains you want, or enter an account ID")
		}
		snap.accounts = accounts
	}

	for _, account := range snap.accounts {
		at := func(name string) *seen {
			name = strings.ToLower(strings.TrimSuffix(name, "."))
			if snap.domains[name] == nil {
				snap.domains[name] = &seen{account: account}
			}
			return snap.domains[name]
		}

		complete := true
		registrations, err := cf.registrations(ctx, account.ID)
		if err != nil {
			hint, refused := refusedHint(err, "Account › Registrar Domains › Read")
			if !refused {
				return nil, err
			}
			snap.warn(fmt.Sprintf("Couldn't read registrations in %s: %s", account.Name, hint))
			complete = false
		} else {
			snap.registrationsRead[account.ID] = true
		}
		for _, r := range registrations {
			r := r
			at(r.DomainName).registration = &r
		}

		zones, err := cf.zones(ctx, account.ID)
		if err != nil {
			hint, refused := refusedHint(err, "Zone › Zone › Read")
			if !refused {
				return nil, err
			}
			snap.warn(fmt.Sprintf("Couldn't read DNS zones in %s: %s", account.Name, hint))
			complete = false
		}
		for _, z := range zones {
			z := z
			s := at(z.Name)
			s.zone = &z
			if mode, err := cf.sslMode(ctx, z.ID); err == nil {
				s.ssl = &mode
			} else if hint, refused := refusedHint(err, "Zone › Zone Settings › Read"); refused {
				snap.warn("Couldn't read SSL modes: " + hint)
			} else {
				return nil, err
			}
			if status, err := cf.dnssec(ctx, z.ID); err == nil {
				s.dnssec = &status
			} else if hint, refused := refusedHint(err, "Zone › DNS › Read"); refused {
				snap.warn("Couldn't read DNSSEC: " + hint)
			} else {
				return nil, err
			}
			if records, err := cf.records(ctx, z.ID); err == nil {
				s.records, s.recordsRead = records, true
			} else if hint, refused := refusedHint(err, "Zone › DNS › Read"); refused {
				snap.warn("Couldn't read DNS records: " + hint)
			} else {
				return nil, err
			}
		}
		snap.complete[account.ID] = complete
	}

	return snap, nil
}

// apply saves what a sync saw: new domains, changed ones, and ones that went missing.
func apply(ctx context.Context, connection Connection, snap *snapshot) (found, added int, err error) {
	now := time.Now()
	if err := model.Update(ctx, &connection, db.Values{"accounts": db.NewJSON(snap.accounts)}); err != nil {
		return 0, 0, err
	}

	names := slices.Sorted(maps.Keys(snap.domains))
	for _, name := range names {
		s := snap.domains[name]
		values := db.Values{
			"connection_id": connection.ID, "account_id": s.account.ID, "account_name": s.account.Name,
			"synced_at": now, "missing_since": nil,
		}
		if r := s.registration; r != nil {
			values["registrar"] = Cloudflare
			values["status"] = r.Status
			values["registered_on"] = dateOf(r.CreatedAt)
			values["expires_on"] = dateOf(r.ExpiresAt)
			values["auto_renew"] = r.AutoRenew
			values["locked"] = r.Locked
			values["privacy_mode"] = r.PrivacyMode
		}
		if z := s.zone; z != nil {
			nameServers := z.NameServers
			if nameServers == nil {
				nameServers = []string{}
			}
			values["zone_id"] = z.ID
			values["zone_status"] = z.Status
			values["plan"] = nullable(z.Plan.Name)
			values["name_servers"] = db.NewJSON(nameServers)
			values["original_registrar"] = z.OriginalRegistrar
			if s.ssl != nil {
				values["ssl_mode"] = *s.ssl
			}
			if s.dnssec != nil {
				values["dnssec"] = *s.dnssec
			}
			if s.recordsRead {
				values["dns_records"] = db.NewJSON(s.records)
			}
		}

		existing, err := model.Query[Domain]().WhereEq("name", name).First(ctx)
		switch {
		case db.IsNotFound(err):
			domain := Domain{
				Name: name, Registrar: Elsewhere, NameServers: db.NewJSON([]string{}), DNSRecords: db.NewJSON([]Record{}),
				PortalFields: db.NewJSON(defaultPortalFields()),
			}
			if err := model.Create(ctx, &domain); err != nil {
				return found, added, err
			}
			if err := model.Update(ctx, &domain, values); err != nil {
				return found, added, err
			}
			domain, err = model.Find[Domain](ctx, domain.ID)
			if err != nil {
				return found, added, err
			}
			if err := event.Dispatch(ctx, DomainFound{Domain: domain}); err != nil {
				return found, added, err
			}
			added++
		case err != nil:
			return found, added, err
		default:
			if s.registration == nil && existing.Registrar == Cloudflare && snap.registrationsRead[s.account.ID] {
				// The registration left Cloudflare, such as a transfer out, while the zone stayed.
				values["registrar"] = Elsewhere
				values["status"], values["auto_renew"], values["locked"], values["privacy_mode"] = nil, nil, nil, nil
			}
			before := existing
			if err := model.Update(ctx, &existing, values); err != nil {
				return found, added, err
			}
			updated, err := model.Find[Domain](ctx, existing.ID)
			if err != nil {
				return found, added, err
			}
			if _, err := Renewed(ctx, updated, before.ExpiresOn); err != nil {
				return found, added, err
			}
			if changes := changed(before, updated); len(changes) > 0 {
				if err := event.Dispatch(ctx, DomainChanged{Domain: updated, Changes: changes}); err != nil {
					return found, added, err
				}
			}
		}
		found++
	}

	// Domains this connection found before, in accounts read in full, that weren't there now.
	complete := []any{}
	for id, ok := range snap.complete {
		if ok {
			complete = append(complete, id)
		}
	}
	if len(complete) > 0 {
		query := model.Query[Domain]().WhereEq("connection_id", connection.ID).WhereIn("account_id", complete).WhereNull("missing_since")
		if len(names) > 0 {
			gone := make([]any, len(names))
			for i, name := range names {
				gone[i] = name
			}
			query = query.WhereNotIn("name", gone)
		}
		if _, err := query.Update(ctx, db.Values{"missing_since": now}); err != nil {
			return found, added, err
		}
	}

	return found, added, nil
}

// changed lists the fields a sync changed that people act on.
func changed(before, after Domain) map[string]Change {
	changes := map[string]Change{}
	compare := func(key string, from, to any) {
		if fmt.Sprint(from) != fmt.Sprint(to) {
			changes[key] = Change{From: from, To: to}
		}
	}
	compare("registrar", string(before.Registrar), string(after.Registrar))
	compare("status", deref(before.Status), deref(after.Status))
	compare("expires_on", dateString(before.ExpiresOn), dateString(after.ExpiresOn))
	compare("auto_renew", derefBool(before.AutoRenew), derefBool(after.AutoRenew))
	compare("locked", derefBool(before.Locked), derefBool(after.Locked))
	compare("name_servers", strings.Join(before.NameServers.V, ","), strings.Join(after.NameServers.V, ","))
	compare("zone_status", deref(before.ZoneStatus), deref(after.ZoneStatus))
	if _, ok := changes["name_servers"]; ok {
		changes["name_servers"] = Change{From: before.NameServers.V, To: after.NameServers.V}
	}

	return changes
}

func dateOf(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}

	return date.Of(t.UTC())
}

func dateString(d *date.Date) any {
	if d == nil || d.IsZero() {
		return nil
	}

	return d.String()
}

func deref(s *string) any {
	if s == nil {
		return nil
	}

	return *s
}

func derefBool(b *bool) any {
	if b == nil {
		return nil
	}

	return *b
}

func nullable(s string) any {
	if s == "" {
		return nil
	}

	return s
}

type syncCommand struct{}

func (*syncCommand) Name() string { return "domains:sync" }
func (*syncCommand) Description() string {
	return "Queue a sync of every connected Cloudflare account's domains"
}

func (*syncCommand) Run(ctx context.Context, out *console.Console) error {
	queued, err := QueueAll(ctx, "schedule", nil)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Queued %d syncs.", len(queued)))

	return nil
}

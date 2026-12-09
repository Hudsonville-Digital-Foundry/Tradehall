package cloudflare

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/schema"
)

// Connection is a read-only Cloudflare API token and the accounts it reaches.
type Connection struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Token is encrypted with APP_KEY and never leaves the server.
	Token crypt.Encrypted[string] `json:"-"`
	// TokenHint is the token's last four characters, so people can tell tokens apart.
	TokenHint string `json:"token_hint"`
	// AccountID limits the connection to one Cloudflare account. Empty reaches every account the
	// token can see.
	AccountID *string            `json:"account_id"`
	Accounts  db.JSON[[]Account] `json:"accounts"`
	// Abilities are what the last check found the token may read, by Ability.
	Abilities db.JSON[map[Ability]bool] `json:"abilities"`
	CheckedAt *time.Time                `json:"checked_at"`
	// SyncedAt is the last time a module read through the connection without an error.
	SyncedAt *time.Time `json:"synced_at"`
	// LastError is what the last read through the connection failed with, if it did.
	LastError *string   `json:"last_error"`
	CreatedBy *int64    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Connection) TableName() string { return "cloudflare_connections" }

// Client is a client that uses the connection's token.
func (c Connection) Client() Client {
	return Client{Token: c.Token.Value}
}

// Can says whether the last check found the token may read what the ability names.
func (c Connection) Can(ability Ability) bool {
	return c.Abilities.V[ability]
}

// Ability is something a token may read, each from one Cloudflare permission.
type Ability string

const (
	ReadZones            Ability = "zones"
	ReadRegistrar        Ability = "registrar"
	ReadZoneAnalytics    Ability = "zone_analytics"
	ReadAccountAnalytics Ability = "account_analytics"
)

// Permission is a Cloudflare token permission, what it's for, and the ability it gives.
type Permission struct {
	Ability Ability `json:"ability"`
	Name    string  `json:"name"`
	Use     string  `json:"use"`
}

// Permissions are the read-only permissions Tradehall uses, in the order Cloudflare's token page
// lists them.
var Permissions = []Permission{
	{Name: "Account › Account Analytics › Read", Use: "Websites: visitors and Core Web Vitals from Web Analytics", Ability: ReadAccountAnalytics},
	{Name: "Account › Account Settings › Read", Use: "Lists the token's accounts and their names"},
	{Name: "Account › Registrar Domains › Read", Use: "Domains: registrations, expiry, auto-renew, lock, privacy", Ability: ReadRegistrar},
	{Name: "Zone › Analytics › Read", Use: "Websites: requests, visits, bandwidth, cache and errors", Ability: ReadZoneAnalytics},
	{Name: "Zone › Zone › Read", Use: "Domains and Websites: zones and nameservers", Ability: ReadZones},
	{Name: "Zone › Zone Settings › Read", Use: "Domains: SSL mode"},
	{Name: "Zone › DNS › Read", Use: "Domains: DNS records and DNSSEC"},
}

// ConnectionAdded is dispatched when a token is connected, so modules can read through it at once.
type ConnectionAdded struct {
	Connection Connection
	By         *int64
}

// ConnectionChanged is dispatched when a connection's token or account changes.
type ConnectionChanged struct {
	Connection Connection
}

const tokenMissing = "Paste a Cloudflare API token."

// Connect checks a token, finds the accounts it reaches and what it may read, and saves it.
// An *Unreachable error says what's wrong with the token or the account ID.
func Connect(ctx context.Context, name, token, accountID string, by *int64) (Connection, error) {
	token, accountID = strings.TrimSpace(token), strings.TrimSpace(accountID)
	if token == "" {
		return Connection{}, &Unreachable{Message: tokenMissing}
	}
	client := Client{Token: token}
	accounts, err := Discover(ctx, client, accountID)
	if err != nil {
		return Connection{}, err
	}
	now := date.Now(ctx)
	connection := Connection{
		Name: strings.TrimSpace(name), Token: crypt.NewEncrypted(token), TokenHint: hint(token),
		Accounts: db.NewJSON(accounts), Abilities: db.NewJSON(abilities(ctx, client, accounts)), CheckedAt: &now, CreatedBy: by,
	}
	if connection.Name == "" && len(accounts) > 0 {
		connection.Name = accounts[0].Name
	}
	if accountID != "" {
		connection.AccountID = &accountID
	}
	if err := model.Create(ctx, &connection); err != nil {
		return connection, err
	}

	return connection, event.Dispatch(ctx, ConnectionAdded{Connection: connection, By: by})
}

// Change renames a connection, and checks and saves a new token or account ID when given. An
// empty token keeps the saved one.
func Change(ctx context.Context, connection Connection, name, token, accountID string) (Connection, error) {
	token, accountID = strings.TrimSpace(token), strings.TrimSpace(accountID)
	values := db.Values{"name": strings.TrimSpace(name), "account_id": nullable(accountID), "updated_at": date.Now(ctx)}
	changed := token != "" || accountID != orEmpty(connection.AccountID)
	if changed {
		current := connection.Token.Value
		if token != "" {
			current = token
		}
		client := Client{Token: current}
		accounts, err := Discover(ctx, client, accountID)
		if err != nil {
			return connection, err
		}
		now := date.Now(ctx)
		values["accounts"] = db.NewJSON(accounts)
		values["abilities"] = db.NewJSON(abilities(ctx, client, accounts))
		values["checked_at"] = now
	}
	if token != "" {
		values["token"], values["token_hint"], values["last_error"] = crypt.NewEncrypted(token), hint(token), nil
	}
	if _, err := db.Table("cloudflare_connections").WhereEq("id", connection.ID).Update(ctx, values); err != nil {
		return connection, err
	}
	updated, err := model.Find[Connection](ctx, connection.ID)
	if err != nil || !changed {
		return updated, err
	}

	return updated, event.Dispatch(ctx, ConnectionChanged{Connection: updated})
}

// Remove deletes a connection. What modules read through it stays, without its connection.
func Remove(ctx context.Context, connection Connection) error {
	return model.Delete(ctx, &connection)
}

// Check reads again which accounts the connection reaches and what it may read.
func Check(ctx context.Context, connection Connection) (Connection, error) {
	client := connection.Client()
	accounts, err := Discover(ctx, client, orEmpty(connection.AccountID))
	now := date.Now(ctx)
	values := db.Values{"checked_at": now, "updated_at": now}
	if err != nil {
		var unreachable *Unreachable
		if !errors.As(err, &unreachable) {
			return connection, err
		}
		values["last_error"], values["abilities"] = unreachable.Message, db.NewJSON(map[Ability]bool{})
	} else {
		values["accounts"], values["abilities"] = db.NewJSON(accounts), db.NewJSON(abilities(ctx, client, accounts))
	}
	if _, err := db.Table("cloudflare_connections").WhereEq("id", connection.ID).Update(ctx, values); err != nil {
		return connection, err
	}

	return model.Find[Connection](ctx, connection.ID)
}

// Report records how a module's read through the connection went: nil marks it synced now, and an
// error is kept to show on the connection.
func Report(ctx context.Context, connectionID int64, failure error) error {
	now := date.Now(ctx)
	values := db.Values{"updated_at": now}
	if failure == nil {
		values["synced_at"], values["last_error"] = now, nil
	} else {
		values["last_error"] = failure.Error()
	}
	_, err := db.Table("cloudflare_connections").WhereEq("id", connectionID).Update(ctx, values)

	return err
}

// abilities tries one small read for each ability on the first account and zone the token reaches.
func abilities(ctx context.Context, client Client, accounts []Account) map[Ability]bool {
	found := map[Ability]bool{}
	if len(accounts) == 0 {
		return found
	}
	account := accounts[0].ID
	found[ReadRegistrar] = client.ReadsRegistrar(ctx, account) == nil
	zone, err := client.FirstZone(ctx, account)
	found[ReadZones] = err == nil && zone != nil
	end := date.Now(ctx).UTC().Truncate(time.Hour)
	since, until := end.Add(-time.Hour).Format(time.RFC3339), end.Format(time.RFC3339)
	if zone != nil {
		_, err = GraphQL[map[string]any](ctx, client, `query ($zone: String!, $since: String!, $until: String!) {
  viewer { zones(filter: {zoneTag: $zone}) { httpRequestsAdaptiveGroups(limit: 1, filter: {datetime_geq: $since, datetime_lt: $until}) { count } } }
}`, map[string]any{"zone": zone.ID, "since": since, "until": until})
		found[ReadZoneAnalytics] = err == nil
	}
	_, err = GraphQL[map[string]any](ctx, client, `query ($account: String!, $since: String!, $until: String!) {
  viewer { accounts(filter: {accountTag: $account}) { rumPageloadEventsAdaptiveGroups(limit: 1, filter: {datetime_geq: $since, datetime_lt: $until}) { count } } }
}`, map[string]any{"account": account, "since": since, "until": until})
	found[ReadAccountAnalytics] = err == nil

	return found
}

// ZoneMatch is where a hostname is served from: the connection whose token reaches its zone.
type ZoneMatch struct {
	Connection Connection
	Zone       Zone
}

// FindZone finds the Cloudflare zone that serves a hostname, such as example.com for
// www.example.com, in any connection. ok is false when no connection reaches one.
func FindZone(ctx context.Context, hostname string) (ZoneMatch, bool, error) {
	connections, err := model.Query[Connection]().OrderBy("id").Get(ctx)
	if err != nil {
		return ZoneMatch{}, false, err
	}
	labels := strings.Split(strings.ToLower(strings.TrimSuffix(hostname, ".")), ".")
	for _, connection := range connections {
		client := connection.Client()
		for i := 0; i < len(labels)-1; i++ {
			name := strings.Join(labels[i:], ".")
			zones, err := client.ZonesNamed(ctx, name, orEmpty(connection.AccountID))
			if IsRefused(err) {
				break
			}
			if err != nil {
				return ZoneMatch{}, false, err
			}
			if len(zones) > 0 {
				return ZoneMatch{Connection: connection, Zone: zones[0]}, true, nil
			}
		}
	}

	return ZoneMatch{}, false, nil
}

func hint(token string) string {
	if len(token) <= 4 {
		return token
	}

	return token[len(token)-4:]
}

func nullable(s string) any {
	if s == "" {
		return nil
	}

	return s
}

func orEmpty(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

// moveConnections takes over the tokens Settings > Domains held, so nobody connects again.
func moveConnections(ctx context.Context) error {
	moved, err := schema.HasTable(ctx, "domain_connections")
	if err != nil {
		return err
	}
	if moved {
		if err := schema.Rename(ctx, "domain_connections", "cloudflare_connections"); err != nil {
			return err
		}
	} else {
		err := schema.Create(ctx, "cloudflare_connections", func(table *schema.Blueprint) {
			table.ID()
			table.String("name")
			table.Text("token")
			table.String("token_hint").Length(8)
			table.String("account_id").Length(64).Nullable()
			table.JSON("accounts").Default("[]")
			table.Timestamp("synced_at").Nullable()
			table.Text("last_error").Nullable()
			table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
			table.Timestamps()
		})
		if err != nil {
			return err
		}
	}
	err = schema.Alter(ctx, "cloudflare_connections", func(table *schema.Blueprint) {
		table.JSON("abilities").Default("{}")
		table.Timestamp("checked_at").Nullable()
	})
	if err != nil || !moved {
		return err
	}

	// Whoever managed the tokens under Domains manages them here.
	roles, err := db.Table("role_permissions").WhereEq("permission", "domains.domains.manage").
		WhereEq("effect", "allow").WhereNull("conditions").Pluck[int64](ctx, "role_id")
	if err != nil {
		return err
	}
	now := time.Now()
	for _, role := range roles {
		err := db.Table("role_permissions").Insert(ctx, db.Values{
			"role_id": role, "permission": ManagePermission, "effect": "allow", "created_at": now, "updated_at": now,
		})
		if err != nil {
			return fmt.Errorf("granting %s: %w", ManagePermission, err)
		}
	}

	return nil
}

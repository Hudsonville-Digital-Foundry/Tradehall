package domains

import (
	"context"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// Connection is a Cloudflare API token and the accounts it reaches.
type Connection struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Token is a read-only Cloudflare API token, encrypted with APP_KEY. It never leaves the server.
	Token crypt.Encrypted[string] `json:"-"`
	// TokenHint is the token's last four characters, so people can tell tokens apart.
	TokenHint string `json:"token_hint"`
	// AccountID limits the connection to one Cloudflare account. Empty syncs every account the
	// token can see.
	AccountID *string            `json:"account_id"`
	Accounts  db.JSON[[]Account] `json:"accounts"`
	SyncedAt  *time.Time         `json:"synced_at"`
	LastError *string            `json:"last_error"`
	CreatedBy *int64             `json:"created_by"`
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
}

// Account is a Cloudflare account a connection reaches.
type Account struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Registrar says who a domain is registered with.
type Registrar string

const (
	// Cloudflare is a domain registered with Cloudflare Registrar, whose dates sync.
	Cloudflare Registrar = "cloudflare"
	// Elsewhere is a domain whose DNS is on Cloudflare but whose registration is with another
	// registrar. Staff enter its renewal date by hand.
	Elsewhere Registrar = "other"
)

// Portal sections staff can show a client for each domain.
const (
	ShowRegistration = "registration"
	ShowSecurity     = "security"
	ShowNameservers  = "nameservers"
	ShowDNS          = "dns"
)

var portalSections = []string{ShowRegistration, ShowSecurity, ShowNameservers, ShowDNS}

// Domain is a domain found in a connected Cloudflare account: its registration, its zone, or both.
type Domain struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	ConnectionID *int64    `json:"connection_id"`
	AccountID    *string   `json:"account_id"`
	AccountName  *string   `json:"account_name"`
	ClientID     *int64    `json:"client_id"`
	Registrar    Registrar `json:"registrar"`

	// Registration, from Cloudflare Registrar.
	Status       *string    `json:"status"`
	RegisteredOn *date.Date `json:"registered_on"`
	ExpiresOn    *date.Date `json:"expires_on"`
	AutoRenew    *bool      `json:"auto_renew"`
	Locked       *bool      `json:"locked"`
	PrivacyMode  *string    `json:"privacy_mode"`

	// Zone, from Cloudflare DNS.
	ZoneID            *string           `json:"zone_id"`
	ZoneStatus        *string           `json:"zone_status"`
	Plan              *string           `json:"plan"`
	NameServers       db.JSON[[]string] `json:"name_servers"`
	OriginalRegistrar *string           `json:"original_registrar"`
	SSLMode           *string           `json:"ssl_mode" db:"ssl_mode"`
	DNSSEC            *string           `json:"dnssec" db:"dnssec"`
	DNSRecords        db.JSON[[]Record] `json:"dns_records" db:"dns_records"`

	// What the client sees in the portal.
	PortalVisible bool              `json:"portal_visible"`
	PortalFields  db.JSON[[]string] `json:"portal_fields"`

	// Kept by staff, since Cloudflare's API doesn't return registrant contacts.
	Registrant *string `json:"registrant"`
	Notes      *string `json:"notes"`

	// Renewal billing. RenewalCost is what the registrar charges a year, which the markup in
	// Settings > Domains applies to. RenewalPrice, when set, is what the client pays a year instead.
	RenewalCost  *numeric.Decimal `json:"renewal_cost"`
	RenewalPrice *numeric.Decimal `json:"renewal_price"`
	BillRenewals bool             `json:"bill_renewals" db:",default"`

	SyncedAt *time.Time `json:"synced_at"`
	// MissingSince is when a sync last failed to find the domain in its account, such as after
	// it was transferred away or deleted.
	MissingSince *time.Time `json:"missing_since"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`

	Client     *models.Client `json:"client,omitzero" model:"belongs_to"`
	Connection *Connection    `json:"connection,omitzero" model:"belongs_to"`
}

// Record is one DNS record in a domain's zone.
type Record struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Proxied bool   `json:"proxied"`
	TTL     int    `json:"ttl"`
}

// DaysLeft is the days until the domain expires, negative once it has, or false when the expiry
// date isn't known.
func (d Domain) DaysLeft(today date.Date) (int, bool) {
	if d.ExpiresOn == nil || d.ExpiresOn.IsZero() {
		return 0, false
	}

	return today.DaysUntil(*d.ExpiresOn), true
}

// Shows says whether staff chose to show a client one of the portal sections.
func (d Domain) Shows(section string) bool {
	for _, chosen := range d.PortalFields.V {
		if chosen == section {
			return true
		}
	}

	return false
}

// SyncStatus is where a sync run is.
type SyncStatus string

const (
	Queued    SyncStatus = "queued"
	Running   SyncStatus = "running"
	Succeeded SyncStatus = "succeeded"
	Failed    SyncStatus = "failed"
	Cancelled SyncStatus = "cancelled"
)

// Sync is one run reading a connection's domains from Cloudflare.
type Sync struct {
	ID           int64             `json:"id"`
	ConnectionID int64             `json:"connection_id"`
	Status       SyncStatus        `json:"status"`
	Trigger      string            `json:"trigger"`
	RequestedBy  *int64            `json:"requested_by"`
	Error        *string           `json:"error"`
	Warnings     db.JSON[[]string] `json:"warnings"`
	Found        int               `json:"found"`
	Added        int               `json:"added"`
	StartedAt    *time.Time        `json:"started_at"`
	FinishedAt   *time.Time        `json:"finished_at"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`

	Connection *Connection `json:"connection,omitzero" model:"belongs_to"`
}

func (Sync) TableName() string { return "domain_syncs" }

func (Connection) TableName() string { return "domain_connections" }

// Reminder records a renewal reminder already sent, so each fires once per expiry date.
type Reminder struct {
	ID        int64     `json:"id"`
	DomainID  int64     `json:"domain_id"`
	ExpiresOn date.Date `json:"expires_on"`
	// Days is the threshold that fired, or 0 for the domain having expired.
	Days      int       `json:"days"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Reminder) TableName() string { return "domain_reminders" }

func createDomainTables(ctx context.Context) error {
	if err := schema.Create(ctx, "domain_connections", func(table *schema.Blueprint) {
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
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "domains", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.ForeignID("connection_id").Nullable().References("domain_connections").NullOnDelete()
		table.String("account_id").Length(64).Nullable()
		table.String("account_name").Nullable()
		table.ForeignID("client_id").Nullable().Constrained().NullOnDelete()
		table.String("registrar").Length(16).Default(string(Elsewhere))

		table.String("status").Length(32).Nullable()
		table.Date("registered_on").Nullable()
		table.Date("expires_on").Nullable()
		table.Boolean("auto_renew").Nullable()
		table.Boolean("locked").Nullable()
		table.String("privacy_mode").Length(32).Nullable()

		table.String("zone_id").Length(64).Nullable()
		table.String("zone_status").Length(32).Nullable()
		table.String("plan").Nullable()
		table.JSON("name_servers").Default("[]")
		table.String("original_registrar").Nullable()
		table.String("ssl_mode").Length(32).Nullable()
		table.String("dnssec").Length(32).Nullable()
		table.JSON("dns_records").Default("[]")

		table.Boolean("portal_visible").Default(false)
		table.JSON("portal_fields").Default("[]")
		table.String("registrant").Nullable()
		table.Text("notes").Nullable()
		table.Decimal("renewal_cost", 10, 2).Nullable()
		table.Decimal("renewal_price", 10, 2).Nullable()
		table.Boolean("bill_renewals").Default(true)

		table.Timestamp("synced_at").Nullable()
		table.Timestamp("missing_since").Nullable()
		table.Timestamps()

		table.Index("client_id")
		table.Index("expires_on")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "domain_syncs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("connection_id").References("domain_connections").CascadeOnDelete()
		table.String("status").Length(16)
		table.String("trigger").Length(16)
		table.ForeignID("requested_by").Nullable().References("users").NullOnDelete()
		table.Text("error").Nullable()
		table.JSON("warnings").Default("[]")
		table.Integer("found").Default(0)
		table.Integer("added").Default(0)
		table.Timestamp("started_at").Nullable()
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()

		table.Index("status", "created_at")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "domain_reminders", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("domain_id").Constrained().CascadeOnDelete()
		table.Date("expires_on")
		table.Integer("days")
		table.Timestamps()

		table.Unique("domain_id", "expires_on", "days")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "domain_renewals", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("domain_id").Constrained().CascadeOnDelete()
		table.ForeignID("client_id").Nullable().Constrained().NullOnDelete()
		table.Date("from_date").Nullable()
		table.Date("expires_on")
		table.Integer("years")
		table.Decimal("amount", 10, 2).Default(0)
		table.ForeignID("billable_item_id").Nullable().References("billable_items").NullOnDelete()
		table.String("skipped").Nullable()
		table.Timestamps()

		table.Unique("domain_id", "expires_on")
	})
}

package m365

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// Tenant is a client's Microsoft 365 organization that the business looks after.
type Tenant struct {
	ID       int64  `json:"id"`
	ClientID int64  `json:"client_id"`
	Name     string `json:"name"`
	// Domain is the tenant's default domain, such as contoso.onmicrosoft.com or contoso.com.
	Domain string `json:"domain"`
	// TenantID is the directory's GUID from Entra, which a later sync uses.
	TenantID *string `json:"tenant_id" db:"tenant_id"`
	// AdminAccess is how the business reaches the tenant: gdap, admin_account, or none.
	AdminAccess AdminAccess `json:"admin_access" db:",default"`
	// GDAPExpiresOn is when the delegated admin relationship ends, if there is one.
	GDAPExpiresOn *date.Date `json:"gdap_expires_on" db:"gdap_expires_on"`
	Notes         *string    `json:"notes"`
	PortalVisible bool       `json:"portal_visible" db:",default"`
	// GraphConsentedAt is when an admin let the app read the tenant through Microsoft Graph.
	GraphConsentedAt *time.Time `json:"graph_consented_at" db:"graph_consented_at"`
	GraphSyncedAt    *time.Time `json:"graph_synced_at" db:"graph_synced_at"`
	GraphError       *string    `json:"graph_error" db:"graph_error"`
	// SeatsFollowMicrosoft lets a sync set each subscription's seats, and so its agreement, to
	// what Microsoft reports.
	SeatsFollowMicrosoft bool `json:"seats_follow_microsoft" db:",default"`
	// GDAPReminder is the smallest reminder threshold, in days, already sent for GDAPExpiresOn.
	GDAPReminder *int      `json:"-" db:"gdap_reminder"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	Client        *models.Client `json:"client,omitzero" model:"belongs_to"`
	Subscriptions []Subscription `json:"subscriptions,omitzero" model:"has_many"`
}

func (Tenant) TableName() string { return "m365_tenants" }

type AdminAccess string

const (
	GDAP         AdminAccess = "gdap"
	AdminAccount AdminAccess = "admin_account"
	NoAccess     AdminAccess = "none"
)

var adminAccesses = []string{string(GDAP), string(AdminAccount), string(NoAccess)}

// Term is how long a subscription commits to. Under Microsoft's new commerce, seats on an annual
// or three-year term can only be reduced at renewal.
type Term string

const (
	Monthly   Term = "monthly"
	Annual    Term = "annual"
	ThreeYear Term = "three_year"
)

var terms = []string{string(Monthly), string(Annual), string(ThreeYear)}

// BillsAs is how a subscription's seats reach the client's agreement.
type BillsAs string

const (
	// NotBilled keeps the seats off any agreement.
	NotBilled BillsAs = "none"
	// AsUsers makes the agreement's user count follow the seats.
	AsUsers BillsAs = "users"
	// AsLine makes the quantity of one of the agreement's add-ons follow the seats.
	AsLine BillsAs = "line"
)

var billsAs = []string{string(NotBilled), string(AsUsers), string(AsLine)}

// Subscription is a license the client pays Microsoft for, such as 12 seats of Microsoft 365
// Business Premium, and how those seats are billed to the client.
type Subscription struct {
	ID       int64  `json:"id"`
	TenantID int64  `json:"tenant_id" db:"tenant_id"`
	Product  string `json:"product"`
	// SKU is Microsoft's part number, such as SPB, which a later sync matches on.
	SKU   *string `json:"sku" db:"sku"`
	Seats int     `json:"seats" db:",default"`
	// Assigned is how many seats are given to users, when known.
	Assigned  *int       `json:"assigned"`
	Term      Term       `json:"term" db:",default"`
	RenewsOn  *date.Date `json:"renews_on"`
	AutoRenew bool       `json:"auto_renew" db:",default"`
	// Cost is what one seat costs the business a month.
	Cost        *numeric.Decimal `json:"cost"`
	AgreementID *int64           `json:"agreement_id"`
	BillsAs     BillsAs          `json:"bills_as" db:",default"`
	// Line is the description of the agreement add-on the seats set, when BillsAs is AsLine.
	Line *string `json:"line"`
	// MicrosoftSeats is the seat count the last sync read, when it matched this subscription's SKU.
	MicrosoftSeats *int `json:"microsoft_seats"`
	// RenewalReminder is the smallest reminder threshold, in days, already sent for RenewsOn.
	RenewalReminder *int      `json:"-"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (Subscription) TableName() string { return "m365_subscriptions" }

// Unused is how many seats are paid for but not given to anyone, when the assigned count is known.
func (s Subscription) Unused() (int, bool) {
	if s.Assigned == nil {
		return 0, false
	}

	return max(s.Seats-*s.Assigned, 0), true
}

func createTables(ctx context.Context) error {
	err := schema.Create(ctx, "m365_tenants", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("domain")
		table.String("tenant_id").Length(64).Nullable()
		table.String("admin_access").Length(16).Default(string(GDAP))
		table.Date("gdap_expires_on").Nullable()
		table.Text("notes").Nullable()
		table.Boolean("portal_visible").Default(true)
		table.Integer("gdap_reminder").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "m365_subscriptions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tenant_id").References("m365_tenants").CascadeOnDelete()
		table.String("product")
		table.String("sku").Length(64).Nullable()
		table.Integer("seats").Default(0)
		table.Integer("assigned").Nullable()
		table.String("term").Length(16).Default(string(Monthly))
		table.Date("renews_on").Nullable()
		table.Boolean("auto_renew").Default(true)
		table.Decimal("cost", 12, 2).Nullable()
		table.ForeignID("agreement_id").Nullable().References("agreements").NullOnDelete()
		table.String("bills_as").Length(8).Default(string(NotBilled))
		table.String("line").Nullable()
		table.Integer("renewal_reminder").Nullable()
		table.Timestamps()
	})
}

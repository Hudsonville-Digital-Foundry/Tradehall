package workspace

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// Customer is a client's Google Workspace account (Google calls it a customer) that the business
// looks after.
type Customer struct {
	ID       int64  `json:"id"`
	ClientID int64  `json:"client_id"`
	Name     string `json:"name"`
	// Domain is the account's primary domain, such as craftcoffee.com.
	Domain string `json:"domain"`
	// AdminEmail is the super admin the service account acts as when it reads the account.
	AdminEmail *string `json:"admin_email" db:"admin_email"`
	// GoogleID is Google's customer ID, such as C01abc23d, which a sync fills in.
	GoogleID      *string `json:"google_id" db:"google_id"`
	Notes         *string `json:"notes"`
	PortalVisible bool    `json:"portal_visible" db:",default"`
	// ConnectedAt is when a sync first got in through domain-wide delegation.
	ConnectedAt *time.Time `json:"connected_at" db:"connected_at"`
	SyncedAt    *time.Time `json:"synced_at" db:"synced_at"`
	SyncError   *string    `json:"sync_error" db:"sync_error"`
	// SeatsFollowAssigned lets a sync set each subscription's seats, and so its agreement, to the
	// licenses assigned in Google, which is what a Flexible plan bills.
	SeatsFollowAssigned bool      `json:"seats_follow_assigned" db:",default"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`

	Client        *models.Client `json:"client,omitzero" model:"belongs_to"`
	Subscriptions []Subscription `json:"subscriptions,omitzero" model:"has_many"`
}

func (Customer) TableName() string { return "workspace_customers" }

// Plan is how a subscription is bought from Google. On an annual plan seats can be added at any
// time but only lowered at renewal; a flexible plan bills each month for the licenses assigned.
type Plan string

const (
	Flexible Plan = "flexible"
	Annual   Plan = "annual"
)

var plans = []string{string(Flexible), string(Annual)}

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

// Subscription is a license the client pays Google for, such as 8 seats of Business Standard, and
// how those seats are billed to the client.
type Subscription struct {
	ID         int64  `json:"id"`
	CustomerID int64  `json:"customer_id" db:"customer_id"`
	Product    string `json:"product"`
	// SKU is Google's SKU ID, such as 1010020028 for Business Standard, which a sync matches on.
	SKU   *string `json:"sku" db:"sku"`
	Seats int     `json:"seats" db:",default"`
	// Assigned is how many licenses are given to users, when known.
	Assigned  *int       `json:"assigned"`
	Plan      Plan       `json:"plan" db:",default"`
	RenewsOn  *date.Date `json:"renews_on"`
	AutoRenew bool       `json:"auto_renew" db:",default"`
	// Cost is what one seat costs the business a month.
	Cost        *numeric.Decimal `json:"cost"`
	AgreementID *int64           `json:"agreement_id"`
	BillsAs     BillsAs          `json:"bills_as" db:",default"`
	// Line is the description of the agreement add-on the seats set, when BillsAs is AsLine.
	Line *string `json:"line"`
	// RenewalReminder is the smallest reminder threshold, in days, already sent for RenewsOn.
	RenewalReminder *int      `json:"-"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (Subscription) TableName() string { return "workspace_subscriptions" }

// Unused is how many seats are paid for but not given to anyone, when the assigned count is known.
func (s Subscription) Unused() (int, bool) {
	if s.Assigned == nil {
		return 0, false
	}

	return max(s.Seats-*s.Assigned, 0), true
}

// User is a person in a client's Workspace account as the last sync read them.
type User struct {
	ID         int64  `json:"id"`
	CustomerID int64  `json:"customer_id" db:"customer_id"`
	GoogleID   string `json:"google_id" db:"google_id"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Suspended  bool   `json:"suspended"`
	Archived   bool   `json:"archived"`
	Admin      bool   `json:"admin"`
	// Licenses are the product names of the licenses assigned to the user.
	Licenses db.JSON[[]string] `json:"licenses"`
	// Enrolled says the user has set up 2-Step Verification.
	Enrolled bool `json:"enrolled_2sv" db:"enrolled_2sv"`
	// Enforced says the account's policy requires 2-Step Verification for the user.
	Enforced    bool       `json:"enforced_2sv" db:"enforced_2sv"`
	LastLoginAt *time.Time `json:"last_login_at" db:"last_login_at"`
	CreatedAt   time.Time  `json:"-"`
	UpdatedAt   time.Time  `json:"-"`
}

func (User) TableName() string { return "workspace_users" }

// Licensed says the user holds at least one license.
func (u User) Licensed() bool { return len(u.Licenses.V) > 0 }

// Active says the user can sign in.
func (u User) Active() bool { return !u.Suspended && !u.Archived }

func createTables(ctx context.Context) error {
	err := schema.Create(ctx, "workspace_customers", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("domain")
		table.String("admin_email").Nullable()
		table.String("google_id").Length(32).Nullable()
		table.Text("notes").Nullable()
		table.Boolean("portal_visible").Default(true)
		table.Timestamp("connected_at").Nullable()
		table.Timestamp("synced_at").Nullable()
		table.Text("sync_error").Nullable()
		table.Boolean("seats_follow_assigned").Default(false)
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "workspace_subscriptions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("customer_id").References("workspace_customers").CascadeOnDelete()
		table.String("product")
		table.String("sku").Length(64).Nullable()
		table.Integer("seats").Default(0)
		table.Integer("assigned").Nullable()
		table.String("plan").Length(16).Default(string(Flexible))
		table.Date("renews_on").Nullable()
		table.Boolean("auto_renew").Default(true)
		table.Decimal("cost", 12, 2).Nullable()
		table.ForeignID("agreement_id").Nullable().References("agreements").NullOnDelete()
		table.String("bills_as").Length(8).Default(string(NotBilled))
		table.String("line").Nullable()
		table.Integer("renewal_reminder").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "workspace_users", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("customer_id").References("workspace_customers").CascadeOnDelete()
		table.String("google_id").Length(64)
		table.String("name")
		table.String("email")
		table.Boolean("suspended").Default(false)
		table.Boolean("archived").Default(false)
		table.Boolean("admin").Default(false)
		table.JSON("licenses").Default("[]")
		table.Boolean("enrolled_2sv").Default(false)
		table.Boolean("enforced_2sv").Default(false)
		table.Timestamp("last_login_at").Nullable()
		table.Timestamps()

		table.Index("customer_id")
	})
}

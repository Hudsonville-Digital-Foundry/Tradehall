package onepassword

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// Account is a client's 1Password account that the business pays for and looks after, with the
// seats it pays 1Password for and how those seats are billed to the client.
type Account struct {
	ID       int64  `json:"id"`
	ClientID int64  `json:"client_id"`
	Name     string `json:"name"`
	// SignInAddress is where the client's people sign in, such as creekside.1password.com.
	SignInAddress *string `json:"sign_in_address" db:"sign_in_address"`
	Region        Region  `json:"region" db:",default"`
	Plan          Plan    `json:"plan" db:",default"`
	// AccountUUID is 1Password's 26-character account ID, which every Users API path names.
	AccountUUID *string `json:"account_uuid" db:"account_uuid"`
	// OAuthClientID is the client ID of the OAuth application made in the client's account.
	OAuthClientID *string `json:"oauth_client_id" db:"oauth_client_id"`
	// ClientSecret is that application's client secret, encrypted with APP_KEY.
	ClientSecret *string `json:"-" db:"client_secret"`
	// Seats is how many seats the business pays 1Password for.
	Seats int `json:"seats" db:",default"`
	// ActiveUsers and SuspendedUsers are what the last sync counted.
	ActiveUsers    *int       `json:"active_users" db:"active_users"`
	SuspendedUsers *int       `json:"suspended_users" db:"suspended_users"`
	Billing        Cycle      `json:"billing" db:",default"`
	RenewsOn       *date.Date `json:"renews_on" db:"renews_on"`
	// Cost is what one seat costs the business a month.
	Cost        *numeric.Decimal `json:"cost"`
	AgreementID *int64           `json:"agreement_id"`
	BillsAs     BillsAs          `json:"bills_as" db:",default"`
	// Line is the description of the agreement add-on the seats set, when BillsAs is AsLine.
	Line *string `json:"line"`
	// SeatsFollowActive lets a sync set Seats, and so the agreement, to the active users.
	SeatsFollowActive bool       `json:"seats_follow_active" db:",default"`
	Notes             *string    `json:"notes"`
	ConnectedAt       *time.Time `json:"connected_at" db:"connected_at"`
	SyncedAt          *time.Time `json:"synced_at" db:"synced_at"`
	SyncError         *string    `json:"sync_error" db:"sync_error"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`

	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
}

func (Account) TableName() string { return "onepassword_accounts" }

// CanSync says whether the account has what a sync needs.
func (a Account) CanSync() bool {
	return a.AccountUUID != nil && a.OAuthClientID != nil && a.ClientSecret != nil && *a.ClientSecret != ""
}

// Unused is how many paid seats no active user takes, when a sync has counted them.
func (a Account) Unused() (int, bool) {
	if a.ActiveUsers == nil {
		return 0, false
	}

	return max(a.Seats-*a.ActiveUsers, 0), true
}

// Region is the 1Password server an account lives on, which decides the API's address.
type Region string

var regions = map[Region]string{
	"com": "https://api.1password.com",
	"ca":  "https://api.1password.ca",
	"eu":  "https://api.1password.eu",
	"ent": "https://api.ent.1password.com",
}

var regionNames = []string{"com", "ca", "eu", "ent"}

// Plan is what the client's account is on. Only Business and Enterprise have the Users API.
type Plan string

const (
	Teams      Plan = "teams"
	Business   Plan = "business"
	Enterprise Plan = "enterprise"
)

var plans = []string{string(Teams), string(Business), string(Enterprise)}

// Cycle is how often 1Password bills the account.
type Cycle string

var cycles = []string{"monthly", "annual"}

// BillsAs is how an account's seats reach the client's agreement.
type BillsAs string

const (
	NotBilled BillsAs = "none"
	AsUsers   BillsAs = "users"
	AsLine    BillsAs = "line"
)

var billsAs = []string{string(NotBilled), string(AsUsers), string(AsLine)}

// User is a person in a client's 1Password account as the last sync read them. People who haven't
// confirmed their invitation yet don't appear, since the Users API leaves them out.
type User struct {
	ID        int64      `json:"id"`
	AccountID int64      `json:"account_id" db:"account_id"`
	UUID      string     `json:"uuid" db:"uuid"`
	Name      string     `json:"name"`
	Email     string     `json:"email"`
	Suspended bool       `json:"suspended"`
	JoinedAt  *time.Time `json:"joined_at" db:"joined_at"`
	CreatedAt time.Time  `json:"-"`
	UpdatedAt time.Time  `json:"-"`
}

func (User) TableName() string { return "onepassword_users" }

func createTables(ctx context.Context) error {
	err := schema.Create(ctx, "onepassword_accounts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("sign_in_address").Nullable()
		table.String("region").Length(8).Default("com")
		table.String("plan").Length(16).Default(string(Business))
		table.String("account_uuid").Length(26).Nullable()
		table.String("oauth_client_id").Length(64).Nullable()
		table.Text("client_secret").Nullable()
		table.Integer("seats").Default(0)
		table.Integer("active_users").Nullable()
		table.Integer("suspended_users").Nullable()
		table.String("billing").Length(8).Default("monthly")
		table.Date("renews_on").Nullable()
		table.Decimal("cost", 12, 2).Nullable()
		table.ForeignID("agreement_id").Nullable().References("agreements").NullOnDelete()
		table.String("bills_as").Length(8).Default(string(NotBilled))
		table.String("line").Nullable()
		table.Boolean("seats_follow_active").Default(false)
		table.Text("notes").Nullable()
		table.Timestamp("connected_at").Nullable()
		table.Timestamp("synced_at").Nullable()
		table.Text("sync_error").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "onepassword_users", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("account_id").References("onepassword_accounts").CascadeOnDelete()
		table.String("uuid").Length(26)
		table.String("name")
		table.String("email")
		table.Boolean("suspended").Default(false)
		table.Timestamp("joined_at").Nullable()
		table.Timestamps()

		table.Index("account_id")
	})
}

package shopify

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// Store is a client's Shopify store, reached through a custom app made for that store in the
// business's Shopify Dev Dashboard. Its app secret and tokens are encrypted.
type Store struct {
	ID        int64  `json:"id"`
	ClientID  int64  `json:"client_id"`
	WebsiteID *int64 `json:"website_id"`
	Name      string `json:"name"`
	// Shop is the store's permanent domain, such as tcb.myshopify.com.
	Shop           string     `json:"shop"`
	AppClientID    string     `json:"app_client_id"`
	AppSecret      string     `json:"-"`
	AccessToken    *string    `json:"-"`
	RefreshToken   *string    `json:"-"`
	TokenExpiresAt *time.Time `json:"-"`
	Scopes         *string    `json:"scopes"`
	Currency       *string    `json:"currency"`
	Timezone       *string    `json:"timezone"`
	ConnectedAt    *time.Time `json:"connected_at"`
	SyncedAt       *time.Time `json:"synced_at"`
	LastError      *string    `json:"last_error"`
	// SharePercent is the business's share of the store's gross profit, such as 2 for 2%, or nil
	// when the store pays no share.
	SharePercent *numeric.Decimal `json:"share_percent"`
	// ShareStartsOn is the first day the share counts from; months before it aren't billed.
	ShareStartsOn *date.Date `json:"share_starts_on"`
	// ExcludePOS leaves Shopify POS sales out of the share, for stores that sell in person too.
	ExcludePOS bool `json:"exclude_pos" db:"exclude_pos,default"`
	// ContractID is the client's signed contract for the share. No share is approved without it.
	ContractID *int64    `json:"contract_id"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
}

func (Store) TableName() string { return "shopify_stores" }

// Connected says whether the store's app is installed and Tradehall holds a token for it.
func (s Store) Connected() bool {
	return s.AccessToken != nil && *s.AccessToken != ""
}

// Day is one day of a store's sales as Shopify's analytics count it, in the store's time zone.
// NetSales is gross sales less discounts and returns, without tax, shipping, duties, or fees.
// GrossProfit is the net sales of items with a cost per item less that cost, so NetSalesUncosted,
// the net sales of items without a cost, is missing from it.
type Day struct {
	ID               int64           `json:"-"`
	StoreID          int64           `json:"-"`
	Day              string          `json:"day"`
	Orders           int64           `json:"orders" db:",default"`
	NetSales         numeric.Decimal `json:"net_sales"`
	NetSalesCosted   numeric.Decimal `json:"net_sales_costed"`
	NetSalesUncosted numeric.Decimal `json:"net_sales_uncosted"`
	Cost             numeric.Decimal `json:"cost"`
	GrossProfit      numeric.Decimal `json:"gross_profit"`
	CreatedAt        time.Time       `json:"-"`
	UpdatedAt        time.Time       `json:"-"`
}

func (Day) TableName() string { return "shopify_sales_days" }

// ShareStatus is where a month's revenue share stands.
type ShareStatus string

const (
	// Draft is a share waiting for staff to review it.
	Draft ShareStatus = "draft"
	// Approved is a share handed to billing, which the client's next invoice carries.
	Approved ShareStatus = "approved"
	// Skipped is a share staff decided not to bill.
	Skipped ShareStatus = "skipped"
)

// Share is one month's revenue share: the store's figures for the month, frozen when it was
// calculated, and what the business bills for them.
type Share struct {
	ID               int64           `json:"id"`
	StoreID          int64           `json:"store_id"`
	ClientID         int64           `json:"client_id"`
	Month            string          `json:"month"`
	Orders           int64           `json:"orders" db:",default"`
	NetSales         numeric.Decimal `json:"net_sales"`
	NetSalesUncosted numeric.Decimal `json:"net_sales_uncosted"`
	Cost             numeric.Decimal `json:"cost"`
	GrossProfit      numeric.Decimal `json:"gross_profit"`
	Percent          numeric.Decimal `json:"percent"`
	Amount           numeric.Decimal `json:"amount"`
	Status           ShareStatus     `json:"status" db:",default"`
	BillableItemID   *int64          `json:"billable_item_id"`
	DecidedBy        *int64          `json:"decided_by"`
	DecidedAt        *time.Time      `json:"decided_at"`
	Note             *string         `json:"note"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`

	Store *Store `json:"store,omitzero" model:"belongs_to"`
}

func (Share) TableName() string { return "shopify_shares" }

func createTables(ctx context.Context) error {
	err := schema.Create(ctx, "shopify_stores", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.ForeignID("website_id").Nullable().Constrained().NullOnDelete()
		table.String("name")
		table.String("shop").Unique()
		table.String("app_client_id")
		table.Text("app_secret")
		table.Text("access_token").Nullable()
		table.Text("refresh_token").Nullable()
		table.Timestamp("token_expires_at").Nullable()
		table.String("scopes").Nullable()
		table.String("currency").Length(8).Nullable()
		table.String("timezone").Length(64).Nullable()
		table.Timestamp("connected_at").Nullable()
		table.Timestamp("synced_at").Nullable()
		table.Text("last_error").Nullable()
		table.Decimal("share_percent", 6, 3).Nullable()
		table.Date("share_starts_on").Nullable()
		table.Boolean("exclude_pos").Default(false)
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "shopify_sales_days", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("store_id").References("shopify_stores").CascadeOnDelete()
		table.String("day").Length(10)
		table.BigInteger("orders").Default(0)
		table.Decimal("net_sales", 14, 2).Default(0)
		table.Decimal("net_sales_costed", 14, 2).Default(0)
		table.Decimal("net_sales_uncosted", 14, 2).Default(0)
		table.Decimal("cost", 14, 2).Default(0)
		table.Decimal("gross_profit", 14, 2).Default(0)
		table.Timestamps()

		table.Unique("store_id", "day")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "shopify_shares", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("store_id").References("shopify_stores").CascadeOnDelete()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("month").Length(7)
		table.BigInteger("orders").Default(0)
		table.Decimal("net_sales", 14, 2).Default(0)
		table.Decimal("net_sales_uncosted", 14, 2).Default(0)
		table.Decimal("cost", 14, 2).Default(0)
		table.Decimal("gross_profit", 14, 2).Default(0)
		table.Decimal("percent", 6, 3).Default(0)
		table.Decimal("amount", 12, 2).Default(0)
		table.String("status").Length(16).Default(string(Draft))
		table.ForeignID("billable_item_id").Nullable().References("billable_items").NullOnDelete()
		table.ForeignID("decided_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("decided_at").Nullable()
		table.Text("note").Nullable()
		table.Timestamps()

		table.Unique("store_id", "month")
	})
}

func addContract(ctx context.Context) error {
	return schema.Alter(ctx, "shopify_stores", func(table *schema.Blueprint) {
		table.ForeignID("contract_id").Nullable().References("contracts").NullOnDelete()
	})
}

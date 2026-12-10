package backoffice

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"
)

// BankAccount is a bank or card account linked through Stripe Financial Connections, so the budget
// can be checked against what actually left the bank. Tradehall never sees the bank sign-in.
type BankAccount struct {
	ID          int64   `json:"id"`
	StripeID    string  `json:"-" db:"stripe_id"`
	Institution string  `json:"institution"`
	Name        string  `json:"name"`
	Last4       *string `json:"last4" db:"last4"`
	// Category is cash, credit, investment, or other, as Stripe reports it.
	Category string `json:"category" db:",default"`
	// Status is active, inactive, or disconnected. Only active accounts sync.
	Status  string           `json:"status" db:",default"`
	Balance *numeric.Decimal `json:"balance"`
	// BalanceAsOf is when the bank reported Balance.
	BalanceAsOf *time.Time `json:"balance_as_of"`
	// BalanceAskedAt is when Tradehall last asked Stripe to refresh the balance, which Stripe charges for.
	BalanceAskedAt *time.Time `json:"-"`
	// RefreshID is the last transaction refresh already read, so a sync only reads what's new.
	RefreshID *string    `json:"-" db:"refresh_id"`
	SyncedAt  *time.Time `json:"synced_at"`
	SyncError *string    `json:"sync_error"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func (BankAccount) TableName() string { return "backoffice_bank_accounts" }

// Review is what someone decided a bank transaction is.
type Review string

const (
	Unreviewed Review = "unreviewed"
	Business   Review = "business"
	Personal   Review = "personal"
	Ignored    Review = "ignored"
)

var reviews = []string{string(Unreviewed), string(Business), string(Personal), string(Ignored)}

// BankTransaction is one line from a linked account. Amount is negative for money out.
type BankTransaction struct {
	ID            int64           `json:"id"`
	BankAccountID int64           `json:"bank_account_id"`
	StripeID      string          `json:"-" db:"stripe_id"`
	Amount        numeric.Decimal `json:"amount"`
	Description   string          `json:"description"`
	// Status is pending, posted, or void. Void transactions count nowhere.
	Status       string    `json:"status" db:",default"`
	TransactedOn date.Date `json:"transacted_on"`
	// CostID is the budget line a business charge pays for, when it matches one.
	CostID *int64 `json:"cost_id"`
	Review Review `json:"review" db:",default"`
	// MatchedBy says who decided Review: auto, rule, or staff.
	MatchedBy *string   `json:"matched_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	BankAccount *BankAccount `json:"bank_account,omitzero" model:"belongs_to"`
	Cost        *Cost        `json:"cost,omitzero" model:"belongs_to"`
}

func (BankTransaction) TableName() string { return "backoffice_bank_transactions" }

// Out says whether the transaction is money leaving the account.
func (t BankTransaction) Out() bool {
	return t.Amount.Sign() < 0
}

// BankRule decides new transactions whose description contains Pattern, such as a grocery store
// that's always personal.
type BankRule struct {
	ID      int64  `json:"id"`
	Pattern string `json:"pattern"`
	Review  Review `json:"review"`
	// CostID is the budget line a business rule files charges under.
	CostID    *int64    `json:"cost_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Cost *Cost `json:"cost,omitzero" model:"belongs_to"`
}

func (BankRule) TableName() string { return "backoffice_bank_rules" }

func createBankTables(ctx context.Context) error {
	err := schema.Create(ctx, "backoffice_bank_accounts", func(table *schema.Blueprint) {
		table.ID()
		table.String("stripe_id").Length(100).Unique()
		table.String("institution")
		table.String("name")
		table.String("last4").Length(8).Nullable()
		table.String("category").Length(16).Default("cash")
		table.String("status").Length(16).Default("active")
		table.Decimal("balance", 14, 2).Nullable()
		table.Timestamp("balance_as_of").Nullable()
		table.Timestamp("balance_asked_at").Nullable()
		table.String("refresh_id").Length(100).Nullable()
		table.Timestamp("synced_at").Nullable()
		table.Text("sync_error").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "backoffice_bank_transactions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("bank_account_id").References("backoffice_bank_accounts").CascadeOnDelete()
		table.String("stripe_id").Length(100).Unique()
		table.Decimal("amount", 14, 2)
		table.String("description").Length(500)
		table.String("status").Length(16).Default("posted")
		table.Date("transacted_on")
		table.ForeignID("cost_id").Nullable().References("backoffice_costs").NullOnDelete()
		table.String("review").Length(16).Default(string(Unreviewed))
		table.String("matched_by").Length(16).Nullable()
		table.Timestamps()
		table.Index("transacted_on")
		table.Index("review")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "backoffice_bank_rules", func(table *schema.Blueprint) {
		table.ID()
		table.String("pattern")
		table.String("review").Length(16)
		table.ForeignID("cost_id").Nullable().References("backoffice_costs").CascadeOnDelete()
		table.Timestamps()
	})
}

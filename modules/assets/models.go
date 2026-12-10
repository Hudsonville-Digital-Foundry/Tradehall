package assets

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// Site is one of a client's locations, such as an office or a shop, where its equipment lives.
type Site struct {
	ID        int64     `json:"id"`
	ClientID  int64     `json:"client_id"`
	Name      string    `json:"name"`
	Address   *string   `json:"address"`
	Notes     *string   `json:"notes"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
}

func (Site) TableName() string { return "asset_sites" }

// Kind is what sort of equipment an asset is.
type Kind string

var kinds = []string{"workstation", "laptop", "server", "network", "printer", "phone", "tablet", "camera", "other"}

// Status is whether an asset is in use, kept as a spare, or retired.
type Status string

const (
	InUse   Status = "in_use"
	Spare   Status = "spare"
	Retired Status = "retired"
)

var statuses = []string{string(InUse), string(Spare), string(Retired)}

// Asset is a piece of a client's equipment the business looks after.
type Asset struct {
	ID           int64   `json:"id"`
	ClientID     int64   `json:"client_id"`
	SiteID       *int64  `json:"site_id"`
	Name         string  `json:"name"`
	Kind         Kind    `json:"kind" db:",default"`
	Status       Status  `json:"status" db:",default"`
	Manufacturer *string `json:"manufacturer"`
	Model        *string `json:"model"`
	Serial       *string `json:"serial"`
	// AssignedTo is who uses it, such as a person's name or a role like "Front desk".
	AssignedTo     *string    `json:"assigned_to"`
	PurchasedOn    *date.Date `json:"purchased_on"`
	WarrantyEndsOn *date.Date `json:"warranty_ends_on"`
	IPAddress      *string    `json:"ip_address" db:"ip_address"`
	Notes          *string    `json:"notes"`
	PortalVisible  bool       `json:"portal_visible" db:",default"`
	// WarrantyReminder is the smallest reminder threshold, in days, already sent for WarrantyEndsOn.
	WarrantyReminder *int      `json:"-"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`

	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
	Site   *Site          `json:"site,omitzero" model:"belongs_to"`
}

func (Asset) TableName() string { return "assets" }

func createTables(ctx context.Context) error {
	err := schema.Create(ctx, "asset_sites", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("address").Nullable()
		table.Text("notes").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "assets", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.ForeignID("site_id").Nullable().References("asset_sites").NullOnDelete()
		table.String("name")
		table.String("kind").Length(16).Default("other")
		table.String("status").Length(16).Default(string(InUse))
		table.String("manufacturer").Nullable()
		table.String("model").Nullable()
		table.String("serial").Nullable()
		table.String("assigned_to").Nullable()
		table.Date("purchased_on").Nullable()
		table.Date("warranty_ends_on").Nullable()
		table.String("ip_address").Length(64).Nullable()
		table.Text("notes").Nullable()
		table.Boolean("portal_visible").Default(true)
		table.Integer("warranty_reminder").Nullable()
		table.Timestamps()
		table.Index("client_id", "serial")
	})
}

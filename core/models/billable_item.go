package models

import (
	"time"

	"go.laravel.com/numeric"
)

// BillableItem is work another module wants billed, waiting for invoicing to pick it up.
type BillableItem struct {
	ID              int64           `json:"id"`
	ClientID        int64           `json:"client_id"`
	Source          string          `json:"source"`
	Description     string          `json:"description"`
	Quantity        numeric.Decimal `json:"quantity"`
	UnitPrice       numeric.Decimal `json:"unit_price"`
	BilledAt        *time.Time      `json:"billed_at"`
	BilledReference *string         `json:"billed_reference"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`

	Client *Client `json:"client,omitzero" model:"belongs_to"`
}

func (b BillableItem) Amount() numeric.Decimal {
	return b.Quantity.Mul(b.UnitPrice)
}

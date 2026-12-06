// Package billing is billing intake: any module can hand billable work to the account's invoicing.
package billing

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
)

type NewItem struct {
	ClientID    int64
	Source      string
	Description string
	Quantity    numeric.Decimal
	UnitPrice   numeric.Decimal
}

func Record(ctx context.Context, item NewItem) (models.BillableItem, error) {
	billable := models.BillableItem{
		ClientID:    item.ClientID,
		Source:      item.Source,
		Description: item.Description,
		Quantity:    item.Quantity,
		UnitPrice:   item.UnitPrice,
	}
	err := model.Create(ctx, &billable)

	return billable, err
}

func Unbilled(ctx context.Context, clientID int64) ([]models.BillableItem, error) {
	return model.Query[models.BillableItem]().
		WhereEq("client_id", clientID).
		WhereNull("billed_at").
		OrderBy("id").
		Get(ctx)
}

// MarkBilled marks items as billed so no other invoice picks them up again.
func MarkBilled(ctx context.Context, ids []int64, reference string) error {
	_, err := model.Query[models.BillableItem]().
		WhereIn("id", ids).
		WhereNull("billed_at").
		Update(ctx, db.Values{"billed_at": date.Now(ctx), "billed_reference": reference})

	return err
}

// Release returns the items billed under reference to unbilled, such as when their invoice is
// voided, so the next invoice picks them up again.
func Release(ctx context.Context, reference string) error {
	_, err := model.Query[models.BillableItem]().
		WhereEq("billed_reference", reference).
		Update(ctx, db.Values{"billed_at": nil, "billed_reference": nil})

	return err
}

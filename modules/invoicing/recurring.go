package invoicing

import (
	"context"
	"fmt"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/access"
	"tradehall/core/models"
)

type Plan struct {
	ClientID int64
	Interval Interval
	StartsOn date.Date
	EndsOn   *date.Date
	DueDays  int
	Notes    *string
	Lines    []PlanLine
}

type PlanLine struct {
	Description string
	Quantity    numeric.Decimal
	UnitPrice   numeric.Decimal
}

// StartPlan schedules a recurring invoice. The first one goes out on the plan's start date.
func StartPlan(ctx context.Context, plan Plan) (RecurringInvoice, error) {
	recurring := RecurringInvoice{
		ClientID: plan.ClientID,
		Interval: plan.Interval,
		StartsOn: plan.StartsOn,
		NextOn:   plan.StartsOn,
		EndsOn:   plan.EndsOn,
		DueDays:  plan.DueDays,
		Notes:    plan.Notes,
		Active:   true,
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &recurring); err != nil {
			return err
		}

		for _, line := range plan.Lines {
			err := model.Create(ctx, &RecurringInvoiceLine{
				RecurringInvoiceID: recurring.ID,
				Description:        line.Description,
				Quantity:           line.Quantity,
				UnitPrice:          line.UnitPrice,
			})
			if err != nil {
				return err
			}
		}

		return nil
	})

	return recurring, err
}

// StopPlan stops a plan. Invoices it already issued stay as they are.
func StopPlan(ctx context.Context, recurring *RecurringInvoice) error {
	return model.Update(ctx, recurring, db.Values{"active": false})
}

// IssueDue issues every invoice that came due on or before today, catching up on missed periods,
// and moves each plan to its next date.
func IssueDue(ctx context.Context, today date.Date) ([]Invoice, error) {
	due, err := model.Query[RecurringInvoice]().
		With("lines").
		WhereEq("active", true).
		Where("next_on", "<=", today).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	issued := []Invoice{}
	for _, recurring := range due {
		for recurring.Active && !recurring.NextOn.After(today) {
			invoice, err := issueNext(ctx, &recurring)
			if err != nil {
				return issued, err
			}
			issued = append(issued, invoice)
		}
	}

	return issued, nil
}

func issueNext(ctx context.Context, recurring *RecurringInvoice) (Invoice, error) {
	issuedOn := recurring.NextOn
	issuedCount := recurring.IssuedCount + 1
	// Count from the start date so a plan starting on the 31st returns to the 31st after February.
	nextOn := recurring.StartsOn.AddMonths(recurring.Interval.Months() * issuedCount)
	active := recurring.EndsOn == nil || !nextOn.After(*recurring.EndsOn)

	draft := Draft{
		ClientID: recurring.ClientID,
		IssuedOn: issuedOn,
		DueOn:    issuedOn.AddDays(recurring.DueDays),
		Notes:    recurring.Notes,
	}
	for _, line := range recurring.Lines {
		draft.Lines = append(draft.Lines, Line{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	var invoice Invoice
	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		if invoice, err = Issue(ctx, draft); err != nil {
			return err
		}
		if err := model.Update(ctx, &invoice, db.Values{"recurring_invoice_id": recurring.ID}); err != nil {
			return err
		}

		return model.Update(ctx, recurring, db.Values{"next_on": nextOn, "issued_count": issuedCount, "active": active})
	})

	return invoice, err
}

// MonthlyRevenue is what the active plans bring in each month, spreading quarterly and yearly
// plans evenly.
func MonthlyRevenue(ctx context.Context) (numeric.Decimal, error) {
	return monthlyRevenue(ctx, model.Query[RecurringInvoice]())
}

// MonthlyRevenueFor is MonthlyRevenue from the clients whose invoices the user may see.
func MonthlyRevenueFor(ctx context.Context, user *models.User) (numeric.Decimal, error) {
	visible, err := access.Scope[RecurringInvoice](ctx, user, viewInvoices, access.ClientOwned)
	if err != nil {
		return numeric.Decimal{}, err
	}

	return monthlyRevenue(ctx, model.Query[RecurringInvoice]().Scope(visible))
}

func monthlyRevenue(ctx context.Context, query *model.Builder[RecurringInvoice]) (numeric.Decimal, error) {
	plans, err := query.With("lines").WhereEq("active", true).Get(ctx)
	if err != nil {
		return numeric.Decimal{}, err
	}

	total := numeric.FromInt(0)
	for _, plan := range plans {
		total = total.Add(planAmount(plan).Div(numeric.FromInt(int64(plan.Interval.Months())), 6))
	}

	return total.Round(2), nil
}

func planAmount(plan RecurringInvoice) numeric.Decimal {
	amount := numeric.FromInt(0)
	for _, line := range plan.Lines {
		amount = amount.Add(line.Amount())
	}

	return amount
}

// recurCommand issues every recurring invoice that is due today.
type recurCommand struct{}

func (*recurCommand) Name() string        { return "invoicing:recur" }
func (*recurCommand) Description() string { return "Issue every recurring invoice that is due today" }

func (*recurCommand) Run(ctx context.Context, out *console.Console) error {
	issued, err := IssueDue(ctx, date.Of(date.Now(ctx)))
	if err != nil {
		return err
	}

	out.Info(fmt.Sprintf("Issued %d recurring invoice(s).", len(issued)))

	return nil
}

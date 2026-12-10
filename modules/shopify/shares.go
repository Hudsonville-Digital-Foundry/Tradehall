package shopify

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/activity"
	"tradehall/core/billing"
	"tradehall/core/models"
)

// ErrDecided is returned when a share that was already approved or skipped is changed.
var ErrDecided = errors.New("that month's share was already approved or skipped")

// ErrNoShare is returned when a share is calculated for a store that pays none, or for a month
// before its share starts.
var ErrNoShare = errors.New("the store pays no revenue share for that month: set a share percent and start date")

// ParseMonth reads a month such as 2026-11.
func ParseMonth(month string) (date.Date, error) {
	first, err := date.Parse(month + "-01")
	if err != nil {
		return first, fmt.Errorf("month must look like 2026-11")
	}

	return first, nil
}

// monthLabel is a month as people read it, such as November 2026.
func monthLabel(first date.Date) string {
	return first.Format("January 2006")
}

// Calculate reads the month's sales from Shopify again and saves the month's share as a draft for
// staff to review. A draft calculated before is recalculated; an approved or skipped one isn't.
func Calculate(ctx context.Context, store Store, month string) (Share, error) {
	first, err := ParseMonth(month)
	if err != nil {
		return Share{}, err
	}
	last := first.AddMonths(1).AddDays(-1)
	if store.SharePercent == nil || store.SharePercent.Sign() <= 0 || store.ShareStartsOn == nil || last.Before(*store.ShareStartsOn) {
		return Share{}, ErrNoShare
	}
	existing, err := model.Query[Share]().WhereEq("store_id", store.ID).WhereEq("month", month).First(ctx)
	found := err == nil
	if err != nil && !db.IsNotFound(err) {
		return existing, err
	}
	if found && existing.Status != Draft {
		return existing, ErrDecided
	}
	from := first
	if from.Before(*store.ShareStartsOn) {
		from = *store.ShareStartsOn
	}
	if store.Connected() {
		if store, _, err = Sync(ctx, store, from, last); err != nil {
			return existing, err
		}
	}
	totals, _, err := Between(ctx, store.ID, from, last)
	if err != nil {
		return existing, err
	}

	share := existing
	share.StoreID, share.ClientID, share.Month, share.Status = store.ID, store.ClientID, month, Draft
	share.Orders, share.NetSales, share.NetSalesUncosted = totals.Orders, totals.NetSales, totals.NetSalesUncosted
	share.Cost, share.GrossProfit, share.Percent = totals.Cost, totals.GrossProfit, *store.SharePercent
	share.Amount = AmountOf(totals.GrossProfit, *store.SharePercent)
	if !found {
		return share, model.Create(ctx, &share)
	}
	_, err = db.Table("shopify_shares").WhereEq("id", share.ID).Update(ctx, db.Values{
		"client_id": share.ClientID, "orders": share.Orders, "net_sales": share.NetSales, "net_sales_uncosted": share.NetSalesUncosted,
		"cost": share.Cost, "gross_profit": share.GrossProfit, "percent": share.Percent, "amount": share.Amount,
		"updated_at": date.Now(ctx),
	})

	return share, err
}

// AmountOf is the share of a month's gross profit, never below zero: a month that lost money
// bills nothing.
func AmountOf(grossProfit, percent numeric.Decimal) numeric.Decimal {
	if grossProfit.Sign() <= 0 {
		return numeric.FromInt(0).Round(2)
	}

	return grossProfit.Mul(percent).Div(numeric.FromInt(100), 2)
}

// Approve hands the share to billing, so the client's next invoice carries it as one line.
func Approve(ctx context.Context, share Share, user *models.User) (Share, error) {
	if share.Status != Draft {
		return share, ErrDecided
	}
	store, err := model.Find[Store](ctx, share.StoreID)
	if err != nil {
		return share, err
	}
	if ok, err := signed(ctx, store); err != nil {
		return share, err
	} else if !ok {
		return share, ErrUnsigned
	}
	first, err := ParseMonth(share.Month)
	if err != nil {
		return share, err
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		values := decided(ctx, Approved, user)
		if share.Amount.Sign() > 0 {
			item, err := billing.Record(ctx, billing.NewItem{
				ClientID: share.ClientID, Source: "shopify", Description: lineFor(store, share, first),
				Quantity: numeric.FromInt(1), UnitPrice: share.Amount,
			})
			if err != nil {
				return err
			}
			values["billable_item_id"], share.BillableItemID = item.ID, &item.ID
		}
		if _, err := db.Table("shopify_shares").WhereEq("id", share.ID).Update(ctx, values); err != nil {
			return err
		}
		entry := activity.Entry{
			ClientID: share.ClientID, Module: "shopify", URL: storePath(store),
			Description: fmt.Sprintf("Approved the %s revenue share from %s: %s", monthLabel(first), store.Name, share.Amount.String()),
		}
		if user != nil {
			entry.UserID = &user.ID
		}
		_, err := activity.Record(ctx, entry)

		return err
	})
	share.Status = Approved

	return share, err
}

// Skip marks the share as not billed, with a reason for the record.
func Skip(ctx context.Context, share Share, user *models.User, note string) (Share, error) {
	if share.Status != Draft {
		return share, ErrDecided
	}
	values := decided(ctx, Skipped, user)
	if note != "" {
		values["note"], share.Note = note, &note
	}
	if _, err := db.Table("shopify_shares").WhereEq("id", share.ID).Update(ctx, values); err != nil {
		return share, err
	}
	share.Status = Skipped

	return share, nil
}

func decided(ctx context.Context, status ShareStatus, user *models.User) db.Values {
	now := date.Now(ctx)
	values := db.Values{"status": status, "decided_at": now, "updated_at": now}
	if user != nil {
		values["decided_by"] = user.ID
	}

	return values
}

// lineFor is the invoice line for a share, which shows how it was worked out.
func lineFor(store Store, share Share, first date.Date) string {
	return fmt.Sprintf("Revenue share, %s: %s%% of %s gross profit on %s net sales (%s)",
		monthLabel(first), trimZeros(share.Percent), share.GrossProfit.Round(2).String(), share.NetSales.Round(2).String(), store.Shop)
}

func trimZeros(d numeric.Decimal) string {
	text := d.String()
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}

	return text
}

// DueShares calculates last month's draft for every store that pays a share. A store that
// can't be read keeps its error and is skipped, so one store can't stop the rest.
func DueShares(ctx context.Context) (int, error) {
	stores, err := model.Query[Store]().WhereNotNull("share_percent").WhereNotNull("share_starts_on").OrderBy("id").Get(ctx)
	if err != nil {
		return 0, err
	}
	drafted := 0
	for _, store := range stores {
		today := storeToday(ctx, store)
		month := date.Date{Year: today.Year, Month: today.Month, Day: 1}.AddMonths(-1).Format("2006-01")
		_, err := Calculate(ctx, store, month)
		switch {
		case err == nil:
			drafted++
		case errors.Is(err, ErrDecided), errors.Is(err, ErrNoShare), IsRefused(err):
		default:
			return drafted, err
		}
	}

	return drafted, nil
}

// awaitingReview counts drafts staff haven't decided, for the sidebar badge.
func awaitingReview(ctx context.Context) (int, error) {
	return model.Query[Share]().WhereEq("status", Draft).Count(ctx)
}

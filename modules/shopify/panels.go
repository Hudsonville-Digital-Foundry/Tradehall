package shopify

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/modules/websites"
)

func (*Shopify) WebsitePanels() []websites.Panel {
	return []websites.Panel{{Key: "shopify.sales", Title: "Online sales", Order: 15, Portal: true, Load: salesPanel}}
}

// salesPanel shows the store behind a website: its last 30 days and the latest revenue shares.
// Clients see their own figures and approved shares; staff also see drafts and setup problems.
func salesPanel(ctx context.Context, user *models.User, website websites.Website) (*websites.PanelData, error) {
	store, err := model.Query[Store]().WhereEq("website_id", website.ID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	client := user != nil && user.ClientID != nil
	today := storeToday(ctx, store)
	totals, _, err := Between(ctx, store.ID, today.AddDays(-30), today.AddDays(-1))
	if err != nil {
		return nil, err
	}
	if totals.Days == 0 {
		if client {
			return nil, nil
		}
		note := "Connect the store to read its sales."
		if store.Connected() {
			note = "No sales read yet."
		}
		if store.LastError != nil {
			note = "The last read failed: " + *store.LastError
		}
		return &websites.PanelData{Note: note, Href: storePath(store), LinkLabel: "Shopify store"}, nil
	}

	currency := ""
	if store.Currency != nil {
		currency = *store.Currency
	}
	data := &websites.PanelData{Stats: []websites.Stat{
		{Label: "Net sales", Value: amount(totals.NetSales, currency), Detail: "last 30 days"},
		{Label: "Orders", Value: fmt.Sprint(totals.Orders)},
		{Label: "Gross profit", Value: amount(totals.GrossProfit, currency)},
	}}
	if uncosted := totals.UncostedShare(); uncosted >= 1 {
		data.Stats = append(data.Stats, websites.Stat{
			Label: "Sales without a cost", Value: fmt.Sprintf("%.0f%%", uncosted),
			Detail: "left out of gross profit", Tone: websites.Warn,
		})
	}
	data.Note = "From Shopify's analytics, without tax or shipping."

	shares := model.Query[Share]().WhereEq("store_id", store.ID).OrderByDesc("month").Limit(3)
	if client {
		shares = shares.WhereEq("status", Approved)
	}
	recent, err := shares.Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, share := range recent {
		first, err := ParseMonth(share.Month)
		if err != nil {
			continue
		}
		row := websites.Row{
			Title:  "Revenue share, " + monthLabel(first),
			Detail: fmt.Sprintf("%s%% of %s gross profit: %s", trimZeros(share.Percent), amount(share.GrossProfit, currency), amount(share.Amount, currency)),
		}
		if !client {
			row.Badge, row.Href = string(share.Status), storePath(store)
			if share.Status == Draft {
				row.Tone = websites.Warn
			}
		}
		data.Rows = append(data.Rows, row)
	}
	if !client {
		data.Href, data.LinkLabel = storePath(store), "Shopify store"
	}

	return data, nil
}

// amount writes money with the store's currency code, such as 1,234.50 USD.
func amount(d numeric.Decimal, currency string) string {
	text := d.Round(2).String()
	negative := len(text) > 0 && text[0] == '-'
	if negative {
		text = text[1:]
	}
	whole, cents := text, "00"
	for i := range text {
		if text[i] == '.' {
			whole, cents = text[:i], text[i+1:]
			break
		}
	}
	for len(cents) < 2 {
		cents += "0"
	}
	grouped := ""
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped += ","
		}
		grouped += string(r)
	}
	sign := ""
	if negative {
		sign = "-"
	}
	if currency == "" || currency == "USD" {
		return sign + "$" + grouped + "." + cents
	}

	return sign + grouped + "." + cents + " " + currency
}

package shopify

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/queue"
)

// salesColumns are the ShopifyQL sales figures each day keeps.
const salesColumns = "orders, net_sales, net_sales_with_cost_recorded, net_sales_without_cost_recorded, cost_of_goods_sold, gross_profit"

type shopifyQLAnswer struct {
	Shop struct {
		Name         string `json:"name"`
		CurrencyCode string `json:"currencyCode"`
		Timezone     string `json:"ianaTimezone"`
	} `json:"shop"`
	Report struct {
		TableData *struct {
			Rows []map[string]any `json:"rows"`
		} `json:"tableData"`
		ParseErrors []string `json:"parseErrors"`
	} `json:"shopifyqlQuery"`
}

const salesQuery = `query ($query: String!) {
  shop { name currencyCode ianaTimezone }
  shopifyqlQuery(query: $query) { tableData { rows } parseErrors }
}`

// SalesQuery is the ShopifyQL that reads a store's daily sales between two days, inclusive.
func SalesQuery(store Store, from, to date.Date) string {
	where := ""
	if store.ExcludePOS {
		where = " WHERE is_pos_sale = false"
	}

	return fmt.Sprintf("FROM sales SHOW %s%s TIMESERIES day SINCE %s UNTIL %s ORDER BY day ASC", salesColumns, where, from, to)
}

// Sync reads the store's daily sales from Shopify between two days and saves them. A failure is
// kept on the store as well as returned.
func Sync(ctx context.Context, store Store, from, to date.Date) (Store, int, error) {
	store, answer, err := GraphQL[shopifyQLAnswer](ctx, store, salesQuery, map[string]any{"query": SalesQuery(store, from, to)})
	if err == nil && len(answer.Report.ParseErrors) > 0 {
		err = &Refused{Message: "Shopify couldn't run the sales report: " + strings.Join(answer.Report.ParseErrors, "; ")}
	}
	if err != nil {
		return store, 0, keepError(ctx, store, err)
	}
	days := []Day{}
	if answer.Report.TableData != nil {
		for _, row := range answer.Report.TableData.Rows {
			day, ok := dayFrom(store.ID, row)
			if ok {
				days = append(days, day)
			}
		}
	}
	if len(days) > 0 {
		if _, err := model.Upsert(ctx, days, []string{"store_id", "day"}); err != nil {
			return store, 0, err
		}
	}
	now := date.Now(ctx)
	values := db.Values{"synced_at": now, "last_error": nil, "updated_at": now}
	if answer.Shop.CurrencyCode != "" {
		values["currency"], store.Currency = answer.Shop.CurrencyCode, &answer.Shop.CurrencyCode
	}
	if answer.Shop.Timezone != "" {
		values["timezone"], store.Timezone = answer.Shop.Timezone, &answer.Shop.Timezone
	}
	if _, err := db.Table("shopify_stores").WhereEq("id", store.ID).Update(ctx, values); err != nil {
		return store, 0, err
	}
	store.SyncedAt, store.LastError = &now, nil

	return store, len(days), nil
}

// SyncRecent reads the last days of sales through today in the store's time zone.
func SyncRecent(ctx context.Context, store Store, days int) (Store, int, error) {
	today := storeToday(ctx, store)

	return Sync(ctx, store, today.AddDays(-max(days, 1)+1), today)
}

// storeToday is today where the store is, which is how Shopify dates its sales.
func storeToday(ctx context.Context, store Store) date.Date {
	if store.Timezone != nil {
		if location, err := time.LoadLocation(*store.Timezone); err == nil {
			return date.TodayIn(ctx, location)
		}
	}

	return date.Today(ctx)
}

func keepError(ctx context.Context, store Store, failure error) error {
	message := failure.Error()
	if _, err := db.Table("shopify_stores").WhereEq("id", store.ID).Update(ctx, db.Values{"last_error": message, "updated_at": date.Now(ctx)}); err != nil {
		return err
	}

	return failure
}

func dayFrom(storeID int64, row map[string]any) (Day, bool) {
	day, _ := row["day"].(string)
	if len(day) < 10 {
		return Day{}, false
	}

	return Day{
		StoreID: storeID, Day: day[:10],
		Orders:           int64(money(row["orders"]).Round(0).Float64()),
		NetSales:         money(row["net_sales"]),
		NetSalesCosted:   money(row["net_sales_with_cost_recorded"]),
		NetSalesUncosted: money(row["net_sales_without_cost_recorded"]),
		Cost:             money(row["cost_of_goods_sold"]),
		GrossProfit:      money(row["gross_profit"]),
	}, true
}

// money reads a ShopifyQL cell, which comes as a decimal string, as zero when it's empty.
func money(value any) numeric.Decimal {
	var text string
	switch v := value.(type) {
	case string:
		text = v
	case float64:
		text = fmt.Sprintf("%.2f", v)
	}
	parsed, err := numeric.Parse(strings.TrimSpace(text))
	if err != nil {
		return numeric.FromInt(0)
	}

	return parsed.Round(2)
}

// Totals add up a stretch of a store's days.
type Totals struct {
	From             string          `json:"from"`
	To               string          `json:"to"`
	Days             int             `json:"days"`
	Orders           int64           `json:"orders"`
	NetSales         numeric.Decimal `json:"net_sales"`
	NetSalesUncosted numeric.Decimal `json:"net_sales_uncosted"`
	Cost             numeric.Decimal `json:"cost"`
	GrossProfit      numeric.Decimal `json:"gross_profit"`
}

// UncostedShare is the percent of net sales that had no cost per item, which gross profit leaves out.
func (t Totals) UncostedShare() float64 {
	if t.NetSales.Sign() <= 0 {
		return 0
	}

	return 100 * t.NetSalesUncosted.Float64() / t.NetSales.Float64()
}

// Between adds up the store's saved days from one day through another.
func Between(ctx context.Context, storeID int64, from, to date.Date) (Totals, []Day, error) {
	zero := numeric.FromInt(0)
	totals := Totals{From: from.String(), To: to.String(), NetSales: zero, NetSalesUncosted: zero, Cost: zero, GrossProfit: zero}
	days, err := model.Query[Day]().WhereEq("store_id", storeID).
		Where("day", ">=", totals.From).Where("day", "<=", totals.To).OrderBy("day").Get(ctx)
	if err != nil {
		return totals, nil, err
	}
	totals.Days = len(days)
	for _, day := range days {
		totals.Orders += day.Orders
		totals.NetSales = totals.NetSales.Add(day.NetSales)
		totals.NetSalesUncosted = totals.NetSalesUncosted.Add(day.NetSalesUncosted)
		totals.Cost = totals.Cost.Add(day.Cost)
		totals.GrossProfit = totals.GrossProfit.Add(day.GrossProfit)
	}

	return totals, days, nil
}

// ReadSales reads a connected store's recent sales in the background.
type ReadSales struct {
	StoreID int64
	Days    int
}

func (ReadSales) JobName() string { return "shopify.sales" }

func (ReadSales) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 5 * time.Minute}
}

func (j ReadSales) Handle(ctx context.Context) error {
	store, err := model.Find[Store](ctx, j.StoreID)
	if db.IsNotFound(err) || (err == nil && !store.Connected()) {
		return nil
	}
	if err != nil {
		return err
	}
	_, _, err = SyncRecent(ctx, store, j.Days)
	if IsRefused(err) {
		return nil
	}

	return err
}

// QueueSales queues a read of every connected store's last days of sales.
func QueueSales(ctx context.Context, days int) (int, error) {
	ids, err := db.Table("shopify_stores").WhereNotNull("access_token").OrderBy("id").Pluck[int64](ctx, "id")
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if _, err := queue.Dispatch(ctx, ReadSales{StoreID: id, Days: days}); err != nil {
			return 0, err
		}
	}

	return len(ids), nil
}

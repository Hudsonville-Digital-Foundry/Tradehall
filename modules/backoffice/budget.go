package backoffice

import (
	"context"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/core/settings"
	"tradehall/modules/agreements"
	"tradehall/modules/invoicing"
)

const settingsKey = "backoffice.options"

// ForecastMonths is how far ahead the forecast looks.
const ForecastMonths = 24

// Options are what an owner sets in Settings > Back office.
type Options struct {
	// CompanyClientID is the client record that stands for the business itself, so its own
	// equipment and domains live in the Assets and Domains modules like any client's.
	CompanyClientID *int64 `json:"company_client_id"`
	// RevenueGoal is the monthly recurring revenue the business is working toward, such as the
	// point where the owner can leave a day job.
	RevenueGoal numeric.Decimal `json:"revenue_goal"`
	// StripePublishableKey opens Stripe's bank sign-in in the browser. It isn't a secret.
	StripePublishableKey string `json:"stripe_publishable_key"`
	// StripeCustomerID is the Stripe customer linked bank accounts belong to, made on the first link.
	StripeCustomerID string `json:"stripe_customer_id"`
}

func defaultOptions() Options {
	return Options{RevenueGoal: numeric.FromInt(3000)}
}

// CurrentOptions are the saved options, or the defaults.
func CurrentOptions(ctx context.Context) (Options, error) {
	stored, ok, err := settings.Get[Options](ctx, settingsKey)
	if err != nil || !ok {
		return defaultOptions(), err
	}

	return stored, nil
}

// SaveOptions stores what an owner chose in Settings > Back office.
func SaveOptions(ctx context.Context, options Options) error {
	return settings.Put(ctx, settingsKey, options)
}

// Summary is where the budget stands this month, all in monthly amounts.
type Summary struct {
	// RunRate is what Running costs come to in an average month.
	RunRate numeric.Decimal `json:"run_rate"`
	// Overhead is the part of RunRate the business carries itself.
	Overhead numeric.Decimal `json:"overhead"`
	// PassThrough is the part of RunRate paid for clients.
	PassThrough numeric.Decimal `json:"pass_through"`
	// Committed adds Proposed and Planned costs to RunRate.
	Committed numeric.Decimal `json:"committed"`
	// Revenue is monthly recurring revenue: recurring invoices plus agreements.
	Revenue           numeric.Decimal `json:"monthly_recurring_revenue"`
	RecurringInvoices numeric.Decimal `json:"recurring_invoices"`
	Agreements        numeric.Decimal `json:"agreements"`
	// Net is Revenue less RunRate.
	Net         numeric.Decimal `json:"net"`
	RevenueGoal numeric.Decimal `json:"revenue_goal"`
	// GoalProgress is Revenue as a percent of RevenueGoal, rounded down.
	GoalProgress int             `json:"goal_progress"`
	Categories   []CategoryTotal `json:"categories"`
	Counts       map[string]int  `json:"counts"`
}

// CategoryTotal is what Running costs in one category come to a month.
type CategoryTotal struct {
	Category string          `json:"category"`
	Monthly  numeric.Decimal `json:"monthly"`
}

// Summarize totals the costs and reads monthly recurring revenue as the user may see it.
func Summarize(ctx context.Context, user *models.User) (Summary, error) {
	costs, err := model.Query[Cost]().Get(ctx)
	if err != nil {
		return Summary{}, err
	}
	options, err := CurrentOptions(ctx)
	if err != nil {
		return Summary{}, err
	}
	zero := numeric.FromInt(0)
	s := Summary{RunRate: zero, Overhead: zero, PassThrough: zero, Committed: zero, RevenueGoal: options.RevenueGoal, Counts: map[string]int{}}
	byCategory := map[string]numeric.Decimal{}
	for _, cost := range costs {
		s.Counts[string(cost.Status)]++
		monthly := cost.MonthlyAmount()
		if cost.Status.Counted() {
			s.Committed = s.Committed.Add(monthly)
		}
		if cost.Status != Running {
			continue
		}
		s.RunRate = s.RunRate.Add(monthly)
		if cost.Kind == PassThrough {
			s.PassThrough = s.PassThrough.Add(monthly)
		} else {
			s.Overhead = s.Overhead.Add(monthly)
		}
		total, ok := byCategory[cost.Category]
		if !ok {
			total = zero
		}
		byCategory[cost.Category] = total.Add(monthly)
	}
	s.Categories = []CategoryTotal{}
	for category, total := range byCategory {
		s.Categories = append(s.Categories, CategoryTotal{Category: category, Monthly: total.Round(2)})
	}
	slices.SortFunc(s.Categories, func(a, b CategoryTotal) int { return b.Monthly.Cmp(a.Monthly) })

	if s.RecurringInvoices, err = invoicing.MonthlyRevenueFor(ctx, user); err != nil {
		return s, err
	}
	if s.Agreements, err = agreements.MonthlyRevenue(ctx, user); err != nil {
		return s, err
	}
	s.Revenue = s.RecurringInvoices.Add(s.Agreements).Round(2)
	s.RunRate, s.Overhead, s.PassThrough, s.Committed = s.RunRate.Round(2), s.Overhead.Round(2), s.PassThrough.Round(2), s.Committed.Round(2)
	s.Net = s.Revenue.Sub(s.RunRate).Round(2)
	if options.RevenueGoal.Sign() > 0 {
		s.GoalProgress = int(s.Revenue.Mul(numeric.FromInt(100)).Div(options.RevenueGoal, 0).Float64())
	}

	return s, nil
}

// Month is one month of the forecast, on a cash basis: a yearly cost counts in the month it's
// charged, and a one-time cost in its month.
type Month struct {
	Month string `json:"month"`
	// Running is what Running costs charge that month.
	Running numeric.Decimal `json:"running"`
	// Committed adds Proposed and Planned costs.
	Committed numeric.Decimal `json:"committed"`
	// Revenue is today's monthly recurring revenue, held flat.
	Revenue numeric.Decimal `json:"revenue"`
	// Net is Revenue less Committed.
	Net numeric.Decimal `json:"net"`
}

// Forecast charges every Running, Proposed, and Planned cost across the months ahead, starting
// with this one, against revenue held at today's level. Deferred and Cut costs are left out.
func Forecast(ctx context.Context, costs []Cost, revenue numeric.Decimal, months int) []Month {
	first := date.Today(ctx)
	first.Day = 1
	out := make([]Month, months)
	for i := range out {
		start := first.AddMonths(i)
		running, committed := numeric.FromInt(0), numeric.FromInt(0)
		for _, cost := range costs {
			if !cost.Status.Counted() {
				continue
			}
			charge := chargeIn(cost, start)
			committed = committed.Add(charge)
			if cost.Status == Running {
				running = running.Add(charge)
			}
		}
		out[i] = Month{
			Month: start.Format("2006-01"), Running: running.Round(2), Committed: committed.Round(2),
			Revenue: revenue.Round(2), Net: revenue.Sub(committed).Round(2),
		}
	}

	return out
}

// chargeIn is what the cost charges in the month that starts on start.
func chargeIn(cost Cost, start date.Date) numeric.Decimal {
	zero := numeric.FromInt(0)
	at := monthIndex(start)
	if cost.StartsOn != nil && monthIndex(*cost.StartsOn) > at {
		return zero
	}
	switch cost.Cadence {
	case Monthly:
		return cost.Amount
	case Yearly:
		if cost.NextChargeOn == nil {
			return cost.Amount.Div(numeric.FromInt(12), 6)
		}
		// The charge repeats in the same month each year, also when the stored date has gone by.
		if diff := at - monthIndex(*cost.NextChargeOn); diff >= 0 && diff%12 == 0 {
			return cost.Amount
		}
		return zero
	default:
		on := cost.NextChargeOn
		if on == nil {
			on = cost.StartsOn
		}
		if on != nil && monthIndex(*on) == at {
			return cost.Amount
		}
		return zero
	}
}

func monthIndex(d date.Date) int {
	return d.Year*12 + int(d.Month) - 1
}

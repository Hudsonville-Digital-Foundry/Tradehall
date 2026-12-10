package agents

import (
	"context"
	"math"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/settings"
	"tradehall/core/tools"
)

type BudgetForm struct {
	// Dollars is the monthly budget in US dollars; zero means no limit.
	Dollars float64 `json:"dollars"`
}

func (f *BudgetForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Dollars, rule.Min(0), rule.Max(100000)))
}

// updateBudget saves the monthly Claude budget. Agents can't change it: an agent mustn't raise its
// own spending limit.
func updateBudget(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[BudgetForm]()
	if err != nil {
		return web.Fail(err)
	}
	cents := int64(math.Round(form.Dollars * 100))
	if err := settings.Put(r, budgetSetting, Budget{MonthlyCents: cents}); err != nil {
		return web.Fail(err)
	}

	message := "Claude budget removed."
	if cents > 0 {
		message = "Claude budget saved: " + dollars(cents*10_000) + " a month."
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect("/agents")
}

func (*Agents) Tools() []tools.Tool {
	return []tools.Tool{{
		Name: "agents_usage", Module: "agents", Title: "Show Claude spend this month",
		Description: "What Tradehall has spent on the Claude API this calendar month, against the monthly budget: in total, " +
			"by agent (with each agent's own budget), and for AI features that aren't agents, such as the phone attendant and " +
			"text screening. Amounts are estimates from Anthropic's list prices; the Claude Console has the bill.",
		Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
		Permission: Permission, Effect: tools.Read, Run: usageTool,
	}}
}

func usageTool(ctx context.Context, _ tools.Invocation) (any, error) {
	return ThisMonth(ctx)
}

// centsOf turns a form's dollars into cents, with zero or less meaning no budget.
func centsOf(dollars *float64) *int64 {
	if dollars == nil || *dollars <= 0 {
		return nil
	}
	cents := int64(math.Round(*dollars * 100))

	return &cents
}

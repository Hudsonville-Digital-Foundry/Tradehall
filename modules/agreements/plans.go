package agreements

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/markdown"
	"tradehall/core/models"
)

type PlanForm struct {
	Name          string          `json:"name"`
	Description   *string         `json:"description"`
	Pricing       Pricing         `json:"pricing"`
	Price         numeric.Decimal `json:"price"`
	IncludedHours numeric.Decimal `json:"included_hours"`
	Active        bool            `json:"active"`
}

func (f *PlanForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Description, rule.Max(5_000)),
		rule.Field(&f.Pricing, rule.Required, rule.In(pricings...)),
		rule.Field(&f.Price, rule.Required, rule.DecimalBetween(0, 2), rule.Min(0)),
		rule.Field(&f.IncludedHours, rule.DecimalBetween(0, 2), rule.Min(0), rule.Max(1_000)),
	)
}

func plansIndex(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageAgreements); err != nil {
		return web.Fail(err)
	}
	plans, err := model.Query[Plan]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	counts := map[int64]int{}
	using, err := model.Query[Agreement]().WhereNotNull("plan_id").WhereNotNull("next_bill_on").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, agreement := range using {
		counts[*agreement.PlanID]++
	}
	rows := make([]map[string]any, len(plans))
	for i, plan := range plans {
		rows[i] = map[string]any{
			"id": plan.ID, "name": plan.Name, "description": plan.Description, "description_html": markdown.NoteOf(plan.Description), "pricing": plan.Pricing, "price": plan.Price,
			"included_hours": plan.IncludedHours, "active": plan.Active, "agreements": counts[plan.ID],
		}
	}

	return inertia.Render("Agreements/Plans", inertia.Props{"plans": rows})
}

func storePlan(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageAgreements); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[PlanForm]()
	if err != nil {
		return web.Fail(err)
	}
	plan := Plan{
		Name: input.Name, Description: input.Description, Pricing: input.Pricing, Price: input.Price,
		IncludedHours: input.IncludedHours, Active: input.Active,
	}
	if err := model.Create(r, &plan); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", plan.Name+" added.")

	return web.Redirect("/settings/agreements")
}

// updatePlan changes a plan. Agreements already started from it keep their own terms.
func updatePlan(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageAgreements); err != nil {
		return web.Fail(err)
	}
	plan, err := model.FromRoute[Plan](r, "plan")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[PlanForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &plan, map[string]any{
		"name": input.Name, "description": input.Description, "pricing": input.Pricing, "price": input.Price,
		"included_hours": input.IncludedHours, "active": input.Active,
	}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", plan.Name+" saved. Agreements already on it keep their terms.")

	return web.Redirect("/settings/agreements")
}

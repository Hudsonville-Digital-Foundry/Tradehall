package agreements

import (
	"errors"
	"fmt"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/markdown"
	"tradehall/core/lists"
	"tradehall/core/models"
)

type CreateQuery struct {
	Client *int64 `json:"client"`
	Plan   *int64 `json:"plan"`
}

type AgreementForm struct {
	ClientID      int64           `json:"client_id"`
	PlanID        *int64          `json:"plan_id"`
	Name          string          `json:"name"`
	Pricing       Pricing         `json:"pricing"`
	Price         numeric.Decimal `json:"price"`
	Quantity      int             `json:"quantity"`
	IncludedHours numeric.Decimal `json:"included_hours"`
	StartsOn      date.Date       `json:"starts_on"`
	EndsOn        *date.Date      `json:"ends_on"`
	Notes         *string         `json:"notes"`
	Lines         []LineForm      `json:"lines"`
}

func (f *AgreementForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.PlanID, model.Exists[Plan]()),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Pricing, rule.Required, rule.In(pricings...)),
		rule.Field(&f.Price, rule.Required, rule.DecimalBetween(0, 2), rule.Min(0)),
		rule.Field(&f.Quantity, rule.Min(1), rule.Max(10_000)),
		rule.Field(&f.IncludedHours, rule.DecimalBetween(0, 2), rule.Min(0), rule.Max(1_000)),
		rule.Field(&f.StartsOn, rule.Required),
		rule.Field(&f.EndsOn, rule.AfterOrEqual(&f.StartsOn)),
		rule.Field(&f.Notes, rule.Max(20_000)),
		rule.Field(&f.Lines, rule.Max(50)),
	)
}

type LineForm struct {
	Description string          `json:"description"`
	Quantity    numeric.Decimal `json:"quantity"`
	UnitPrice   numeric.Decimal `json:"unit_price"`
}

func (f *LineForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Description, rule.Required, rule.Max(255)),
		rule.Field(&f.Quantity, rule.Required, rule.DecimalBetween(0, 2), rule.Min(0)),
		rule.Field(&f.UnitPrice, rule.Required, rule.DecimalBetween(0, 2), rule.Min(0)),
	)
}

func (f AgreementForm) terms() Terms {
	terms := Terms{
		PlanID: f.PlanID, Name: f.Name, Pricing: f.Pricing, Price: f.Price, Quantity: f.Quantity,
		IncludedHours: f.IncludedHours, StartsOn: f.StartsOn, EndsOn: f.EndsOn, Notes: f.Notes,
	}
	for _, line := range f.Lines {
		terms.Lines = append(terms.Lines, LineTerms{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	return terms
}

func agreementPath(agreement Agreement) string {
	return fmt.Sprintf("/agreements/%d", agreement.ID)
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewAgreements); err != nil {
		return web.Fail(err)
	}
	visible, err := visibleAgreements(r, user, viewAgreements)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := access.ScopeClients(r, user, viewAgreements)
	if err != nil {
		return web.Fail(err)
	}
	client, err := lists.ClientFilter[Agreement](r, clients, "agreements.client_id")
	if err != nil {
		return web.Fail(err)
	}
	today := date.Today(r)
	found, list, err := lists.Get(r, model.Query[Agreement]().Scope(visible).With("client").With("lines"), lists.Spec[Agreement]{
		SearchPlaceholder: "Find an agreement or client",
		Search: func(q *model.Builder[Agreement], pattern string) *model.Builder[Agreement] {
			return lists.OrClientNamed(q.WhereLike("agreements.name", pattern, false), "agreements.client_id", pattern)
		},
		Sorts: map[string]string{
			"client": lists.ClientName("agreements.client_id"), "name": "lower(agreements.name)",
			"starts": "agreements.starts_on", "next_bill": "agreements.next_bill_on",
		},
		Sort: "client", Tiebreak: "agreements.id",
		Filters: []lists.Filter[Agreement]{
			{
				Key: "status", Label: "Status", Default: "active", Tabs: true,
				Options: []lists.Option{
					{Value: "active", Label: "Active"}, {Value: "upcoming", Label: "Starting soon"},
					{Value: "ended", Label: "Ended"}, {Value: "", Label: "All"},
				},
				Apply: func(q *model.Builder[Agreement], value string) *model.Builder[Agreement] {
					switch value {
					case "ended":
						return q.WhereNotNull("agreements.ends_on").WhereLt("agreements.ends_on", today)
					case "upcoming":
						return q.WhereGt("agreements.starts_on", today).
							WhereGroup(func(q *model.Builder[Agreement]) *model.Builder[Agreement] {
								return q.WhereNull("agreements.ends_on").OrWhereGe("agreements.ends_on", today)
							})
					}

					return q.WhereLe("agreements.starts_on", today).
						WhereGroup(func(q *model.Builder[Agreement]) *model.Builder[Agreement] {
							return q.WhereNull("agreements.ends_on").OrWhereGe("agreements.ends_on", today)
						})
				},
			},
			client,
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	rows := []map[string]any{}
	for _, agreement := range found {
		row, err := summary(r, agreement)
		if err != nil {
			return web.Fail(err)
		}
		rows = append(rows, row)
	}
	monthly, err := MonthlyRevenue(r, user)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, manageAgreements)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Agreements/Index", inertia.Props{
		"agreements": rows, "list": list, "monthly_revenue": monthly, "can_manage": canManage,
	})
}

func formProps(r *web.Request) (inertia.Props, error) {
	choices, err := clientChoices(r, models.CurrentUser(r))
	if err != nil {
		return nil, err
	}
	clients, err := model.Query[models.Client]().Scope(choices).OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}
	plans, err := model.Query[Plan]().WhereEq("active", true).OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}
	options := make([]map[string]any, len(clients))
	for i, client := range clients {
		options[i] = map[string]any{"id": client.ID, "name": client.Name}
	}

	return inertia.Props{"clients": options, "plans": plans, "today": date.Today(r)}, nil
}

func create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageAgreements); err != nil {
		return web.Fail(err)
	}
	query, err := r.Query[CreateQuery]()
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["agreement"], props["client_id"], props["plan_id"] = nil, query.Client, query.Plan

	return inertia.Render("Agreements/Form", props)
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageAgreements); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[AgreementForm]()
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}
	agreement, err := Start(r, input.ClientID, input.terms(), user)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Agreement started.")

	return web.Redirect(agreementPath(agreement))
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewAgreements); err != nil {
		return web.Fail(err)
	}
	agreement, err := staffAgreement(r, viewAgreements)
	if err != nil {
		return web.Fail(err)
	}
	row, err := summary(r, agreement)
	if err != nil {
		return web.Fail(err)
	}
	bills, err := model.Query[Bill]().WhereEq("agreement_id", agreement.ID).OrderByDesc("period_start").Limit(24).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.Allows(r, user, manageAgreements, agreementRecord(agreement))
	if err != nil {
		return web.Fail(err)
	}
	row["lines"], row["notes"], row["notes_html"] = agreement.Lines, agreement.Notes, markdown.NoteOf(agreement.Notes)

	return inertia.Render("Agreements/Show", inertia.Props{
		"agreement": row, "bills": bills, "can_manage": canManage, "today": date.Today(r),
	})
}

func edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageAgreements); err != nil {
		return web.Fail(err)
	}
	agreement, err := staffAgreement(r, manageAgreements)
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["agreement"], props["client_id"], props["plan_id"] = agreement, agreement.ClientID, agreement.PlanID

	return inertia.Render("Agreements/Form", props)
}

func update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageAgreements); err != nil {
		return web.Fail(err)
	}
	agreement, err := staffAgreement(r, manageAgreements)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[AgreementForm]()
	if err != nil {
		return web.Fail(err)
	}
	if input.ClientID != agreement.ClientID {
		return web.Back().WithError("client_id", "An agreement stays with its client. End it and start one for the other client.")
	}
	if err := Change(r, &agreement, input.terms(), user); errors.Is(err, ErrAlreadyBilled) {
		return web.Back().WithError("starts_on", "This agreement has billed, so its start date stays.")
	} else if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Agreement saved. Changes apply from the next bill.")

	return web.Redirect(agreementPath(agreement))
}

type EndingForm struct {
	EndsOn date.Date `json:"ends_on"`
}

func (f *EndingForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.EndsOn, rule.Required))
}

// storeEnding handles POST /agreements/{agreement}/ending: the last day the agreement covers.
func storeEnding(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageAgreements); err != nil {
		return web.Fail(err)
	}
	agreement, err := staffAgreement(r, manageAgreements)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[EndingForm]()
	if err != nil {
		return web.Fail(err)
	}
	if input.EndsOn.Before(agreement.StartsOn) {
		return web.Back().WithError("ends_on", "Pick a day on or after the agreement starts.")
	}
	if err := End(r, &agreement, input.EndsOn, user); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Agreement ends "+input.EndsOn.Format("January 2, 2006")+".")

	return web.Redirect(agreementPath(agreement))
}

func clientTab(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewAgreements); err != nil {
		return web.Fail(err)
	}
	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := access.MayUseForClient(r, user, viewAgreements, client.ID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Fail(&web.Error{Status: http.StatusNotFound})
	}
	visible, err := visibleAgreements(r, user, viewAgreements)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Agreement]().Scope(visible).With("lines").WhereEq("client_id", client.ID).OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]map[string]any, len(found))
	for i, agreement := range found {
		if rows[i], err = summary(r, agreement); err != nil {
			return web.Fail(err)
		}
	}
	canManage, err := mayWriteFor(r, user, client.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Agreements/ClientTab", inertia.Props{"client": client, "agreements": rows, "can_manage": canManage})
}

// portalShow handles GET /portal/plan: a contact's own agreements, with this month's hours.
func portalShow(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalPlan); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := visibleAgreements(r, user, portalPlan)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Agreement]().Scope(visible).With("lines").OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	today := date.Today(r)
	rows := []map[string]any{}
	for _, agreement := range found {
		if agreement.Status(today) == "ended" {
			continue
		}
		usage, err := CurrentUsage(r, agreement)
		if err != nil {
			return web.Fail(err)
		}
		lines := make([]map[string]any, len(agreement.Lines))
		for i, line := range agreement.Lines {
			lines[i] = map[string]any{"description": line.Description, "quantity": line.Quantity, "amount": line.Amount()}
		}
		rows = append(rows, map[string]any{
			"id": agreement.ID, "name": agreement.Name, "pricing": agreement.Pricing, "price": agreement.Price,
			"quantity": agreement.Quantity, "included_hours": agreement.IncludedHours, "starts_on": agreement.StartsOn,
			"ends_on": agreement.EndsOn, "next_bill_on": agreement.NextBillOn, "plan_amount": agreement.PlanAmount(),
			"monthly_amount": agreement.MonthlyAmount(), "lines": lines, "status": agreement.Status(today),
			"usage": map[string]any{"hours": usage.Hours, "covered": usage.Covered, "over": usage.Over},
		})
	}

	return inertia.Render("Agreements/Portal", inertia.Props{"agreements": rows})
}

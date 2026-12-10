package backoffice

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/modules/stripe"
)

type AccountForm struct {
	Name       string  `json:"name"`
	URL        *string `json:"url"`
	LoginEmail *string `json:"login_email"`
	TwoFactor  *string `json:"two_factor"`
	PaidWith   *string `json:"paid_with"`
	Notes      *string `json:"notes"`
}

func (f *AccountForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.URL, rule.Max(500)),
		rule.Field(&f.LoginEmail, rule.Max(255)),
		rule.Field(&f.TwoFactor, rule.Max(255)),
		rule.Field(&f.PaidWith, rule.Max(255)),
		rule.Field(&f.Notes, rule.Max(20_000)),
	)
}

func (f AccountForm) details() AccountDetails {
	return AccountDetails{Name: f.Name, URL: f.URL, LoginEmail: f.LoginEmail, TwoFactor: f.TwoFactor, PaidWith: f.PaidWith, Notes: f.Notes}
}

type CostForm struct {
	AccountID    *int64          `json:"account_id"`
	Name         string          `json:"name"`
	Category     string          `json:"category"`
	Amount       numeric.Decimal `json:"amount"`
	Cadence      string          `json:"cadence"`
	Status       string          `json:"status"`
	Kind         string          `json:"kind"`
	ClientID     *int64          `json:"client_id"`
	StartsOn     *date.Date      `json:"starts_on"`
	NextChargeOn *date.Date      `json:"next_charge_on"`
	Notes        *string         `json:"notes"`
}

func (f *CostForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.AccountID, model.Exists[Account]()),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Category, rule.Required, rule.In(categories...)),
		rule.Field(&f.Amount, rule.Required, rule.DecimalBetween(0, 2), rule.Min(0), rule.Max(1_000_000)),
		rule.Field(&f.Cadence, rule.Required, rule.In(cadences...)),
		rule.Field(&f.Status, rule.Required, rule.In(statuses...)),
		rule.Field(&f.Kind, rule.Required, rule.In(costKinds...)),
		rule.Field(&f.ClientID, model.Exists[models.Client]()),
		rule.Field(&f.Notes, rule.Max(20_000)),
	)
}

func (f CostForm) details() CostDetails {
	return CostDetails{
		AccountID: f.AccountID, Name: f.Name, Category: f.Category, Amount: f.Amount, Cadence: Cadence(f.Cadence),
		Status: Status(f.Status), Kind: Kind(f.Kind), ClientID: f.ClientID, StartsOn: f.StartsOn, NextChargeOn: f.NextChargeOn, Notes: f.Notes,
	}
}

type SettingsForm struct {
	CompanyClientID      *int64          `json:"company_client_id"`
	RevenueGoal          numeric.Decimal `json:"revenue_goal"`
	StripePublishableKey string          `json:"stripe_publishable_key"`
}

func (f *SettingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CompanyClientID, model.Exists[models.Client]()),
		rule.Field(&f.RevenueGoal, rule.DecimalBetween(0, 2), rule.Min(0), rule.Max(100_000_000)),
		rule.Field(&f.StripePublishableKey, rule.Max(255), rule.Func(func(ctx context.Context, field validation.Field) error {
			key := strings.TrimSpace(field.String())
			switch {
			case key == "":
				return nil
			case !strings.HasPrefix(key, "pk_test_") && !strings.HasPrefix(key, "pk_live_"):
				return field.Fail("A publishable key starts with pk_live_ or pk_test_. Find it in Stripe under Developers, API keys.")
			case stripe.Ready(ctx) && stripe.Live(ctx) != strings.HasPrefix(key, "pk_live_"):
				return field.Fail("This key's mode doesn't match the Stripe secret key in Settings > Integrations: use both live or both test.")
			}

			return nil
		})),
	)
}

type ImportForm struct {
	CSV string `json:"csv"`
}

func (f *ImportForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.CSV, rule.Required, rule.Max(2_000_000)))
}

type CostsQuery struct {
	Status string `json:"status"`
	Due    string `json:"due"`
}

// costRow is a cost as pages and tools show it.
func costRow(ctx context.Context, c Cost) map[string]any {
	out := payload(c)
	out["notes"], out["days_until_charge"] = c.Notes, nil
	if c.NextChargeOn != nil {
		out["days_until_charge"] = date.Today(ctx).DaysUntil(*c.NextChargeOn)
	}

	return out
}

func costRows(ctx context.Context, costs []Cost) []map[string]any {
	out := make([]map[string]any, len(costs))
	for i, cost := range costs {
		out[i] = costRow(ctx, cost)
	}

	return out
}

// accountRow is an account with what its counted costs come to a month.
func accountRow(a Account) map[string]any {
	monthly, running := numeric.FromInt(0), 0
	for _, cost := range a.Costs {
		if cost.Status == Running {
			monthly = monthly.Add(cost.MonthlyAmount())
			running++
		}
	}

	return map[string]any{
		"id": a.ID, "name": a.Name, "url": a.URL, "login_email": a.LoginEmail, "two_factor": a.TwoFactor, "paid_with": a.PaidWith,
		"costs": len(a.Costs), "running": running, "monthly": monthly.Round(2), "path": accountPath(a),
	}
}

func canManage(r *web.Request) (bool, error) {
	return models.CurrentUser(r).Can(r, ManagePermission)
}

func budget(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	summary, err := Summarize(r, user)
	if err != nil {
		return web.Fail(err)
	}
	costs, err := model.Query[Cost]().Get(r)
	if err != nil {
		return web.Fail(err)
	}
	coming, err := upcoming(r, 60)
	if err != nil {
		return web.Fail(err)
	}
	options, err := CurrentOptions(r)
	if err != nil {
		return web.Fail(err)
	}
	var company any
	if options.CompanyClientID != nil {
		client, err := model.Query[models.Client]().Find(r, *options.CompanyClientID)
		if err == nil {
			company = map[string]any{"id": client.ID, "name": client.Name}
		} else if !db.IsNotFound(err) {
			return web.Fail(err)
		}
	}
	manage, err := canManage(r)
	if err != nil {
		return web.Fail(err)
	}
	bank, err := SummarizeBank(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Backoffice/Budget", inertia.Props{
		"summary": summary, "forecast": Forecast(r, costs, summary.Revenue, ForecastMonths), "upcoming": costRows(r, coming),
		"company": company, "can_manage": manage, "empty": len(costs) == 0, "bank": bank,
	})
}

func costsIndex(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ViewPermission); err != nil {
		return web.Fail(err)
	}
	filter, err := r.Query[CostsQuery]()
	if err != nil {
		return web.Fail(err)
	}
	var costs []Cost
	if filter.Due == "soon" {
		costs, err = upcoming(r, lookAhead)
	} else {
		costs, err = model.Query[Cost]().With("account").With("client").OrderBy("name").Get(r)
	}
	if err != nil {
		return web.Fail(err)
	}
	manage, err := canManage(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Backoffice/Costs", inertia.Props{"costs": costRows(r, costs), "due": filter.Due, "can_manage": manage})
}

// costFormProps are the accounts and clients a cost can belong to.
func costFormProps(r *web.Request) (inertia.Props, error) {
	accounts, err := model.Query[Account]().OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}
	accountOptions := make([]map[string]any, len(accounts))
	for i, account := range accounts {
		accountOptions[i] = map[string]any{"id": account.ID, "name": account.Name}
	}
	clients, err := model.Query[models.Client]().OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}
	clientOptions := make([]map[string]any, len(clients))
	for i, client := range clients {
		clientOptions[i] = map[string]any{"id": client.ID, "name": client.Name}
	}

	return inertia.Props{"accounts": accountOptions, "clients": clientOptions, "categories": categories}, nil
}

type CreateCostQuery struct {
	Account *int64 `json:"account"`
}

func createCost(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	query, err := r.Query[CreateCostQuery]()
	if err != nil {
		return web.Fail(err)
	}
	props, err := costFormProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["cost"], props["account_id"] = nil, query.Account

	return inertia.Render("Backoffice/CostForm", props)
}

func storeCost(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[CostForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := AddCost(r, input.details()); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Cost added.")

	return web.Redirect(back(input.AccountID))
}

func editCost(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	cost, err := findCost(r, r.PathValue("cost"))
	if err != nil {
		return web.Fail(err)
	}
	props, err := costFormProps(r)
	if err != nil {
		return web.Fail(err)
	}
	cost.Account, cost.Client = nil, nil
	props["cost"], props["account_id"] = cost, cost.AccountID

	return inertia.Render("Backoffice/CostForm", props)
}

func updateCost(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	cost, err := findCost(r, r.PathValue("cost"))
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[CostForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := ChangeCost(r, cost, input.details()); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Cost saved.")

	return web.Redirect(back(input.AccountID))
}

func destroyCost(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	cost, err := findCost(r, r.PathValue("cost"))
	if err != nil {
		return web.Fail(err)
	}
	if err := RemoveCost(r, cost); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Cost removed.")

	return web.Redirect(back(cost.AccountID))
}

// back is the page to return to after saving a cost: its account's, or the cost list.
func back(accountID *int64) string {
	if accountID != nil && *accountID != 0 {
		return accountPath(Account{ID: *accountID})
	}

	return "/backoffice/costs"
}

func accountsIndex(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ViewPermission); err != nil {
		return web.Fail(err)
	}
	accounts, err := model.Query[Account]().With("costs").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]map[string]any, len(accounts))
	for i, account := range accounts {
		rows[i] = accountRow(account)
	}
	manage, err := canManage(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Backoffice/Accounts", inertia.Props{"accounts": rows, "can_manage": manage})
}

func showAccount(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ViewPermission); err != nil {
		return web.Fail(err)
	}
	account, err := findAccount(r, r.PathValue("account"))
	if err != nil {
		return web.Fail(err)
	}
	costs, err := model.Query[Cost]().With("account").With("client").WhereEq("account_id", account.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	account.Costs = costs
	out := accountRow(account)
	out["notes"], out["notes_html"] = account.Notes, markdown.NoteOf(account.Notes)
	manage, err := canManage(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Backoffice/AccountShow", inertia.Props{"account": out, "costs": costRows(r, costs), "can_manage": manage})
}

func createAccount(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Backoffice/AccountForm", inertia.Props{"account": nil})
}

func storeAccount(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[AccountForm]()
	if err != nil {
		return web.Fail(err)
	}
	account, err := AddAccount(r, input.details())
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Account added.")

	return web.Redirect(accountPath(account))
}

func editAccount(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	account, err := findAccount(r, r.PathValue("account"))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Backoffice/AccountForm", inertia.Props{"account": account})
}

func updateAccount(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	account, err := findAccount(r, r.PathValue("account"))
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[AccountForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := ChangeAccount(r, account, input.details()); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Account saved.")

	return web.Redirect(accountPath(account))
}

func destroyAccount(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	account, err := findAccount(r, r.PathValue("account"))
	if err != nil {
		return web.Fail(err)
	}
	if err := RemoveAccount(r, account); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Account removed. Its costs stay, without an account.")

	return web.Redirect("/backoffice/accounts")
}

func createImport(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Backoffice/Import", inertia.Props{"max_rows": MaxImportRows, "categories": categories})
}

func storeImport(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[ImportForm]()
	if err != nil {
		return web.Fail(err)
	}
	result, err := Import(r, input.CSV)
	if err != nil {
		return web.Fail(err)
	}
	if len(result.Errors) > 0 {
		return web.Invalid("csv", importProblems(result.Errors))
	}
	inertia.Flash(r, "toast", importSummary(result))

	return web.Redirect("/backoffice/costs")
}

// importProblems lists the first rows that are wrong, for the form.
func importProblems(problems []RowError) string {
	lines := []string{"Nothing was imported. Fix these rows and try again:"}
	for i, problem := range problems {
		if i == 10 {
			lines = append(lines, fmt.Sprintf("and %d more.", len(problems)-10))
			break
		}
		lines = append(lines, fmt.Sprintf("Row %d: %s", problem.Row, problem.Message))
	}

	return strings.Join(lines, "\n")
}

func importSummary(result Imported) string {
	text := "Imported costs: " + itoa(result.Added) + " added, " + itoa(result.Updated) + " updated"
	if result.AccountsAdded > 0 {
		text += ", " + itoa(result.AccountsAdded) + " new accounts"
	}

	return text + "."
}

func editSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	options, err := CurrentOptions(r)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := model.Query[models.Client]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	clientOptions := make([]map[string]any, len(clients))
	for i, client := range clients {
		clientOptions[i] = map[string]any{"id": client.ID, "name": client.Name}
	}

	return inertia.Render("Backoffice/Settings", inertia.Props{"options": options, "clients": clientOptions})
}

func updateSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[SettingsForm]()
	if err != nil {
		return web.Fail(err)
	}
	options, err := CurrentOptions(r)
	if err != nil {
		return web.Fail(err)
	}
	options.CompanyClientID, options.RevenueGoal = input.CompanyClientID, input.RevenueGoal.Round(2)
	options.StripePublishableKey = strings.TrimSpace(input.StripePublishableKey)
	if options.CompanyClientID != nil && *options.CompanyClientID == 0 {
		options.CompanyClientID = nil
	}
	if err := SaveOptions(r, options); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Back office settings saved.")

	return web.Redirect("/settings/backoffice")
}

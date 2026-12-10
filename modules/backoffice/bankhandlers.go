package backoffice

import (
	"context"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
)

// transactionLimit is how many transactions a page or tool lists at once.
const transactionLimit = 200

// TransactionFilter narrows the transactions listed. Show is review for charges waiting (the
// default), business, personal, ignored, money_in, or all.
type TransactionFilter struct {
	Show      string `json:"show"`
	Account   int64  `json:"account"`
	Month     string `json:"month"`
	Search    string `json:"search"`
	Unmatched bool   `json:"unmatched"`
}

var shows = []string{"review", "business", "personal", "ignored", "money_in", "all"}

// transactions lists what a filter asks for, newest first.
func transactions(ctx context.Context, filter TransactionFilter, limit int) ([]BankTransaction, error) {
	query := model.Query[BankTransaction]().With("bank_account").With("cost").WhereNe("status", "void")
	switch filter.Show {
	case "", "review":
		query = query.WhereEq("review", string(Unreviewed)).Where("amount", "<", 0)
	case "money_in":
		query = query.Where("amount", ">", 0)
	case "all":
	default:
		query = query.WhereEq("review", filter.Show)
	}
	if filter.Unmatched {
		query = query.WhereNull("cost_id")
	}
	if filter.Account != 0 {
		query = query.WhereEq("bank_account_id", filter.Account)
	}
	if start, err := date.Parse(filter.Month + "-01"); filter.Month != "" && err == nil {
		query = query.Where("transacted_on", ">=", start).Where("transacted_on", "<", start.AddMonths(1))
	}
	if filter.Search != "" {
		query = query.Where("description", "like", "%"+filter.Search+"%")
	}

	return query.OrderByDesc("transacted_on").OrderByDesc("id").Limit(limit).Get(ctx)
}

func transactionRow(t BankTransaction) map[string]any {
	row := map[string]any{
		"id": t.ID, "date": t.TransactedOn.String(), "description": t.Description, "amount": t.Amount, "status": t.Status,
		"review": t.Review, "matched_by": t.MatchedBy, "cost_id": t.CostID, "cost": nil, "account": nil, "merchant": MerchantOf(t.Description),
	}
	if t.Cost != nil {
		row["cost"] = t.Cost.Name
	}
	if t.BankAccount != nil {
		row["account"] = bankLabel(*t.BankAccount)
	}

	return row
}

func transactionRows(list []BankTransaction) []map[string]any {
	out := make([]map[string]any, len(list))
	for i, t := range list {
		out[i] = transactionRow(t)
	}

	return out
}

func bankLabel(a BankAccount) string {
	label := a.Institution + " " + a.Name
	if a.Last4 != nil {
		label += " ••" + *a.Last4
	}

	return label
}

func bankAccountRow(a BankAccount) map[string]any {
	return map[string]any{
		"id": a.ID, "institution": a.Institution, "name": a.Name, "last4": a.Last4, "category": a.Category, "status": a.Status,
		"balance": a.Balance, "balance_as_of": a.BalanceAsOf, "synced_at": a.SyncedAt, "sync_error": a.SyncError, "label": bankLabel(a),
	}
}

func bankAccounts(ctx context.Context) ([]map[string]any, error) {
	accounts, err := model.Query[BankAccount]().OrderBy("institution").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(accounts))
	for i, account := range accounts {
		out[i] = bankAccountRow(account)
	}

	return out, nil
}

func bankRules(ctx context.Context) ([]map[string]any, error) {
	rules, err := model.Query[BankRule]().With("cost").OrderBy("pattern").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(rules))
	for i, r := range rules {
		row := map[string]any{"id": r.ID, "pattern": r.Pattern, "review": r.Review, "cost_id": r.CostID, "cost": nil}
		if r.Cost != nil {
			row["cost"] = r.Cost.Name
		}
		out[i] = row
	}

	return out, nil
}

// reviewCounts are how many transactions each tab of the bank page holds.
func reviewCounts(ctx context.Context) (map[string]int, error) {
	counts := map[string]int{}
	waiting, err := waitingCount(ctx)
	if err != nil {
		return nil, err
	}
	counts["review"] = waiting
	for _, review := range []Review{Business, Personal, Ignored} {
		n, err := model.Query[BankTransaction]().WhereEq("review", string(review)).WhereNe("status", "void").Count(ctx)
		if err != nil {
			return nil, err
		}
		counts[string(review)] = n
	}

	return counts, nil
}

func bankIndex(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ViewPermission); err != nil {
		return web.Fail(err)
	}
	filter, err := r.Query[TransactionFilter]()
	if err != nil {
		return web.Fail(err)
	}
	accounts, err := bankAccounts(r)
	if err != nil {
		return web.Fail(err)
	}
	list, err := transactions(r, filter, transactionLimit)
	if err != nil {
		return web.Fail(err)
	}
	counts, err := reviewCounts(r)
	if err != nil {
		return web.Fail(err)
	}
	rules, err := bankRules(r)
	if err != nil {
		return web.Fail(err)
	}
	costs, err := model.Query[Cost]().With("account").WhereIn("status", []any{string(Running), string(Proposed), string(Planned)}).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	costOptions := make([]map[string]any, len(costs))
	for i, cost := range costs {
		label := cost.Name
		if cost.Account != nil {
			label = cost.Account.Name + ": " + cost.Name
		}
		costOptions[i] = map[string]any{"id": cost.ID, "name": label, "amount": cost.Amount}
	}
	missing, err := BankReady(r)
	if err != nil {
		return web.Fail(err)
	}
	snapshot, err := CurrentStripeSnapshot(r)
	if err != nil {
		return web.Fail(err)
	}
	manage, err := canManage(r)
	if err != nil {
		return web.Fail(err)
	}
	if filter.Show == "" {
		filter.Show = "review"
	}

	return inertia.Render("Backoffice/Bank", inertia.Props{
		"accounts": accounts, "transactions": transactionRows(list), "limit": transactionLimit, "counts": counts, "rules": rules,
		"costs": costOptions, "filter": filter, "missing": missing, "stripe": snapshot, "can_manage": manage,
	})
}

// storeBankSession opens Stripe's bank sign-in. The browser needs a person at the bank's screens,
// so it answers JSON for the page's script rather than a page.
func storeBankSession(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	link, err := StartBankLink(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(link)
}

type BankLinkForm struct {
	SessionID string `json:"session_id"`
}

func (f *BankLinkForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.SessionID, rule.Required, rule.Max(255)))
}

func storeBankAccounts(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[BankLinkForm]()
	if err != nil {
		return web.Fail(err)
	}
	linked, err := FinishBankLink(r, input.SessionID)
	if err != nil && len(linked) == 0 {
		return web.Fail(err)
	}
	switch {
	case err != nil:
		inertia.Flash(r, "toast", "Linked, but the first sync failed: "+err.Error())
	case len(linked) == 0:
		inertia.Flash(r, "toast", "No accounts were linked.")
	default:
		inertia.Flash(r, "toast", "Linked "+strconv.Itoa(len(linked))+" account(s). Stripe reads new transactions daily.")
	}

	return web.Redirect("/backoffice/bank")
}

func destroyBankAccount(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	account, err := findBankAccount(r, r.PathValue("account"))
	if err != nil {
		return web.Fail(err)
	}
	if err := DisconnectBank(r, account); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Disconnected. Its transactions stay in the budget's history.")

	return web.Redirect("/backoffice/bank")
}

func storeBankSync(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	if err := SyncAllBanks(r); err != nil {
		inertia.Flash(r, "toast", "Sync finished with a problem: "+err.Error())
	} else {
		inertia.Flash(r, "toast", "Synced. Banks post new transactions to Stripe about once a day.")
	}

	return web.Redirect("/backoffice/bank")
}

type ReviewForm struct {
	IDs        []int64 `json:"ids"`
	Review     string  `json:"review"`
	CostID     *int64  `json:"cost_id"`
	RememberAs string  `json:"remember_as"`
}

func (f *ReviewForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Review, rule.Required, rule.In(reviews...)),
		rule.Field(&f.CostID, model.Exists[Cost]()),
		rule.Field(&f.RememberAs, rule.Max(255)),
	)
}

func storeReview(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[ReviewForm]()
	if err != nil {
		return web.Fail(err)
	}
	if len(input.IDs) == 0 && input.RememberAs == "" {
		return web.Invalid("ids", "Pick at least one transaction.")
	}
	changed, err := ReviewTransactions(r, ReviewDecision{IDs: input.IDs, Review: Review(input.Review), CostID: input.CostID, RememberAs: input.RememberAs})
	if err != nil {
		return web.Fail(err)
	}
	text := "Saved " + strconv.Itoa(changed) + " transaction(s)."
	if input.RememberAs != "" {
		text += " New ones from “" + input.RememberAs + "” will be decided the same way."
	}
	inertia.Flash(r, "toast", text)

	return web.Back()
}

func destroyBankRule(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	rule, err := findBankRule(r, r.PathValue("rule"))
	if err != nil {
		return web.Fail(err)
	}
	if err := RemoveBankRule(r, rule); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Rule removed. Transactions it decided keep their decision.")

	return web.Back()
}

func findBankAccount(ctx context.Context, id any) (BankAccount, error) {
	return model.Query[BankAccount]().Find(ctx, id)
}

func findBankRule(ctx context.Context, id any) (BankRule, error) {
	return model.Query[BankRule]().Find(ctx, id)
}

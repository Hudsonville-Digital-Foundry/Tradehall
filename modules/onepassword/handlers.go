package onepassword

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/modules/agreements"
)

type CreateQuery struct {
	Client *int64 `json:"client"`
}

type AccountForm struct {
	ClientID          int64            `json:"client_id"`
	Name              string           `json:"name"`
	SignInAddress     *string          `json:"sign_in_address"`
	Region            string           `json:"region"`
	Plan              string           `json:"plan"`
	AccountUUID       *string          `json:"account_uuid"`
	OAuthClientID     *string          `json:"oauth_client_id"`
	ClientSecret      *string          `json:"client_secret"`
	Seats             int              `json:"seats"`
	Billing           string           `json:"billing"`
	RenewsOn          *date.Date       `json:"renews_on"`
	Cost              *numeric.Decimal `json:"cost"`
	AgreementID       *int64           `json:"agreement_id"`
	BillsAs           string           `json:"bills_as"`
	Line              *string          `json:"line"`
	SeatsFollowActive bool             `json:"seats_follow_active"`
	Notes             *string          `json:"notes"`
}

func (f *AccountForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.SignInAddress, rule.Max(255)),
		rule.Field(&f.Region, rule.Required, rule.In(regionNames...)),
		rule.Field(&f.Plan, rule.Required, rule.In(plans...)),
		rule.Field(&f.AccountUUID, rule.Max(26)),
		rule.Field(&f.OAuthClientID, rule.Max(64)),
		rule.Field(&f.ClientSecret, rule.Max(512)),
		rule.Field(&f.Seats, rule.Min(0), rule.Max(100_000)),
		rule.Field(&f.Billing, rule.Required, rule.In(cycles...)),
		rule.Field(&f.BillsAs, rule.Required, rule.In(billsAs...)),
		rule.Field(&f.Line, rule.Max(255)),
		rule.Field(&f.Notes, rule.Max(20_000)),
	)
}

func (f AccountForm) details() Details {
	return Details{
		Name: f.Name, SignInAddress: f.SignInAddress, Region: Region(f.Region), Plan: Plan(f.Plan), AccountUUID: f.AccountUUID,
		OAuthClientID: f.OAuthClientID, ClientSecret: deref(f.ClientSecret), Seats: f.Seats, Billing: Cycle(f.Billing),
		RenewsOn: f.RenewsOn, Cost: f.Cost, AgreementID: f.AgreementID, BillsAs: BillsAs(f.BillsAs), Line: f.Line,
		SeatsFollowActive: f.SeatsFollowActive, Notes: f.Notes,
	}
}

// billing is how an account's seats compare with what its agreement bills, and, when an add-on
// bills them, what the client pays a month against what the seats cost.
func billing(ctx context.Context, account Account) map[string]any {
	if account.AgreementID == nil {
		return nil
	}
	agreement, billed, err := agreements.Seats(ctx, *account.AgreementID, deref(account.Line))
	if err != nil {
		return map[string]any{"agreement_id": account.AgreementID, "problem": err.Error()}
	}
	row := map[string]any{
		"agreement_id": agreement.ID, "agreement": agreement.Name, "billed": billed, "matches": billed == account.Seats,
	}
	for _, line := range agreement.Lines {
		if account.Line != nil && strings.EqualFold(strings.TrimSpace(line.Description), *account.Line) {
			row["billed_monthly"] = line.UnitPrice.Mul(line.Quantity).Round(2).String()
		}
	}

	return row
}

// monthlyCost is what the account's seats cost the business a month, when a seat's cost is known.
func monthlyCost(account Account) *string {
	if account.Cost == nil {
		return nil
	}
	cost := account.Cost.Mul(numeric.FromInt(int64(account.Seats))).Round(2).String()

	return &cost
}

// summary is an account as lists, tools, and pages show it to staff. The client secret stays out.
func summary(ctx context.Context, account Account) map[string]any {
	row := map[string]any{
		"id": account.ID, "client_id": account.ClientID, "client": account.Client, "name": account.Name,
		"sign_in_address": account.SignInAddress, "region": account.Region, "plan": account.Plan,
		"account_uuid": account.AccountUUID, "oauth_client_id": account.OAuthClientID,
		"has_secret": account.ClientSecret != nil && *account.ClientSecret != "", "can_sync": account.CanSync() && account.Plan != Teams,
		"seats": account.Seats, "active_users": account.ActiveUsers, "suspended_users": account.SuspendedUsers,
		"billing": account.Billing, "renews_on": account.RenewsOn, "cost": account.Cost, "monthly_cost": monthlyCost(account),
		"agreement_id": account.AgreementID, "bills_as": account.BillsAs, "line": account.Line,
		"seats_follow_active": account.SeatsFollowActive, "billed": billing(ctx, account),
		"connected_at": account.ConnectedAt, "synced_at": account.SyncedAt, "sync_error": account.SyncError,
	}
	if unused, ok := account.Unused(); ok {
		row["unused"] = unused
	}

	return row
}

func summaries(ctx context.Context, found []Account) []map[string]any {
	rows := make([]map[string]any, len(found))
	for i, account := range found {
		rows[i] = summary(ctx, account)
	}

	return rows
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	visible, err := visibleAccounts(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Account]().Scope(visible).With("client").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("OnePassword/Index", inertia.Props{"accounts": summaries(r, found), "can_manage": canManage})
}

// agreementOptions are each client's current agreements whose counts the user may set, with
// their add-ons, keyed by client, for the form.
func agreementOptions(ctx context.Context, user *models.User, clientIDs []int64) (map[int64][]map[string]any, error) {
	options := map[int64][]map[string]any{}
	for _, clientID := range clientIDs {
		allowed, err := access.MayUseForClient(ctx, user, agreements.ManagePermission, clientID)
		if err != nil {
			return nil, err
		}
		if !allowed {
			continue
		}
		current, err := agreements.Active(ctx, clientID)
		if err != nil {
			return nil, err
		}
		for _, agreement := range current {
			lines := make([]string, len(agreement.Lines))
			for j, line := range agreement.Lines {
				lines[j] = line.Description
			}
			options[clientID] = append(options[clientID], map[string]any{
				"id": agreement.ID, "name": agreement.Name, "pricing": agreement.Pricing, "quantity": agreement.Quantity, "lines": lines,
			})
		}
	}

	return options, nil
}

func formProps(r *web.Request) (inertia.Props, error) {
	user := models.CurrentUser(r)
	choices, err := access.ScopeClients(r, user, ManagePermission)
	if err != nil {
		return nil, err
	}
	clients, err := model.Query[models.Client]().Scope(choices).OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}
	options := make([]map[string]any, len(clients))
	ids := make([]int64, len(clients))
	for i, client := range clients {
		options[i], ids[i] = map[string]any{"id": client.ID, "name": client.Name}, client.ID
	}
	agreementsByClient, err := agreementOptions(r, user, ids)
	if err != nil {
		return nil, err
	}

	return inertia.Props{"clients": options, "agreements": agreementsByClient}, nil
}

func create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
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
	props["account"], props["client_id"] = nil, query.Client

	return inertia.Render("OnePassword/Form", props)
}

// mayBill checks the user may set the agreement the details bill and that it fits the client.
func mayBill(ctx context.Context, user *models.User, clientID int64, details Details, existing *Account) error {
	if details.AgreementID == nil || details.BillsAs == NotBilled || details.BillsAs == "" {
		return nil
	}
	unchanged := existing != nil && existing.AgreementID != nil && *existing.AgreementID == *details.AgreementID &&
		existing.BillsAs == details.BillsAs && existing.Seats == details.Seats
	if !unchanged && user != nil {
		allowed, err := access.MayUseForClient(ctx, user, agreements.ManagePermission, clientID)
		if err != nil {
			return err
		}
		if !allowed {
			return &Problem{"agreement_id", "You can't change this client's agreements, so leave the seats unbilled or ask someone who can."}
		}
	}

	return CheckBilling(ctx, clientID, details)
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[AccountForm]()
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}
	details := input.details()
	var problem *Problem
	if err := mayBill(r, user, input.ClientID, details, nil); errors.As(err, &problem) {
		return web.Invalid(problem.Field, problem.Message)
	} else if err != nil {
		return web.Fail(err)
	}
	saved, err := Add(r, input.ClientID, details, user)
	if errors.As(err, &problem) {
		return web.Invalid(problem.Field, problem.Message)
	} else if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", savedMessage("Account added.", saved))

	return web.Redirect(accountPath(saved.Account))
}

func savedMessage(prefix string, saved Saved) string {
	if saved.Billed {
		return prefix + fmt.Sprintf(" The agreement now bills %d from its next bill.", saved.Account.Seats)
	}

	return prefix
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	account, err := staffAccount(r, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.Allows(r, user, ManagePermission, accountRecord(account))
	if err != nil {
		return web.Fail(err)
	}
	users, err := usersOf(r, account)
	if err != nil {
		return web.Fail(err)
	}
	row := summary(r, account)
	row["notes"], row["notes_html"] = account.Notes, markdown.NoteOf(account.Notes)

	return inertia.Render("OnePassword/Show", inertia.Props{"account": row, "users": users, "can_manage": canManage})
}

func edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	account, err := staffAccount(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["account"], props["client_id"] = summary(r, account), account.ClientID
	props["account"].(map[string]any)["notes"] = account.Notes

	return inertia.Render("OnePassword/Form", props)
}

func update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	account, err := staffAccount(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[AccountForm]()
	if err != nil {
		return web.Fail(err)
	}
	if input.ClientID != account.ClientID {
		if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
			return web.Fail(err)
		} else if !allowed {
			return web.Invalid("client_id", "Pick a client you look after.")
		}
	}
	details := input.details()
	var problem *Problem
	if err := mayBill(r, user, input.ClientID, details, &account); errors.As(err, &problem) {
		return web.Invalid(problem.Field, problem.Message)
	} else if err != nil {
		return web.Fail(err)
	}
	if input.ClientID != account.ClientID {
		if account, err = MoveTo(r, account, input.ClientID); err != nil {
			return web.Fail(err)
		}
	}
	saved, err := Change(r, account, details, user)
	if errors.As(err, &problem) {
		return web.Invalid(problem.Field, problem.Message)
	} else if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", savedMessage("Account saved.", saved))

	return web.Redirect(accountPath(account))
}

func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	account, err := staffAccount(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if err := Remove(r, account); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Account removed. Its agreement still bills what it did.")

	return web.Redirect("/1password")
}

func clientTab(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := access.MayUseForClient(r, user, ViewPermission, client.ID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := visibleAccounts(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Account]().Scope(visible).WhereEq("client_id", client.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := mayWriteFor(r, user, client.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("OnePassword/ClientTab", inertia.Props{"client": client, "accounts": summaries(r, found), "can_manage": canManage})
}

// storeSync handles POST /1password/{account}/syncs: read the account from 1Password now.
func storeSync(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	account, err := staffAccount(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	synced, err := Sync(r, account, user)
	if err != nil {
		return web.Back().WithError("onepassword", err.Error())
	}
	message := fmt.Sprintf("Synced: %d active and %d suspended.", synced.Active, synced.Suspended)
	if synced.Billed {
		message += fmt.Sprintf(" The agreement now bills %d from its next bill.", synced.Seats)
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect(accountPath(account))
}

package domains

import (
	"slices"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
)

// tokenPermissions are what a connection's Cloudflare token needs, all read-only.
var tokenPermissions = []string{
	"Account › Registrar Domains › Read (registrations, expiry, auto-renew, lock, privacy)",
	"Zone › Zone › Read (zones and nameservers)",
	"Zone › Zone Settings › Read (SSL mode)",
	"Zone › DNS › Read (DNS records and DNSSEC)",
}

func editSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	options, err := currentOptions(r)
	if err != nil {
		return web.Fail(err)
	}
	connections, err := model.Query[Connection]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	list := make([]map[string]any, len(connections))
	for i, connection := range connections {
		count, err := model.Query[Domain]().WhereEq("connection_id", connection.ID).Count(r)
		if err != nil {
			return web.Fail(err)
		}
		var latest any
		last, err := model.Query[Sync]().WhereEq("connection_id", connection.ID).OrderByDesc("id").First(r)
		if err == nil {
			latest = last
		} else if !db.IsNotFound(err) {
			return web.Fail(err)
		}
		list[i] = map[string]any{"connection": connection, "domains": count, "latest_sync": latest}
	}

	return inertia.Render("Domains/Settings", inertia.Props{
		"options": options, "connections": list, "permissions": tokenPermissions, "sections": portalSections,
	})
}

type OptionsForm struct {
	ReminderDays  []int    `json:"reminder_days"`
	PortalFields  []string `json:"portal_fields"`
	BillRenewals  bool     `json:"bill_renewals"`
	RenewalPrice  string   `json:"renewal_price"`
	RenewalMarkup string   `json:"renewal_markup"`
}

func (f *OptionsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ReminderDays, rule.Max(10)),
		rule.Field(&f.RenewalPrice, rule.Max(12)),
		rule.Field(&f.RenewalMarkup, rule.Max(12)),
	)
}

func updateSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[OptionsForm]()
	if err != nil {
		return web.Fail(err)
	}
	days := []int{}
	for _, d := range form.ReminderDays {
		if d < 1 || d > 365 {
			return web.Invalid("reminder_days", "Each reminder is between 1 and 365 days before expiry.")
		}
		if !slices.Contains(days, d) {
			days = append(days, d)
		}
	}
	slices.Sort(days)
	slices.Reverse(days)
	chosen := []string{}
	for _, section := range form.PortalFields {
		if !slices.Contains(portalSections, section) {
			return web.Invalid("portal_fields", "Choose from registration, security, nameservers, and DNS.")
		}
		if !slices.Contains(chosen, section) {
			chosen = append(chosen, section)
		}
	}
	price, ok := parseMoney(form.RenewalPrice)
	if !ok {
		return web.Invalid("renewal_price", "Enter the yearly price as an amount, such as 25.00.")
	}
	markup, ok := parseMoney(strings.TrimSuffix(strings.TrimSpace(form.RenewalMarkup), "%"))
	if !ok {
		return web.Invalid("renewal_markup", "Enter the markup as a percent, such as 50.")
	}
	options := Options{ReminderDays: days, PortalFields: chosen, BillRenewals: form.BillRenewals}
	if price != nil {
		options.RenewalPrice = *price
	}
	if markup != nil {
		options.RenewalMarkup = *markup
	}
	if err := SaveOptions(r, options); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Domain settings saved.")

	return web.Redirect("/settings/domains")
}

type ConnectionForm struct {
	Name      string `json:"name"`
	Token     string `json:"token"`
	AccountID string `json:"account_id"`
}

func (f *ConnectionForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Token, rule.Max(200)),
		rule.Field(&f.AccountID, rule.Max(64)),
	)
}

// check reads the accounts a token reaches, so a mistyped or under-scoped token is caught when
// it's entered instead of at the next sync.
func check(r *web.Request, token, accountID string) ([]Account, *web.Response) {
	cf := cloudflare{token: token}
	if accountID != "" {
		account, err := cf.account(r, accountID)
		if err != nil {
			if hint, refused := refusedHint(err, "access to that account"); refused {
				return nil, web.Invalid("account_id", "Cloudflare refused: "+hint)
			}
			return nil, web.Invalid("token", "Couldn't reach Cloudflare: "+err.Error())
		}
		return []Account{account}, nil
	}
	accounts, err := cf.accounts(r)
	if err != nil {
		if hint, refused := refusedHint(err, "Account Settings Read"); refused {
			return nil, web.Invalid("token", "Cloudflare refused this token: "+hint)
		}
		return nil, web.Invalid("token", "Couldn't reach Cloudflare: "+err.Error())
	}
	if len(accounts) == 0 {
		return nil, web.Invalid("token", "This token can't see any Cloudflare account. Enter the account ID, or give the token access to the account.")
	}

	return accounts, nil
}

func hint(token string) string {
	if len(token) <= 4 {
		return token
	}

	return token[len(token)-4:]
}

func storeConnection(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ConnectionForm]()
	if err != nil {
		return web.Fail(err)
	}
	token, accountID := strings.TrimSpace(form.Token), strings.TrimSpace(form.AccountID)
	if token == "" {
		return web.Invalid("token", "Paste a Cloudflare API token.")
	}
	accounts, failed := check(r, token, accountID)
	if failed != nil {
		return failed
	}

	connection := Connection{
		Name: strings.TrimSpace(form.Name), Token: crypt.NewEncrypted(token), TokenHint: hint(token),
		Accounts: db.NewJSON(accounts), CreatedBy: &user.ID,
	}
	if accountID != "" {
		connection.AccountID = &accountID
	}
	if err := model.Create(r, &connection); err != nil {
		return web.Fail(err)
	}
	if _, err := QueueSync(r, connection, "connected", &user.ID); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Connected. Domains appear once the first sync finishes.")

	return web.Redirect("/settings/domains")
}

// updateConnection renames a connection, and replaces its token when a new one is pasted.
func updateConnection(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	connection, err := model.FromRoute[Connection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ConnectionForm]()
	if err != nil {
		return web.Fail(err)
	}
	accountID := strings.TrimSpace(form.AccountID)
	values := db.Values{"name": strings.TrimSpace(form.Name), "account_id": nullable(accountID)}
	token := strings.TrimSpace(form.Token)
	current := connection.Token.Value
	if token != "" {
		current = token
	}
	if token != "" || accountID != orEmpty(connection.AccountID) {
		accounts, failed := check(r, current, accountID)
		if failed != nil {
			return failed
		}
		values["accounts"] = db.NewJSON(accounts)
	}
	if token != "" {
		values["token"] = crypt.NewEncrypted(token)
		values["token_hint"] = hint(token)
		values["last_error"] = nil
	}
	if err := model.Update(r, &connection, values); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Connection saved.")

	return web.Redirect("/settings/domains")
}

func orEmpty(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

// destroyConnection disconnects an account. Its domains stay, with their clients, until removed.
func destroyConnection(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	connection, err := model.FromRoute[Connection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &connection); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", connection.Name+" disconnected. Its domains stay until you remove them.")

	return web.Redirect("/settings/domains")
}

func syncConnection(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	connection, err := model.FromRoute[Connection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	if _, err := QueueSync(r, connection, "manual", &user.ID); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Syncing "+connection.Name+".")

	return web.Redirect("/settings/domains")
}

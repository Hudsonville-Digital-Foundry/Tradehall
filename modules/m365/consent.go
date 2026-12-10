package m365

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
)

// consentState ties Microsoft's answer to the tenant and person who asked, for an hour.
func consentState(ctx context.Context, tenant Tenant, user *models.User) (string, error) {
	return crypt.EncryptString(ctx, fmt.Sprintf("%d:%d:%d", tenant.ID, user.ID, date.Now(ctx).Unix()))
}

func readState(ctx context.Context, state string, user *models.User) (int64, bool) {
	plain, err := crypt.DecryptString(ctx, state)
	if err != nil {
		return 0, false
	}
	parts := strings.Split(plain, ":")
	if len(parts) != 3 {
		return 0, false
	}
	tenantID, err1 := strconv.ParseInt(parts[0], 10, 64)
	userID, err2 := strconv.ParseInt(parts[1], 10, 64)
	at, err3 := strconv.ParseInt(parts[2], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil || userID != user.ID || date.Now(ctx).Sub(time.Unix(at, 0)) > time.Hour {
		return 0, false
	}

	return tenantID, true
}

// ConsentLink is the link that lets the app read the tenant, for staff to open or send to the
// client's admin.
func ConsentLink(ctx context.Context, tenant Tenant, user *models.User) (string, error) {
	app, ok, err := savedApp(ctx)
	if err != nil || !ok {
		return "", err
	}
	state, err := consentState(ctx, tenant, user)
	if err != nil {
		return "", err
	}

	return ConsentURL(ctx, app, tenant, state), nil
}

// consent handles GET /m365/{tenant}/consent: send the person to Microsoft to let the app read the
// tenant.
func consent(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	tenant, err := staffTenant(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	link, err := ConsentLink(r, tenant, user)
	if err != nil {
		return web.Fail(err)
	}
	if link == "" {
		return web.Back().WithError("graph", "Connect the Microsoft 365 app on Settings > Integrations first.")
	}

	return inertia.Location(link)
}

type ConsentAnswer struct {
	AdminConsent     string `json:"admin_consent"`
	Tenant           string `json:"tenant"`
	State            string `json:"state"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// consented handles GET /m365/consent, where Microsoft sends the admin back.
func consented(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	answer, err := r.Query[ConsentAnswer]()
	if err != nil {
		return web.Fail(err)
	}
	id, ok := readState(r, answer.State, user)
	if !ok {
		inertia.Flash(r, "toast", "That consent link expired or was for someone else. Try connecting again.")
		return web.Redirect("/m365")
	}
	tenant, err := findTenant(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if err := access.AuthorizeRecord(r, user, ManagePermission, tenantRecord(tenant)); err != nil {
		return web.Fail(err)
	}
	if answer.Error != "" || !strings.EqualFold(answer.AdminConsent, "true") {
		inertia.Flash(r, "toast", "Microsoft didn't grant access: "+firstLine(answer.ErrorDescription))
		return web.Redirect(tenantPath(tenant))
	}
	if tenant.TenantID != nil && answer.Tenant != "" && !strings.EqualFold(*tenant.TenantID, answer.Tenant) {
		inertia.Flash(r, "toast", "That admin consented for a different tenant ("+answer.Tenant+") than this one's ID, so nothing changed.")
		return web.Redirect(tenantPath(tenant))
	}
	tenant, err = Connected(r, tenant, answer.Tenant)
	if err != nil {
		return web.Fail(err)
	}
	message := "Connected. "
	if synced, err := Sync(r, tenant, user); err != nil {
		message += "The first sync failed: " + err.Error()
	} else {
		message += fmt.Sprintf("Read %d licenses and %d users.", synced.Licenses, synced.Users)
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect(tenantPath(tenant))
}

// Connected records that an admin let the app read the tenant, whose directory ID Microsoft gave.
func Connected(ctx context.Context, tenant Tenant, directoryID string) (Tenant, error) {
	now := date.Now(ctx)
	values := db.Values{"graph_consented_at": now, "graph_error": nil, "updated_at": now}
	if directoryID != "" {
		values["tenant_id"] = strings.ToLower(directoryID)
	}
	if _, err := db.Table("m365_tenants").WhereEq("id", tenant.ID).Update(ctx, values); err != nil {
		return tenant, err
	}

	return findTenant(ctx, tenant.ID)
}

// storeSync handles POST /m365/{tenant}/syncs: read the tenant from Microsoft now.
func storeSync(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	tenant, err := staffTenant(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	synced, err := Sync(r, tenant, user)
	if err != nil {
		return web.Back().WithError("graph", err.Error())
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Synced %d licenses and %d users.", synced.Licenses, synced.Users))

	return web.Redirect(tenantPath(tenant))
}

// usersOf is a tenant's users as the last sync read them, licensed first.
func usersOf(ctx context.Context, tenant Tenant) ([]User, error) {
	return model.Query[User]().WhereEq("tenant_id", tenant.ID).OrderBy("name").Get(ctx)
}

// userSummary counts a tenant's synced users.
func userSummary(users []User) map[string]any {
	licensed, withoutMFA, disabledLicensed, admins := 0, 0, 0, 0
	known := false
	for _, u := range users {
		if u.MFARegistered != nil {
			known = true
		}
		if u.Admin != nil && *u.Admin {
			admins++
		}
		if !u.Licensed() {
			continue
		}
		licensed++
		if !u.Enabled {
			disabledLicensed++
		} else if u.MFARegistered != nil && !*u.MFARegistered {
			withoutMFA++
		}
	}

	return map[string]any{
		"users": len(users), "licensed": licensed, "without_mfa": withoutMFA, "mfa_known": known,
		"disabled_licensed": disabledLicensed, "admins": admins,
	}
}

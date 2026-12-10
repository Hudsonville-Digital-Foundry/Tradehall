package users

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/actions"
	"tradehall/core/access"
	"tradehall/core/audit"
	"tradehall/core/lists"
	"tradehall/core/models"
)

type Kind string

const (
	Staff   Kind = "staff"
	Contact Kind = "contact"
)

type Filters struct {
	Kind Kind `json:"kind"`
}

func (f Filters) kind() Kind {
	if f.Kind == Contact {
		return Contact
	}

	return Staff
}

type NewUser struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Kind     Kind   `json:"kind"`
	RoleID   *int64 `json:"role_id"`
	ClientID *int64 `json:"client_id"`
}

func (f *NewUser) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&f.Kind, rule.Required, rule.In(Staff, Contact)),
		rule.Field(&f.RoleID, rule.When(f.Kind == Staff, rule.Required), model.Exists[models.Role]()),
		rule.Field(&f.ClientID, rule.When(f.Kind == Contact, rule.Required), model.Exists[models.Client]()),
	)
}

type UserForm struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	RoleID   *int64 `json:"role_id"`
	ClientID *int64 `json:"client_id"`
}

func (f *UserForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.RoleID, model.Exists[models.Role]()),
		rule.Field(&f.ClientID, model.Exists[models.Client]()),
	)
}

type Row struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Email  string  `json:"email"`
	Kind   Kind    `json:"kind"`
	Role   *string `json:"role"`
	Client *string `json:"client"`
	Active bool    `json:"active"`
	IsYou  bool    `json:"is_you"`
	// TwoFactor is whether the user has an authenticator app set up.
	TwoFactor bool `json:"two_factor"`
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, access.Users); err != nil {
		return web.Fail(err)
	}

	roles, err := model.Query[models.Role]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	roleOptions := []lists.Option{{Value: "none", Label: "No role"}}
	for _, role := range roles {
		roleOptions = append(roleOptions, lists.Option{Value: strconv.FormatInt(role.ID, 10), Label: role.Name})
	}
	client, err := lists.ClientFilter[models.User](r, nil, "users.client_id")
	if err != nil {
		return web.Fail(err)
	}
	// Service accounts, such as an agent's, sign in with no password and aren't people to manage.
	people := model.Query[models.User]().With("role", "client").WhereRaw("users.email not like ?", "%.invalid")
	accounts, list, err := lists.Get(r, people, lists.Spec[models.User]{
		SearchPlaceholder: "Find a name or email",
		Search: func(q *model.Builder[models.User], pattern string) *model.Builder[models.User] {
			return lists.OrClientNamed(q.WhereLike("users.name", pattern, false).OrWhereLike("users.email", pattern, false), "users.client_id", pattern)
		},
		Sorts: map[string]string{"name": "lower(users.name)", "email": "lower(users.email)", "created": "users.created_at"},
		Sort:  "name", Tiebreak: "users.id",
		Filters: []lists.Filter[models.User]{
			{
				Key: "kind", Label: "Kind", Default: string(Staff), Tabs: true,
				Options: []lists.Option{{Value: string(Staff), Label: "Staff"}, {Value: string(Contact), Label: "Client contacts"}},
				Apply: func(q *model.Builder[models.User], value string) *model.Builder[models.User] {
					if value == string(Contact) {
						return q.WhereNotNull("users.client_id")
					}

					return q.WhereNull("users.client_id")
				},
			},
			{
				Key: "status", Label: "Status",
				Options: []lists.Option{{Value: "active", Label: "Active"}, {Value: "deactivated", Label: "Deactivated"}},
				Apply: func(q *model.Builder[models.User], value string) *model.Builder[models.User] {
					if value == "deactivated" {
						return q.WhereNotNull("users.deactivated_at")
					}

					return q.WhereNull("users.deactivated_at")
				},
			},
			{
				Key: "two_factor", Label: "Two-factor",
				Options: []lists.Option{{Value: "on", Label: "On"}, {Value: "off", Label: "Off"}},
				Apply: func(q *model.Builder[models.User], value string) *model.Builder[models.User] {
					if value == "on" {
						return q.WhereNotNull("users.two_factor_confirmed_at")
					}

					return q.WhereNull("users.two_factor_confirmed_at")
				},
			},
			{
				Key: "role", Label: "Role", Options: roleOptions,
				Apply: func(q *model.Builder[models.User], value string) *model.Builder[models.User] {
					if value == "none" {
						return q.WhereNull("users.role_id")
					}

					return q.WhereEq("users.role_id", value)
				},
			},
			client,
		},
	})
	if err != nil {
		return web.Fail(err)
	}

	rows := []Row{}
	for _, account := range accounts {
		row := Row{
			ID: account.ID, Name: account.Name, Email: account.Email, Kind: kindOf(&account),
			Active: account.IsActive(), IsYou: account.ID == user.ID, TwoFactor: account.HasTwoFactor(),
		}
		if account.Role != nil {
			row.Role = &account.Role.Name
		}
		if account.Client != nil {
			row.Client = &account.Client.Name
		}
		rows = append(rows, row)
	}

	return inertia.Render("Settings/Users/Index", inertia.Props{
		"users": rows, "list": list, "kind": list.Filters["kind"],
	})
}

func Create(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, access.Users); err != nil {
		return web.Fail(err)
	}

	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	roles, err := assignableRoles(r, user)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := model.Query[models.Client]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/Users/Create", inertia.Props{"kind": filters.kind(), "roles": roles, "clients": clients})
}

// Store creates the account with an unguessable password and emails an invitation to choose one.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, access.Users); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewUser]()
	if err != nil {
		return web.Fail(err)
	}

	account := models.User{Name: form.Name, Email: form.Email}
	if form.Kind == Staff {
		account.RoleID = form.RoleID
		if err := ensureAssignable(r, user, *form.RoleID); err != nil {
			return web.Fail(err)
		}
	} else {
		account.ClientID = form.ClientID
	}

	if account.Password, err = hash.Make(r, str.Random(48)); err != nil {
		return web.Fail(err)
	}
	if err := model.Create(r, &account); err != nil {
		return web.Fail(err)
	}
	if err := actions.SyncContact(r, &account); err != nil {
		return web.Fail(err)
	}
	if err := actions.SendInvitation(r, &account, user); err != nil {
		return web.Fail(err)
	}
	summary := "Added staff member " + account.Name + " with the " + roleName(r, account.RoleID) + " role"
	if form.Kind == Contact {
		summary = "Added a portal login for " + account.Name + " at " + clientName(r, account.ClientID)
	}
	if err := Audit(r, "user.created", summary, account, nil); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Invitation sent to "+account.Email+".")

	if form.Kind == Contact {
		return web.Redirect("/settings/users?kind=contact")
	}

	return web.Redirect("/settings/users")
}

type editedAccount struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	RoleID    *int64 `json:"role_id"`
	ClientID  *int64 `json:"client_id"`
	Kind      Kind   `json:"kind"`
	Active    bool   `json:"active"`
	IsYou     bool   `json:"is_you"`
	TwoFactor bool   `json:"two_factor"`
	// SSOLinked says a single sign-on account is linked, so the page offers to unlink it.
	SSOLinked bool `json:"sso_linked"`
}

func Edit(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	account, err := Manageable(r, user)
	if err != nil {
		return web.Fail(err)
	}

	roles, err := assignableRoles(r, user)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := model.Query[models.Client]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/Users/Edit", inertia.Props{
		"account": editedAccount{
			ID: account.ID, Name: account.Name, Email: account.Email, RoleID: account.RoleID,
			ClientID: account.ClientID, Kind: kindOf(&account), Active: account.IsActive(), IsYou: account.ID == user.ID,
			TwoFactor: account.HasTwoFactor(), SSOLinked: account.SSOSubject != nil,
		},
		"roles":   roles,
		"clients": clients,
	})
}

func Update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	account, err := Manageable(r, user)
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UserForm]()
	if err != nil {
		return web.Fail(err)
	}

	taken, err := model.Query[models.User]().WhereEq("email", form.Email).WhereNe("id", account.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if taken {
		return web.Invalid("email", "Another account already uses that email.")
	}

	values := db.Values{"name": form.Name, "email": form.Email, "role_id": nil, "client_id": nil}
	if account.IsStaff() {
		if form.RoleID == nil {
			return web.Invalid("role_id", "Pick a role.")
		}
		if account.ID == user.ID && (account.RoleID == nil || *form.RoleID != *account.RoleID) {
			return web.Invalid("role_id", "You can't change your own role. Ask another owner.")
		}
		if err := ensureAssignable(r, user, *form.RoleID); err != nil {
			return web.Fail(err)
		}
		values["role_id"] = *form.RoleID
	} else {
		if form.ClientID == nil {
			return web.Invalid("client_id", "Pick a client.")
		}
		values["client_id"] = *form.ClientID
	}

	before := account
	if err := model.Update(r, &account, values); err != nil {
		return web.Fail(err)
	}
	if err := actions.SyncContact(r, &account); err != nil {
		return web.Fail(err)
	}
	if err := auditUpdate(r, before, account); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "User saved.")

	return web.Redirect("/settings/users")
}

// Manageable loads the account the route names and checks that user may manage it: they need
// users.manage, and only owners may change owners, so nobody can lock out the people above them.
func Manageable(r *web.Request, user *models.User) (models.User, error) {
	if err := access.Authorize(r, user, access.Users); err != nil {
		return models.User{}, err
	}

	account, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return account, err
	}
	if account.IsServiceAccount() {
		return account, &web.Error{Status: http.StatusNotFound}
	}

	if account.RoleID != nil {
		unrestricted, err := unrestrictedRoleIDs(r)
		if err != nil {
			return account, err
		}
		if slices.Contains(unrestricted, *account.RoleID) {
			isOwner, err := user.Can(r, access.Everything)
			if err != nil {
				return account, err
			}
			if !isOwner {
				return account, &web.Error{Status: http.StatusForbidden}
			}
		}
	}

	return account, nil
}

func kindOf(user *models.User) Kind {
	if user.IsStaff() {
		return Staff
	}

	return Contact
}

// assignableRoles are the roles in the role picker. Only someone holding every permission may
// hand it out.
func assignableRoles(ctx context.Context, user *models.User) ([]models.Role, error) {
	roles, err := model.Query[models.Role]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	isOwner, err := user.Can(ctx, access.Everything)
	if err != nil || isOwner {
		return roles, err
	}

	unrestricted, err := unrestrictedRoleIDs(ctx)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(roles, func(role models.Role) bool { return slices.Contains(unrestricted, role.ID) }), nil
}

func ensureAssignable(ctx context.Context, user *models.User, roleID int64) error {
	isOwner, err := user.Can(ctx, access.Everything)
	if err != nil || isOwner {
		return err
	}

	unrestricted, err := unrestrictedRoleIDs(ctx)
	if err != nil {
		return err
	}
	if slices.Contains(unrestricted, roleID) {
		var invalid validation.Errors
		invalid.Add("role_id", "Only an owner can give someone every permission.")

		return &web.InputError{Fields: invalid}
	}

	return nil
}

func unrestrictedRoleIDs(ctx context.Context) ([]int64, error) {
	return model.Query[models.RolePermission]().WhereEq("permission", access.Everything).Pluck[int64](ctx, "role_id")
}

// Audit records a change to account in the audit log.
func Audit(ctx context.Context, action, summary string, account models.User, details map[string]any) error {
	if details == nil {
		details = map[string]any{}
	}
	details["email"] = account.Email

	return audit.Record(ctx, audit.Change{
		Action: action, Summary: summary, ClientID: account.ClientID,
		Subject: "user", SubjectID: account.ID, Details: details,
	})
}

func roleName(ctx context.Context, id *int64) string {
	if id == nil {
		return "no role"
	}
	role, err := model.Find[models.Role](ctx, *id)
	if err != nil {
		return "a removed role"
	}

	return role.Name
}

func clientName(ctx context.Context, id *int64) string {
	if id == nil {
		return "no client"
	}
	client, err := model.Find[models.Client](ctx, *id)
	if err != nil {
		return "a removed client"
	}

	return client.Name
}

// auditUpdate records what an edit changed: a new role or client on its own line, since those
// change what the person can see.
func auditUpdate(ctx context.Context, before, after models.User) error {
	changed := []string{}
	if before.Name != after.Name {
		changed = append(changed, "name")
	}
	if before.Email != after.Email {
		changed = append(changed, "email")
	}
	details := map[string]any{"changed": changed}
	if before.Email != after.Email {
		details["previous_email"] = before.Email
	}

	if !sameID(before.RoleID, after.RoleID) {
		details["from_role"], details["to_role"] = roleName(ctx, before.RoleID), roleName(ctx, after.RoleID)
		return Audit(ctx, "user.role_changed", "Changed "+after.Name+"'s role from "+details["from_role"].(string)+
			" to "+details["to_role"].(string), after, details)
	}
	if !sameID(before.ClientID, after.ClientID) {
		details["from_client"], details["to_client"] = clientName(ctx, before.ClientID), clientName(ctx, after.ClientID)
		return Audit(ctx, "user.client_changed", "Moved "+after.Name+"'s portal login from "+details["from_client"].(string)+
			" to "+details["to_client"].(string), after, details)
	}
	if len(changed) == 0 {
		audit.Unchanged(ctx)
		return nil
	}

	return Audit(ctx, "user.updated", "Changed "+after.Name+"'s "+strings.Join(changed, " and "), after, details)
}

func sameID(a, b *int64) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

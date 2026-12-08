package users

import (
	"context"
	"net/http"
	"slices"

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

	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}

	kind := filters.kind()
	query := model.Query[models.User]().WhereNull("client_id")
	if kind == Contact {
		query = model.Query[models.User]().WhereNotNull("client_id")
	}
	accounts, err := query.With("role", "client").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	rows := []Row{}
	for _, account := range accounts {
		if account.IsServiceAccount() {
			continue
		}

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

	return inertia.Render("Settings/Users/Index", inertia.Props{"users": rows, "kind": kind})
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
			TwoFactor: account.HasTwoFactor(),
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

	if err := model.Update(r, &account, values); err != nil {
		return web.Fail(err)
	}
	if err := actions.SyncContact(r, &account); err != nil {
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

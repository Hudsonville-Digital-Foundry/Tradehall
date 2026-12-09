package roles

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"
)

type RoleForm struct {
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}

func (f *RoleForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(100)))
}

type summary struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Everything  bool   `json:"everything"`
	Permissions int    `json:"permissions"`
	Users       int    `json:"users"`
	// RequiresTwoFactor is shown, and changed, on the roles list for every role, the owner's too.
	RequiresTwoFactor bool `json:"requires_two_factor"`
}

func Index(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Roles); err != nil {
		return web.Fail(err)
	}

	roles, err := model.Query[models.Role]().With("permissions").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	holders, err := model.Query[models.User]().WhereNotNull("role_id").Pluck[int64](r, "role_id")
	if err != nil {
		return web.Fail(err)
	}

	summaries := []summary{}
	for _, role := range roles {
		summaries = append(summaries, summary{
			ID:   role.ID,
			Name: role.Name,
			Everything: slices.ContainsFunc(role.Permissions, func(grant models.RolePermission) bool {
				return grant.Permission == access.Everything
			}),
			Permissions:       len(role.Permissions),
			Users:             count(holders, role.ID),
			RequiresTwoFactor: role.RequiresTwoFactor,
		})
	}

	return inertia.Render("Settings/Roles/Index", inertia.Props{"roles": summaries})
}

func Create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Roles); err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/Roles/Form", inertia.Props{
		"role":    nil,
		"granted": []string{},
		"groups":  core.RegistryFrom(r).PermissionGroups(),
	})
}

func Store(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Roles); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[RoleForm]()
	if err != nil {
		return web.Fail(err)
	}
	permissions, ok := checked(r, form)
	if !ok {
		return web.Invalid("permissions", "One of those permissions isn't offered by core or an installed module.")
	}

	taken, err := model.Query[models.Role]().WhereEq("name", form.Name).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if taken {
		return web.Invalid("name", "There's already a role with that name.")
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		role := models.Role{Name: form.Name}
		if err := model.Create(ctx, &role); err != nil {
			return err
		}

		return grant(ctx, role.ID, permissions)
	})
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", fmt.Sprintf("Created the %s role.", form.Name))

	return web.Redirect("/settings/roles")
}

func Edit(r *web.Request) *web.Response {
	role, err := editable(r)
	if err != nil {
		return web.Fail(err)
	}

	granted, err := model.Query[models.RolePermission]().WhereEq("role_id", role.ID).Pluck[string](r, "permission")
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/Roles/Form", inertia.Props{
		"role":    role,
		"granted": granted,
		"groups":  core.RegistryFrom(r).PermissionGroups(),
	})
}

func Update(r *web.Request) *web.Response {
	role, err := editable(r)
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[RoleForm]()
	if err != nil {
		return web.Fail(err)
	}
	permissions, ok := checked(r, form)
	if !ok {
		return web.Invalid("permissions", "One of those permissions isn't offered by core or an installed module.")
	}

	taken, err := model.Query[models.Role]().WhereEq("name", form.Name).WhereNe("id", role.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if taken {
		return web.Invalid("name", "There's already a role with that name.")
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Update(ctx, &role, db.Values{"name": form.Name}); err != nil {
			return err
		}
		return regrant(ctx, role.ID, permissions)
	})
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", fmt.Sprintf("Saved the %s role.", form.Name))

	return web.Redirect("/settings/roles")
}

// Destroy deletes a role nobody holds. AI agents count, since each works as its own account.
func Destroy(r *web.Request) *web.Response {
	role, err := editable(r)
	if err != nil {
		return web.Fail(err)
	}

	holders, err := model.Query[models.User]().WhereEq("role_id", role.ID).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if holders > 0 {
		inertia.Flash(r, "toast", fmt.Sprintf("Move the %d account(s) with the %s role to another role first.", holders, role.Name))

		return web.Back()
	}

	if err := model.Delete(r, &role); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", fmt.Sprintf("Deleted the %s role.", role.Name))

	return web.Redirect("/settings/roles")
}

// editable loads the role the route names. The role holding every permission is the owner's, and
// stays as it is so nobody can lock the business out of its own settings.
func editable(r *web.Request) (models.Role, error) {
	if err := access.Authorize(r, models.CurrentUser(r), access.Roles); err != nil {
		return models.Role{}, err
	}

	role, err := model.FromRoute[models.Role](r, "role")
	if err != nil {
		return role, err
	}

	unrestricted, err := model.Query[models.RolePermission]().
		WhereEq("role_id", role.ID).
		WhereEq("permission", access.Everything).
		Exists(r)
	if err != nil {
		return role, err
	}
	if unrestricted {
		return role, &web.Error{Status: http.StatusForbidden}
	}

	return role, nil
}

// checked returns the form's permissions without duplicates, or false when one isn't offered by
// core or an installed module.
func checked(ctx context.Context, form RoleForm) ([]string, bool) {
	known := core.RegistryFrom(ctx).Permissions()
	permissions := slices.Compact(slices.Sorted(slices.Values(form.Permissions)))

	for _, key := range permissions {
		if !slices.ContainsFunc(known, func(permission core.Permission) bool { return permission.Key == key }) {
			return nil, false
		}
	}

	return permissions, true
}

// regrant sets which permissions the role holds while keeping the conditions on those it still
// holds: a permission granted with conditions stays narrowed, rather than becoming a plain grant
// for every record. Deny grants stay as they are.
func regrant(ctx context.Context, roleID int64, permissions []string) error {
	existing, err := model.Query[models.RolePermission]().WhereEq("role_id", roleID).Get(ctx)
	if err != nil {
		return err
	}

	narrowed := map[string]bool{}
	var drop []int64
	for _, row := range existing {
		kept := slices.Contains(permissions, row.Permission)
		conditional := row.Conditions != nil && len(row.Conditions.V) > 0
		switch {
		case row.Effect == models.Deny:
		case kept && conditional:
			narrowed[row.Permission] = true
		default:
			drop = append(drop, row.ID)
		}
	}
	if len(drop) > 0 {
		if _, err := model.Query[models.RolePermission]().WhereIn("id", drop).Delete(ctx); err != nil {
			return err
		}
	}

	return grant(ctx, roleID, slices.DeleteFunc(slices.Clone(permissions), func(p string) bool { return narrowed[p] }))
}

func grant(ctx context.Context, roleID int64, permissions []string) error {
	for _, permission := range permissions {
		if err := model.Create(ctx, &models.RolePermission{RoleID: roleID, Permission: permission}); err != nil {
			return err
		}
	}

	return nil
}

func count(ids []int64, id int64) int {
	n := 0
	for _, each := range ids {
		if each == id {
			n++
		}
	}

	return n
}

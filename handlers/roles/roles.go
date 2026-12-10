package roles

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/audit"
	"tradehall/core/models"
)

type RoleForm struct {
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	// Scopes narrow permissions on records, each as permission=preset, such as
	// clients.view=assigned. A permission left out keeps the grants it has.
	Scopes []string `json:"scopes"`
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
		"scopes":  map[string]string{},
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
	scopes, ok := scoped(r, form)
	if !ok {
		return web.Invalid("permissions", "One of those permissions can't be narrowed that way.")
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
		if err := regrant(ctx, role.ID, permissions, scopes); err != nil {
			return err
		}
		after, err := grantsOf(ctx, role.ID)
		if err != nil {
			return err
		}

		return audit.Record(ctx, audit.Change{
			Action: "role.created", Summary: "Created the " + role.Name + " role",
			Subject: "role", SubjectID: role.ID, Details: map[string]any{"granted": after},
		})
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

	grants, err := model.Query[models.RolePermission]().WhereEq("role_id", role.ID).WhereNe("effect", models.Deny).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	granted := []string{}
	scopes := map[string]string{}
	for _, row := range grants {
		preset := access.PresetOf(conditionsOf(row))
		if _, seen := scopes[row.Permission]; seen {
			preset = access.Custom
		} else {
			granted = append(granted, row.Permission)
		}
		scopes[row.Permission] = preset
	}

	return inertia.Render("Settings/Roles/Form", inertia.Props{
		"role":    role,
		"granted": granted,
		"scopes":  scopes,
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
	scopes, ok := scoped(r, form)
	if !ok {
		return web.Invalid("permissions", "One of those permissions can't be narrowed that way.")
	}

	taken, err := model.Query[models.Role]().WhereEq("name", form.Name).WhereNe("id", role.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if taken {
		return web.Invalid("name", "There's already a role with that name.")
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		oldName := role.Name
		before, err := grantsOf(ctx, role.ID)
		if err != nil {
			return err
		}
		if err := model.Update(ctx, &role, db.Values{"name": form.Name}); err != nil {
			return err
		}
		if err := regrant(ctx, role.ID, permissions, scopes); err != nil {
			return err
		}
		after, err := grantsOf(ctx, role.ID)
		if err != nil {
			return err
		}

		return auditRoleChange(ctx, role, oldName, before, after)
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
	err = audit.Record(r, audit.Change{Action: "role.deleted", Summary: "Deleted the " + role.Name + " role", Subject: "role", SubjectID: role.ID})
	if err != nil {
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

// scoped reads the form's scopes, and false when one names a permission that can't carry conditions
// or a preset that isn't offered.
func scoped(ctx context.Context, form RoleForm) (map[string]string, bool) {
	narrowable := map[string]bool{}
	for _, permission := range core.RegistryFrom(ctx).Permissions() {
		narrowable[permission.Key] = permission.Resource != ""
	}

	scopes := map[string]string{}
	for _, entry := range form.Scopes {
		permission, preset, found := strings.Cut(entry, "=")
		if !found || !narrowable[permission] {
			return nil, false
		}
		if preset == access.Custom {
			continue
		}
		if _, ok := access.PresetConditions(preset); !ok {
			return nil, false
		}
		scopes[permission] = preset
	}

	return scopes, true
}

// regrant sets which permissions the role holds. A permission with a scope gets one grant with
// that preset's conditions; one without keeps the grants it has, so conditions set some other way
// (custom ones) aren't lost. Deny grants stay as they are.
func regrant(ctx context.Context, roleID int64, permissions []string, scopes map[string]string) error {
	existing, err := model.Query[models.RolePermission]().WhereEq("role_id", roleID).Get(ctx)
	if err != nil {
		return err
	}

	held := map[string][]models.RolePermission{}
	var drop []int64
	for _, row := range existing {
		switch {
		case row.Effect == models.Deny:
		case slices.Contains(permissions, row.Permission):
			held[row.Permission] = append(held[row.Permission], row)
		default:
			drop = append(drop, row.ID)
		}
	}

	var create []models.RolePermission
	for _, permission := range permissions {
		rows := held[permission]
		preset, chosen := scopes[permission]
		if !chosen {
			if len(rows) == 0 {
				create = append(create, models.RolePermission{RoleID: roleID, Permission: permission})
			}
			continue
		}
		if len(rows) == 1 && access.PresetOf(conditionsOf(rows[0])) == preset {
			continue
		}
		for _, row := range rows {
			drop = append(drop, row.ID)
		}
		grant := models.RolePermission{RoleID: roleID, Permission: permission}
		if conditions, _ := access.PresetConditions(preset); len(conditions) > 0 {
			grant.Conditions = &db.JSON[[]models.Condition]{V: conditions}
		}
		create = append(create, grant)
	}

	if len(drop) > 0 {
		if _, err := model.Query[models.RolePermission]().WhereIn("id", drop).Delete(ctx); err != nil {
			return err
		}
	}
	for i := range create {
		if err := model.Create(ctx, &create[i]); err != nil {
			return err
		}
	}

	return nil
}

func conditionsOf(row models.RolePermission) []models.Condition {
	if row.Conditions == nil {
		return nil
	}

	return row.Conditions.V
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

// grantsOf maps each permission the role allows to its scope: all, assigned, or custom.
func grantsOf(ctx context.Context, roleID int64) (map[string]string, error) {
	rows, err := model.Query[models.RolePermission]().WhereEq("role_id", roleID).WhereNe("effect", models.Deny).Get(ctx)
	if err != nil {
		return nil, err
	}
	grants := map[string]string{}
	for _, row := range rows {
		if _, seen := grants[row.Permission]; seen {
			grants[row.Permission] = access.Custom
			continue
		}
		grants[row.Permission] = access.PresetOf(conditionsOf(row))
	}

	return grants, nil
}

// auditRoleChange records which permissions a save granted, took away, or narrowed, or nothing
// when it changed nothing.
func auditRoleChange(ctx context.Context, role models.Role, oldName string, before, after map[string]string) error {
	granted, removed, rescoped := []string{}, []string{}, []string{}
	for permission, scope := range after {
		was, held := before[permission]
		switch {
		case !held:
			granted = append(granted, permission)
		case was != scope:
			rescoped = append(rescoped, permission+": "+was+" to "+scope)
		}
	}
	for permission := range before {
		if _, held := after[permission]; !held {
			removed = append(removed, permission)
		}
	}
	slices.Sort(granted)
	slices.Sort(removed)
	slices.Sort(rescoped)

	parts := []string{}
	if oldName != role.Name {
		parts = append(parts, "renamed it from "+oldName)
	}
	if len(granted) > 0 {
		parts = append(parts, "granted "+strings.Join(granted, ", "))
	}
	if len(removed) > 0 {
		parts = append(parts, "took away "+strings.Join(removed, ", "))
	}
	if len(rescoped) > 0 {
		parts = append(parts, "changed the scope of "+strings.Join(rescoped, ", "))
	}
	if len(parts) == 0 {
		audit.Unchanged(ctx)
		return nil
	}

	return audit.Record(ctx, audit.Change{
		Action: "role.updated", Summary: "Changed the " + role.Name + " role: " + strings.Join(parts, "; "),
		Subject: "role", SubjectID: role.ID,
		Details: map[string]any{"granted": granted, "removed": removed, "rescoped": rescoped, "previous_name": oldName},
	})
}

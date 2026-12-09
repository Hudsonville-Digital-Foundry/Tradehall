package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/tests"
)

func conditions(list ...models.Condition) *db.JSON[[]models.Condition] {
	value := db.NewJSON(list)
	return &value
}

func TestExistingRolesKeepTheirPermissions(t *testing.T) {
	c := tests.New(t)
	tech := tests.StaffWith(c, "clients.view")
	owner := tests.Owner(c)

	for _, check := range []struct {
		user       *models.User
		permission string
		want       bool
	}{
		{tech, "clients.view", true},
		{tech, "clients.manage", false},
		{owner, "clients.manage", true},
	} {
		got, err := check.user.Can(c.Context(), check.permission)
		if err != nil || got != check.want {
			t.Errorf("Can(%s) = %v, %v; want %v", check.permission, got, err, check.want)
		}
	}
}

func TestAConditionNarrowsAGrantToSomeRecords(t *testing.T) {
	c := tests.New(t)
	tech := tests.StaffWith(c)
	mine := tests.Client(c)
	theirs := tests.Client(c)
	ctx := c.Context()
	err := model.Create(ctx, &models.RolePermission{
		RoleID: *tech.RoleID, Permission: "clients.view",
		Conditions: conditions(models.Condition{Attribute: "record.client_id", Op: access.In, Value: []any{mine.ID}}),
	})
	if err != nil {
		t.Fatal(err)
	}

	if can, _ := tech.Can(ctx, "clients.view"); !can {
		t.Error("a narrowed grant still counts as holding the permission")
	}
	if ok, _ := access.Allows(ctx, tech, "clients.view", access.Record{"client_id": mine.ID}); !ok {
		t.Error("the condition should let them see their client")
	}
	if ok, _ := access.Allows(ctx, tech, "clients.view", access.Record{"client_id": theirs.ID}); ok {
		t.Error("the condition should hide other clients")
	}

	scope, err := access.Scope[models.Client](ctx, tech, "clients.view", access.Clients)
	if err != nil {
		t.Fatal(err)
	}
	seen, err := model.Query[models.Client]().Scope(scope).Pluck[int64](ctx, "id")
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen[0] != mine.ID {
		t.Errorf("the scoped query found %v, want only %d", seen, mine.ID)
	}
}

func TestADenyGrantWinsOverAnAllow(t *testing.T) {
	c := tests.New(t)
	tech := tests.StaffWith(c, "clients.view")
	hidden := tests.Client(c)
	shown := tests.Client(c)
	ctx := c.Context()
	err := model.Create(ctx, &models.UserPermission{
		UserID: tech.ID, Permission: "clients.view", Effect: models.Deny,
		Conditions: conditions(models.Condition{Attribute: "record.client_id", Op: access.Eq, Value: hidden.ID}),
	})
	if err != nil {
		t.Fatal(err)
	}

	if ok, _ := access.Allows(ctx, tech, "clients.view", access.Record{"client_id": hidden.ID}); ok {
		t.Error("the deny grant should hide that client")
	}
	scope, err := access.Scope[models.Client](ctx, tech, "clients.view", access.Clients)
	if err != nil {
		t.Fatal(err)
	}
	seen, err := model.Query[models.Client]().Scope(scope).Pluck[int64](ctx, "id")
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen[0] != shown.ID {
		t.Errorf("the scoped query found %v, want only %d", seen, shown.ID)
	}

	if err := model.Create(ctx, &models.UserPermission{UserID: tech.ID, Permission: "clients.view", Effect: models.Deny}); err != nil {
		t.Fatal(err)
	}
	if can, _ := tech.Can(ctx, "clients.view"); can {
		t.Error("a deny grant without conditions takes the permission away")
	}
}

func TestAPersonCanHoldAGrantBeyondTheirRole(t *testing.T) {
	c := tests.New(t)
	tech := tests.StaffWith(c, "clients.view")
	if err := model.Create(c.Context(), &models.UserPermission{UserID: tech.ID, Permission: "clients.manage"}); err != nil {
		t.Fatal(err)
	}

	if can, _ := tech.Can(c.Context(), "clients.manage"); !can {
		t.Error("their own grant should count")
	}
	c.ActingAs(tech).Get("/clients/create").AssertOK()
}

func TestConditionsReadThePersonAndTheRequest(t *testing.T) {
	c := tests.New(t)
	tech := tests.StaffWith(c)
	ctx := c.Context()
	err := model.Create(ctx, &models.RolePermission{
		RoleID: *tech.RoleID, Permission: "support.tickets.view",
		Conditions: conditions(models.Condition{Attribute: "record.assignee_id", Op: access.Eq, Value: "$subject.id"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	err = model.Create(ctx, &models.RolePermission{
		RoleID: *tech.RoleID, Permission: "support.tickets.view", Effect: models.Deny,
		Conditions: conditions(models.Condition{Attribute: "env.impersonating", Op: access.Eq, Value: true}),
	})
	if err != nil {
		t.Fatal(err)
	}

	if ok, _ := access.Allows(ctx, tech, "support.tickets.view", access.Record{"assignee_id": tech.ID}); !ok {
		t.Error("their own ticket should be allowed")
	}
	if ok, _ := access.Allows(ctx, tech, "support.tickets.view", access.Record{"assignee_id": tech.ID + 1}); ok {
		t.Error("someone else's ticket shouldn't be")
	}
	assignee, nobody := tech.ID, (*int64)(nil)
	if ok, _ := access.Allows(ctx, tech, "support.tickets.view", access.Record{"assignee_id": &assignee}); !ok {
		t.Error("a nullable column read as a pointer should compare by its value")
	}
	if ok, _ := access.Allows(ctx, tech, "support.tickets.view", access.Record{"assignee_id": nobody}); ok {
		t.Error("an unassigned ticket isn't theirs")
	}
	if ok, _ := access.Allows(access.WithEnv(ctx, "impersonating", true), tech, "support.tickets.view", access.Record{"assignee_id": tech.ID}); ok {
		t.Error("the deny grant should apply while impersonating")
	}
}

func TestAConditionOnAnUnknownAttributeFailsClosed(t *testing.T) {
	c := tests.New(t)
	tech := tests.StaffWith(c)
	tests.Client(c)
	ctx := c.Context()
	err := model.Create(ctx, &models.RolePermission{
		RoleID: *tech.RoleID, Permission: "clients.view",
		Conditions: conditions(models.Condition{Attribute: "record.region", Op: access.Eq, Value: "west"}),
	})
	if err != nil {
		t.Fatal(err)
	}

	scope, err := access.Scope[models.Client](ctx, tech, "clients.view", access.Clients)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := model.Query[models.Client]().Scope(scope).Count(ctx); n != 0 {
		t.Errorf("a condition the resource can't map should match nothing, found %d", n)
	}
}

func TestSavingARoleKeepsItsConditions(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := tests.StaffWith(c, "clients.manage")
	ctx := c.Context()
	narrowed := conditions(models.Condition{Attribute: "record.client_id", Op: access.In, Value: []any{1}})
	if err := model.Create(ctx, &models.RolePermission{RoleID: *tech.RoleID, Permission: "clients.view", Conditions: narrowed}); err != nil {
		t.Fatal(err)
	}

	c.ActingAs(owner).Put("/settings/roles/"+itoa(*tech.RoleID), url.Values{
		"name": {"Tech"}, "permissions[]": {"clients.view", "support.tickets.view"},
	}).AssertRedirect("/settings/roles")

	rows, err := model.Query[models.RolePermission]().WhereEq("role_id", *tech.RoleID).OrderBy("permission").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Permission != "clients.view" || rows[0].Conditions == nil || rows[1].Permission != "support.tickets.view" {
		t.Errorf("the role holds %+v", rows)
	}
}

func TestOwnersCheckSomeonesAccessOverMCP(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := tests.StaffWith(c, "clients.view")
	client := tests.Client(c)
	registry := core.RegistryFrom(c.Context())
	call := func(user *models.User, input map[string]any) (access.Explanation, error) {
		encoded, _ := json.Marshal(input)
		result, err := registry.Call(c.Context(), user, "users_check_access", tools.Invocation{Arguments: jsontext.Value(encoded)})
		if err != nil {
			return access.Explanation{}, err
		}
		return result.(access.Explanation), nil
	}

	result, err := call(owner, map[string]any{"user_id": tech.ID, "permission": "clients.view", "record": map[string]any{"client_id": 3}})
	if err != nil || !result.Allowed {
		t.Errorf("users_check_access gave %v, %v", result, err)
	}
	result, err = call(owner, map[string]any{"user_id": tech.ID, "permission": "clients.view", "client_id": client.ID})
	if err != nil || !result.Allowed || len(result.Reasons) != 1 || result.Reasons[0].From != models.FromRole || !result.Reasons[0].Decides {
		t.Errorf("users_check_access gave %+v, %v", result, err)
	}
	result, err = call(owner, map[string]any{"user_id": tech.ID, "permission": "clients.manage"})
	if err != nil || result.Allowed || len(result.Reasons) != 0 {
		t.Errorf("users_check_access gave %+v, %v", result, err)
	}
	if _, err := call(tech, map[string]any{"user_id": owner.ID, "permission": "clients.view"}); err == nil {
		t.Error("only people who manage roles can check others' access")
	}
}

package models

import (
	"context"
	"sync"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// ClientPermissions lists the permissions that guard a client's records (those with a Resource).
// core sets it, since the modules declare them.
var ClientPermissions func(ctx context.Context) []string

type grantCacheKey struct{}

type grantCache struct {
	mu       sync.Mutex
	grants   map[int64][]Grant
	assigned map[int64][]int64
	contacts map[int64]ContactFlags
	family   map[int64][]int64
}

// CacheGrants keeps each person's grants for the rest of ctx, so a request checking many
// permissions reads them once.
func CacheGrants(ctx context.Context) context.Context {
	return context.WithValue(ctx, grantCacheKey{}, &grantCache{grants: map[int64][]Grant{}, assigned: map[int64][]int64{}, contacts: map[int64]ContactFlags{}, family: map[int64][]int64{}})
}

// GrantsOf returns everything the user's role and the user themselves are granted, and for a client
// contact the portal grants every contact holds. An inactive user holds nothing.
func GrantsOf(ctx context.Context, u *User) ([]Grant, error) {
	if !u.IsActive() {
		return nil, nil
	}
	cache, _ := ctx.Value(grantCacheKey{}).(*grantCache)
	if cache != nil {
		cache.mu.Lock()
		grants, ok := cache.grants[u.ID]
		cache.mu.Unlock()
		if ok {
			return grants, nil
		}
	}

	grants := []Grant{}
	if !u.IsStaff() {
		portal, err := portalGrants(ctx)
		if err != nil {
			return nil, err
		}
		grants = append(grants, portal...)
	}
	if u.RoleID != nil {
		rows, err := model.Query[RolePermission]().WhereEq("role_id", *u.RoleID).OrderBy("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			grant := grantFrom(row.Permission, row.Effect, row.Conditions)
			grant.From = FromRole
			grants = append(grants, grant)
		}
	}
	rows, err := model.Query[UserPermission]().WhereEq("user_id", u.ID).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		grant := grantFrom(row.Permission, row.Effect, row.Conditions)
		grant.From = FromPerson
		grants = append(grants, grant)
	}
	if u.IsStaff() && u.AssignedClientsOnly && ClientPermissions != nil {
		for _, permission := range ClientPermissions(ctx) {
			grants = append(grants, Grant{Permission: permission, Effect: Deny, From: FromClientLimit, Conditions: []Condition{
				{Attribute: "record.client_id", Op: "not_in", Value: "$subject.assigned_client_ids"},
			}})
		}
	}

	if cache != nil {
		cache.mu.Lock()
		cache.grants[u.ID] = grants
		cache.mu.Unlock()
	}

	return grants, nil
}

func grantFrom(permission, effect string, conditions *db.JSON[[]Condition]) Grant {
	grant := Grant{Permission: permission, Effect: effect}
	if grant.Effect == "" {
		grant.Effect = Allow
	}
	if conditions != nil {
		grant.Conditions = conditions.V
	}

	return grant
}

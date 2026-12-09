package models

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// PortalPermission is a grant every client contact holds, chosen under Settings > Portal access. A
// portal permission with no row holds for every contact of the record's own client, which is how
// the portal worked before it could be narrowed.
type PortalPermission struct {
	ID         int64                 `json:"id"`
	Permission string                `json:"permission"`
	Effect     string                `json:"effect" db:",default"`
	Conditions *db.JSON[[]Condition] `json:"conditions"`
	CreatedAt  time.Time             `json:"created_at"`
	UpdatedAt  time.Time             `json:"updated_at"`
}

// PortalKeys lists the portal permissions the installed modules declare. core sets it, since
// models can't see the modules.
var PortalKeys func(ctx context.Context) []string

// OwnClient is the condition of a portal grant nobody has narrowed: the record is for the contact's
// own client.
func OwnClient() []Condition {
	return []Condition{{Attribute: "record.client_id", Op: "eq", Value: "$subject.client_id"}}
}

// portalGrants are the grants every contact holds: the saved ones, and OwnClient for each portal
// permission nobody has saved.
func portalGrants(ctx context.Context) ([]Grant, error) {
	rows, err := model.Query[PortalPermission]().OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	grants := []Grant{}
	saved := []string{}
	for _, row := range rows {
		grant := grantFrom(row.Permission, row.Effect, row.Conditions)
		grant.From = FromPortal
		grants = append(grants, grant)
		saved = append(saved, row.Permission)
	}
	if PortalKeys != nil {
		for _, key := range PortalKeys(ctx) {
			if !slices.Contains(saved, key) {
				grants = append(grants, Grant{Permission: key, Effect: Allow, Conditions: OwnClient(), From: FromPortal})
			}
		}
	}

	return grants, nil
}

// ContactFlags say whether the user is a billing contact and the primary contact of their client.
// Staff are neither.
type ContactFlags struct {
	Billing bool
	Primary bool
}

// ContactFlagsOf reads the contact behind a portal login.
func ContactFlagsOf(ctx context.Context, u *User) (ContactFlags, error) {
	if u.IsStaff() {
		return ContactFlags{}, nil
	}
	cache, _ := ctx.Value(grantCacheKey{}).(*grantCache)
	if cache != nil {
		cache.mu.Lock()
		flags, ok := cache.contacts[u.ID]
		cache.mu.Unlock()
		if ok {
			return flags, nil
		}
	}

	contact, err := model.Query[ClientContact]().WhereEq("user_id", u.ID).OrderBy("id").First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return ContactFlags{}, err
	}
	flags := ContactFlags{Billing: contact.IsBilling, Primary: contact.IsPrimary}

	if cache != nil {
		cache.mu.Lock()
		cache.contacts[u.ID] = flags
		cache.mu.Unlock()
	}

	return flags, nil
}

// ClientFamilyIDs are a contact's client and its sub-brands, which a portal grant set to reach
// sub-brands covers. Staff have none.
func ClientFamilyIDs(ctx context.Context, u *User) ([]int64, error) {
	if u.ClientID == nil {
		return []int64{}, nil
	}
	cache, _ := ctx.Value(grantCacheKey{}).(*grantCache)
	if cache != nil {
		cache.mu.Lock()
		ids, ok := cache.family[u.ID]
		cache.mu.Unlock()
		if ok {
			return ids, nil
		}
	}

	subBrands, err := model.Query[Client]().WhereEq("parent_id", *u.ClientID).Pluck[int64](ctx, "id")
	if err != nil {
		return nil, err
	}
	ids := append([]int64{*u.ClientID}, subBrands...)

	if cache != nil {
		cache.mu.Lock()
		cache.family[u.ID] = ids
		cache.mu.Unlock()
	}

	return ids, nil
}

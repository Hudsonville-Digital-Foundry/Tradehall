package access

import (
	"context"
	"slices"

	"tradehall/core/models"
)

// Portal presets, who among a client's contacts a portal permission reaches. Settings > Portal
// access offers them for each portal permission. A saved grant that matches none is Custom.
const (
	PortalContacts = "contacts"
	PortalBilling  = "billing"
	PortalPrimary  = "primary"
	PortalNobody   = "nobody"
)

// PortalPresets are the presets in the order Settings > Portal access lists them.
var PortalPresets = []string{PortalContacts, PortalBilling, PortalPrimary, PortalNobody}

// PortalGrant is the effect and conditions a portal preset stands for, and false for one that
// isn't offered. With subBrands, a parent client's contacts reach its sub-brands' records too.
func PortalGrant(preset string, subBrands bool) (string, []models.Condition, bool) {
	own := models.OwnClient()
	if subBrands {
		own = []models.Condition{{Attribute: "record.client_id", Op: In, Value: "$subject.client_ids"}}
	}
	switch preset {
	case PortalContacts:
		return models.Allow, own, true
	case PortalBilling:
		return models.Allow, append(own, models.Condition{Attribute: "subject.is_billing", Op: Eq, Value: true}), true
	case PortalPrimary:
		return models.Allow, append(own, models.Condition{Attribute: "subject.is_primary", Op: Eq, Value: true}), true
	case PortalNobody:
		return models.Deny, nil, true
	}

	return "", nil, false
}

// PortalPresetOf names the preset a saved portal grant matches, and whether it reaches sub-brands,
// or Custom.
func PortalPresetOf(effect string, conditions []models.Condition) (string, bool) {
	for _, subBrands := range []bool{false, true} {
		for _, preset := range PortalPresets {
			want, wanted, _ := PortalGrant(preset, subBrands)
			if want == effect && slices.EqualFunc(conditions, wanted, func(a, b models.Condition) bool {
				return a.Attribute == b.Attribute && a.Op == b.Op && same(a.Value, b.Value)
			}) {
				return preset, subBrands && preset != PortalNobody
			}
		}
	}

	return Custom, false
}

// Permits says whether the user holds the permission for at least some records, given who they
// are: an allow grant whose conditions on the person and the request hold, and no deny grant that
// holds for every record. Use it to show or hide a page or menu entry, then check each record.
func Permits(ctx context.Context, user *models.User, permission string) (bool, error) {
	grants, err := models.GrantsOf(ctx, user)
	if err != nil {
		return false, err
	}
	subject, err := subjectOf(ctx, user)
	if err != nil {
		return false, err
	}

	allowed := false
	for _, grant := range grants {
		if !grant.Covers(permission) {
			continue
		}
		recordConditions, rest := splitConditions(grant.Conditions)
		if !allHold(ctx, rest, subject, nil) {
			continue
		}
		if grant.Effect == models.Deny {
			if len(recordConditions) == 0 {
				return false, nil
			}
			continue
		}
		allowed = true
	}

	return allowed, nil
}

// PortalClient is the client a contact uses the portal for, and false when the user isn't a contact
// or the portal permission doesn't reach them at all, which a portal page shows as not found.
func PortalClient(ctx context.Context, user *models.User, permission string) (int64, bool, error) {
	if user.ClientID == nil {
		return 0, false, nil
	}
	allowed, err := Permits(ctx, user, permission)

	return *user.ClientID, allowed, err
}

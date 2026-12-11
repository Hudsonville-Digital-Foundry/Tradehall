package domains

import (
	"context"
	"tradehall/core"
	"tradehall/core/models"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

func domainSummary(ctx context.Context, user *models.User, clientID int64) (core.TabSummary, error) {
	visible, err := visibleDomains(ctx, user, ViewPermission)
	if err != nil {
		return core.TabSummary{}, err
	}
	found, err := model.Query[Domain]().Scope(managed).Scope(visible).WhereEq("client_id", clientID).Get(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	today := date.Today(ctx)
	var next *date.Date
	soon := 0
	for _, domain := range found {
		if domain.ExpiresOn == nil {
			continue
		}
		if next == nil || domain.ExpiresOn.Before(*next) {
			next = domain.ExpiresOn
		}
		if days := today.DaysUntil(*domain.ExpiresOn); days >= 0 && days <= 30 {
			soon++
		}
	}
	detail := core.Quantity(len(found), "domain", "domains")
	if next != nil {
		detail += ", next renews " + next.Format("Jan 2, 2006")
	}
	return core.TabSummary{Count: len(found), Badge: soon, Detail: detail}, nil
}

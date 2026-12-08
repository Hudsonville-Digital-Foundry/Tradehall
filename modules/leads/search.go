package leads

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*Leads) Search() []search.Source {
	return []search.Source{
		{Permission: viewLeads, Find: findLeads},
		{Permission: viewLeads, Find: findPartners},
	}
}

// findLeads matches a lead's business, contact, or email.
func findLeads(ctx context.Context, _ *models.User, query string) ([]search.Result, error) {
	pattern := search.Pattern(query)
	found, err := model.Query[Lead]().
		WhereGroup(func(q *model.Builder[Lead]) *model.Builder[Lead] {
			return q.WhereLike("company", pattern, false).OrWhereLike("contact_name", pattern, false).OrWhereLike("email", pattern, false)
		}).
		OrderByDesc("id").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, lead := range found {
		results = append(results, search.Result{Kind: "Lead", Title: lead.Company, Detail: lead.Stage.Label(), Href: leadPath(lead)})
	}

	return results, nil
}

func findPartners(ctx context.Context, _ *models.User, query string) ([]search.Result, error) {
	pattern := search.Pattern(query)
	found, err := model.Query[Partner]().
		WhereGroup(func(q *model.Builder[Partner]) *model.Builder[Partner] {
			return q.WhereLike("name", pattern, false).OrWhereLike("company", pattern, false)
		}).
		OrderBy("name").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, partner := range found {
		detail := "Referral partner"
		if partner.Company != nil {
			detail = *partner.Company
		}
		results = append(results, search.Result{Kind: "Referral partner", Title: partner.Name, Detail: detail, Href: fmt.Sprintf("/referral-partners/%d", partner.ID)})
	}

	return results, nil
}

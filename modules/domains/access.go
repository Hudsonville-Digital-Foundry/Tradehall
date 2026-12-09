package domains

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// domainResource is what grant conditions on domain permissions can test. A domain no client has
// yet has no client_id, so a grant limited to assigned clients doesn't reach it.
var domainResource = access.Resource{Type: "domain", Columns: map[string]string{"client_id": "client_id"}}

func (*Domains) Resources() []access.Resource {
	return []access.Resource{domainResource}
}

func domainRecord(domain Domain) access.Record {
	if domain.ClientID == nil {
		return access.Record{"client_id": nil}
	}

	return access.Record{"client_id": *domain.ClientID}
}

func visibleDomains(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Domain]) *model.Builder[Domain], error) {
	return access.Scope[Domain](ctx, user, permission, domainResource)
}

// staffDomain loads the route's domain for staff whose grants for the permission reach it.
func staffDomain(r *web.Request, permission string) (Domain, error) {
	domain, err := model.FromRoute[Domain](r, "domain")
	if err != nil {
		return domain, err
	}

	return domain, access.AuthorizeRecord(r, models.CurrentUser(r), permission, domainRecord(domain))
}

// reachable says whether a tool's caller may use the permission on the domain.
func reachable(ctx context.Context, user *models.User, permission string, domain Domain) error {
	if user == nil {
		return nil
	}
	if allowed, err := access.Allows(ctx, user, permission, domainRecord(domain)); err != nil {
		return err
	} else if !allowed {
		return tools.NotFound("domain")
	}

	return nil
}

// mayAssignTo says whether the user may give a domain to the client.
func mayAssignTo(ctx context.Context, user *models.User, clientID *int64) (bool, error) {
	if clientID == nil || user == nil {
		return true, nil
	}

	return access.MayUseForClient(ctx, user, ManagePermission, *clientID)
}

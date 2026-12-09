package agreements

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// agreementResource is what grant conditions on agreement permissions can test.
var agreementResource = access.Resource{Type: "agreement", Columns: map[string]string{"client_id": "client_id"}}

func (*Agreements) Resources() []access.Resource {
	return []access.Resource{agreementResource}
}

func agreementRecord(agreement Agreement) access.Record {
	return access.Record{"client_id": agreement.ClientID}
}

func visibleAgreements(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Agreement]) *model.Builder[Agreement], error) {
	return access.Scope[Agreement](ctx, user, permission, agreementResource)
}

// staffAgreement loads the route's agreement for staff whose grants for the permission reach it.
func staffAgreement(r *web.Request, permission string) (Agreement, error) {
	agreement, err := model.Query[Agreement]().With("client").With("lines").Find(r, r.PathValue("agreement"))
	if err != nil {
		return agreement, err
	}

	return agreement, access.AuthorizeRecord(r, models.CurrentUser(r), permission, agreementRecord(agreement))
}

// toolAgreement loads an agreement for a tool, as not found when the caller's grants don't reach it.
func toolAgreement(ctx context.Context, user *models.User, id int64, permission string) (Agreement, error) {
	agreement, err := model.Query[Agreement]().With("client").With("lines").Find(ctx, id)
	if db.IsNotFound(err) {
		return agreement, tools.NotFound("agreement")
	}
	if err != nil || user == nil {
		return agreement, err
	}
	if allowed, err := access.Allows(ctx, user, permission, agreementRecord(agreement)); err != nil {
		return agreement, err
	} else if !allowed {
		return agreement, tools.NotFound("agreement")
	}

	return agreement, nil
}

// clientChoices narrows a client query to those the user may start an agreement for.
func clientChoices(ctx context.Context, user *models.User) (func(*model.Builder[models.Client]) *model.Builder[models.Client], error) {
	return access.ScopeClients(ctx, user, manageAgreements)
}

// mayWriteFor says whether the user may start or change an agreement for the client.
func mayWriteFor(ctx context.Context, user *models.User, clientID int64) (bool, error) {
	return access.MayUseForClient(ctx, user, manageAgreements, clientID)
}

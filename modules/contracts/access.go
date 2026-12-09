package contracts

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// contractResource is what grant conditions on contract permissions can test.
var contractResource = access.Resource{Type: "contract", Columns: map[string]string{"client_id": "client_id", "status": "status"}}

func (*Contracts) Resources() []access.Resource {
	return []access.Resource{contractResource}
}

func contractRecord(contract Contract) access.Record {
	return access.Record{"client_id": contract.ClientID, "status": string(contract.Status)}
}

func visibleContracts(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Contract]) *model.Builder[Contract], error) {
	return access.Scope[Contract](ctx, user, permission, contractResource)
}

// staffContract loads the route's contract for staff whose grants for the permission reach it.
func staffContract(r *web.Request, permission string) (Contract, error) {
	contract, err := model.Query[Contract]().With("client").Find(r, r.PathValue("contract"))
	if err != nil {
		return contract, err
	}

	return contract, access.AuthorizeRecord(r, models.CurrentUser(r), permission, contractRecord(contract))
}

// toolContract loads a contract for a tool, as not found when the caller's grants don't reach it.
func toolContract(ctx context.Context, user *models.User, id int64, permission string) (Contract, error) {
	contract, err := model.Query[Contract]().With("client").Find(ctx, id)
	if db.IsNotFound(err) {
		return contract, tools.NotFound("contract")
	}
	if err != nil || user == nil {
		return contract, err
	}
	if allowed, err := access.Allows(ctx, user, permission, contractRecord(contract)); err != nil {
		return contract, err
	} else if !allowed {
		return contract, tools.NotFound("contract")
	}

	return contract, nil
}

// clientChoices narrows a client query to those the user may start a contract for.
func clientChoices(ctx context.Context, user *models.User) (func(*model.Builder[models.Client]) *model.Builder[models.Client], error) {
	return access.ScopeClients(ctx, user, manageContracts)
}

// mayWriteFor says whether the user may write a contract for the client.
func mayWriteFor(ctx context.Context, user *models.User, clientID int64) (bool, error) {
	return access.MayUseForClient(ctx, user, manageContracts, clientID)
}

package workspace

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// customerResource is what grant conditions on Google Workspace permissions can test.
var customerResource = access.Resource{Type: "workspace_customer", Columns: map[string]string{"client_id": "client_id"}}

func (*Workspace) Resources() []access.Resource {
	return []access.Resource{customerResource}
}

func customerRecord(customer Customer) access.Record {
	return access.Record{"client_id": customer.ClientID}
}

func visibleCustomers(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Customer]) *model.Builder[Customer], error) {
	return access.Scope[Customer](ctx, user, permission, customerResource)
}

func findCustomer(ctx context.Context, id any) (Customer, error) {
	return model.Query[Customer]().With("client").With("subscriptions").Find(ctx, id)
}

// staffCustomer loads the route's account for staff whose grants for the permission reach it.
func staffCustomer(r *web.Request, permission string) (Customer, error) {
	customer, err := findCustomer(r, r.PathValue("customer"))
	if err != nil {
		return customer, err
	}

	return customer, access.AuthorizeRecord(r, models.CurrentUser(r), permission, customerRecord(customer))
}

// toolCustomer loads an account for a tool, as not found when the caller's grants don't reach it.
func toolCustomer(ctx context.Context, user *models.User, id int64, permission string) (Customer, error) {
	customer, err := findCustomer(ctx, id)
	if db.IsNotFound(err) {
		return customer, tools.NotFound("account")
	}
	if err != nil || user == nil {
		return customer, err
	}
	if allowed, err := access.Allows(ctx, user, permission, customerRecord(customer)); err != nil {
		return customer, err
	} else if !allowed {
		return customer, tools.NotFound("account")
	}

	return customer, nil
}

// mayWriteFor says whether the user may add or change an account for the client.
func mayWriteFor(ctx context.Context, user *models.User, clientID int64) (bool, error) {
	return access.MayUseForClient(ctx, user, ManagePermission, clientID)
}

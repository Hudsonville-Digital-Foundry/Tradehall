package m365

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// tenantResource is what grant conditions on Microsoft 365 permissions can test.
var tenantResource = access.Resource{Type: "m365_tenant", Columns: map[string]string{"client_id": "client_id"}}

func (*M365) Resources() []access.Resource {
	return []access.Resource{tenantResource}
}

func tenantRecord(tenant Tenant) access.Record {
	return access.Record{"client_id": tenant.ClientID}
}

func visibleTenants(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Tenant]) *model.Builder[Tenant], error) {
	return access.Scope[Tenant](ctx, user, permission, tenantResource)
}

func findTenant(ctx context.Context, id any) (Tenant, error) {
	return model.Query[Tenant]().With("client").With("subscriptions").Find(ctx, id)
}

// staffTenant loads the route's tenant for staff whose grants for the permission reach it.
func staffTenant(r *web.Request, permission string) (Tenant, error) {
	tenant, err := findTenant(r, r.PathValue("tenant"))
	if err != nil {
		return tenant, err
	}

	return tenant, access.AuthorizeRecord(r, models.CurrentUser(r), permission, tenantRecord(tenant))
}

// toolTenant loads a tenant for a tool, as not found when the caller's grants don't reach it.
func toolTenant(ctx context.Context, user *models.User, id int64, permission string) (Tenant, error) {
	tenant, err := findTenant(ctx, id)
	if db.IsNotFound(err) {
		return tenant, tools.NotFound("tenant")
	}
	if err != nil || user == nil {
		return tenant, err
	}
	if allowed, err := access.Allows(ctx, user, permission, tenantRecord(tenant)); err != nil {
		return tenant, err
	} else if !allowed {
		return tenant, tools.NotFound("tenant")
	}

	return tenant, nil
}

// mayWriteFor says whether the user may add or change a tenant for the client.
func mayWriteFor(ctx context.Context, user *models.User, clientID int64) (bool, error) {
	return access.MayUseForClient(ctx, user, ManagePermission, clientID)
}

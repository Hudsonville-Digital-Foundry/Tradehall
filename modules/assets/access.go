package assets

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// assetResource is what grant conditions on asset permissions can test. Sites follow the same
// grants, since both belong to a client.
var assetResource = access.Resource{Type: "asset", Columns: map[string]string{"client_id": "client_id"}}

func (*Assets) Resources() []access.Resource {
	return []access.Resource{assetResource}
}

func clientRecord(clientID int64) access.Record {
	return access.Record{"client_id": clientID}
}

func visibleAssets(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Asset]) *model.Builder[Asset], error) {
	return access.Scope[Asset](ctx, user, permission, assetResource)
}

func visibleSites(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Site]) *model.Builder[Site], error) {
	return access.Scope[Site](ctx, user, permission, assetResource)
}

func findAsset(ctx context.Context, id any) (Asset, error) {
	return model.Query[Asset]().With("client").With("site").Find(ctx, id)
}

func findSite(ctx context.Context, id any) (Site, error) {
	return model.Query[Site]().With("client").Find(ctx, id)
}

// staffAsset loads the route's asset for staff whose grants for the permission reach it.
func staffAsset(r *web.Request, permission string) (Asset, error) {
	asset, err := findAsset(r, r.PathValue("asset"))
	if err != nil {
		return asset, err
	}

	return asset, access.AuthorizeRecord(r, models.CurrentUser(r), permission, clientRecord(asset.ClientID))
}

func staffSite(r *web.Request, permission string) (Site, error) {
	site, err := findSite(r, r.PathValue("site"))
	if err != nil {
		return site, err
	}

	return site, access.AuthorizeRecord(r, models.CurrentUser(r), permission, clientRecord(site.ClientID))
}

// toolAsset loads an asset for a tool, as not found when the caller's grants don't reach it.
func toolAsset(ctx context.Context, user *models.User, id int64, permission string) (Asset, error) {
	asset, err := findAsset(ctx, id)
	if db.IsNotFound(err) {
		return asset, tools.NotFound("asset")
	}
	if err != nil {
		return asset, err
	}

	return asset, reaches(ctx, user, permission, asset.ClientID, "asset")
}

func toolSite(ctx context.Context, user *models.User, id int64, permission string) (Site, error) {
	site, err := findSite(ctx, id)
	if db.IsNotFound(err) {
		return site, tools.NotFound("site")
	}
	if err != nil {
		return site, err
	}

	return site, reaches(ctx, user, permission, site.ClientID, "site")
}

func reaches(ctx context.Context, user *models.User, permission string, clientID int64, what string) error {
	if user == nil {
		return nil
	}
	allowed, err := access.Allows(ctx, user, permission, clientRecord(clientID))
	if err != nil {
		return err
	}
	if !allowed {
		return tools.NotFound(what)
	}

	return nil
}

// mayWriteFor says whether the user may add or change assets and sites for the client.
func mayWriteFor(ctx context.Context, user *models.User, clientID int64) (bool, error) {
	return access.MayUseForClient(ctx, user, ManagePermission, clientID)
}

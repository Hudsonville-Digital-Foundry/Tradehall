package websites

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// websiteResource is what grant conditions on website permissions can test.
var websiteResource = access.Resource{Type: "website", Columns: map[string]string{"client_id": "client_id"}}

func (*Websites) Resources() []access.Resource {
	return []access.Resource{websiteResource}
}

func websiteRecord(website Website) access.Record {
	return access.Record{"client_id": website.ClientID}
}

func visibleWebsites(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Website]) *model.Builder[Website], error) {
	return access.Scope[Website](ctx, user, permission, websiteResource)
}

// staffWebsite loads the route's website for staff whose grants for the permission reach it.
func staffWebsite(r *web.Request, permission string) (Website, error) {
	website, err := model.Query[Website]().With("client").Find(r, r.PathValue("website"))
	if err != nil {
		return website, err
	}

	return website, access.AuthorizeRecord(r, models.CurrentUser(r), permission, websiteRecord(website))
}

// toolWebsite loads a website for a tool, as not found when the caller's grants don't reach it.
func toolWebsite(ctx context.Context, user *models.User, id int64, permission string) (Website, error) {
	website, err := model.Query[Website]().With("client").Find(ctx, id)
	if db.IsNotFound(err) {
		return website, tools.NotFound("website")
	}
	if err != nil || user == nil {
		return website, err
	}
	if allowed, err := access.Allows(ctx, user, permission, websiteRecord(website)); err != nil {
		return website, err
	} else if !allowed {
		return website, tools.NotFound("website")
	}

	return website, nil
}

// mayWriteFor says whether the user may add or change a website for the client.
func mayWriteFor(ctx context.Context, user *models.User, clientID int64) (bool, error) {
	return access.MayUseForClient(ctx, user, ManagePermission, clientID)
}

// ForTool loads a website for another module's tool, as not found when the caller's grants for the
// permission don't reach it.
func ForTool(ctx context.Context, user *models.User, id int64, permission string) (Website, error) {
	return toolWebsite(ctx, user, id, permission)
}

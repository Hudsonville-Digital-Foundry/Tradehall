package websites

import (
	"context"
	"net/http"
	"strconv"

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
	return []access.Resource{websiteResource, changeResource}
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

// changeResource is what grant conditions on change request permissions can test.
var changeResource = access.Resource{Type: "website_change", Columns: map[string]string{"client_id": "client_id"}}

func changeRecord(change ChangeRequest) access.Record {
	return access.Record{"client_id": change.ClientID}
}

func visibleChanges(ctx context.Context, user *models.User, permission string) (func(*model.Builder[ChangeRequest]) *model.Builder[ChangeRequest], error) {
	return access.Scope[ChangeRequest](ctx, user, permission, changeResource)
}

// staffChange loads the route's change request for staff whose grants for the permission reach it.
func staffChange(r *web.Request, permission string) (ChangeRequest, error) {
	change, err := loadChange(r, routeID(r.PathValue("change")))
	if err != nil {
		return change, err
	}

	return change, access.AuthorizeRecord(r, models.CurrentUser(r), permission, changeRecord(change))
}

// portalChange loads the route's change request for a contact whose portal grants reach it, as
// not found otherwise.
func portalChange(r *web.Request) (ChangeRequest, error) {
	change, err := loadChange(r, routeID(r.PathValue("change")))
	if db.IsNotFound(err) {
		return change, &web.Error{Status: http.StatusNotFound}
	}
	if err != nil {
		return change, err
	}
	allowed, err := access.Allows(r, models.CurrentUser(r), portalChanges, changeRecord(change))
	if err != nil {
		return change, err
	}
	if !allowed {
		return change, &web.Error{Status: http.StatusNotFound}
	}

	return change, nil
}

// toolChange loads a change request for a tool, as not found when the caller's grants don't reach it.
func toolChange(ctx context.Context, user *models.User, id int64, permission string) (ChangeRequest, error) {
	change, err := loadChange(ctx, id)
	if db.IsNotFound(err) {
		return change, tools.NotFound("change request")
	}
	if err != nil || user == nil {
		return change, err
	}
	if allowed, err := access.Allows(ctx, user, permission, changeRecord(change)); err != nil {
		return change, err
	} else if !allowed {
		return change, tools.NotFound("change request")
	}

	return change, nil
}

func routeID(raw string) int64 {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0
	}

	return id
}

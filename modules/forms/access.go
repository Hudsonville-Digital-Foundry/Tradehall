package forms

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// requestResource is what grant conditions on form request permissions can test. Forms
// themselves belong to no client, so building them stays a plain permission.
var requestResource = access.Resource{Type: "form_request", Columns: map[string]string{"client_id": "client_id", "status": "status"}}

func (*Forms) Resources() []access.Resource {
	return []access.Resource{requestResource}
}

func requestRecord(request Request) access.Record {
	return access.Record{"client_id": request.ClientID, "status": string(request.Status)}
}

func visibleRequests(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Request]) *model.Builder[Request], error) {
	return access.Scope[Request](ctx, user, permission, requestResource)
}

// staffRequest loads the route's request for staff whose grants for the permission reach it.
func staffRequest(r *web.Request, permission string) (Request, error) {
	request, err := model.Find[Request](r, r.PathValue("request"))
	if err != nil {
		return request, err
	}

	return request, access.AuthorizeRecord(r, models.CurrentUser(r), permission, requestRecord(request))
}

// toolRequest loads a request for a tool, as not found when the caller's grants don't reach it.
func toolRequest(ctx context.Context, user *models.User, id int64, permission string) (Request, error) {
	request, err := model.Find[Request](ctx, id)
	if db.IsNotFound(err) {
		return request, tools.NotFound("form request")
	}
	if err != nil || user == nil {
		return request, err
	}
	if allowed, err := access.Allows(ctx, user, permission, requestRecord(request)); err != nil {
		return request, err
	} else if !allowed {
		return request, tools.NotFound("form request")
	}

	return request, nil
}

// maySendTo says whether the user may send the client a form.
func maySendTo(ctx context.Context, user *models.User, clientID int64) (bool, error) {
	return access.MayUseForClient(ctx, user, sendRequests, clientID)
}

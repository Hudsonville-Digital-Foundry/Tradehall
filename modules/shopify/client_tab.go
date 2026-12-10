package shopify

import (
	"context"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"
)

// clientTab handles GET /clients/{client}/shopify: the client's stores and their revenue shares.
func clientTab(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := access.MayUseForClient(r, user, ViewPermission, client.ID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := visibleStores(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Store]().Scope(visible).WhereEq("client_id", client.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := summaries(r, found)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.MayUseForClient(r, user, ManagePermission, client.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Shopify/ClientTab", inertia.Props{"client": client, "stores": rows, "can_manage": canManage})
}

func storeSummary(ctx context.Context, user *models.User, clientID int64) (core.TabSummary, error) {
	visible, err := visibleStores(ctx, user, ViewPermission)
	if err != nil {
		return core.TabSummary{}, err
	}
	total, err := model.Query[Store]().Scope(visible).WhereEq("client_id", clientID).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}

	return core.TabSummary{Count: total, Detail: core.Quantity(total, "store", "stores")}, nil
}

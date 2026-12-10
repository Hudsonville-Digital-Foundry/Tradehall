package shopify

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// storeResource and shareResource are what grant conditions on Shopify permissions can test.
var (
	storeResource = access.Resource{Type: "shopify_store", Columns: map[string]string{"client_id": "client_id"}}
	shareResource = access.Resource{Type: "shopify_share", Columns: map[string]string{"client_id": "client_id"}}
)

func (*Shopify) Resources() []access.Resource {
	return []access.Resource{storeResource, shareResource}
}

func clientRecord(clientID int64) access.Record {
	return access.Record{"client_id": clientID}
}

func storePath(store Store) string {
	return fmt.Sprintf("/shopify/%d", store.ID)
}

func visibleStores(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Store]) *model.Builder[Store], error) {
	return access.Scope[Store](ctx, user, permission, storeResource)
}

func visibleShares(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Share]) *model.Builder[Share], error) {
	return access.Scope[Share](ctx, user, permission, shareResource)
}

func findStore(ctx context.Context, id any) (Store, error) {
	return model.Query[Store]().With("client").Find(ctx, id)
}

// staffStore loads the route's store for staff whose grants for the permission reach it.
func staffStore(r *web.Request, permission string) (Store, error) {
	store, err := findStore(r, r.PathValue("store"))
	if err != nil {
		return store, err
	}

	return store, access.AuthorizeRecord(r, models.CurrentUser(r), permission, clientRecord(store.ClientID))
}

// staffShare loads the route's share for staff who may approve it.
func staffShare(r *web.Request) (Share, error) {
	share, err := model.Query[Share]().With("store").Find(r, r.PathValue("share"))
	if err != nil {
		return share, err
	}

	return share, access.AuthorizeRecord(r, models.CurrentUser(r), ApprovePermission, clientRecord(share.ClientID))
}

// toolStore loads a store for a tool, as not found when the caller's grants don't reach it.
func toolStore(ctx context.Context, user *models.User, id int64, permission string) (Store, error) {
	store, err := findStore(ctx, id)
	if db.IsNotFound(err) {
		return store, tools.NotFound("store")
	}
	if err != nil {
		return store, err
	}

	return store, reaches(ctx, user, permission, store.ClientID, "store")
}

func toolShare(ctx context.Context, user *models.User, id int64, permission string) (Share, error) {
	share, err := model.Query[Share]().With("store").Find(ctx, id)
	if db.IsNotFound(err) {
		return share, tools.NotFound("share")
	}
	if err != nil {
		return share, err
	}

	return share, reaches(ctx, user, permission, share.ClientID, "share")
}

func reaches(ctx context.Context, user *models.User, permission string, clientID int64, noun string) error {
	if user == nil {
		return nil
	}
	allowed, err := access.Allows(ctx, user, permission, clientRecord(clientID))
	if err != nil {
		return err
	}
	if !allowed {
		return tools.NotFound(noun)
	}

	return nil
}

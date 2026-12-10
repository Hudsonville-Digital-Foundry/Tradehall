package onepassword

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// accountResource is what grant conditions on 1Password permissions can test.
var accountResource = access.Resource{Type: "onepassword_account", Columns: map[string]string{"client_id": "client_id"}}

func (*OnePassword) Resources() []access.Resource {
	return []access.Resource{accountResource}
}

func accountRecord(account Account) access.Record {
	return access.Record{"client_id": account.ClientID}
}

func visibleAccounts(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Account]) *model.Builder[Account], error) {
	return access.Scope[Account](ctx, user, permission, accountResource)
}

func findAccount(ctx context.Context, id any) (Account, error) {
	return model.Query[Account]().With("client").Find(ctx, id)
}

// staffAccount loads the route's account for staff whose grants for the permission reach it.
func staffAccount(r *web.Request, permission string) (Account, error) {
	account, err := findAccount(r, r.PathValue("account"))
	if err != nil {
		return account, err
	}

	return account, access.AuthorizeRecord(r, models.CurrentUser(r), permission, accountRecord(account))
}

// toolAccount loads an account for a tool, as not found when the caller's grants don't reach it.
func toolAccount(ctx context.Context, user *models.User, id int64, permission string) (Account, error) {
	account, err := findAccount(ctx, id)
	if db.IsNotFound(err) {
		return account, tools.NotFound("account")
	}
	if err != nil || user == nil {
		return account, err
	}
	if allowed, err := access.Allows(ctx, user, permission, accountRecord(account)); err != nil {
		return account, err
	} else if !allowed {
		return account, tools.NotFound("account")
	}

	return account, nil
}

// mayWriteFor says whether the user may add or change an account for the client.
func mayWriteFor(ctx context.Context, user *models.User, clientID int64) (bool, error) {
	return access.MayUseForClient(ctx, user, ManagePermission, clientID)
}

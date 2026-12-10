package shopify

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

// Details are what staff set on a store. An empty AppSecret keeps the saved one.
type Details struct {
	ClientID      int64
	WebsiteID     *int64
	Name          string
	Shop          string
	AppClientID   string
	AppSecret     string
	SharePercent  *numeric.Decimal
	ShareStartsOn *date.Date
	ExcludePOS    bool
	ContractID    *int64
}

// Invalid is a detail that can't be saved, named by its field.
type Invalid struct {
	Field   string
	Message string
}

func (e *Invalid) Error() string {
	return e.Message
}

func check(ctx context.Context, details *Details, storeID int64) error {
	details.Name = strings.TrimSpace(details.Name)
	details.AppClientID = strings.TrimSpace(details.AppClientID)
	shop := NormalizeShop(details.Shop)
	switch {
	case details.Name == "" || len(details.Name) > 255:
		return &Invalid{"name", "Give the store a name, 255 characters at most."}
	case shop == "":
		return &Invalid{"shop", "Enter the store's myshopify.com domain, such as tcb.myshopify.com."}
	case details.AppClientID == "" || len(details.AppClientID) > 255:
		return &Invalid{"app_client_id", "Paste the app's client ID from the Dev Dashboard."}
	case storeID == 0 && strings.TrimSpace(details.AppSecret) == "":
		return &Invalid{"app_secret", "Paste the app's client secret from the Dev Dashboard."}
	case details.SharePercent != nil && (details.SharePercent.Sign() < 0 || details.SharePercent.Cmp(numeric.FromInt(100)) > 0):
		return &Invalid{"share_percent", "The share is a percent from 0 to 100."}
	case details.SharePercent != nil && details.SharePercent.Sign() > 0 && details.ShareStartsOn == nil:
		return &Invalid{"share_starts_on", "Pick the first day the share counts from."}
	}
	details.Shop = shop
	taken, err := model.Query[Store]().WhereEq("shop", shop).Where("id", "!=", storeID).Exists(ctx)
	if err != nil {
		return err
	}
	if taken {
		return &Invalid{"shop", "That store is already set up."}
	}
	if details.ContractID != nil {
		ok, err := db.Table("contracts").WhereEq("id", *details.ContractID).WhereEq("client_id", details.ClientID).Exists(ctx)
		if err != nil {
			return err
		}
		if !ok {
			return &Invalid{"contract_id", "Pick one of the client's contracts, or none."}
		}
	}
	if details.WebsiteID != nil {
		ok, err := db.Table("websites").WhereEq("id", *details.WebsiteID).WhereEq("client_id", details.ClientID).Exists(ctx)
		if err != nil {
			return err
		}
		if !ok {
			return &Invalid{"website_id", "Pick one of the client's websites, or none."}
		}
	}

	return nil
}

// Add sets up a client's store. It reads nothing until the store's app is connected.
func Add(ctx context.Context, details Details) (Store, error) {
	if err := check(ctx, &details, 0); err != nil {
		return Store{}, err
	}
	secret, err := crypt.EncryptString(ctx, strings.TrimSpace(details.AppSecret))
	if err != nil {
		return Store{}, err
	}
	store := Store{
		ClientID: details.ClientID, WebsiteID: details.WebsiteID, Name: details.Name, Shop: details.Shop,
		AppClientID: details.AppClientID, AppSecret: secret, SharePercent: percentOrNil(details.SharePercent),
		ShareStartsOn: details.ShareStartsOn, ExcludePOS: details.ExcludePOS, ContractID: details.ContractID,
	}
	if err := model.Create(ctx, &store); err != nil {
		return store, err
	}

	return findStore(ctx, store.ID)
}

// Change saves new details. A new shop domain or app forgets the token, which belonged to the
// old app, so the store has to be connected again.
func Change(ctx context.Context, store Store, details Details) (Store, error) {
	if err := check(ctx, &details, store.ID); err != nil {
		return store, err
	}
	values := db.Values{
		"client_id": details.ClientID, "website_id": details.WebsiteID, "name": details.Name, "shop": details.Shop,
		"app_client_id": details.AppClientID, "share_percent": percentOrNil(details.SharePercent),
		"share_starts_on": details.ShareStartsOn, "exclude_pos": details.ExcludePOS, "contract_id": details.ContractID, "updated_at": date.Now(ctx),
	}
	if secret := strings.TrimSpace(details.AppSecret); secret != "" {
		encrypted, err := crypt.EncryptString(ctx, secret)
		if err != nil {
			return store, err
		}
		values["app_secret"] = encrypted
	}
	if details.Shop != store.Shop || details.AppClientID != store.AppClientID || values["app_secret"] != nil {
		for _, column := range []string{"access_token", "refresh_token", "token_expires_at", "scopes", "connected_at"} {
			values[column] = nil
		}
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("shopify_stores").WhereEq("id", store.ID).Update(ctx, values); err != nil {
			return err
		}
		if details.ClientID == store.ClientID {
			return nil
		}
		_, err := db.Table("shopify_shares").WhereEq("store_id", store.ID).WhereEq("status", Draft).
			Update(ctx, db.Values{"client_id": details.ClientID})

		return err
	})
	if err != nil {
		return store, err
	}

	return findStore(ctx, store.ID)
}

// Remove deletes the store with its saved sales and shares. Shares already billed stay on their
// invoices.
func Remove(ctx context.Context, store Store) error {
	_, err := db.Table("shopify_stores").WhereEq("id", store.ID).Delete(ctx)

	return err
}

// percentOrNil keeps a zero share as no share.
func percentOrNil(percent *numeric.Decimal) *numeric.Decimal {
	if percent == nil || percent.Sign() == 0 {
		return nil
	}

	return percent
}

func detailsOf(store Store) Details {
	return Details{
		ClientID: store.ClientID, WebsiteID: store.WebsiteID, Name: store.Name, Shop: store.Shop, AppClientID: store.AppClientID,
		SharePercent: store.SharePercent, ShareStartsOn: store.ShareStartsOn, ExcludePOS: store.ExcludePOS, ContractID: store.ContractID,
	}
}

// IsInvalid says whether err is a detail to fix, and which.
func IsInvalid(err error) (*Invalid, bool) {
	var invalid *Invalid
	ok := errors.As(err, &invalid)

	return invalid, ok
}

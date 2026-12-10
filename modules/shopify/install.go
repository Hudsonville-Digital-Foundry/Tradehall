package shopify

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
)

const (
	// LaunchPath is the app's App URL: Shopify opens it after someone installs the app from its
	// install link, and when they open the app from the store's admin.
	LaunchPath = "/shopify/launch"
	// CallbackPath is the app's allowed redirection URL, where Shopify sends the code.
	CallbackPath = "/shopify/callback"
)

// AppURL and CallbackURL are this installation's addresses for the app's settings in Shopify.
func AppURL(ctx context.Context) string {
	return strings.TrimRight(config.From(ctx).App.URL, "/") + LaunchPath
}

func CallbackURL(ctx context.Context) string {
	return strings.TrimRight(config.From(ctx).App.URL, "/") + CallbackPath
}

// installState ties Shopify's answer to the store, for an hour.
func installState(ctx context.Context, store Store) (string, error) {
	return crypt.EncryptString(ctx, fmt.Sprintf("%d:%d", store.ID, date.Now(ctx).Unix()))
}

func readState(ctx context.Context, state string) (int64, bool) {
	plain, err := crypt.DecryptString(ctx, state)
	if err != nil {
		return 0, false
	}
	id, at, found := strings.Cut(plain, ":")
	storeID, err1 := strconv.ParseInt(id, 10, 64)
	unix, err2 := strconv.ParseInt(at, 10, 64)
	if !found || err1 != nil || err2 != nil || date.Now(ctx).Sub(time.Unix(unix, 0)) > time.Hour {
		return 0, false
	}

	return storeID, true
}

// InstallLink is where to send someone to let the store's app read the store.
func InstallLink(ctx context.Context, store Store) (string, error) {
	state, err := installState(ctx, store)
	if err != nil {
		return "", err
	}

	return AuthorizeURL(store, CallbackURL(ctx), state), nil
}

// connect handles GET /shopify/{store}/connect: send staff to Shopify to approve the app.
func connect(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	store, err := staffStore(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	link, err := InstallLink(r, store)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(link)
}

// launch handles GET /shopify/launch, where Shopify sends whoever installed or opened the app.
// Shopify signs the request, so it needs no session: a store not connected yet goes on to approve
// the app, and a connected one goes to its page.
func launch(r *web.Request) *web.Response {
	query := r.URL.Query()
	store, err := model.Query[Store]().WhereEq("shop", NormalizeShop(query.Get("shop"))).First(r)
	if db.IsNotFound(err) {
		return page("This store isn't set up in Tradehall", "Add the store on Tradehall's Shopify page first, then open the app again.")
	}
	if err != nil {
		return web.Fail(err)
	}
	if !signedBy(r, store, query) {
		return page("Tradehall couldn't check this request", "The request wasn't signed with the store's app secret. Check the client secret saved in Tradehall.")
	}
	if store.Connected() {
		return web.Redirect(storePath(store))
	}
	link, err := InstallLink(r, store)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(link)
}

// callback handles GET /shopify/callback: trade Shopify's code for a token and read the store's
// sales. It needs no session either, since the store owner may be the one who installed the app.
func callback(r *web.Request) *web.Response {
	query := r.URL.Query()
	id, ok := readState(r, query.Get("state"))
	if !ok {
		return page("That link expired", "Start connecting the store again from Tradehall.")
	}
	store, err := model.Find[Store](r, id)
	if db.IsNotFound(err) {
		return page("This store isn't set up in Tradehall", "It may have been removed. Add it again and reconnect.")
	}
	if err != nil {
		return web.Fail(err)
	}
	if NormalizeShop(query.Get("shop")) != store.Shop || !signedBy(r, store, query) {
		return page("Tradehall couldn't check this request", "Shopify's answer wasn't for this store or wasn't signed with its app secret.")
	}
	if store, err = Exchange(r, store, query.Get("code")); err != nil {
		_ = keepError(r, store, err)
		return page("Shopify didn't give Tradehall access", html.EscapeString(err.Error()))
	}
	if _, err := queue.Dispatch(r, ReadSales{StoreID: store.ID, Days: backfillDays(r, store)}); err != nil {
		return web.Fail(err)
	}

	return page("Connected", fmt.Sprintf("Tradehall can now read %s's sales. You can close this tab.", html.EscapeString(store.Name)))
}

// backfillDays is how far back a newly connected store's first read goes: to the start of its
// revenue share, or 90 days.
func backfillDays(ctx context.Context, store Store) int {
	days := 90
	if store.ShareStartsOn != nil {
		days = max(days, store.ShareStartsOn.DaysUntil(date.Today(ctx))+1)
	}

	return min(days, 730)
}

func signedBy(ctx context.Context, store Store, query map[string][]string) bool {
	secret, err := crypt.DecryptString(ctx, store.AppSecret)

	return err == nil && Signed(query, secret)
}

// page is a plain page for the store owner, who may not have a Tradehall login.
func page(title, message string) *web.Response {
	body := `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">` +
		`<title>` + html.EscapeString(title) + `</title><style>body{font-family:system-ui,sans-serif;max-width:32rem;margin:15vh auto;padding:0 1.5rem;color:#1f2937}h1{font-size:1.4rem}</style>` +
		`</head><body><h1>` + html.EscapeString(title) + `</h1><p>` + message + `</p></body></html>`

	return web.Text(body).WithHeader("Content-Type", "text/html; charset=utf-8")
}

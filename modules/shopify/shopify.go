// Package shopify reads the sales of clients' Shopify stores and bills a monthly share of their
// gross profit. Each store is reached through a custom app made for it in the business's Shopify
// Dev Dashboard and installed from a custom distribution link, since a Partner or collaborator
// login can't read a store's sales through the API. Sales come from ShopifyQL, so the figures
// match the store's own analytics. On the 2nd, last month's share is drafted for review; an
// approved share becomes a line on the client's next invoice.
package shopify

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"

	"tradehall/core"
	"tradehall/core/integrations"
	"tradehall/core/models"
)

const (
	// ViewPermission lets a person see stores and their sales.
	ViewPermission = "shopify.stores.view"
	// ManagePermission lets a person add, connect, change, and remove stores.
	ManagePermission = "shopify.stores.manage"
	// ApprovePermission lets a person work out monthly revenue shares and approve or skip them.
	ApprovePermission = "shopify.shares.approve"
)

type Shopify struct {
	core.Defaults
}

func New() *Shopify {
	return &Shopify{}
}

func (*Shopify) Register(app *laravel.Registrar) error {
	app.Migrations(
		db.Migration{Name: "2026_12_10_520000_create_shopify_tables", Run: createTables},
		db.Migration{Name: "2026_12_10_530000_add_contract_to_shopify_stores", Run: addContract},
	)
	app.Jobs(ReadSales{})
	app.Commands(&salesCommand{}, &sharesCommand{})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Command("shopify:sales").DailyAt("03:50").WithoutOverlapping()
		s.Command("shopify:shares").MonthlyOn(2, "06:40").WithoutOverlapping()
	})
	// Shopify signs these, and the store owner who installs the app may have no Tradehall login.
	app.Bare(func(route *routing.Router, _ *config.Config) {
		route.Get(LaunchPath, launch)
		route.Get(CallbackPath, callback)
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/shopify", index)
			route.Get("/clients/{client}/shopify", clientTab)
			route.Get("/shopify/create", create)
			route.Post("/shopify", store)
			route.Get("/shopify/{store}", show)
			route.Get("/shopify/{store}/edit", edit)
			route.Put("/shopify/{store}", update)
			route.Delete("/shopify/{store}", destroy)
			route.Get("/shopify/{store}/connect", connect)
			route.Post("/shopify/{store}/syncs", storeSync)
			route.Post("/shopify/{store}/shares", storeShare)
			route.Put("/shopify/shares/{share}", updateShare)
		})
	})

	return nil
}

func (*Shopify) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "shopify",
		Name:        "Shopify",
		Version:     "0.1.0",
		Description: "Client Shopify stores' sales and gross profit, and a monthly revenue share billed on review.",
	}
}

func (*Shopify) Permissions() []core.Permission {
	return []core.Permission{
		{Key: ViewPermission, Label: "See Shopify stores and their sales", Resource: storeResource.Type},
		{Key: ManagePermission, Label: "Add, connect, change, and remove Shopify stores", Resource: storeResource.Type},
		{Key: ApprovePermission, Label: "Work out and approve Shopify revenue shares", Resource: shareResource.Type},
	}
}

func (*Shopify) EncryptedColumns() []core.EncryptedColumn {
	return []core.EncryptedColumn{
		{Table: "shopify_stores", Column: "app_secret"},
		{Table: "shopify_stores", Column: "access_token"},
		{Table: "shopify_stores", Column: "refresh_token"},
	}
}

func (*Shopify) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{
		Label: "Shopify", Path: "/clients/{client}/shopify", Group: core.ClientServices, Order: 30,
		Permission: ViewPermission, Summary: storeSummary, Optional: true,
	}}
}

func (*Shopify) Navigation() []core.NavItem {
	return []core.NavItem{{
		Label: "Shopify", Href: "/shopify", Group: core.NavServices, Icon: "shopping-bag", Order: 49,
		Permission: ViewPermission, Check: draftBadge,
	}}
}

// draftBadge counts the revenue shares waiting for review.
func draftBadge(ctx context.Context, user *models.User) (bool, int, error) {
	can, err := user.Can(ctx, ApprovePermission)
	if err != nil || !can {
		return true, 0, err
	}
	count, err := awaitingReview(ctx)

	return true, count, err
}

func (*Shopify) QuickActions() []core.QuickAction {
	return []core.QuickAction{{Key: "shopify.create", Label: "New Shopify store", Href: "/shopify/create", Icon: "shopping-bag", Permission: ManagePermission}}
}

func (*Shopify) Tour() []core.TourStep {
	return []core.TourStep{{
		Key:   "shopify.stores",
		Title: "Shopify",
		Body:  "Your clients' Shopify stores: sales and gross profit read nightly from each store's own analytics. For a store that pays you a share of its profit, Tradehall works out last month's share on the 2nd for you to review.",
		Try:   "Add a client's store and connect its app.",
		Href:  "/shopify",
	}}
}

func (*Shopify) Integrations() []integrations.Integration {
	return []integrations.Integration{{
		Key:         "shopify",
		Name:        "Shopify",
		Summary:     "Read client stores' sales and gross profit, and bill a share of it.",
		Icon:        "shopping-bag",
		Permission:  ManagePermission,
		ManageHref:  "/shopify",
		ManageLabel: "Manage Shopify stores",
		Guide: []string{
			"In your Shopify Dev Dashboard, create an app for the client's store with the read_reports scope, the App URL and redirection URL shown on the store's page in Tradehall, the IP allowlist set to your server's address, and protected customer data access requested under Settings > Access requests (ShopifyQL needs it).",
			"Under Distribution pick Custom distribution, enter the store's myshopify.com domain, and send the install link to the store owner.",
			"Add the store in Tradehall with the app's client ID and secret, then connect it.",
		},
		DocsURL: "https://hudsonville-digital-foundry.github.io/tradehall/docs/shopify/",
		Status:  status,
	}}
}

func status(ctx context.Context) (integrations.Status, error) {
	stores, err := model.Query[Store]().OrderBy("name").Get(ctx)
	if err != nil || len(stores) == 0 {
		return integrations.Status{}, err
	}
	connected := 0
	facts := []integrations.Fact{}
	for _, store := range stores {
		state := "not connected"
		if store.Connected() {
			connected++
			state = "connected"
		}
		if store.LastError != nil {
			state += ". Last error: " + *store.LastError
		}
		facts = append(facts, integrations.Fact{Label: store.Name, Value: store.Shop + ", " + state})
	}

	return integrations.Status{
		Connected: connected > 0,
		Account:   fmt.Sprintf("%d of %d stores connected", connected, len(stores)),
		Facts:     facts,
	}, nil
}

type salesCommand struct{}

func (*salesCommand) Name() string { return "shopify:sales" }
func (*salesCommand) Description() string {
	return "Queue a read of every connected Shopify store's last three days of sales"
}

func (*salesCommand) Run(ctx context.Context, out *console.Console) error {
	queued, err := QueueSales(ctx, 3)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Queued %d stores.", queued))

	return nil
}

type sharesCommand struct{}

func (*sharesCommand) Name() string { return "shopify:shares" }
func (*sharesCommand) Description() string {
	return "Work out last month's Shopify revenue shares as drafts for review"
}

func (*sharesCommand) Run(ctx context.Context, out *console.Console) error {
	drafted, err := DueShares(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Drafted %d revenue shares.", drafted))

	return nil
}

// Package umami connects Tradehall to an Umami install, the privacy-friendly web analytics app.
// Settings > Integrations holds the address and API key; each website can then be linked to an
// Umami site, or have one created for it, and its page shows visitors and top pages from Umami.
// Clients see the same figures in the portal.
package umami

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/schema"

	"tradehall/core"
	"tradehall/core/integrations"
	"tradehall/core/tools"
	"tradehall/modules/websites"
)

// Site links a Tradehall website to the Umami site that tracks it.
type Site struct {
	ID        int64     `json:"id"`
	WebsiteID int64     `json:"website_id"`
	UmamiID   string    `json:"umami_id" db:"umami_id"`
	Name      string    `json:"name"`
	Domain    *string   `json:"domain"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Site) TableName() string { return "umami_sites" }

type Umami struct {
	core.Defaults

	// env is the connection from UMAMI_*. An API key there wins over Settings > Integrations.
	env connection
}

func New() *Umami {
	return &Umami{}
}

func (u *Umami) Register(app *laravel.Registrar) error {
	env := app.Env()
	u.env = connection{
		URL:          trimURL(env.String("UMAMI_URL", "")),
		APIKey:       env.String("UMAMI_API_KEY", ""),
		DashboardURL: trimURL(env.String("UMAMI_DASHBOARD_URL", "")),
		ScriptURL:    env.String("UMAMI_SCRIPT_URL", ""),
	}
	app.Services(u)
	app.Migrations(db.Migration{Name: "2026_12_09_600000_create_umami_sites_table", Run: createSitesTable})

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/websites/{website}/umami", show)
			route.Put("/websites/{website}/umami", update)
			route.Post("/websites/{website}/umami", store)
			route.Delete("/websites/{website}/umami", destroy)
		})
	})

	return nil
}

func (*Umami) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "umami",
		Name:        "Umami",
		Version:     "0.1.0",
		Description: "Visitors and top pages from Umami web analytics on each website, for staff and in the portal.",
	}
}

func (*Umami) Integrations() []integrations.Integration {
	return []integrations.Integration{integration()}
}

func (*Umami) Tools() []tools.Tool {
	return allTools()
}

func (*Umami) WebsitePanels() []websites.Panel {
	return []websites.Panel{{Key: "umami.traffic", Title: "Visitors", Order: 15, Portal: true, Load: loadPanel}}
}

func createSitesTable(ctx context.Context) error {
	return schema.Create(ctx, "umami_sites", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("website_id").Constrained().CascadeOnDelete()
		table.String("umami_id").Length(64)
		table.String("name")
		table.String("domain").Nullable()
		table.Timestamps()

		table.Unique("website_id")
	})
}

func servicesOf(ctx context.Context) *Umami {
	return laravel.ServicesOf[*Umami](ctx)
}

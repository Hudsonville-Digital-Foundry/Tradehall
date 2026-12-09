// Package bugsink connects Tradehall to a Bugsink install, the self-hosted error tracker that takes
// Sentry SDK reports. Settings > Integrations holds the address and API token; each website can
// then be linked to a Bugsink project, or have one created for it, and its page shows the open
// issues and recent error volume. Error details stay staff-only.
package bugsink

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

// Project links a Tradehall website to the Bugsink project its errors go to.
type Project struct {
	ID        int64     `json:"id"`
	WebsiteID int64     `json:"website_id"`
	ProjectID int64     `json:"project_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Project) TableName() string { return "bugsink_projects" }

type Bugsink struct {
	core.Defaults

	// env is the connection from BUGSINK_*. A token there wins over Settings > Integrations.
	env connection
}

func New() *Bugsink {
	return &Bugsink{}
}

func (b *Bugsink) Register(app *laravel.Registrar) error {
	env := app.Env()
	b.env = connection{
		URL:          trimURL(env.String("BUGSINK_URL", "")),
		Token:        env.String("BUGSINK_TOKEN", ""),
		DashboardURL: trimURL(env.String("BUGSINK_DASHBOARD_URL", "")),
		IngestURL:    trimURL(env.String("BUGSINK_INGEST_URL", "")),
	}
	app.Services(b)
	app.Migrations(db.Migration{Name: "2026_12_09_600100_create_bugsink_projects_table", Run: createProjectsTable})

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/websites/{website}/bugsink", show)
			route.Put("/websites/{website}/bugsink", update)
			route.Post("/websites/{website}/bugsink", store)
			route.Delete("/websites/{website}/bugsink", destroy)
		})
	})

	return nil
}

func (*Bugsink) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "bugsink",
		Name:        "Bugsink",
		Version:     "0.1.0",
		Description: "Open errors from Bugsink on each website's page, with links to the issues and the DSN for new sites.",
	}
}

func (*Bugsink) Integrations() []integrations.Integration {
	return []integrations.Integration{integration()}
}

func (*Bugsink) Tools() []tools.Tool {
	return allTools()
}

func (*Bugsink) WebsitePanels() []websites.Panel {
	return []websites.Panel{{Key: "bugsink.errors", Title: "Errors", Order: 20, Load: loadPanel}}
}

func createProjectsTable(ctx context.Context) error {
	return schema.Create(ctx, "bugsink_projects", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("website_id").Constrained().CascadeOnDelete()
		table.BigInteger("project_id")
		table.String("name")
		table.Timestamps()

		table.Unique("website_id")
	})
}

func servicesOf(ctx context.Context) *Bugsink {
	return laravel.ServicesOf[*Bugsink](ctx)
}

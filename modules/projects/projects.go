// Package projects handles client projects with a task board and fixed-fee milestones.
//
// Completing a milestone hands its fee to invoicing through core/billing, and the module listens
// for invoicing's InvoicePaid event to mark milestones paid. That is the pattern for a module that
// reacts to another: import its package for the event types, and never write its tables.
package projects

import (
	"context"
	"embed"
	"io/fs"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/dashboard"
	"tradehall/core/fields"
	"tradehall/core/tools"
	"tradehall/modules/invoicing"
)

const (
	viewProjects   = "projects.projects.view"
	manageProjects = "projects.projects.manage"
	portalProjects = "projects.portal.projects"
)

// commentLimits leave room for a comment's files.
var commentLimits = web.Limits{Uploads: maxFiles * maxFileKB << 10}

//go:embed resources/views
var views embed.FS

type Projects struct {
	core.Defaults
}

func New() *Projects {
	return &Projects{}
}

func (*Projects) Register(app *laravel.Registrar) error {
	files, err := fs.Sub(views, "resources/views")
	if err != nil {
		return err
	}
	app.Views("projects", files)

	app.Migrations(
		db.Migration{Name: "2026_12_03_400000_create_projects_tables", Run: createProjectsTables},
		db.Migration{Name: "2026_12_07_100000_add_project_collaboration", Run: addCollaboration},
	)
	app.Listeners(
		laravel.Listen(markMilestonesPaid),
		laravel.Listen(recordComment),
		laravel.Listen(publishComment),
		laravel.Listen(signalComment),
		laravel.Listen(emailClient),
	)

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/projects", index)
			route.Get("/projects/create", create)
			route.Post("/projects", store)
			route.Get("/projects/{project}", show)
			route.Patch("/projects/{project}", update)
			route.Put("/projects/{project}/portal", updatePortal)
			route.Post("/projects/{project}/comments", storeComment).Limits(commentLimits)
			route.Get("/projects/{project}/files/{file}", showFile)
			route.Post("/projects/{project}/tasks", storeTask)
			route.Patch("/tasks/{task}", updateTask)
			route.Post("/projects/{project}/milestones", storeMilestone)
			route.Post("/milestones/{milestone}/completion", completeMilestone)

			route.Get("/clients/{client}/projects", clientIndex)

			route.Get("/portal/projects", portalIndex)
			route.Get("/portal/projects/{project}", portalShow)
			route.Post("/portal/projects/{project}/comments", portalComment).Limits(commentLimits)
			route.Get("/portal/projects/{project}/files/{file}", portalFile)
		})
	})

	return nil
}

func (*Projects) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "projects",
		Name:        "Projects",
		Version:     "0.1.0",
		Description: "Client projects with a task board and fixed-fee milestones.",
	}
}

func (*Projects) Permissions() []core.Permission {
	return []core.Permission{
		{Key: viewProjects, Label: "View projects", Resource: projectResource.Type},
		{Key: manageProjects, Label: "Manage projects, tasks, and milestones", Resource: projectResource.Type},
	}
}

func (*Projects) PortalPermissions() []core.Permission {
	return []core.Permission{{Key: portalProjects, Label: "See shared projects and join their discussion", Resource: projectResource.Type}}
}

func (*Projects) QuickActions() []core.QuickAction {
	return []core.QuickAction{{Key: "projects.create", Label: "New project", Href: "/projects/create", Icon: "kanban", Permission: manageProjects}}
}

func (*Projects) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Projects", Href: "/projects", Group: core.NavWork, Icon: "kanban", Order: 30, Permission: viewProjects}}
}

func (*Projects) PortalNavigation() []core.NavItem {
	return []core.NavItem{{Label: "Projects", Href: "/portal/projects", Icon: "kanban", Order: 20, Permission: portalProjects}}
}

func (*Projects) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Projects", Path: "/clients/{client}/projects", Group: core.ClientWork, Order: 20, Permission: viewProjects, Summary: projectSummary}}
}

func (*Projects) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 30, Permission: viewProjects, Load: loadDashboard}}
}

func (*Projects) CustomFields() []fields.Entity {
	return []fields.Entity{{
		Key: "project", Label: "Projects", Module: "projects", Table: "projects",
		ViewPermission: viewProjects, EditPermission: manageProjects, Portal: true,
		Find: fields.FindModel(func(project Project) *int64 { return &project.ClientID }),
	}}
}

func (*Projects) Tools() []tools.Tool {
	return allTools()
}

// markMilestonesPaid marks a milestone paid once the invoice that billed its fee is paid.
func markMilestonesPaid(ctx context.Context, e invoicing.InvoicePaid) error {
	return MarkPaid(ctx, e.Invoice.Number)
}

func createProjectsTables(ctx context.Context) error {
	err := schema.Create(ctx, "projects", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("description").Nullable()
		table.String("status").Default("active")
		table.Date("due_on").Nullable()
		table.Timestamps()

		table.Index("client_id", "status")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "project_tasks", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.String("status").Default("todo")
		table.ForeignID("assignee_id").Nullable().References("users").NullOnDelete()
		table.Date("due_on").Nullable()
		table.Boolean("visible_to_client").Default(true)
		table.Timestamps()

		table.Index("project_id", "status")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "project_milestones", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Decimal("amount", 12, 2).Default(0)
		table.Date("due_on").Nullable()
		table.Timestamp("completed_at").Nullable()
		table.ForeignID("billable_item_id").Nullable().Constrained().NullOnDelete()
		table.Timestamp("paid_at").Nullable()
		table.Timestamps()
	})
}

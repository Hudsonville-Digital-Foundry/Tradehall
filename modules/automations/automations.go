// Package automations runs business rules written in JavaScript when something happens in
// Tradehall, such as emailing the owner when a large invoice is paid or adding a new client to a
// mailing list.
//
// An automation listens for one event in the catalog (core/catalog). When it fires, a queue worker
// runs the automation's live version in a sandbox, as the automation's own staff account. A script
// can call Tradehall's tools, send email, and make HTTPS requests to the domains its version allows,
// with API keys passed as named secrets it never sees. Every version is kept for rollback, every
// run is logged, and an automation that keeps failing pauses itself.
//
// Owners who don't write code describe a rule instead: an agent from the agents module drafts the
// script, Tradehall replays it against recent real events with nothing sent or changed, and a person
// approves the draft before it goes live.
package automations

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"
	"go.laravel.com/schema"

	"tradehall/core"
	"tradehall/core/dashboard"
	"tradehall/core/runs"
	"tradehall/core/tools"
)

const (
	// Permission lets a person write automations, approve drafts, and manage secrets.
	Permission = "automations.manage"
	// DraftPermission lets an agent or MCP client draft automations for a person to approve.
	DraftPermission = "automations.draft"
)

//go:embed resources/views
var views embed.FS

type Automations struct {
	core.Defaults

	engine     Engine
	limits     Limits
	perMinute  int
	pauseAfter int
	keepDays   int
}

func New() *Automations {
	return &Automations{engine: gojaEngine{}}
}

func options(ctx context.Context) *Automations {
	return laravel.ServicesOf[*Automations](ctx)
}

func (a *Automations) Register(app *laravel.Registrar) error {
	env := app.Env()
	timeout := env.Int("AUTOMATIONS_TIMEOUT_SECONDS", 10)
	memory := env.Int("AUTOMATIONS_MEMORY_MB", 64)
	a.perMinute = env.Int("AUTOMATIONS_RUNS_PER_MINUTE", 30)
	a.pauseAfter = env.Int("AUTOMATIONS_PAUSE_AFTER", 5)
	a.keepDays = env.Int("AUTOMATIONS_KEEP_DAYS", 90)
	if timeout < 1 || memory < 8 || a.perMinute < 1 || a.pauseAfter < 1 || a.keepDays < 1 {
		return fmt.Errorf("automations: AUTOMATIONS_TIMEOUT_SECONDS, _MEMORY_MB (8 or more), _RUNS_PER_MINUTE, " +
			"_PAUSE_AFTER, and _KEEP_DAYS must be positive")
	}
	a.limits = Limits{Timeout: time.Duration(timeout) * time.Second, Memory: uint64(memory) << 20}
	app.Services(a)

	files, err := fs.Sub(views, "resources/views")
	if err != nil {
		return err
	}
	app.Views("automations", files)

	app.Migrations(
		db.Migration{Name: "2026_12_06_100000_create_automations_tables", Run: createAutomationsTables},
		db.Migration{Name: "2026_12_07_300100_rename_automation_tools", Run: renameScriptTools},
	)
	app.Listeners(laravel.Listen(recordEvent))
	app.Jobs(RunAutomation{})
	app.Commands(&pruneCommand{})
	app.Schedule(func(ctx context.Context, s *schedule.Schedule) {
		s.Command("automations:prune").DailyAt("04:00").WithoutOverlapping()
	})

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/automations", index)
			route.Get("/automations/create", create)
			route.Post("/automations", store)
			route.Get("/automations/{automation}", show)
			route.Get("/automations/{automation}/edit", edit)
			route.Put("/automations/{automation}", update)
			route.Put("/automations/{automation}/status", updateStatus)
			route.Put("/automations/{automation}/live-version", updateLiveVersion)
			route.Post("/automations/{automation}/test-runs", storeTestRun)
			route.Get("/automation-runs/{run}", showRun)

			route.Post("/automation-drafts", storeDraft)
			route.Get("/automation-drafts/{draft}", showDraft)
			route.Post("/automation-drafts/{draft}/decision", decideDraft)

			route.Get("/settings/automation-secrets", secretsIndex)
			route.Post("/settings/automation-secrets", storeSecret)
			route.Delete("/settings/automation-secrets/{secret}", destroySecret)
		})
	})

	return nil
}

func (*Automations) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "automations",
		Name:        "Automations",
		Version:     "0.1.0",
		Description: "Rules that run a script when something happens, written by hand or drafted by an agent.",
	}
}

func (*Automations) Permissions() []core.Permission {
	return []core.Permission{
		{Key: Permission, Label: "Write and approve automations, and manage their secrets"},
		{Key: DraftPermission, Label: "Draft automations for a person to approve"},
	}
}

func (*Automations) QuickActions() []core.QuickAction {
	return []core.QuickAction{{Key: "automations.create", Label: "New automation", Href: "/automations/create", Icon: "workflow", Permission: Permission}}
}

func (*Automations) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Automations", Href: "/automations", Group: core.NavAutomation, Icon: "workflow", Order: 20, Permission: Permission}}
}

func (*Automations) Settings() []core.SettingsSection {
	return []core.SettingsSection{{
		Label:       "Automation secrets",
		Href:        "/settings/automation-secrets",
		Description: "API keys and tokens automations use by name, without ever seeing them.",
		Group:       core.Connections,
		Permission:  Permission,
		Keywords:    []string{"api keys", "tokens", "scripts"},
	}}
}

func (*Automations) Runs() []runs.Source {
	return runSources()
}

func (*Automations) Tools() []tools.Tool {
	return draftingTools()
}

func (*Automations) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 55, Permission: Permission, Load: loadDashboard}}
}

func createAutomationsTables(ctx context.Context) error {
	err := schema.Create(ctx, "automations", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Text("description").Nullable()
		table.ForeignID("user_id").Unique().Constrained()
		table.String("trigger")
		table.BigInteger("version_id").Nullable()
		table.String("status").Default("active")
		table.Text("paused_reason").Nullable()
		table.Integer("consecutive_failures").Default(0)
		table.Timestamp("last_run_at").Nullable()
		table.Timestamps()

		table.Index("trigger", "status")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "automation_versions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("automation_id").Constrained().CascadeOnDelete()
		table.Integer("number")
		table.String("trigger")
		table.Text("code")
		table.JSON("allowed_domains").Default("[]")
		table.String("source")
		table.Text("prompt").Nullable()
		table.Text("summary").Nullable()
		table.JSON("dry_run").Nullable()
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Unique("automation_id", "number")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "automation_events", func(table *schema.Blueprint) {
		table.ID()
		table.String("key")
		table.ForeignID("client_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("actor_id").Nullable().References("users").NullOnDelete()
		table.Integer("depth").Default(0)
		table.JSON("payload")
		table.Timestamps()

		table.Index("key", "id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "automation_runs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("automation_id").Constrained().CascadeOnDelete()
		table.ForeignID("version_id").References("automation_versions").CascadeOnDelete()
		table.ForeignID("event_id").Nullable().References("automation_events").NullOnDelete()
		table.Boolean("dry_run").Default(false)
		table.String("status").Default("queued")
		table.Integer("attempts").Default(0)
		table.JSON("logs").Default("[]")
		table.JSON("calls").Default("[]")
		table.Text("error").Nullable()
		table.Integer("duration_ms").Default(0)
		table.ForeignID("started_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("started_at").Nullable()
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()

		table.Index("automation_id", "created_at")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "automation_secrets", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.Text("value")
		table.Text("description").Nullable()
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "automation_drafts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("automation_id").Nullable().Constrained().CascadeOnDelete()
		table.Text("prompt")
		table.ForeignID("role_id").Constrained()
		table.ForeignID("requested_by").References("users").CascadeOnDelete()
		table.String("status").Default("drafting")
		table.String("name").Nullable()
		table.String("trigger").Nullable()
		table.Text("code").Nullable()
		table.Text("summary").Nullable()
		table.JSON("allowed_domains").Default("[]")
		table.JSON("dry_run").Nullable()
		table.Text("notes").Nullable()
		table.BigInteger("agent_run_id").Nullable()
		table.ForeignID("decided_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("decided_at").Nullable()
		table.Timestamps()

		table.Index("status", "created_at")
	})
}

// pruneCommand deletes events and runs older than AUTOMATIONS_KEEP_DAYS.
type pruneCommand struct{}

func (*pruneCommand) Name() string { return "automations:prune" }
func (*pruneCommand) Description() string {
	return "Delete automation events and runs older than AUTOMATIONS_KEEP_DAYS"
}

func (*pruneCommand) Run(ctx context.Context, out *console.Console) error {
	before := date.Now(ctx).AddDate(0, 0, -options(ctx).keepDays)
	runs, err := model.Query[Run]().Where("created_at", "<", before).Delete(ctx)
	if err != nil {
		return err
	}
	events, err := model.Query[Event]().Where("created_at", "<", before).Delete(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Deleted %d runs and %d events.", runs, events))

	return nil
}

// renameScriptTools moves the tool names scripts call to the names tools took in 0.2.0, in every
// version, so a rollback to an older version keeps working too.
func renameScriptTools(ctx context.Context) error {
	versions, err := model.Query[Version]().Get(ctx)
	if err != nil {
		return err
	}
	for _, version := range versions {
		code := version.Code
		for from, to := range tools.Renamed {
			for _, quote := range []string{`"`, `'`, "`"} {
				code = strings.ReplaceAll(code, quote+from+quote, quote+to+quote)
			}
		}
		if code != version.Code {
			if err := model.Update(ctx, &version, db.Values{"code": code}); err != nil {
				return err
			}
		}
	}

	return nil
}

func (*Automations) EncryptedColumns() []core.EncryptedColumn {
	return []core.EncryptedColumn{{Table: "automation_secrets", Column: "value"}}
}

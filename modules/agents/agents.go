// Package agents runs AI workers configured in Tradehall on the Claude API.
//
// An agent is instructions, a set of tools from core and the installed modules, and what starts
// it: a person, a signal a module sends (such as a client opening a ticket), or a post to its
// public intake address. Each agent works as its own staff account, so its role caps what it can
// do, and tools that change things can wait for a person to approve them.
package agents

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"
	"go.laravel.com/schema"
	"go.laravel.com/str"

	"tradehall/core"
	"tradehall/core/dashboard"
	"tradehall/core/models"
	"tradehall/core/runs"
	"tradehall/core/tools"
)

// Permission lets a staff member set up agents and approve their actions.
const Permission = "agents.manage"

//go:embed resources/views
var views embed.FS

type Agents struct {
	core.Defaults

	// apiKey is ANTHROPIC_API_KEY, which wins over the key saved on Settings > Integrations.
	apiKey string
	// maxTurns is how many model turns one run may take before it stops.
	maxTurns int
	// keepDays is how long finished runs are kept.
	keepDays int
}

func New() *Agents {
	return &Agents{}
}

func servicesOf(ctx context.Context) *Agents {
	return laravel.ServicesOf[*Agents](ctx)
}

// configured reports whether agents can run.
func configured(ctx context.Context) bool {
	return apiKey(ctx) != ""
}

// Configured reports whether agents can run, for modules that start agents of their own.
func Configured(ctx context.Context) bool {
	return configured(ctx)
}

// Create saves an agent with a new staff account holding the role, which caps what it can do.
func Create(ctx context.Context, agent *Agent, roleID int64) error {
	password, err := hash.Make(ctx, str.Random(48))
	if err != nil {
		return err
	}
	account := models.User{
		Name:     agent.Name,
		Email:    "agent-" + strings.ToLower(str.Random(16)) + "@agents.tradehall.invalid",
		RoleID:   &roleID,
		Password: password,
	}

	return db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Create(tx, &account); err != nil {
			return err
		}
		agent.UserID = account.ID

		return model.Create(tx, agent)
	})
}

// Ask starts a run of the agent with a task, as if a person had typed it.
func Ask(ctx context.Context, agent Agent, task string, startedBy *int64) (AgentRun, error) {
	return startRun(ctx, agent, start{Trigger: Manual, StartedBy: startedBy, Input: task})
}

func (a *Agents) Register(app *laravel.Registrar) error {
	a.apiKey = app.Env().String("ANTHROPIC_API_KEY", "")
	a.maxTurns = app.Env().Int("AGENTS_MAX_TURNS", 15)
	a.keepDays = app.Env().Int("AGENTS_KEEP_DAYS", 180)
	if a.keepDays < 1 {
		return fmt.Errorf("agents: AGENTS_KEEP_DAYS must be positive")
	}
	app.Services(a)

	files, err := fs.Sub(views, "resources/views")
	if err != nil {
		return err
	}
	app.Views("agents", files)

	app.Migrations(
		db.Migration{Name: "2026_12_04_100000_create_agents_tables", Run: createAgentsTables},
		db.Migration{Name: "2026_12_06_800000_add_pending_results_to_agent_runs", Run: addPendingResults},
		db.Migration{Name: "2026_12_07_300000_rename_agent_tools", Run: renameAgentTools},
		db.Migration{Name: "2026_12_10_100000_add_personality_to_agents", Run: addPersonality},
		db.Migration{Name: "2026_12_10_900000_add_agent_budgets_and_schedules", Run: addBudgetsAndSchedules},
	)
	app.Listeners(
		laravel.Listen(startAgents), laravel.Listen(emailDailySummary),
		laravel.Listen(runCreated), laravel.Listen(runUpdated), laravel.Listen(actionCreated), laravel.Listen(actionUpdated),
	)
	app.Jobs(RunAgent{})
	app.Commands(&pruneCommand{}, &dailyCommand{})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Command("agents:prune").DailyAt("04:15").WithoutOverlapping()
		s.Command("agents:daily").Cron("*/5 * * * *").WithoutOverlapping()
	})

	// Website forms post here from other origins, so the route takes no session or CSRF token.
	app.Bare(func(route *routing.Router, _ *config.Config) {
		route.Post("/intake/{key}", intake).Middleware(middleware.ThrottlePerMinute(10))
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/agents", index)
			route.Get("/agents/create", create)
			route.Put("/agents/budget", updateBudget)
			route.Post("/agents", store)
			route.Get("/agent-runs/{run}", showRun)
			route.Post("/agents/actions/{action}/decision", decide)
			route.Get("/agents/{agent}", show)
			route.Get("/agents/{agent}/edit", edit)
			route.Put("/agents/{agent}", update)
			route.Post("/agents/{agent}/runs", storeRun)
		})
	})

	return nil
}

func (*Agents) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "agents",
		Name:        "Agents",
		Version:     "0.1.0",
		Description: "AI agents that triage support, take intake, and help with back-office work.",
	}
}

func (*Agents) Permissions() []core.Permission {
	return []core.Permission{{Key: Permission, Label: "Set up agents and approve their actions"}}
}

func (*Agents) QuickActions() []core.QuickAction {
	return []core.QuickAction{{Key: "agents.create", Label: "New agent", Href: "/agents/create", Icon: "bot", Permission: Permission}}
}

func (*Agents) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Agents", Href: "/agents", Group: core.NavAutomation, Icon: "bot", Order: 10, Permission: Permission}}
}

func (*Agents) Runs() []runs.Source {
	return runSources()
}

func (*Agents) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 50, Permission: Permission, Load: loadDashboard}}
}

func createAgentsTables(ctx context.Context) error {
	err := schema.Create(ctx, "agents", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Text("description").Nullable()
		table.ForeignID("user_id").Unique().Constrained()
		table.String("model")
		table.String("effort").Default("medium")
		table.Text("instructions")
		table.JSON("tools").Default("[]")
		table.JSON("signals").Default("[]")
		table.String("intake_key").Nullable().Unique()
		table.Boolean("active").Default(true)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "agent_runs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("agent_id").Constrained().CascadeOnDelete()
		table.String("trigger")
		table.String("signal_key").Nullable()
		table.ForeignID("client_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("started_by").Nullable().References("users").NullOnDelete()
		table.Text("input")
		table.String("status").Default("queued")
		table.JSON("transcript").Default("[]")
		table.Text("output").Nullable()
		table.Text("error").Nullable()
		table.Integer("input_tokens").Default(0)
		table.Integer("output_tokens").Default(0)
		table.Timestamp("started_at").Nullable()
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()

		table.Index("agent_id", "created_at")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "agent_actions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("agent_run_id").Constrained().CascadeOnDelete()
		table.ForeignID("agent_id").Constrained().CascadeOnDelete()
		table.String("tool")
		table.JSON("arguments")
		table.String("status").Default("pending")
		table.JSON("result").Nullable()
		table.ForeignID("decided_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("decided_at").Nullable()
		table.Timestamps()

		table.Index("status", "created_at")
	})
}

// renameAgentTools moves agents' saved tools to the names tools took in 0.2.0. It reads only the
// columns it needs, since the Agent model has columns later migrations add.
func renameAgentTools(ctx context.Context) error {
	type row struct {
		ID    int64                `db:"id"`
		Tools db.JSON[[]AgentTool] `db:"tools"`
	}
	rows, err := db.Table("agents").Select("id", "tools").Get[row](ctx)
	if err != nil {
		return err
	}
	for _, agent := range rows {
		chosen, changed := agent.Tools.V, false
		for i, tool := range chosen {
			if name, ok := tools.Renamed[tool.Name]; ok {
				chosen[i].Name, changed = name, true
			}
		}
		if changed {
			if _, err := db.Table("agents").WhereEq("id", agent.ID).Update(ctx, db.Values{"tools": db.NewJSON(chosen)}); err != nil {
				return err
			}
		}
	}

	return nil
}

func addPendingResults(ctx context.Context) error {
	return schema.Alter(ctx, "agent_runs", func(table *schema.Blueprint) {
		table.JSON("pending_results").Nullable()
	})
}

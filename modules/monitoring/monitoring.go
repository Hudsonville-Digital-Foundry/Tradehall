// Package monitoring is one place for owners to see Tradehall's background work: queued jobs,
// scheduled tasks, and the runs modules report (automations, agents), with what failed and why.
//
// It records every job attempt and scheduled task run from the framework's queue and schedule
// events, lets people retry or cancel work where that is safe, emails a digest when something
// fails, prunes its log, and offers /health and Prometheus /metrics for self-hosters.
package monitoring

import (
	"context"
	"embed"
	"io/fs"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"

	"tradehall/core"
	"tradehall/core/dashboard"
	"tradehall/core/integrations"
	"tradehall/core/tools"
)

const (
	// ViewPermission lets a person see the monitoring page.
	ViewPermission = "monitoring.view"
	// ManagePermission lets a person retry and cancel work, change monitoring settings, and get
	// failure alerts.
	ManagePermission = "monitoring.manage"
)

//go:embed resources/views
var views embed.FS

type Monitoring struct {
	core.Defaults

	// token guards /health and /metrics. Empty turns them off.
	token    string
	schedule *schedule.Schedule
	// pager is Pushover from PUSHOVER_APP_TOKEN and PUSHOVER_USER_KEY, which win over the card.
	pager pager
}

func New() *Monitoring {
	return &Monitoring{}
}

func module(ctx context.Context) *Monitoring {
	return laravel.ServicesOf[*Monitoring](ctx)
}

func (m *Monitoring) Register(app *laravel.Registrar) error {
	m.token = app.Env().String("TRADEHALL_METRICS_TOKEN", "")
	m.pager = pager{AppToken: app.Env().String("PUSHOVER_APP_TOKEN", ""), UserKey: app.Env().String("PUSHOVER_USER_KEY", "")}
	app.Services(m)

	files, err := fs.Sub(views, "resources/views")
	if err != nil {
		return err
	}
	app.Views("monitoring", files)

	app.Migrations(db.Migration{Name: "2026_12_06_200000_create_monitoring_runs_table", Run: createRunsTable})
	app.Listeners(
		laravel.Listen(recordJob),
		laravel.Listen(recordJobFailure),
		laravel.Listen(recordTaskStart),
		laravel.Listen(recordTaskFinish),
		laravel.Listen(recordTaskSkip),
	)
	app.Commands(&checkCommand{}, &pruneCommand{})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		// The schedule is the same for every package, so keeping it here lets the page list every
		// task, not only these.
		m.schedule = s
		s.Command("monitoring:check").Cron("*/5 * * * *").WithoutOverlapping()
		s.Command("monitoring:prune").DailyAt("04:30").WithoutOverlapping()
	})

	app.Bare(func(route *routing.Router, _ *config.Config) {
		route.Get("/health", health)
		route.Get("/metrics", metrics)
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/monitoring", overview)
			route.Get("/monitoring/queue", queuePage)
			route.Get("/monitoring/schedule", schedulePage)
			route.Get("/monitoring/history", history)

			route.Post("/monitoring/failed-jobs/retries", retryAllFailedJobs)
			route.Post("/monitoring/failed-jobs/{job}/retries", retryFailedJob)
			route.Delete("/monitoring/failed-jobs/{job}", forgetFailedJob)
			route.Delete("/monitoring/queued-jobs/{job}", cancelQueuedJob)
			route.Post("/monitoring/runs/{source}/{run}/retries", retryRun)
			route.Post("/monitoring/runs/{source}/{run}/cancellation", cancelRun)

			route.Get("/settings/monitoring", editSettings)
			route.Put("/settings/monitoring", updateSettings)
		})
	})

	return nil
}

func (*Monitoring) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "monitoring",
		Name:        "Monitoring",
		Version:     "0.1.0",
		Description: "Queued jobs, scheduled tasks, and automation and agent runs in one place, with alerts and metrics.",
	}
}

func (*Monitoring) Permissions() []core.Permission {
	return []core.Permission{
		{Key: ViewPermission, Label: "See background jobs, scheduled tasks, and runs"},
		{Key: ManagePermission, Label: "Retry and cancel background work, and get failure alerts"},
	}
}

func (*Monitoring) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Monitoring", Href: "/monitoring", Group: core.NavAdmin, Icon: "activity", Order: 10, Permission: ViewPermission}}
}

func (*Monitoring) Settings() []core.SettingsSection {
	return []core.SettingsSection{{
		Label:       "Monitoring",
		Href:        "/settings/monitoring",
		Description: "Failure alerts, how long job history is kept, and the health and metrics endpoints.",
		Group:       core.System,
		Permission:  ManagePermission,
		Keywords:    []string{"alerts", "jobs", "health", "metrics", "prometheus", "pushover", "watchdog", "check-in"},
	}}
}

func (*Monitoring) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 5, Permission: ViewPermission, Load: loadDashboard}}
}

func (*Monitoring) Integrations() []integrations.Integration {
	return []integrations.Integration{pushoverIntegration()}
}

func (*Monitoring) Tools() []tools.Tool {
	return allTools()
}

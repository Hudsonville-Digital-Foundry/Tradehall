package agents

import (
	"context"
	"fmt"
	"html/template"
	"regexp"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	lmail "go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/urls"

	"tradehall/core/markdown"
)

// clock is a daily time as HH:MM on a 24-hour clock.
var clock = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// dailyCommand starts each agent's daily run once its time has come today. It runs every five
// minutes, so a run starts within five minutes of its time, and once a day even if a check is missed.
type dailyCommand struct{}

func (*dailyCommand) Name() string        { return "agents:daily" }
func (*dailyCommand) Description() string { return "Start agents' daily runs that are due" }

func (*dailyCommand) Run(ctx context.Context, out *console.Console) error {
	started, err := StartDue(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Started %d daily runs.", started))

	return nil
}

// StartDue starts the daily run of every active agent whose time has passed today and that
// hasn't run today. An agent over its budget skips the day.
func StartDue(ctx context.Context) (int, error) {
	if !configured(ctx) {
		return 0, nil
	}
	now := date.Now(ctx)
	today := now.Format(time.DateOnly)

	agents, err := model.Query[Agent]().WhereEq("active", true).WhereNotNull("daily_at").Get(ctx)
	if err != nil {
		return 0, err
	}

	started := 0
	for _, agent := range agents {
		if !due(agent, now) {
			continue
		}
		// Claim the day first, so two schedulers can't both start it.
		claimed, err := model.Query[Agent]().WhereEq("id", agent.ID).
			WhereGroup(func(q *model.Builder[Agent]) *model.Builder[Agent] {
				return q.WhereNull("last_daily_on").OrWhere("last_daily_on", "<>", today)
			}).
			Update(ctx, db.Values{"last_daily_on": today})
		if err != nil {
			return started, err
		}
		if claimed == 0 {
			continue
		}
		blocked, err := allowed(ctx, &agent)
		if err != nil {
			return started, err
		}
		if blocked != "" {
			continue
		}

		task := "Do your daily run."
		if agent.DailyTask != nil && *agent.DailyTask != "" {
			task = *agent.DailyTask
		}
		if _, err := startRun(ctx, agent, start{Trigger: Daily, Input: task}); err != nil {
			return started, err
		}
		started++
	}

	return started, nil
}

func due(agent Agent, now time.Time) bool {
	if agent.DailyAt == nil || !clock.MatchString(*agent.DailyAt) {
		return false
	}
	if agent.LastDailyOn != nil && *agent.LastDailyOn == now.Format(time.DateOnly) {
		return false
	}
	at, err := time.ParseInLocation("15:04", *agent.DailyAt, now.Location())
	if err != nil {
		return false
	}
	scheduled := time.Date(now.Year(), now.Month(), now.Day(), at.Hour(), at.Minute(), 0, 0, now.Location())

	return !now.Before(scheduled)
}

// emailDailySummary sends a finished daily run's summary to the people who manage agents.
func emailDailySummary(ctx context.Context, finished RunFinished) error {
	run := finished.Run
	if run.Trigger != Daily || run.Status != Completed || run.Output == nil || *run.Output == "" {
		return nil
	}
	agent, err := model.Find[Agent](ctx, run.AgentID)
	if err != nil {
		return err
	}
	recipients, err := managers(ctx)
	if err != nil || len(recipients) == 0 {
		return err
	}

	return lmail.To(recipients...).Queue(ctx, DailyMail{
		Agent:   agent.Name,
		Date:    date.Now(ctx).Format("Monday, January 2"),
		Summary: markdown.HTML(*run.Output),
		URL:     urls.To(ctx, fmt.Sprintf("/agent-runs/%d", run.ID)),
	})
}

// DailyMail is an agent's daily summary.
type DailyMail struct {
	Agent   string
	Date    string
	Summary template.HTML
	URL     string
}

func (m DailyMail) Build() lmail.Message {
	return lmail.Message{Subject: m.Agent + ": " + m.Date, View: "agents::mail.daily", Data: m}
}

func addBudgetsAndSchedules(ctx context.Context) error {
	err := schema.Create(ctx, "agent_usage", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("agent_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("agent_run_id").Nullable().Constrained().NullOnDelete()
		table.String("purpose")
		table.String("model")
		table.Integer("input_tokens").Default(0)
		table.Integer("cache_write_tokens").Default(0)
		table.Integer("cache_read_tokens").Default(0)
		table.Integer("output_tokens").Default(0)
		table.BigInteger("cost_micros").Default(0)
		table.Timestamps()

		table.Index("created_at")
		table.Index("agent_id", "created_at")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "agents", func(table *schema.Blueprint) {
		table.BigInteger("monthly_budget_cents").Nullable()
		table.String("daily_at").Nullable()
		table.Text("daily_task").Nullable()
		table.String("last_daily_on").Nullable()
	})
}

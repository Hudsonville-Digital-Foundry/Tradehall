package agents

import (
	"context"
	"fmt"
	"math"
	"time"

	"go.laravel.com/date"
	lmail "go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"tradehall/core"
	"tradehall/core/models"
	"tradehall/core/settings"
)

const (
	budgetSetting = "agents.budget"
	alertsSetting = "agents.budget_alerts"
	// warnAt is the share of the monthly budget that sends the early warning.
	warnAt = 0.8
	// longPrompt is where Claude Haiku 5.5 switches to its long-prompt prices.
	longPrompt = 100_000
)

// ErrBudgetSpent is why Tradehall didn't call Claude: this month's budget is used up. It wraps
// core.ErrNoAssistant, so modules asking a quick question fall back as if Claude weren't connected.
var ErrBudgetSpent = fmt.Errorf("%w: this month's Claude budget is used up", core.ErrNoAssistant)

// Usage is one call to the Claude API and what it cost.
type Usage struct {
	ID               int64  `json:"id"`
	AgentID          *int64 `json:"agent_id"`
	AgentRunID       *int64 `json:"agent_run_id"`
	Purpose          string `json:"purpose"`
	Model            string `json:"model"`
	InputTokens      int    `json:"input_tokens"`
	CacheWriteTokens int    `json:"cache_write_tokens"`
	CacheReadTokens  int    `json:"cache_read_tokens"`
	OutputTokens     int    `json:"output_tokens"`
	// CostMicros is the cost in millionths of a US dollar.
	CostMicros int64     `json:"cost_micros"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (Usage) TableName() string { return "agent_usage" }

// Budget is the most Tradehall spends on Claude in a calendar month, across agents, chat, and
// quick questions such as the phone attendant's. Zero cents means no limit.
type Budget struct {
	MonthlyCents int64 `json:"monthly_cents"`
}

type budgetAlerts struct {
	Month   string `json:"month"`
	Warned  bool   `json:"warned"`
	Reached bool   `json:"reached"`
}

// rates are US dollars per million tokens, which is also millionths of a dollar per token.
type rates struct{ input, cacheWrite, cacheRead, output float64 }

// prices are Anthropic's list prices for the models Tradehall may run, including the ones a
// declined request falls back to. Checked against platform.claude.com/docs/en/about-claude/pricing
// on 2026-12-10. Cache writes are the five-minute kind, which is what Tradehall asks for.
var prices = map[string]rates{
	"claude-haiku-5-5":  {0.10, 0.125, 0.01, 0.50},
	"claude-sonnet-5-5": {2, 2.50, 0.10, 10},
	"claude-sonnet-5":   {2, 2.50, 0.20, 10},
	"claude-opus-5-5":   {4, 5, 0.20, 20},
	"claude-opus-5":     {5, 6.25, 0.50, 25},
	"claude-fable-5-2":  {8, 10, 0.20, 40},
	"claude-fable-5-1":  {10, 12.50, 0.25, 50},
}

// haikuLong is Claude Haiku 5.5's price for a prompt over longPrompt tokens.
var haikuLong = rates{0.50, 0.625, 0.05, 2.50}

// unknownModel prices a model the table doesn't list at the dearest rates in it, so the budget
// errs toward stopping early.
var unknownModel = prices["claude-fable-5-1"]

// costMicros is what one response cost, in millionths of a dollar, rounded up.
func costMicros(model string, input, cacheWrite, cacheRead, output int) int64 {
	r, ok := prices[model]
	if !ok {
		r = unknownModel
	}
	if model == "claude-haiku-5-5" && input+cacheWrite+cacheRead > longPrompt {
		r = haikuLong
	}
	cost := float64(input)*r.input + float64(cacheWrite)*r.cacheWrite + float64(cacheRead)*r.cacheRead + float64(output)*r.output

	return int64(math.Ceil(cost))
}

type spend struct {
	AgentID *int64
	RunID   *int64
	Purpose string
	// Model is the model asked for; the response's model wins when it names one.
	Model string
}

// record saves what a response cost and sends the budget emails when this month crosses them.
func record(ctx context.Context, s spend, message claudeMessage) error {
	served := s.Model
	if message.Model != "" {
		served = message.Model
	}
	u := message.Usage
	usage := Usage{
		AgentID:          s.AgentID,
		AgentRunID:       s.RunID,
		Purpose:          s.Purpose,
		Model:            served,
		InputTokens:      u.InputTokens,
		CacheWriteTokens: u.CacheCreationInputTokens,
		CacheReadTokens:  u.CacheReadInputTokens,
		OutputTokens:     u.OutputTokens,
		CostMicros:       costMicros(served, u.InputTokens, u.CacheCreationInputTokens, u.CacheReadInputTokens, u.OutputTokens),
	}
	if err := model.Create(ctx, &usage); err != nil {
		return err
	}

	return alertIfCrossed(ctx)
}

// CurrentBudget is the monthly budget saved on the Agents page.
func CurrentBudget(ctx context.Context) (Budget, error) {
	budget, _, err := settings.Get[Budget](ctx, budgetSetting)

	return budget, err
}

func monthStart(ctx context.Context) time.Time {
	return date.FirstOfMonth(date.Now(ctx))
}

// spentMicros is this calendar month's Claude spend, for one agent or, with nil, for everything.
func spentMicros(ctx context.Context, agentID *int64) (int64, error) {
	q := model.Query[Usage]().Where("created_at", ">=", monthStart(ctx))
	if agentID != nil {
		q = q.WhereEq("agent_id", *agentID)
	}
	rows, err := q.Get(ctx)
	var total int64
	for _, row := range rows {
		total += row.CostMicros
	}

	return total, err
}

// allowed says why a call to Claude can't go ahead this month, or "" when it can. agent is nil
// for calls that belong to no agent.
func allowed(ctx context.Context, agent *Agent) (string, error) {
	budget, err := CurrentBudget(ctx)
	if err != nil {
		return "", err
	}
	if budget.MonthlyCents > 0 {
		spent, err := spentMicros(ctx, nil)
		if err != nil {
			return "", err
		}
		if spent >= budget.MonthlyCents*10_000 {
			return fmt.Sprintf("This month's Claude budget of %s is used up, so agents and AI features are paused until the 1st. "+
				"Raise it on the Agents page if this work can't wait.", dollars(budget.MonthlyCents*10_000)), nil
		}
	}
	if agent != nil && agent.MonthlyBudgetCents != nil && *agent.MonthlyBudgetCents > 0 {
		spent, err := spentMicros(ctx, &agent.ID)
		if err != nil {
			return "", err
		}
		if spent >= *agent.MonthlyBudgetCents*10_000 {
			return fmt.Sprintf("%s has used its %s budget for this month, so it's paused until the 1st. Raise it on the agent's "+
				"settings if this work can't wait.", agent.Name, dollars(*agent.MonthlyBudgetCents*10_000)), nil
		}
	}

	return "", nil
}

// dollars shows millionths of a dollar as money, to the cent, or to a tenth of a cent below a dollar.
func dollars(micros int64) string {
	if micros > 0 && micros < 1_000_000 {
		return fmt.Sprintf("$%.3f", float64(micros)/1e6)
	}

	return fmt.Sprintf("$%.2f", float64(micros)/1e6)
}

// alertIfCrossed emails the people who manage agents once when this month's spend passes 80% of
// the budget, and once more when it reaches it.
func alertIfCrossed(ctx context.Context) error {
	budget, err := CurrentBudget(ctx)
	if err != nil || budget.MonthlyCents <= 0 {
		return err
	}
	spent, err := spentMicros(ctx, nil)
	if err != nil {
		return err
	}
	limit := budget.MonthlyCents * 10_000
	if float64(spent) < warnAt*float64(limit) {
		return nil
	}

	month := monthStart(ctx).Format("2006-01")
	alerts, _, err := settings.Get[budgetAlerts](ctx, alertsSetting)
	if err != nil {
		return err
	}
	if alerts.Month != month {
		alerts = budgetAlerts{Month: month}
	}
	reached := spent >= limit
	if alerts.Reached || (alerts.Warned && !reached) {
		return nil
	}
	alerts.Warned, alerts.Reached = true, reached
	if err := settings.Put(ctx, alertsSetting, alerts); err != nil {
		return err
	}

	recipients, err := managers(ctx)
	if err != nil || len(recipients) == 0 {
		return err
	}

	return lmail.To(recipients...).Queue(ctx, BudgetMail{
		Spent: dollars(spent), Budget: dollars(limit), Reached: reached, URL: urls.To(ctx, "/agents"),
	})
}

// managers are the active people who may set up agents.
func managers(ctx context.Context) ([]lmail.Recipient, error) {
	staff, err := model.Query[models.User]().WhereNull("client_id").WhereNull("deactivated_at").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	recipients := []lmail.Recipient{}
	for _, person := range staff {
		if person.IsServiceAccount() {
			continue
		}
		can, err := person.Can(ctx, Permission)
		if err != nil {
			return nil, err
		}
		if can {
			recipients = append(recipients, person.MailAddress())
		}
	}

	return recipients, nil
}

// BudgetMail warns that Claude spend is close to, or at, the monthly budget.
type BudgetMail struct {
	Spent   string
	Budget  string
	Reached bool
	URL     string
}

func (m BudgetMail) Build() lmail.Message {
	subject := "Claude spend is at 80% of this month's budget"
	if m.Reached {
		subject = "This month's Claude budget is used up"
	}

	return lmail.Message{Subject: subject, View: "agents::mail.budget", Data: m}
}

// AgentSpend is one agent's Claude spend this month.
type AgentSpend struct {
	AgentID     int64  `json:"agent_id"`
	Name        string `json:"name"`
	Spent       string `json:"spent"`
	SpentMicros int64  `json:"spent_micros"`
	Budget      string `json:"budget,omitempty"`
	Runs        int64  `json:"runs"`
}

// MonthUsage is this month's Claude spend, for the Agents page and the agents_usage tool.
type MonthUsage struct {
	Month       string       `json:"month"`
	Spent       string       `json:"spent"`
	SpentMicros int64        `json:"spent_micros"`
	Budget      string       `json:"budget"`
	BudgetCents int64        `json:"budget_cents"`
	Agents      []AgentSpend `json:"agents"`
	// Other is spend that belongs to no agent, such as the phone attendant and text screening.
	Other     []PurposeSpend `json:"other"`
	Calls     int64          `json:"calls"`
	Estimated bool           `json:"estimated"`
}

type PurposeSpend struct {
	Purpose string `json:"purpose"`
	Spent   string `json:"spent"`
	Calls   int64  `json:"calls"`
}

// ThisMonth sums this month's Claude spend by agent and by purpose.
func ThisMonth(ctx context.Context) (MonthUsage, error) {
	budget, err := CurrentBudget(ctx)
	if err != nil {
		return MonthUsage{}, err
	}
	rows, err := model.Query[Usage]().Where("created_at", ">=", monthStart(ctx)).Get(ctx)
	if err != nil {
		return MonthUsage{}, err
	}

	usage := MonthUsage{
		Month:       monthStart(ctx).Format("January 2006"),
		Budget:      "No limit",
		BudgetCents: budget.MonthlyCents,
		Agents:      []AgentSpend{},
		Other:       []PurposeSpend{},
		Calls:       int64(len(rows)),
		Estimated:   true,
	}
	if budget.MonthlyCents > 0 {
		usage.Budget = dollars(budget.MonthlyCents * 10_000)
	}

	byAgent := map[int64]int64{}
	runsByAgent := map[int64]map[int64]bool{}
	byPurpose := map[string]int64{}
	callsByPurpose := map[string]int64{}
	purposes := []string{}
	for _, row := range rows {
		usage.SpentMicros += row.CostMicros
		if row.AgentID != nil {
			byAgent[*row.AgentID] += row.CostMicros
			if runsByAgent[*row.AgentID] == nil {
				runsByAgent[*row.AgentID] = map[int64]bool{}
			}
			if row.AgentRunID != nil {
				runsByAgent[*row.AgentID][*row.AgentRunID] = true
			}
			continue
		}
		if _, seen := byPurpose[row.Purpose]; !seen {
			purposes = append(purposes, row.Purpose)
		}
		byPurpose[row.Purpose] += row.CostMicros
		callsByPurpose[row.Purpose]++
	}
	usage.Spent = dollars(usage.SpentMicros)

	agents, err := model.Query[Agent]().OrderBy("name").Get(ctx)
	if err != nil {
		return MonthUsage{}, err
	}
	for _, agent := range agents {
		spent, ok := byAgent[agent.ID]
		if !ok && agent.MonthlyBudgetCents == nil {
			continue
		}
		row := AgentSpend{AgentID: agent.ID, Name: agent.Name, Spent: dollars(spent), SpentMicros: spent, Runs: int64(len(runsByAgent[agent.ID]))}
		if agent.MonthlyBudgetCents != nil && *agent.MonthlyBudgetCents > 0 {
			row.Budget = dollars(*agent.MonthlyBudgetCents * 10_000)
		}
		usage.Agents = append(usage.Agents, row)
	}
	for _, purpose := range purposes {
		usage.Other = append(usage.Other, PurposeSpend{Purpose: purpose, Spent: dollars(byPurpose[purpose]), Calls: callsByPurpose[purpose]})
	}

	return usage, nil
}

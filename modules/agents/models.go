package agents

import (
	"encoding/json/jsontext"
	"slices"
	"time"

	"go.laravel.com/db"

	"tradehall/core/models"
	"tradehall/core/tools"
)

// AgentTool is a tool an agent may use, and whether a person approves each use first. Only tools
// that change something can need approval.
type AgentTool struct {
	Name     string `json:"name"`
	Approval bool   `json:"approval"`
}

// Agent is an AI agent: instructions, the tools it may use, and what starts it. It works as its
// own staff account, so its role caps what any of its tools can do, and everything it does is
// recorded under its name.
type Agent struct {
	ID           int64                `json:"id"`
	Name         string               `json:"name"`
	Description  *string              `json:"description"`
	UserID       int64                `json:"user_id"`
	Model        string               `json:"model"`
	Effort       string               `json:"effort"`
	Instructions string               `json:"instructions"`
	Personality  db.JSON[Personality] `json:"personality"`
	Tools        db.JSON[[]AgentTool] `json:"tools"`
	Signals      db.JSON[[]string]    `json:"signals"`
	IntakeKey    *string              `json:"intake_key"`
	// MonthlyBudgetCents caps what the agent spends on Claude in a calendar month. Nil means only
	// the overall budget applies.
	MonthlyBudgetCents *int64 `json:"monthly_budget_cents"`
	// DailyAt is when the agent runs each day, as HH:MM in the app's time zone, with DailyTask as
	// its task. Nil means it doesn't run on a schedule.
	DailyAt   *string `json:"daily_at"`
	DailyTask *string `json:"daily_task"`
	// LastDailyOn is the date of its last scheduled run, as YYYY-MM-DD, so it runs once a day.
	LastDailyOn *string   `json:"-"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	User *models.User `json:"user,omitzero" model:"belongs_to"`
}

func (a Agent) tool(name string) (AgentTool, bool) {
	i := slices.IndexFunc(a.Tools.V, func(tool AgentTool) bool { return tool.Name == name })
	if i < 0 {
		return AgentTool{}, false
	}

	return a.Tools.V[i], true
}

func (a Agent) listensFor(key string) bool {
	return slices.Contains(a.Signals.V, key)
}

type Trigger string

const (
	Manual Trigger = "manual"
	Signal Trigger = "signal"
	Intake Trigger = "intake"
	// Chat runs answer people in a chat thread. A tool that needs approval pauses the run until
	// someone decides, and the run then carries on with the result.
	Chat Trigger = "chat"
	// Daily runs start on the agent's daily schedule, and their summary is emailed to the people
	// who manage agents.
	Daily Trigger = "daily"
)

type RunStatus string

const (
	Queued  RunStatus = "queued"
	Running RunStatus = "running"
	// Waiting runs are paused until a person decides on the actions they asked for.
	Waiting   RunStatus = "waiting"
	Completed RunStatus = "completed"
	RunFailed RunStatus = "failed"
	// Cancelled runs were stopped by a person before they started.
	Cancelled RunStatus = "cancelled"
)

type AgentRun struct {
	ID        int64     `json:"id"`
	AgentID   int64     `json:"agent_id"`
	Trigger   Trigger   `json:"trigger"`
	SignalKey *string   `json:"signal_key"`
	ClientID  *int64    `json:"client_id"`
	StartedBy *int64    `json:"started_by"`
	Input     string    `json:"input"`
	Status    RunStatus `json:"status" db:",default"`
	// Transcript is the conversation with Claude, as the Messages API takes it.
	Transcript   db.JSON[[]jsontext.Value] `json:"transcript"`
	Output       *string                   `json:"output"`
	Error        *string                   `json:"error"`
	InputTokens  int                       `json:"input_tokens" db:",default"`
	OutputTokens int                       `json:"output_tokens" db:",default"`
	// PendingResults holds a waiting run's answers to the turn's tool calls until every action
	// it asked for is decided.
	PendingResults *db.JSON[[]PendingResult] `json:"-"`
	StartedAt      *time.Time                `json:"started_at"`
	FinishedAt     *time.Time                `json:"finished_at"`
	CreatedAt      time.Time                 `json:"created_at"`
	UpdatedAt      time.Time                 `json:"updated_at"`

	Agent  *Agent         `json:"agent,omitzero" model:"belongs_to"`
	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
}

// PendingResult is the answer to one tool call in a waiting run's turn. Calls that wait for a
// person carry their action's ID and get their content once it is decided.
type PendingResult struct {
	ToolUseID jsontext.Value `json:"tool_use_id"`
	Content   string         `json:"content"`
	IsError   bool           `json:"is_error"`
	ActionID  *int64         `json:"action_id,omitempty"`
	// Files are pictures and PDFs the tool handed over for the model to see.
	Files []tools.File `json:"files,omitempty"`
}

// IsUnfinished reports whether the run still has work to do or is paused for a person.
func (r AgentRun) IsUnfinished() bool {
	return r.Status == Queued || r.Status == Running || r.Status == Waiting
}

type ActionStatus string

const (
	Pending      ActionStatus = "pending"
	Done         ActionStatus = "done"
	Rejected     ActionStatus = "rejected"
	ActionFailed ActionStatus = "failed"
)

// AgentAction is a tool call an agent wanted to make that waits for a person.
type AgentAction struct {
	ID         int64                    `json:"id"`
	AgentRunID int64                    `json:"agent_run_id"`
	AgentID    int64                    `json:"agent_id"`
	Tool       string                   `json:"tool"`
	Arguments  db.JSON[jsontext.Value]  `json:"arguments"`
	Status     ActionStatus             `json:"status" db:",default"`
	Result     *db.JSON[jsontext.Value] `json:"result"`
	DecidedBy  *int64                   `json:"decided_by"`
	DecidedAt  *time.Time               `json:"decided_at"`
	CreatedAt  time.Time                `json:"created_at"`
	UpdatedAt  time.Time                `json:"updated_at"`

	Agent *Agent `json:"agent,omitzero" model:"belongs_to"`
}

package automations

import (
	"encoding/json/jsontext"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"

	"tradehall/core/models"
)

type Status string

const (
	Active Status = "active"
	// Paused automations don't run. A person pauses one, or Tradehall does after repeated failures.
	Paused Status = "paused"
)

// Automation is a rule that runs a script when an event in the catalog fires. It works as its own
// staff account, so its role caps what the script's tools can do, and every change it makes is
// recorded under its name.
type Automation struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	UserID      int64   `json:"user_id"`
	// Trigger is the event key of the live version, kept here so events find their automations in
	// one query.
	Trigger             string     `json:"trigger"`
	VersionID           *int64     `json:"version_id"`
	Status              Status     `json:"status" db:",default"`
	PausedReason        *string    `json:"paused_reason"`
	ConsecutiveFailures int        `json:"consecutive_failures" db:",default"`
	LastRunAt           *time.Time `json:"last_run_at"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`

	User    *models.User `json:"user,omitzero" model:"belongs_to"`
	Version *Version     `json:"version,omitzero" model:"belongs_to"`
}

func (a Automation) IsActive() bool {
	return a.Status == Active
}

type Source string

const (
	// Written is a version a person wrote or edited.
	Written Source = "written"
	// Drafted is a version an agent drafted and a person approved.
	Drafted Source = "drafted"
)

// Version is one saved script of an automation, with what it runs on and where it may connect.
// Versions are never changed after they're saved, so the run log always shows what ran, and
// rolling back is making an older version live again.
type Version struct {
	ID             int64             `json:"id"`
	AutomationID   int64             `json:"automation_id"`
	Number         int               `json:"number"`
	Trigger        string            `json:"trigger"`
	Code           string            `json:"code"`
	AllowedDomains db.JSON[[]string] `json:"allowed_domains"`
	Source         Source            `json:"source"`
	Prompt         *string           `json:"prompt"`
	Summary        *string           `json:"summary"`
	DryRun         *db.JSON[DryRun]  `json:"dry_run"`
	CreatedBy      *int64            `json:"created_by"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`

	Creator *models.User `json:"creator,omitzero" model:"belongs_to,foreign_key=created_by"`
}

// Event is an event from the catalog as automations saw it, kept so drafts and test runs can
// replay real history.
type Event struct {
	ID        int64                   `json:"id"`
	Key       string                  `json:"key"`
	ClientID  *int64                  `json:"client_id"`
	ActorID   *int64                  `json:"actor_id"`
	Depth     int                     `json:"depth" db:",default"`
	Payload   db.JSON[jsontext.Value] `json:"payload"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`

	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
}

type RunStatus string

const (
	Queued    RunStatus = "queued"
	Running   RunStatus = "running"
	Succeeded RunStatus = "succeeded"
	Failed    RunStatus = "failed"
	// Skipped runs hit the automation's rate limit and did nothing.
	Skipped RunStatus = "skipped"
	// Cancelled runs were stopped by a person before they started.
	Cancelled RunStatus = "cancelled"
)

// Run is one run of an automation: for real on an event, or a dry run that records what the script
// would do without doing it.
type Run struct {
	ID           int64             `json:"id"`
	AutomationID int64             `json:"automation_id"`
	VersionID    int64             `json:"version_id"`
	EventID      *int64            `json:"event_id"`
	DryRun       bool              `json:"dry_run" db:",default"`
	Status       RunStatus         `json:"status" db:",default"`
	Attempts     int               `json:"attempts" db:",default"`
	Logs         db.JSON[[]string] `json:"logs"`
	Calls        db.JSON[[]Call]   `json:"calls"`
	Error        *string           `json:"error"`
	DurationMS   int               `json:"duration_ms" db:"duration_ms,default"`
	StartedBy    *int64            `json:"started_by"`
	StartedAt    *time.Time        `json:"started_at"`
	FinishedAt   *time.Time        `json:"finished_at"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`

	Automation *Automation `json:"automation,omitzero" model:"belongs_to"`
	Version    *Version    `json:"version,omitzero" model:"belongs_to"`
	Event      *Event      `json:"event,omitzero" model:"belongs_to"`
}

// Call is one thing a script asked Tradehall to do: an email, an HTTP request, or a tool.
type Call struct {
	Kind string `json:"kind"`
	// Summary is what happened, in words, such as "POST https://api.example.com/contacts → 201".
	Summary string `json:"summary"`
	// Performed is false when the call was only recorded, in a dry run or because it was refused.
	Performed bool   `json:"performed"`
	Error     string `json:"error,omitempty"`
	// Domain is the host an HTTP call went to.
	Domain string `json:"domain,omitempty"`
	Secret string `json:"secret,omitempty"`
	Tool   string `json:"tool,omitempty"`
}

// DryRun is what a script did when replayed against sample events.
type DryRun struct {
	Samples []Sample `json:"samples"`
	// Domains are every host the script tried to reach.
	Domains []string `json:"domains"`
	// Secrets are every secret the script asked for.
	Secrets []string `json:"secrets"`
	// MissingSecrets are named secrets that aren't stored yet.
	MissingSecrets []string `json:"missing_secrets"`
	Failures       int      `json:"failures"`
}

type Sample struct {
	EventID *int64 `json:"event_id"`
	// Label describes the event, such as "Invoice paid, Lakeshore Insurance Agency, Dec 4".
	Label string   `json:"label"`
	Calls []Call   `json:"calls"`
	Logs  []string `json:"logs"`
	Error string   `json:"error,omitempty"`
}

// Secret is an API key or token scripts use by name. Its value is encrypted with the app key and
// never shown again, to people, scripts, or agents.
type Secret struct {
	ID          int64                   `json:"id"`
	Name        string                  `json:"name"`
	Value       crypt.Encrypted[string] `json:"-"`
	Description *string                 `json:"description"`
	CreatedBy   *int64                  `json:"created_by"`
	CreatedAt   time.Time               `json:"created_at"`
	UpdatedAt   time.Time               `json:"updated_at"`
}

type DraftStatus string

const (
	// Drafting drafts wait on the agent.
	Drafting DraftStatus = "drafting"
	// Ready drafts wait on a person.
	Ready    DraftStatus = "ready"
	Approved DraftStatus = "approved"
	Rejected DraftStatus = "rejected"
	// Discarded drafts were dropped by a person.
	Discarded DraftStatus = "discarded"
)

// Draft is an automation an agent is writing from a person's description. It never runs for real:
// a person reviews its dry run and approves it, which saves it as a new automation or a new
// version of the one it revises.
type Draft struct {
	ID             int64             `json:"id"`
	AutomationID   *int64            `json:"automation_id"`
	Prompt         string            `json:"prompt"`
	RoleID         int64             `json:"role_id"`
	RequestedBy    int64             `json:"requested_by"`
	Status         DraftStatus       `json:"status" db:",default"`
	Name           *string           `json:"name"`
	Trigger        *string           `json:"trigger"`
	Code           *string           `json:"code"`
	Summary        *string           `json:"summary"`
	AllowedDomains db.JSON[[]string] `json:"allowed_domains"`
	DryRun         *db.JSON[DryRun]  `json:"dry_run"`
	Notes          *string           `json:"notes"`
	AgentRunID     *int64            `json:"agent_run_id"`
	DecidedBy      *int64            `json:"decided_by"`
	DecidedAt      *time.Time        `json:"decided_at"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`

	Automation *Automation  `json:"automation,omitzero" model:"belongs_to"`
	Role       *models.Role `json:"role,omitzero" model:"belongs_to"`
	Requester  *models.User `json:"requester,omitzero" model:"belongs_to,foreign_key=requested_by"`
}

func (Version) TableName() string { return "automation_versions" }
func (Event) TableName() string   { return "automation_events" }
func (Run) TableName() string     { return "automation_runs" }
func (Secret) TableName() string  { return "automation_secrets" }
func (Draft) TableName() string   { return "automation_drafts" }

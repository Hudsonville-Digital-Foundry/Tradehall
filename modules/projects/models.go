package projects

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"

	"tradehall/core/models"
)

type ProjectStatus string

const (
	Active    ProjectStatus = "active"
	Completed ProjectStatus = "completed"
)

type Project struct {
	ID          int64         `json:"id"`
	ClientID    int64         `json:"client_id"`
	Name        string        `json:"name"`
	Description *string       `json:"description"`
	Status      ProjectStatus `json:"status" db:",default"`
	DueOn       *date.Date    `json:"due_on"`
	// PortalVisible, PortalTasks, and PortalMilestones say what the client sees in the portal.
	PortalVisible    bool      `json:"portal_visible" db:",default"`
	PortalTasks      bool      `json:"portal_tasks" db:",default"`
	PortalMilestones bool      `json:"portal_milestones" db:",default"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`

	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
}

type TaskStatus string

const (
	Todo  TaskStatus = "todo"
	Doing TaskStatus = "doing"
	Done  TaskStatus = "done"
)

var taskStatuses = []TaskStatus{Todo, Doing, Done}

type Task struct {
	ID              int64      `json:"id"`
	ProjectID       int64      `json:"project_id"`
	Title           string     `json:"title"`
	Status          TaskStatus `json:"status" db:",default"`
	AssigneeID      *int64     `json:"assignee_id"`
	DueOn           *date.Date `json:"due_on"`
	VisibleToClient bool       `json:"visible_to_client"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`

	Assignee *models.User `json:"assignee,omitzero" model:"belongs_to,foreign_key=assignee_id"`
}

func (Task) TableName() string { return "project_tasks" }

// Milestone is a deliverable with a fixed fee. Completing it hands the fee to invoicing.
type Milestone struct {
	ID             int64           `json:"id"`
	ProjectID      int64           `json:"project_id"`
	Name           string          `json:"name"`
	Amount         numeric.Decimal `json:"amount" db:",default"`
	DueOn          *date.Date      `json:"due_on"`
	CompletedAt    *time.Time      `json:"completed_at"`
	BillableItemID *int64          `json:"billable_item_id"`
	PaidAt         *time.Time      `json:"paid_at"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

func (Milestone) TableName() string { return "project_milestones" }

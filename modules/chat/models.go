package chat

import (
	"time"

	"go.laravel.com/db"

	"tradehall/core/models"
)

// Thread is a conversation between its members. AgentUserID is the account of the agent the
// thread was started with, which answers every message that doesn't mention only other people.
type Thread struct {
	ID            int64      `json:"id"`
	Title         *string    `json:"title"`
	AgentUserID   *int64     `json:"agent_user_id"`
	CreatedBy     *int64     `json:"created_by"`
	LastMessageID int64      `json:"last_message_id" db:",default"`
	LastMessageAt *time.Time `json:"last_message_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (Thread) TableName() string { return "chat_threads" }

type Member struct {
	ID                int64     `json:"id"`
	ThreadID          int64     `json:"thread_id"`
	UserID            int64     `json:"user_id"`
	LastReadMessageID int64     `json:"last_read_message_id" db:",default"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`

	User *models.User `json:"user,omitzero" model:"belongs_to"`
}

func (Member) TableName() string { return "chat_members" }

type Kind string

const (
	// Said is a message a person or agent wrote.
	Said Kind = "message"
	// Notice is a line the thread itself adds, such as who joined.
	Notice Kind = "notice"
	// Approval is an agent's request to use a tool, which a member approves or declines.
	Approval Kind = "approval"
)

type Message struct {
	ID            int64            `json:"id"`
	ThreadID      int64            `json:"thread_id"`
	UserID        *int64           `json:"user_id"`
	Kind          Kind             `json:"kind" db:",default"`
	Body          string           `json:"body"`
	Mentions      db.JSON[[]int64] `json:"mentions"`
	AgentActionID *int64           `json:"agent_action_id"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

func (Message) TableName() string { return "chat_messages" }

// Reply is an agent's turn at answering a thread, through ThroughMessageID. It is done once the
// agent's run finishes.
type Reply struct {
	ID               int64     `json:"id"`
	ThreadID         int64     `json:"thread_id"`
	AgentID          int64     `json:"agent_id"`
	AgentRunID       *int64    `json:"agent_run_id"`
	ThroughMessageID int64     `json:"through_message_id"`
	Done             bool      `json:"done" db:",default"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (Reply) TableName() string { return "chat_replies" }

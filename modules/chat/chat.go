// Package chat lets staff talk in threads, with each other and with AI agents.
//
// A thread has members: staff, and the accounts agents work as. An agent answers when someone
// mentions it, and answers every message in a thread started with it unless the message mentions
// only other people. When an agent wants to use a tool that needs approval, its turn pauses and
// the request shows in the thread for a member to approve or decline.
package chat

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/schema"

	"tradehall/core"
	"tradehall/core/models"
	"tradehall/core/settings"
)

const (
	// UsePermission lets a staff member chat with other staff.
	UsePermission = "chat.use"
	// AgentsPermission lets a staff member bring agents into a chat.
	AgentsPermission = "chat.agents"
	// ManagePermission lets a staff member turn chat, or agents in chat, on or off.
	ManagePermission = "chat.manage"
)

const optionsKey = "chat.options"

// Options are the owner's switches for chat.
type Options struct {
	Enabled bool `json:"enabled"`
	Agents  bool `json:"agents"`
}

// Current returns the chat switches, both on until the owner changes them.
func Current(ctx context.Context) (Options, error) {
	options, ok, err := settings.Get[Options](ctx, optionsKey)
	if err != nil || !ok {
		return Options{Enabled: true, Agents: true}, err
	}

	return options, nil
}

type Chat struct {
	core.Defaults
}

func New() *Chat {
	return &Chat{}
}

func (c *Chat) Register(app *laravel.Registrar) error {
	app.Migrations(db.Migration{Name: "2026_12_06_810000_create_chat_tables", Run: createChatTables})
	app.Listeners(
		laravel.Listen(postAgentReply),
		laravel.Listen(postApprovalRequests),
		laravel.Listen(touchDecidedApproval),
	)

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/chat", index)
			route.Post("/chat", store)
			route.Get("/chat/{thread}", show)
			route.Get("/chat/{thread}/updates", updates)
			route.Post("/chat/{thread}/messages", storeMessage)
			route.Post("/chat/{thread}/members", storeMembers)
			route.Delete("/chat/{thread}/members/{user}", destroyMember)
			route.Post("/chat/{thread}/approvals/{action}", decide)

			route.Get("/settings/chat", editSettings)
			route.Put("/settings/chat", updateSettings)
		})
	})

	return nil
}

func (*Chat) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "chat",
		Name:        "Chat",
		Version:     "0.1.0",
		Description: "Threads where staff work together and with AI agents.",
	}
}

func (*Chat) Permissions() []core.Permission {
	return []core.Permission{
		{Key: UsePermission, Label: "Chat with other staff"},
		{Key: AgentsPermission, Label: "Bring agents into chats"},
		{Key: ManagePermission, Label: "Turn chat on or off"},
	}
}

func (*Chat) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Chat", Href: "/chat", Group: core.NavWork, Icon: "messages-square", Order: 40, Permission: UsePermission, Check: navigationBadge}}
}

func (*Chat) Settings() []core.SettingsSection {
	return []core.SettingsSection{{
		Label:       "Chat",
		Href:        "/settings/chat",
		Description: "Turn staff chat on or off, and whether agents can join chats.",
		Group:       core.Workspace,
		Permission:  ManagePermission,
		Keywords:    []string{"messages", "agents"},
	}}
}

func navigationBadge(ctx context.Context, user *models.User) (bool, int, error) {
	options, err := Current(ctx)
	if err != nil || !options.Enabled {
		return false, 0, err
	}

	unread, err := unreadThreads(ctx, user.ID)

	return true, unread, err
}

func createChatTables(ctx context.Context) error {
	err := schema.Create(ctx, "chat_threads", func(table *schema.Blueprint) {
		table.ID()
		table.String("title").Nullable()
		table.ForeignID("agent_user_id").Nullable().References("users").NullOnDelete()
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.BigInteger("last_message_id").Default(0)
		table.Timestamp("last_message_at").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "chat_members", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("thread_id").References("chat_threads").CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.BigInteger("last_read_message_id").Default(0)
		table.Timestamps()

		table.Unique("thread_id", "user_id")
		table.Index("user_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "chat_messages", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("thread_id").References("chat_threads").CascadeOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("kind").Default("message")
		table.Text("body")
		table.JSON("mentions").Default("[]")
		table.BigInteger("agent_action_id").Nullable()
		table.Timestamps()

		table.Index("thread_id", "id")
		table.Index("agent_action_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "chat_replies", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("thread_id").References("chat_threads").CascadeOnDelete()
		table.BigInteger("agent_id")
		table.BigInteger("agent_run_id").Nullable()
		table.BigInteger("through_message_id")
		table.Boolean("done").Default(false)
		table.Timestamps()

		table.Index("agent_run_id")
		table.Index("thread_id", "done")
	})
}

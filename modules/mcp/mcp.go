// Package mcp lets AI assistants such as Claude, Claude Code, or any other MCP client work in
// Tradehall as a staff member, using the tools core and the installed modules offer.
//
// Clients that support OAuth (claude.ai connectors, for one) connect with just the /mcp address
// and a consent screen. Clients that take a header use a personal token from Settings, AI
// connections.
package mcp

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/schema"

	"tradehall/core"
	"tradehall/core/models"
)

// Permission lets a staff member connect AI assistants that act with their permissions.
const Permission = "mcp.connect"

type MCP struct {
	core.Defaults
}

func New() *MCP {
	return &MCP{}
}

func (*MCP) Register(app *laravel.Registrar) error {
	app.Migrations(db.Migration{Name: "2026_12_04_000000_create_mcp_tables", Run: createMCPTables})

	// MCP clients authenticate with bearer tokens and PKCE, so these take no session or CSRF token.
	app.Bare(func(route *routing.Router, _ *config.Config) {
		route.Post("/mcp", endpoint)
		route.Get("/mcp", unsupported)
		route.Delete("/mcp", unsupported)
		route.Get("/.well-known/oauth-protected-resource", protectedResource)
		route.Get("/.well-known/oauth-protected-resource/mcp", protectedResource)
		route.Get("/.well-known/oauth-authorization-server", authorizationServer)
		route.Post("/oauth/register", registerClient).Middleware(middleware.ThrottlePerHour(20).WithBucket("mcp:register"))
		route.Post("/oauth/token", issueToken).Middleware(middleware.ThrottlePerMinute(20).WithBucket("mcp:token"))
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/oauth/authorize", showAuthorization)
			route.Post("/oauth/authorize", storeAuthorization)
			route.Get("/settings/connections", connections)
			route.Post("/settings/connections", storeConnection)
			route.Delete("/settings/connections/{token}", destroyConnection)
		})
	})

	return nil
}

func (*MCP) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "mcp",
		Name:        "MCP",
		Version:     "0.1.0",
		Description: "Connect AI assistants such as Claude over the Model Context Protocol.",
	}
}

func (*MCP) Permissions() []core.Permission {
	return []core.Permission{{Key: Permission, Label: "Connect AI assistants that act with your permissions"}}
}

func (*MCP) Settings() []core.SettingsSection {
	return []core.SettingsSection{{
		Label:       "AI connections",
		Href:        "/settings/connections",
		Description: "Connect Claude or another MCP client to work with your permissions.",
		Group:       core.Account,
		Permission:  Permission,
		StaffOnly:   true,
		Keywords:    []string{"mcp", "claude", "oauth", "tokens"},
	}}
}

// Client is an MCP client that registered itself or identified itself by a metadata document URL.
type Client struct {
	ID           int64             `json:"id"`
	ClientID     string            `json:"client_id"`
	Name         string            `json:"name"`
	RedirectURIs db.JSON[[]string] `json:"redirect_uris" db:"redirect_uris"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

func (Client) TableName() string { return "mcp_clients" }

type AuthorizationCode struct {
	ID            int64      `json:"id"`
	CodeHash      string     `json:"-"`
	ClientID      string     `json:"client_id"`
	UserID        int64      `json:"user_id"`
	RedirectURI   string     `json:"redirect_uri"`
	CodeChallenge string     `json:"code_challenge"`
	ExpiresAt     time.Time  `json:"expires_at"`
	UsedAt        *time.Time `json:"used_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (AuthorizationCode) TableName() string { return "mcp_authorization_codes" }

// AccessToken is a credential for the MCP endpoint: a personal token a staff member made, or one
// an MCP client got through OAuth. Only hashes are stored.
type AccessToken struct {
	ID               int64      `json:"id"`
	UserID           int64      `json:"user_id"`
	Name             string     `json:"name"`
	ClientID         *string    `json:"client_id"`
	TokenHash        string     `json:"-"`
	RefreshHash      *string    `json:"-"`
	ExpiresAt        *time.Time `json:"expires_at"`
	RefreshExpiresAt *time.Time `json:"refresh_expires_at"`
	LastUsedAt       *time.Time `json:"last_used_at"`
	RevokedAt        *time.Time `json:"revoked_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`

	User *models.User `json:"user,omitzero" model:"belongs_to"`
}

func (AccessToken) TableName() string { return "mcp_tokens" }

func createMCPTables(ctx context.Context) error {
	err := schema.Create(ctx, "mcp_clients", func(table *schema.Blueprint) {
		table.ID()
		table.String("client_id").Unique()
		table.String("name")
		table.JSON("redirect_uris")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "mcp_authorization_codes", func(table *schema.Blueprint) {
		table.ID()
		table.String("code_hash").Unique()
		table.String("client_id")
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Text("redirect_uri")
		table.String("code_challenge")
		table.Timestamp("expires_at")
		table.Timestamp("used_at").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "mcp_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("client_id").Nullable()
		table.String("token_hash").Unique()
		table.String("refresh_hash").Nullable().Unique()
		table.Timestamp("expires_at").Nullable()
		table.Timestamp("refresh_expires_at").Nullable()
		table.Timestamp("last_used_at").Nullable()
		table.Timestamp("revoked_at").Nullable()
		table.Timestamps()
	})
}

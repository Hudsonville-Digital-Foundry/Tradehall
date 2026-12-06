// Package core is Tradehall's kernel: the module contract, the registry of installed modules,
// and core's own permissions, settings pages, tools, and dashboard widgets.
//
// The entities every module shares live in core/models, and the helpers modules call live beside
// it: access for permission checks, billing for billing intake, activity for the client timeline,
// settings and branding for runtime settings, tools, signals, and dashboard.
package core

import (
	"context"

	laravel "go.laravel.com"

	"tradehall/core/catalog"
	"tradehall/core/dashboard"
	"tradehall/core/fields"
	"tradehall/core/models"
	"tradehall/core/runs"
	"tradehall/core/signals"
	"tradehall/core/tools"
)

// Module is a Laravel package that also tells Tradehall how to present it. Register (from
// laravel.Package) adds what the module runs: routes, migrations, commands, listeners, and
// services. The other methods describe it to Tradehall. Embed Defaults to leave out any of them.
type Module interface {
	laravel.Package

	Manifest() Manifest
	// Permissions are the keys the module checks, so accounts can grant them to roles.
	Permissions() []Permission
	// Navigation is the module's entries in the staff sidebar.
	Navigation() []NavItem
	// PortalNavigation is the module's entries in the client portal's sidebar.
	PortalNavigation() []NavItem
	// ClientTabs are tabs on a client's page. {client} in a tab's path becomes the client's ID.
	ClientTabs() []ClientTab
	// InvoiceActions are buttons on an unpaid invoice in the client portal, such as a payment
	// provider's "Pay now". {invoice} in a path becomes the invoice's ID. The button posts there.
	InvoiceActions() []InvoiceAction
	// Tools are actions agents and MCP clients can take.
	Tools() []tools.Tool
	// Signals are moments the module announces, which agents can be set to act on.
	Signals() []signals.Kind
	// Events are the catalog events the module publishes, which automations can run on.
	Events() []catalog.Kind
	// Dashboard is the module's stats and lists for the staff dashboard.
	Dashboard() []dashboard.Source
	// Settings are pages under Settings: the user's own preferences under Account, and controls
	// for the whole business under Business. Each page renders with @/layouts/SettingsLayout.
	Settings() []SettingsSection
	// Runs are the module's background runs, for the monitoring page.
	Runs() []runs.Source
	// CustomFields are the module's record types the owner can add custom fields to.
	CustomFields() []fields.Entity
}

// Defaults gives a module every optional method, returning nothing.
type Defaults struct{}

func (Defaults) Permissions() []Permission       { return nil }
func (Defaults) Navigation() []NavItem           { return nil }
func (Defaults) PortalNavigation() []NavItem     { return nil }
func (Defaults) ClientTabs() []ClientTab         { return nil }
func (Defaults) InvoiceActions() []InvoiceAction { return nil }
func (Defaults) Tools() []tools.Tool             { return nil }
func (Defaults) Signals() []signals.Kind         { return nil }
func (Defaults) Events() []catalog.Kind          { return nil }
func (Defaults) Dashboard() []dashboard.Source   { return nil }
func (Defaults) Settings() []SettingsSection     { return nil }
func (Defaults) Runs() []runs.Source             { return nil }
func (Defaults) CustomFields() []fields.Entity   { return nil }

type Manifest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
}

type Permission struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type PermissionGroup struct {
	Name        string       `json:"name"`
	Permissions []Permission `json:"permissions"`
}

type NavItem struct {
	Label      string `json:"label"`
	Href       string `json:"href"`
	Permission string `json:"-"`
	// Badge is a count shown beside the label, such as unread messages. Check sets it.
	Badge int `json:"badge,omitzero"`
	// Check, when set, runs on each page for a user who holds Permission: it can hide the entry,
	// such as for a feature the owner turned off, and returns its badge. Keep it quick.
	Check func(ctx context.Context, user *models.User) (show bool, badge int, err error) `json:"-"`
}

type ClientTab struct {
	Label      string `json:"label"`
	Path       string `json:"path"`
	Permission string `json:"-"`
}

// Link is a tab or action with its path filled in.
type Link struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}

type InvoiceAction struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

type SettingsGroup string

const (
	Account  SettingsGroup = "account"
	Business SettingsGroup = "business"
)

type SettingsSection struct {
	Label       string        `json:"label"`
	Href        string        `json:"href"`
	Description string        `json:"description"`
	Group       SettingsGroup `json:"group"`
	// Permission is who may open the page. Business sections need one; account sections without
	// one show to everyone, client contacts included.
	Permission string `json:"-"`
	// StaffOnly keeps an account section only staff use, such as AI connections, from client
	// contacts.
	StaffOnly bool `json:"-"`
}

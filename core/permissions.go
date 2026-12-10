package core

import "tradehall/core/access"

// corePermissions are the permissions core itself checks. Modules declare theirs through their
// Permissions method.
func corePermissions() []Permission {
	return []Permission{
		{Key: "clients.view", Label: "View clients", Resource: "client"},
		{Key: "clients.manage", Label: "Add and edit clients", Resource: "client"},
		{Key: access.Users, Label: "Add, edit, and deactivate staff and client logins"},
		{Key: access.Impersonate, Label: "View the portal as a client contact, read-only (every session is logged)"},
		{Key: access.ImpersonateWrite, Label: "Switch from viewing to acting as a client contact, such as replying to a ticket for them (they still can't pay, sign, or accept anything)"},
		{Key: access.Roles, Label: "Create and edit roles (whoever holds this can grant any permission)"},
		{Key: access.Branding, Label: "Change the business name, logo, favicon, theme, and email look"},
		{Key: access.BrandingCode, Label: "Add custom HTML, CSS, and JavaScript to pages (runs in every visitor's browser, so grant only to owners)"},
		{Key: access.CustomFields, Label: "Add, change, and remove custom fields on clients and other records"},
		{Key: access.Updates, Label: "See which version is running and install updates"},
		{Key: access.Email, Label: "Set up how Tradehall sends email and read every email it sent (the mail server login can send as your business, so grant only to owners)"},
		{Key: access.Integrations, Label: "Connect and disconnect Stripe, Twilio, SendGrid, Claude, and other services (their keys can spend money and send as your business, so grant only to owners)"},
		{Key: access.Storage, Label: "Set up file storage and database backups, and download backups (they hold every record, so grant only to owners)"},
		{Key: access.AuditLog, Label: "Read the audit log of who changed settings, access, invoices, and contracts, and set how long it's kept"},
	}
}

func coreResources() []access.Resource {
	return []access.Resource{access.Clients}
}

func coreSettings() []SettingsSection {
	return []SettingsSection{
		{Label: "Profile", Href: "/settings/profile", Description: "Your name and email address.", Group: Account, Keywords: []string{"name", "email"}},
		{
			Label: "Sign-in and security", Href: "/settings/password", Description: "Change your password and sign out other devices.",
			Group: Account, Tab: "Password", Keywords: []string{"password", "sessions", "devices"},
		},
		{
			Label: "Two-factor", Href: "/settings/two-factor", Description: "Ask for a code from your phone when you sign in.",
			Group: Account, Parent: "/settings/password", Keywords: []string{"2fa", "mfa", "authenticator", "recovery codes"},
		},
		{
			Label: "Keyboard shortcuts", Href: "/settings/shortcuts", Description: "Jump around and start new work without the mouse. Change any key.",
			Group: Account, Keywords: []string{"keys", "hotkeys"},
		},
		{
			Label: "Users", Href: "/settings/users", Description: "Staff accounts and client portal logins.",
			Group: Team, Permission: access.Users, StaffOnly: true, Keywords: []string{"staff", "invite", "deactivate", "logins"},
		},
		{
			Label: "Portal views", Href: "/settings/impersonations",
			Description: "Every time staff viewed or acted as a client contact, why, and what they changed.",
			Group:       Team, Parent: "/settings/users", Permission: access.Users, StaffOnly: true,
			Keywords: []string{"impersonation", "view as", "audit"},
		},
		{
			Label: "Roles and permissions", Href: "/settings/roles", Description: "What each role is allowed to do.",
			Group: Team, Tab: "Roles", Permission: access.Roles, StaffOnly: true, Keywords: []string{"access", "grants", "assigned clients"},
		},
		{
			Label: "Portal access", Href: "/settings/portal-access",
			Description: "Which of a client's contacts can open invoices, tickets, and the rest of the portal.",
			Group:       Team, Parent: "/settings/roles", Permission: access.Roles, StaffOnly: true,
			Keywords: []string{"contacts", "billing contact", "primary contact", "sub-brands"},
		},
		{
			Label: "Check access", Href: "/settings/check-access",
			Description: "Whether someone can see or do something, and which grant decides it.",
			Group:       Team, Parent: "/settings/roles", Permission: access.Roles, StaffOnly: true,
			Keywords: []string{"why", "permission", "explain"},
		},
		{
			Label: "Branding", Href: "/settings/branding",
			Description: "Business name, logo, favicon, email look, and contact details clients see.",
			Group:       Workspace, Permission: access.Branding, StaffOnly: true,
			Keywords: []string{"logo", "favicon", "name", "white label", "support email", "phone"},
		},
		{
			Label: "Theme", Href: "/settings/branding/theme",
			Description: "Colours, fonts, corner radius, and light and dark mode.",
			Group:       Workspace, Parent: "/settings/branding", Permission: access.Branding, StaffOnly: true,
			Keywords: []string{"colors", "fonts", "dark mode", "tweakcn", "shadcn"},
		},
		{
			Label: "Custom code", Href: "/settings/branding/code",
			Description: "Your own HTML, CSS, and scripts on the portal and login pages.",
			Group:       Workspace, Parent: "/settings/branding", Permission: access.BrandingCode, StaffOnly: true,
			Keywords: []string{"html", "css", "javascript", "analytics"},
		},
		{
			Label: "Custom fields", Href: "/settings/custom-fields",
			Description: "Your own fields on clients, invoices, tickets, and other records.",
			Group:       Workspace, Permission: access.CustomFields, StaffOnly: true,
		},
		{
			Label: "Integrations", Href: "/settings/integrations",
			Description: "Connect Stripe, Twilio, SendGrid, and Claude. Tradehall checks each key and sets up the webhooks.",
			Group:       Connections, Permission: access.Integrations, StaffOnly: true,
			Keywords: []string{"api key", "webhook", "anthropic", "sms", "payments"},
		},
		{
			Label: "Email", Href: "/settings/email",
			Description: "Who Tradehall's email comes from, and an SMTP server if you don't use SendGrid.",
			Group:       Connections, Tab: "Sending", Permission: access.Email, StaffOnly: true,
			Keywords: []string{"smtp", "from address", "sender", "mail"},
		},
		{
			Label: "Sent email", Href: "/settings/sent-email",
			Description: "Every email Tradehall sent in the last 30 days, and a preview of each.",
			Group:       Connections, Parent: "/settings/email", Permission: access.Email, StaffOnly: true,
			Keywords: []string{"outbox", "delivered", "bounced", "log"},
		},
		{
			Label: "Files and backups", Href: "/settings/storage",
			Description: "Keep uploads in the storage volume or an S3-compatible bucket.",
			Group:       System, Tab: "File storage", Permission: access.Storage, StaffOnly: true,
			Keywords: []string{"file storage", "s3", "spaces", "bucket", "uploads"},
		},
		{
			Label: "Backups", Href: "/settings/backups",
			Description: "Scheduled database backups, how many to keep, and how to restore one.",
			Group:       System, Parent: "/settings/storage", Permission: access.Storage, StaffOnly: true,
			Keywords: []string{"restore", "database", "schedule"},
		},
		{
			Label: "Audit log", Href: "/settings/audit-log",
			Description: "Who changed settings, access, invoices, and contracts, from the web, an MCP client, or an agent.",
			Group:       System, Permission: access.AuditLog, StaffOnly: true,
			Keywords: []string{"audit", "history", "who changed", "security", "log", "retention"},
		},
		{
			Label: "About and updates", Href: "/settings/updates",
			Description: "The running version, new releases, and how to update.",
			Group:       System, Permission: access.Updates, StaffOnly: true,
			Keywords: []string{"version", "release", "upgrade", "modules"},
		},
	}
}

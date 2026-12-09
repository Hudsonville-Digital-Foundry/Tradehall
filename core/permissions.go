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
	}
}

func coreResources() []access.Resource {
	return []access.Resource{access.Clients}
}

func coreSettings() []SettingsSection {
	return []SettingsSection{
		{Label: "Profile", Href: "/settings/profile", Description: "Your name and email address.", Group: Account},
		{Label: "Password", Href: "/settings/password", Description: "Change your password and sign out other devices.", Group: Account},
		{Label: "Two-factor", Href: "/settings/two-factor", Description: "Ask for a code from your phone when you sign in.", Group: Account},
		{Label: "Keyboard shortcuts", Href: "/settings/shortcuts", Description: "Jump around and start new work without the mouse. Change any key.", Group: Account},
		{
			Label: "Users", Href: "/settings/users", Description: "Staff accounts and client portal logins.",
			Group: Business, Permission: access.Users, StaffOnly: true,
		},
		{
			Label: "Portal views", Href: "/settings/impersonations",
			Description: "Every time staff viewed or acted as a client contact, why, and what they changed.",
			Group:       Business, Permission: access.Users, StaffOnly: true,
		},
		{
			Label: "Roles and permissions", Href: "/settings/roles", Description: "What each role is allowed to do.",
			Group: Business, Permission: access.Roles, StaffOnly: true,
		},
		{
			Label: "Check access", Href: "/settings/check-access",
			Description: "Whether someone can see or do something, and which grant decides it.",
			Group:       Business, Permission: access.Roles, StaffOnly: true,
		},
		{
			Label: "Portal access", Href: "/settings/portal-access",
			Description: "Which of a client's contacts can open invoices, tickets, and the rest of the portal.",
			Group:       Business, Permission: access.Roles, StaffOnly: true,
		},
		{
			Label: "Branding", Href: "/settings/branding",
			Description: "Business name, logo, favicon, email look, and contact details clients see.",
			Group:       Business, Permission: access.Branding, StaffOnly: true,
		},
		{
			Label: "Theme", Href: "/settings/branding/theme",
			Description: "Colours, fonts, corner radius, and light and dark mode.",
			Group:       Business, Permission: access.Branding, StaffOnly: true,
		},
		{
			Label: "Custom code", Href: "/settings/branding/code",
			Description: "Your own HTML, CSS, and scripts on the portal and login pages.",
			Group:       Business, Permission: access.BrandingCode, StaffOnly: true,
		},
		{
			Label: "Custom fields", Href: "/settings/custom-fields",
			Description: "Your own fields on clients, invoices, tickets, and other records.",
			Group:       Business, Permission: access.CustomFields, StaffOnly: true,
		},
		{
			Label: "Integrations", Href: "/settings/integrations",
			Description: "Connect Stripe, Twilio, SendGrid, and Claude. Tradehall checks each key and sets up the webhooks.",
			Group:       Business, Permission: access.Integrations, StaffOnly: true,
		},
		{
			Label: "Email", Href: "/settings/email",
			Description: "Who Tradehall's email comes from, and an SMTP server if you don't use SendGrid.",
			Group:       Business, Permission: access.Email, StaffOnly: true,
		},
		{
			Label: "Sent email", Href: "/settings/sent-email",
			Description: "Every email Tradehall sent in the last 30 days, and a preview of each.",
			Group:       Business, Permission: access.Email, StaffOnly: true,
		},
		{
			Label: "File storage", Href: "/settings/storage",
			Description: "Keep uploads in the storage volume or an S3-compatible bucket.",
			Group:       Business, Permission: access.Storage, StaffOnly: true,
		},
		{
			Label: "Backups", Href: "/settings/backups",
			Description: "Scheduled database backups, how many to keep, and how to restore one.",
			Group:       Business, Permission: access.Storage, StaffOnly: true,
		},
		{
			Label: "About and updates", Href: "/settings/updates",
			Description: "The running version, new releases, and how to update.",
			Group:       Business, Permission: access.Updates, StaffOnly: true,
		},
	}
}

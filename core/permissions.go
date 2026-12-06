package core

import "tradehall/core/access"

// corePermissions are the permissions core itself checks. Modules declare theirs through their
// Permissions method.
func corePermissions() []Permission {
	return []Permission{
		{Key: "clients.view", Label: "View clients"},
		{Key: "clients.manage", Label: "Add and edit clients"},
		{Key: access.Users, Label: "Add, edit, and deactivate staff and client logins"},
		{Key: access.Roles, Label: "Create and edit roles (whoever holds this can grant any permission)"},
		{Key: access.Branding, Label: "Change the business name, logo, and colours"},
		{Key: access.Updates, Label: "See which version is running and when a new one is out"},
	}
}

func coreSettings() []SettingsSection {
	return []SettingsSection{
		{Label: "Profile", Href: "/settings/profile", Description: "Your name and email address.", Group: Account},
		{Label: "Password", Href: "/settings/password", Description: "Change your password and sign out other devices.", Group: Account},
		{
			Label: "Users", Href: "/settings/users", Description: "Staff accounts and client portal logins.",
			Group: Business, Permission: access.Users, StaffOnly: true,
		},
		{
			Label: "Roles and permissions", Href: "/settings/roles", Description: "What each role is allowed to do.",
			Group: Business, Permission: access.Roles, StaffOnly: true,
		},
		{
			Label: "Branding", Href: "/settings/branding",
			Description: "Business name, logo, colour, and contact details clients see.",
			Group:       Business, Permission: access.Branding, StaffOnly: true,
		},
		{
			Label: "About and updates", Href: "/settings/updates",
			Description: "The running version, new releases, and how to update.",
			Group:       Business, Permission: access.Updates, StaffOnly: true,
		},
	}
}

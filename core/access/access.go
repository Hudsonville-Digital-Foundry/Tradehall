// Package access holds the permission checks shared by core and every module.
//
// Modules declare permission keys such as invoicing.invoices.manage. Accounts group them into
// roles, and a role holding * may do everything.
package access

import (
	"context"
	"net/http"

	"go.laravel.com/web"

	"tradehall/core/models"
)

const (
	Everything = models.EveryPermission
	Users      = "users.manage"
	Roles      = "roles.manage"
	Branding   = "branding.manage"
	// BrandingCode adds HTML and scripts every visitor runs, staff included, so it is as powerful
	// as holding every permission.
	BrandingCode = "branding.code"
	Updates      = "system.updates"
	// Storage covers file storage and database backups. A backup holds every record, so whoever
	// can download one can read everything.
	Storage = "system.storage"
	// Email covers how Tradehall sends email. The mail server's password can send as the
	// business, so it's for owners.
	Email = "system.email"
	// Integrations connects outside services, such as Stripe and Twilio, whose keys can spend the
	// business's money and send as it, so it's for owners.
	Integrations = "system.integrations"
	// CustomFields adds, changes, and removes the custom fields on every record type.
	CustomFields = "custom_fields.manage"
	// Impersonate lets staff view the portal as a client contact, read-only.
	Impersonate = "users.impersonate"
	// ImpersonateWrite also lets them switch to acting as the contact, short of paying, signing,
	// accepting, or changing the contact's sign-in.
	ImpersonateWrite = "users.impersonate.write"
	// AuditLog reads the log of sensitive changes and sets how long it's kept.
	AuditLog = "system.audit"
)

// Authorize fails with a 403 unless the user holds the permission.
func Authorize(ctx context.Context, user *models.User, permission string) error {
	allowed, err := user.Can(ctx, permission)
	if err != nil {
		return err
	}
	if !allowed {
		return &web.Error{Status: http.StatusForbidden}
	}

	return nil
}

// AuthorizeClient fails with a 404 unless the user may see the client's records: staff need the
// permission, and a client's own contacts always see their client.
func AuthorizeClient(ctx context.Context, user *models.User, clientID int64, permission string) error {
	if user.BelongsToClient(clientID) {
		return nil
	}

	if user.IsStaff() {
		allowed, err := Allows(ctx, user, permission, Record{"id": clientID, "client_id": clientID})
		if err != nil {
			return err
		}
		if allowed {
			return nil
		}
	}

	return &web.Error{Status: http.StatusNotFound}
}

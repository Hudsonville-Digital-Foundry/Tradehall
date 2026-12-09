package access

import (
	"context"
	"slices"

	"go.laravel.com/model"

	"tradehall/core/models"
)

// Clients is a client business, for conditions on clients.view and clients.manage. A client is its
// own client_id, so the same condition can cover clients and every module's records.
var Clients = Resource{
	Type:    "client",
	Columns: map[string]string{"id": "id", "client_id": "id", "parent_id": "parent_id"},
}

// ClientOwned is any record with a client_id column, such as a client's contacts or timeline,
// for a list narrowed by a client permission. Conditions on anything but client_id fail closed.
var ClientOwned = Resource{Type: "client_record", Columns: map[string]string{"client_id": "client_id"}}

// Scope presets, the narrowings the Roles page offers for a permission on a resource with a
// client_id. A grant whose conditions match no preset is Custom, and the Roles page leaves it be.
const (
	AllRecords      = "all"
	AssignedClients = "assigned"
	Custom          = "custom"
)

var presets = map[string][]models.Condition{
	AllRecords:      nil,
	AssignedClients: {{Attribute: "record.client_id", Op: In, Value: "$subject.assigned_client_ids"}},
}

// PresetConditions are the conditions a preset stands for, and false for one that isn't offered.
func PresetConditions(preset string) ([]models.Condition, bool) {
	conditions, ok := presets[preset]

	return slices.Clone(conditions), ok
}

// PresetOf names the preset the conditions match, or Custom.
func PresetOf(conditions []models.Condition) string {
	if len(conditions) == 0 {
		return AllRecords
	}
	for name, preset := range presets {
		if slices.EqualFunc(conditions, preset, func(a, b models.Condition) bool {
			return a.Attribute == b.Attribute && a.Op == b.Op && same(a.Value, b.Value)
		}) {
			return name
		}
	}

	return Custom
}

// ClientRecord is what conditions read about a client.
func ClientRecord(client models.Client) Record {
	record := Record{"id": client.ID, "client_id": client.ID, "parent_id": nil}
	if client.ParentID != nil {
		record["parent_id"] = *client.ParentID
	}

	return record
}

// AuthorizeClientRecord fails with a 404 unless the user may use the permission on the client.
// Use it for staff pages and tools; AuthorizeClient also lets a client's own contacts in.
func AuthorizeClientRecord(ctx context.Context, user *models.User, client models.Client, permission string) error {
	return AuthorizeRecord(ctx, user, permission, ClientRecord(client))
}

// ScopeClients narrows a client query to those the user may use the permission on.
func ScopeClients(ctx context.Context, user *models.User, permission string) (func(*model.Builder[models.Client]) *model.Builder[models.Client], error) {
	return Scope[models.Client](ctx, user, permission, Clients)
}

// MayUseForClient says whether the user may use the permission on new work for the client, such as
// opening a ticket or issuing an invoice: their grants for it reach that client_id.
func MayUseForClient(ctx context.Context, user *models.User, permission string, clientID int64) (bool, error) {
	return Allows(ctx, user, permission, Record{"id": clientID, "client_id": clientID})
}

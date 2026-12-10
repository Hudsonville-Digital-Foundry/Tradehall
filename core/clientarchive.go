package core

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/activity"
	"tradehall/core/audit"
	"tradehall/core/catalog"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// ArchiveClient archives a client that's no longer active, with any of its sub-brands that aren't
// archived yet. Archived clients leave the clients list and the client choices on new records;
// their records, history, and portal sign-ins stay.
func ArchiveClient(ctx context.Context, actor *models.User, client *models.Client) error {
	if client.ArchivedAt != nil {
		return nil
	}
	now := time.Now().UTC().Truncate(time.Second)
	_, err := db.Table("clients").
		WhereGroup(func(q *db.Query) *db.Query { return q.WhereEq("id", client.ID).OrWhereEq("parent_id", client.ID) }).
		WhereNull("archived_at").
		Update(ctx, db.Values{"archived_at": now, "updated_at": now})
	if err != nil {
		return err
	}
	client.ArchivedAt = &now

	return archiveNoted(ctx, actor, *client, "core.client_archived", "Archived the client")
}

// RestoreClient brings an archived client back, with the sub-brands archived along with it.
func RestoreClient(ctx context.Context, actor *models.User, client *models.Client) error {
	if client.ArchivedAt == nil {
		return nil
	}
	now := time.Now().UTC()
	_, err := db.Table("clients").
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereEq("id", client.ID).OrWhereGroup(func(q *db.Query) *db.Query {
				return q.WhereEq("parent_id", client.ID).WhereEq("archived_at", *client.ArchivedAt)
			})
		}).
		Update(ctx, db.Values{"archived_at": nil, "updated_at": now})
	if err != nil {
		return err
	}
	client.ArchivedAt = nil

	return archiveNoted(ctx, actor, *client, "core.client_restored", "Restored the client from the archive")
}

func archiveNoted(ctx context.Context, actor *models.User, client models.Client, event, description string) error {
	var actorID *int64
	if actor != nil {
		actorID = &actor.ID
	}
	if _, err := activity.Record(ctx, activity.Entry{ClientID: client.ID, UserID: actorID, Module: "core", Description: description}); err != nil {
		return err
	}
	action, verb := "client.archived", "Archived "
	if event == "core.client_restored" {
		action, verb = "client.restored", "Restored "
	}
	err := audit.Record(ctx, audit.Change{
		Action: action, Summary: verb + client.Name, ClientID: &client.ID, Subject: "client", SubjectID: client.ID, Actor: actor,
	})
	if err != nil {
		return err
	}

	return catalog.Publish(ctx, event, &client.ID, map[string]any{"client": client})
}

func archiveTools() []tools.Tool {
	return []tools.Tool{
		{
			Name: "clients_archive", Module: "core", Title: "Archive a client",
			Description: "Archive a client that's no longer active, such as one that stopped using the business. " +
				"Its sub-brands are archived with it. Archived clients leave the clients list and the client " +
				"choices on new records; their records, history, and portal sign-ins stay, and clients_restore " +
				"brings them back. Confirm with the user first.",
			Schema:     tools.ClientIDSchema(),
			Permission: "clients.manage", Effect: tools.Write, Run: archiveClient,
		},
		{
			Name: "clients_restore", Module: "core", Title: "Restore an archived client",
			Description: "Bring an archived client back to the clients list, with the sub-brands archived along with it.",
			Schema:      tools.ClientIDSchema(),
			Permission:  "clients.manage", Effect: tools.Write, Run: restoreClient,
		},
	}
}

func archiveClient(ctx context.Context, call tools.Invocation) (any, error) {
	return changeArchive(ctx, call, ArchiveClient)
}

func restoreClient(ctx context.Context, call tools.Invocation) (any, error) {
	return changeArchive(ctx, call, RestoreClient)
}

func changeArchive(ctx context.Context, call tools.Invocation, change func(context.Context, *models.User, *models.Client) error) (any, error) {
	input, err := tools.Input[ClientID](call)
	if err != nil {
		return nil, err
	}
	client, err := ToolClient(ctx, call.User, input.ClientID, "clients.manage")
	if err != nil {
		return nil, err
	}
	if err := change(ctx, call.User, &client); err != nil {
		return nil, err
	}
	client, err = model.Find[models.Client](ctx, client.ID)
	if err != nil {
		return nil, err
	}

	return map[string]any{"client": client}, nil
}

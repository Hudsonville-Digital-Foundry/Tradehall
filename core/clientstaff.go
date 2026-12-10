package core

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/access"
	"tradehall/core/activity"
	"tradehall/core/audit"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// AssignedPerson is a staff member assigned to a client.
type AssignedPerson struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Agent bool   `json:"agent"`
}

// ClientStaff lists who is assigned to a client.
func ClientStaff(ctx context.Context, clientID int64) ([]AssignedPerson, error) {
	users, err := models.AssignedStaff(ctx, clientID)
	if err != nil {
		return nil, err
	}
	people := []AssignedPerson{}
	for _, user := range users {
		people = append(people, AssignedPerson{ID: user.ID, Name: user.Name, Agent: user.IsServiceAccount()})
	}

	return people, nil
}

// AssignableStaff are the active staff accounts, agents included, that can be assigned to a client.
func AssignableStaff(ctx context.Context) ([]AssignedPerson, error) {
	users, err := model.Query[models.User]().WhereNull("client_id").WhereNull("deactivated_at").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	people := []AssignedPerson{}
	for _, user := range users {
		people = append(people, AssignedPerson{ID: user.ID, Name: user.Name, Agent: user.IsServiceAccount()})
	}

	return people, nil
}

// SetClientStaff makes userIDs the staff assigned to the client, and notes the change on its
// timeline. It returns a problem to show when one of them isn't an active staff account.
func SetClientStaff(ctx context.Context, actor *models.User, client models.Client, userIDs []int64) (string, error) {
	userIDs = slices.Compact(slices.Sorted(slices.Values(userIDs)))
	people := []models.User{}
	if len(userIDs) > 0 {
		var err error
		people, err = model.Query[models.User]().WhereIn("id", userIDs).WhereNull("client_id").WhereNull("deactivated_at").
			OrderBy("name").Get(ctx)
		if err != nil {
			return "", err
		}
		if len(people) != len(userIDs) {
			return "Only active staff accounts can be assigned to a client.", nil
		}
	}

	current, err := model.Query[models.ClientStaff]().WhereEq("client_id", client.ID).Pluck[int64](ctx, "user_id")
	if err != nil {
		return "", err
	}
	slices.Sort(current)
	if slices.Equal(current, userIDs) {
		return "", nil
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		removing := model.Query[models.ClientStaff]().WhereEq("client_id", client.ID)
		if len(userIDs) > 0 {
			removing = removing.WhereNotIn("user_id", userIDs)
		}
		if _, err := removing.Delete(ctx); err != nil {
			return err
		}
		for _, id := range userIDs {
			if slices.Contains(current, id) {
				continue
			}
			if err := model.Create(ctx, &models.ClientStaff{ClientID: client.ID, UserID: id}); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return "", err
	}

	names := []string{}
	for _, person := range people {
		names = append(names, person.Name)
	}
	description := "Removed everyone assigned"
	if len(names) > 0 {
		description = "Assigned " + strings.Join(names, ", ")
	}
	var actorID *int64
	if actor != nil {
		actorID = &actor.ID
	}
	if _, err = activity.Record(ctx, activity.Entry{ClientID: client.ID, UserID: actorID, Module: "core", Description: description}); err != nil {
		return "", err
	}

	return "", audit.Record(ctx, audit.Change{
		Action: "client.staff_assigned", Summary: description + " to " + client.Name, ClientID: &client.ID,
		Subject: "client", SubjectID: client.ID, Actor: actor,
		Details: map[string]any{"from_user_ids": current, "to_user_ids": userIDs},
	})
}

// AssignCreator assigns a new client to the staff member who added it when they couldn't see it
// otherwise, so someone limited to their assigned clients doesn't lose what they just made.
func AssignCreator(ctx context.Context, user *models.User, client models.Client) error {
	if user == nil || !user.IsStaff() {
		return nil
	}
	sees, err := access.Allows(ctx, user, "clients.view", access.ClientRecord(client))
	if err != nil || sees {
		return err
	}

	return model.Create(ctx, &models.ClientStaff{ClientID: client.ID, UserID: user.ID})
}

func clientStaffTools() []tools.Tool {
	return []tools.Tool{{
		Name: "clients_assign_staff", Module: "core", Title: "Assign staff to a client",
		Description: "Set who on staff is assigned to a client, replacing the current list (pass an empty list to " +
			"unassign everyone). Assigning a client covers its sub-brands. Roles limited to \"Assigned clients\" " +
			"only reach the clients their people are assigned to. user_ids come from users_list.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"client_id": map[string]any{"type": "integer"},
				"user_ids":  map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
			},
			"required": []string{"client_id", "user_ids"},
		},
		Permission: "clients.manage",
		Effect:     tools.Write,
		Run:        assignStaff,
	}}
}

type staffAssignment struct {
	ClientID int64   `json:"client_id"`
	UserIDs  []int64 `json:"user_ids"`
}

func assignStaff(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[staffAssignment](call)
	if err != nil {
		return nil, err
	}
	client, err := ToolClient(ctx, call.User, input.ClientID, "clients.manage")
	if err != nil {
		return nil, err
	}
	problem, err := SetClientStaff(ctx, call.User, client, input.UserIDs)
	if err != nil {
		return nil, err
	}
	if problem != "" {
		return nil, tools.InvalidInput(problem)
	}
	staff, err := ClientStaff(ctx, client.ID)
	if err != nil {
		return nil, err
	}

	return map[string]any{"client_id": client.ID, "assigned_staff": staff}, nil
}

// ToolClient loads a client for a tool, as not found when the caller's grants don't reach it.
func ToolClient(ctx context.Context, user *models.User, clientID int64, permission string) (models.Client, error) {
	client, err := model.Find[models.Client](ctx, clientID)
	if db.IsNotFound(err) {
		return client, tools.NotFound("client")
	}
	if err != nil {
		return client, err
	}
	if user != nil {
		allowed, err := access.Allows(ctx, user, permission, access.ClientRecord(client))
		if err != nil {
			return client, err
		}
		if !allowed {
			return client, tools.NotFound("client")
		}
	}

	return client, nil
}

// AssignedClients lists the clients a staff account is assigned to, by name, without the
// sub-brands an assignment covers.
func AssignedClients(ctx context.Context, user models.User) ([]models.Client, error) {
	ids, err := model.Query[models.ClientStaff]().WhereEq("user_id", user.ID).Pluck[int64](ctx, "client_id")
	if err != nil || len(ids) == 0 {
		return []models.Client{}, err
	}

	return model.Query[models.Client]().WhereIn("id", ids).OrderBy("name").Get(ctx)
}

// SetAssignedClients makes clientIDs the clients a staff account is assigned to, and notes each
// change on the client's timeline. It returns a problem to show when one of them isn't a client.
func SetAssignedClients(ctx context.Context, actor *models.User, user models.User, clientIDs []int64) (string, error) {
	if !user.IsStaff() {
		return "Only staff accounts can be assigned to clients.", nil
	}
	clientIDs = slices.Compact(slices.Sorted(slices.Values(clientIDs)))
	if len(clientIDs) > 0 {
		found, err := model.Query[models.Client]().WhereIn("id", clientIDs).Count(ctx)
		if err != nil {
			return "", err
		}
		if int(found) != len(clientIDs) {
			return "One of the clients doesn't exist.", nil
		}
	}

	current, err := model.Query[models.ClientStaff]().WhereEq("user_id", user.ID).Pluck[int64](ctx, "client_id")
	if err != nil {
		return "", err
	}

	var actorID *int64
	if actor != nil {
		actorID = &actor.ID
	}

	return "", db.Transaction(ctx, func(ctx context.Context) error {
		for _, id := range current {
			if slices.Contains(clientIDs, id) {
				continue
			}
			if _, err := model.Query[models.ClientStaff]().WhereEq("user_id", user.ID).WhereEq("client_id", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := activity.Record(ctx, activity.Entry{ClientID: id, UserID: actorID, Module: "core", Description: "Unassigned " + user.Name}); err != nil {
				return err
			}
		}
		for _, id := range clientIDs {
			if slices.Contains(current, id) {
				continue
			}
			if err := model.Create(ctx, &models.ClientStaff{ClientID: id, UserID: user.ID}); err != nil {
				return err
			}
			if _, err := activity.Record(ctx, activity.Entry{ClientID: id, UserID: actorID, Module: "core", Description: "Assigned " + user.Name}); err != nil {
				return err
			}
		}
		slices.Sort(current)
		if slices.Equal(current, clientIDs) {
			return nil
		}

		return audit.Record(ctx, audit.Change{
			Action: "user.clients_assigned", Summary: "Changed the clients " + user.Name + " is assigned to",
			Subject: "user", SubjectID: user.ID, Actor: actor,
			Details: map[string]any{"from_client_ids": current, "to_client_ids": clientIDs},
		})
	})
}

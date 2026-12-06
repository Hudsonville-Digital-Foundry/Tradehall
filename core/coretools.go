package core

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/activity"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// coreTools are core's own tools: finding, reading, and adding clients.
func coreTools() []tools.Tool {
	return []tools.Tool{
		{
			Name: "clients_search", Module: "core", Title: "Search clients",
			Description: "Find clients by part of their name, email, or phone. Returns up to 25 matches with their " +
				"IDs. Leave the query out to list clients alphabetically.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Part of a name, email address, or phone number."},
					"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
				},
			},
			Permission: "clients.view",
			Effect:     tools.Read,
			Run:        searchClients,
		},
		{
			Name: "clients_get", Module: "core", Title: "Get a client",
			Description: "A client's details, their portal contacts, and their 20 most recent activities from every module.",
			Schema:      tools.ClientIDSchema(),
			Permission:  "clients.view",
			Effect:      tools.Read,
			Run:         getClient,
		},
		{
			Name: "clients_create", Module: "core", Title: "Add a client",
			Description: "Add a new client business. Search first so you don't add one that already exists.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":  map[string]any{"type": "string"},
					"email": map[string]any{"type": "string"},
					"phone": map[string]any{"type": "string"},
					"notes": map[string]any{"type": "string"},
				},
				"required": []string{"name"},
			},
			Permission: "clients.manage",
			Effect:     tools.Write,
			Run:        addClient,
		},
	}
}

type clientSearch struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

func searchClients(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[clientSearch](call)
	if err != nil {
		return nil, err
	}

	limit := input.Limit
	if limit <= 0 {
		limit = 25
	}

	query := model.Query[models.Client]().OrderBy("name").Limit(min(limit, 100))
	if term := strings.TrimSpace(input.Query); term != "" {
		pattern := "%" + term + "%"
		query = query.WhereGroup(func(q *model.Builder[models.Client]) *model.Builder[models.Client] {
			return q.WhereLike("name", pattern, false).OrWhereLike("email", pattern, false).OrWhereLike("phone", pattern, false)
		})
	}

	clients, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"clients": clients}, nil
}

// ClientID is the input of a tool that takes only a client's ID.
type ClientID struct {
	ClientID int64 `json:"client_id"`
}

func getClient(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[ClientID](call)
	if err != nil {
		return nil, err
	}

	client, err := model.Find[models.Client](ctx, input.ClientID)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("client")
	}
	if err != nil {
		return nil, err
	}

	contacts, err := model.Query[models.User]().WhereEq("client_id", client.ID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	activities, err := activity.Recent(ctx, client.ID, 20)
	if err != nil {
		return nil, err
	}

	return map[string]any{"client": client, "contacts": contacts, "recent_activity": activities}, nil
}

type newClient struct {
	Name  string  `json:"name"`
	Email *string `json:"email"`
	Phone *string `json:"phone"`
	Notes *string `json:"notes"`
}

func addClient(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[newClient](call)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(input.Name) == "" {
		return nil, tools.InvalidInput("A client needs a name.")
	}

	client := models.Client{Name: strings.TrimSpace(input.Name), Email: input.Email, Phone: input.Phone, Notes: input.Notes}
	if err := model.Create(ctx, &client); err != nil {
		return nil, err
	}

	return map[string]any{"client": client}, nil
}

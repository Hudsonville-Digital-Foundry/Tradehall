package core

import (
	"context"
	"log/slog"

	"go.laravel.com/model"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// staffTools tell an assistant who it works with and which outside services are connected.
func staffTools() []tools.Tool {
	return []tools.Tool{
		{
			Name: "users_list", Module: "core", Title: "List staff",
			Description: "Active staff accounts with their user IDs, emails, and roles, for assigning tickets and " +
				"tasks. Agents' own accounts are marked agent; sso_linked says the person signs in through single sign-on.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{}},
			Effect: tools.Read,
			Run:    listStaff,
		},
		{
			Name: "integrations_list", Module: "core", Title: "List integrations",
			Description: "The outside services on Settings > Integrations (such as Stripe, Twilio, SendGrid, and " +
				"Claude): whether each is connected, the account, whether the environment sets it, and its most " +
				"recent connect, test, or disconnect. Keys and secrets are never shown.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: access.Integrations,
			Effect:     tools.Read,
			Run:        listIntegrations,
		},
	}
}

func listStaff(ctx context.Context, _ tools.Invocation) (any, error) {
	users, err := model.Query[models.User]().With("role").WhereNull("client_id").WhereNull("deactivated_at").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	staff := []map[string]any{}
	for _, user := range users {
		row := map[string]any{"id": user.ID, "name": user.Name, "email": user.Email, "agent": user.IsServiceAccount(), "sso_linked": user.SSOSubject != nil}
		if user.Role != nil {
			row["role"] = user.Role.Name
		}
		staff = append(staff, row)
	}

	return map[string]any{"staff": staff}, nil
}

func listIntegrations(ctx context.Context, call tools.Invocation) (any, error) {
	available, err := RegistryFrom(ctx).IntegrationsFor(ctx, call.User)
	if err != nil {
		return nil, err
	}

	listed := []map[string]any{}
	for _, integration := range available {
		row := map[string]any{"key": integration.Key, "name": integration.Name, "summary": integration.Summary}
		status, err := integration.Status(ctx)
		if err != nil {
			slog.WarnContext(ctx, "couldn't read an integration's status", "integration", integration.Key, "error", err)
			row["error"] = err.Error()
		}
		row["connected"], row["from_env"], row["account"], row["facts"] = status.Connected, status.FromEnv, status.Account, status.Facts
		listed = append(listed, row)
	}

	return map[string]any{"integrations": listed}, nil
}

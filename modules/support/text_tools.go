package support

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/tools"
)

// textTools let an assistant triage texts from numbers no contact has, as the Texts page does.
func textTools() []tools.Tool {
	textID := map[string]any{"type": "integer"}

	return []tools.Tool{
		{
			Name: "support_list_texts", Module: "support", Title: "List text messages",
			Description: "Texts waiting in triage (from a number no contact has, or one several clients share), oldest " +
				"first, and the most recent texts in and out with the ticket each went to. Use support_assign_text " +
				"or support_dismiss_text on a waiting one.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"waiting_only": map[string]any{"type": "boolean", "default": false},
					"limit":        map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "description": "Recent texts to include. Defaults to 25."},
				},
			},
			Permission: manageTickets, Effect: tools.Read, Run: listTextsTool,
		},
		{
			Name: "support_assign_text", Module: "support", Title: "Say who sent a text",
			Description: "Assign a waiting text to the contact who sent it, or add them as a new contact (name) at a " +
				"client. The number is saved on the contact, and their waiting texts go on a ticket. A new ticket " +
				"texts them a confirmation, so be sure of the sender first.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text_id":    textID,
					"contact_id": map[string]any{"type": "integer", "description": "An existing contact, from clients_get."},
					"client_id":  map[string]any{"type": "integer", "description": "With name, adds a new contact at this client."},
					"name":       map[string]any{"type": "string"},
				},
				"required": []string{"text_id"},
			},
			Permission: manageTickets, Effect: tools.Write, Run: assignTextTool,
		},
		{
			Name: "support_dismiss_text", Module: "support", Title: "Dismiss a text",
			Description: "Set aside a waiting text, such as spam or a wrong number, without opening a ticket.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"text_id": textID},
				"required":   []string{"text_id"},
			},
			Permission: manageTickets, Effect: tools.Write, Run: dismissTextTool,
		},
	}
}

type textsFilter struct {
	WaitingOnly bool `json:"waiting_only"`
	Limit       *int `json:"limit"`
}

func listTextsTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[textsFilter](call)
	if err != nil {
		return nil, err
	}

	waiting, err := model.Query[TextMessage]().WhereEq("outcome", Triage).WhereNull("resolved_at").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	result := map[string]any{"waiting": withFormattedPhones(waiting)}
	if input.WaitingOnly {
		return result, nil
	}

	limit := 25
	if input.Limit != nil {
		limit = min(max(*input.Limit, 1), 100)
	}
	recent, err := model.Query[TextMessage]().With("contact").
		WhereRaw("(outcome <> ? or resolved_at is not null)", Triage).
		OrderByDesc("id").Limit(limit).Get(ctx)
	if err != nil {
		return nil, err
	}
	result["recent"] = withFormattedPhones(recent)

	return result, nil
}

type textAssignment struct {
	TextID         int64 `json:"text_id"`
	TextAssignment `json:",inline"`
}

func waitingText(ctx context.Context, id int64) (TextMessage, error) {
	text, err := model.Find[TextMessage](ctx, id)
	if db.IsNotFound(err) {
		return text, tools.NotFound("text")
	} else if err != nil {
		return text, err
	}
	if text.Outcome != Triage || text.ResolvedAt != nil {
		return text, tools.InvalidInput("That text isn't waiting in triage.")
	}

	return text, nil
}

func assignTextTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[textAssignment](call)
	if err != nil {
		return nil, err
	}
	text, err := waitingText(ctx, input.TextID)
	if err != nil {
		return nil, err
	}

	switch {
	case input.ContactID != nil:
		if _, err := model.Find[models.ClientContact](ctx, *input.ContactID); db.IsNotFound(err) {
			return nil, tools.NotFound("contact")
		} else if err != nil {
			return nil, err
		}
	case input.ClientID != nil && strings.TrimSpace(input.Name) != "":
		if _, err := model.Find[models.Client](ctx, *input.ClientID); db.IsNotFound(err) {
			return nil, tools.NotFound("client")
		} else if err != nil {
			return nil, err
		}
		input.Name = strings.TrimSpace(input.Name)
	default:
		return nil, tools.InvalidInput("Give contact_id, or client_id and name for a new contact.")
	}

	contact, err := AssignText(ctx, text, input.TextAssignment, call.User)
	if err != nil {
		return nil, err
	}
	assigned, err := model.Find[TextMessage](ctx, text.ID)
	if err != nil {
		return nil, err
	}

	return map[string]any{"contact": contact, "text": assigned}, nil
}

type textID struct {
	TextID int64 `json:"text_id"`
}

func dismissTextTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[textID](call)
	if err != nil {
		return nil, err
	}
	text, err := waitingText(ctx, input.TextID)
	if err != nil {
		return nil, err
	}
	if err := DismissText(ctx, text, call.User); err != nil {
		return nil, err
	}

	return map[string]any{"dismissed": text.ID}, nil
}

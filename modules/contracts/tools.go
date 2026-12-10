package contracts

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/branding"
	"tradehall/core/mailers"
	"tradehall/core/models"
	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	object := func(properties map[string]any, required ...string) map[string]any {
		schema := map[string]any{"type": "object", "properties": properties}
		if len(required) > 0 {
			schema["required"] = required
		}

		return schema
	}
	id := map[string]any{"type": "integer"}

	return []tools.Tool{
		{
			Name: "contracts_list", Module: "contracts", Title: "List contracts",
			Description: "List contracts, newest first, with their status: draft (not sent yet), sent (waiting on the " +
				"client's signature), signed, declined, or withdrawn.",
			Schema:     object(map[string]any{"client_id": id, "status": map[string]any{"type": "string", "enum": []string{"draft", "sent", "signed", "declined", "withdrawn"}}}),
			Permission: viewContracts, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "contracts_get", Module: "contracts", Title: "Get a contract",
			Description: "One contract with its full Markdown text and, once signed, the signing record: the name the " +
				"signer typed, when, their IP address, and the SHA-256 of the text they signed. " +
				"Its emails say when it was emailed, to whom, whether it arrived, and, with open and click tracking on, " +
				"when it was first opened and clicked (opens in machine_opens were Apple Mail's privacy protection, not a person reading).",
			Schema:     object(map[string]any{"contract_id": id}, "contract_id"),
			Permission: viewContracts, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "contracts_list_templates", Module: "contracts", Title: "List contract templates",
			Description: "The business's reusable contract templates, with their Markdown text. {client}, {business}, " +
				"and {date} in a template are filled in when a contract starts from it.",
			Schema:     object(map[string]any{}),
			Permission: manageContracts, Effect: tools.Read, Run: listTemplatesTool,
		},
		{
			Name: "contracts_draft", Module: "contracts", Title: "Draft a contract",
			Description: "Save a draft contract for a client, from a template or from Markdown you write. A draft isn't " +
				"sent: staff review it first, or send it with contracts_send.",
			Schema: object(map[string]any{
				"client_id":   id,
				"title":       map[string]any{"type": "string"},
				"template_id": map[string]any{"type": "integer", "description": "Start from this template. Leave out body."},
				"body":        map[string]any{"type": "string", "description": "The contract in Markdown."},
			}, "client_id", "title"),
			Permission: manageContracts, Effect: tools.Write, Run: draftTool,
		},
		{
			Name: "contracts_send", Module: "contracts", Title: "Send a contract for signature",
			Description: "Send a draft contract to the client, who is emailed a link to sign it in the portal. Its text " +
				"can't change after this, so confirm it first.",
			Schema:     object(map[string]any{"contract_id": id}, "contract_id"),
			Permission: manageContracts, Effect: tools.Write, Run: sendTool,
		},
		{
			Name: "contracts_update", Module: "contracts", Title: "Change a draft contract",
			Description: "Change a draft contract's title or Markdown text. Leave out what shouldn't change. Only a " +
				"draft can change; a sent contract's text is fixed.",
			Schema: object(map[string]any{
				"contract_id": id,
				"title":       map[string]any{"type": "string"},
				"body":        map[string]any{"type": "string", "description": "The full contract in Markdown."},
			}, "contract_id"),
			Permission: manageContracts, Effect: tools.Write, Run: updateTool,
		},
		{
			Name: "contracts_withdraw", Module: "contracts", Title: "Withdraw a contract",
			Description: "Take back a sent contract the client hasn't signed. They can no longer sign it.",
			Schema:      object(map[string]any{"contract_id": id}, "contract_id"),
			Permission:  manageContracts, Effect: tools.Write, Run: withdrawTool,
		},
	}
}

type filter struct {
	ClientID *int64  `json:"client_id"`
	Status   *string `json:"status"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[filter](call)
	if err != nil {
		return nil, err
	}

	visible, err := visibleContracts(ctx, call.User, viewContracts)
	if err != nil {
		return nil, err
	}
	query := model.Query[Contract]().Scope(visible).With("client").OrderByDesc("id").Limit(50)
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.Status != nil {
		query = query.WhereEq("status", *input.Status)
	}
	contracts, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	for i := range contracts {
		contracts[i].Body = ""
	}

	return map[string]any{"contracts": contracts}, nil
}

type lookup struct {
	ContractID int64 `json:"contract_id"`
}

func find(ctx context.Context, call tools.Invocation, permission string) (Contract, error) {
	input, err := tools.Input[lookup](call)
	if err != nil {
		return Contract{}, err
	}

	return toolContract(ctx, call.User, input.ContractID, permission)
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	contract, err := find(ctx, call, viewContracts)
	if err != nil {
		return nil, err
	}

	emails, err := mailers.ActivityFor(ctx, Tracked, contract.ID)
	if err != nil {
		return nil, err
	}

	return map[string]any{"contract": contract, "intact": contract.Intact(), "emails": emails}, nil
}

func listTemplatesTool(ctx context.Context, _ tools.Invocation) (any, error) {
	templates, err := model.Query[Template]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"templates": templates}, nil
}

type draftRequest struct {
	ClientID   int64   `json:"client_id"`
	Title      string  `json:"title"`
	TemplateID *int64  `json:"template_id"`
	Body       *string `json:"body"`
}

func draftTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[draftRequest](call)
	if err != nil {
		return nil, err
	}

	client, err := model.Find[models.Client](ctx, input.ClientID)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("client")
	} else if err != nil {
		return nil, err
	}
	if allowed, err := mayWriteFor(ctx, call.User, client.ID); err != nil {
		return nil, err
	} else if !allowed {
		return nil, tools.NotFound("client")
	}
	if strings.TrimSpace(input.Title) == "" {
		return nil, tools.InvalidInput("title is required.")
	}

	var body string
	switch {
	case input.TemplateID != nil:
		template, err := model.Find[Template](ctx, *input.TemplateID)
		if db.IsNotFound(err) {
			return nil, tools.NotFound("template")
		} else if err != nil {
			return nil, err
		}
		brand, err := branding.Current(ctx)
		if err != nil {
			return nil, err
		}
		body = Fill(template.Body, client, brand.Name, date.Today(ctx))
	case input.Body != nil && strings.TrimSpace(*input.Body) != "":
		body = *input.Body
	default:
		return nil, tools.InvalidInput("Give either template_id or body.")
	}

	contract, err := CreateDraft(ctx, client.ID, strings.TrimSpace(input.Title), body)
	if err != nil {
		return nil, err
	}

	return map[string]any{"contract": contract}, nil
}

func sendTool(ctx context.Context, call tools.Invocation) (any, error) {
	contract, err := find(ctx, call, manageContracts)
	if err != nil {
		return nil, err
	}
	if contract.Status != Draft {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: contract.Number + " is " + string(contract.Status) + ", and only a draft can be sent."}
	}
	if err := Send(ctx, &contract, call.User, true); err != nil {
		return nil, err
	}

	return map[string]any{"contract": contract}, nil
}

type changes struct {
	ContractID int64   `json:"contract_id"`
	Title      *string `json:"title"`
	Body       *string `json:"body"`
}

func updateTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[changes](call)
	if err != nil {
		return nil, err
	}
	contract, err := toolContract(ctx, call.User, input.ContractID, manageContracts)
	if err != nil {
		return nil, err
	}

	title, body := contract.Title, contract.Body
	if input.Title != nil {
		title = strings.TrimSpace(*input.Title)
	}
	if input.Body != nil {
		body = *input.Body
	}
	if title == "" || strings.TrimSpace(body) == "" {
		return nil, tools.InvalidInput("A contract needs a title and text.")
	}

	if err := UpdateDraft(ctx, &contract, contract.ClientID, title, body); errors.Is(err, ErrNotDraft) {
		return nil, tools.InvalidInput(contract.Number + " is " + string(contract.Status) + ", and only a draft can change.")
	} else if err != nil {
		return nil, err
	}

	return map[string]any{"contract": contract}, nil
}

func withdrawTool(ctx context.Context, call tools.Invocation) (any, error) {
	contract, err := find(ctx, call, manageContracts)
	if err != nil {
		return nil, err
	}
	if err := Withdraw(ctx, &contract); errors.Is(err, ErrNotSent) {
		return nil, tools.InvalidInput("Only a contract waiting on a signature can be withdrawn.")
	} else if err != nil {
		return nil, err
	}

	return map[string]any{"contract": contract}, nil
}

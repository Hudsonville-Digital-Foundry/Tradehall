package proposals

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/contracts"
	"tradehall/modules/invoicing"
)

func allTools() []tools.Tool {
	id := map[string]any{"type": "integer"}

	return []tools.Tool{
		{
			Name: "proposals_list_proposals", Module: "proposals", Title: "List proposals",
			Description: "List proposals, newest first, with their status: draft, sent (waiting on the client), " +
				"accepted, declined, or withdrawn. A sent proposal past expires_on can no longer be accepted.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"client_id": id,
				"status":    map[string]any{"type": "string", "enum": []string{"draft", "sent", "accepted", "declined", "withdrawn"}},
			}},
			Permission: viewProposals, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "proposals_get_proposal", Module: "proposals", Title: "Get a proposal",
			Description: "One proposal with its Markdown text, pricing lines, and, once accepted, who accepted it and " +
				"the invoice it issued.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"proposal_id": id}, "required": []string{"proposal_id"}},
			Permission: viewProposals, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "proposals_draft_proposal", Module: "proposals", Title: "Draft a proposal",
			Description: "Save a draft proposal for a client: a Markdown scope, optional pricing lines, and an optional " +
				"contract (a draft or sent contract for the same client, from contracts_list_contracts). Nothing " +
				"is sent; staff review it, or send it with proposals_send_proposal. Accepting it issues an invoice " +
				"for the lines, due due_days later.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"client_id":   id,
					"title":       map[string]any{"type": "string"},
					"body":        map[string]any{"type": "string", "description": "The proposal in Markdown: the problem, scope, timeline."},
					"expires_on":  map[string]any{"type": "string", "description": "YYYY-MM-DD. Defaults to 30 days from today."},
					"due_days":    map[string]any{"type": "integer", "minimum": 1, "maximum": 365},
					"contract_id": id,
					"lines": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"description": map[string]any{"type": "string"},
								"quantity":    map[string]any{"type": []string{"number", "string"}},
								"unit_price":  map[string]any{"type": []string{"number", "string"}},
							},
							"required": []string{"description", "quantity", "unit_price"},
						},
					},
				},
				"required": []string{"client_id", "title", "body"},
			},
			Permission: manageProposals, Effect: tools.Write, Run: draftTool,
		},
		{
			Name: "proposals_send_proposal", Module: "proposals", Title: "Send a proposal",
			Description: "Send a draft proposal to the client, who is emailed a link to accept it in the portal. Its " +
				"contract goes with it. Confirm the text and amounts first.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"proposal_id": id}, "required": []string{"proposal_id"}},
			Permission: manageProposals, Effect: tools.Write, Run: sendTool,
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

	query := model.Query[Proposal]().With("client").OrderByDesc("id").Limit(50)
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.Status != nil {
		query = query.WhereEq("status", *input.Status)
	}
	proposals, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	for i := range proposals {
		proposals[i].Body = ""
	}

	return map[string]any{"proposals": proposals}, nil
}

type lookup struct {
	ProposalID int64 `json:"proposal_id"`
}

func find(ctx context.Context, call tools.Invocation) (Proposal, error) {
	input, err := tools.Input[lookup](call)
	if err != nil {
		return Proposal{}, err
	}
	proposal, err := model.Query[Proposal]().With("client").Find(ctx, input.ProposalID)
	if db.IsNotFound(err) {
		return proposal, tools.NotFound("proposal")
	}

	return proposal, err
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	proposal, err := find(ctx, call)
	if err != nil {
		return nil, err
	}
	lines, err := Lines(ctx, proposal)
	if err != nil {
		return nil, err
	}

	return map[string]any{"proposal": proposal, "lines": lines}, nil
}

type toolLine struct {
	Description string          `json:"description"`
	Quantity    numeric.Decimal `json:"quantity"`
	UnitPrice   numeric.Decimal `json:"unit_price"`
}

type draftRequest struct {
	ClientID   int64      `json:"client_id"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	ExpiresOn  *date.Date `json:"expires_on"`
	DueDays    *int       `json:"due_days"`
	ContractID *int64     `json:"contract_id"`
	Lines      []toolLine `json:"lines"`
}

func draftTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[draftRequest](call)
	if err != nil {
		return nil, err
	}

	if _, err := model.Find[models.Client](ctx, input.ClientID); db.IsNotFound(err) {
		return nil, tools.NotFound("client")
	} else if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Title) == "" || strings.TrimSpace(input.Body) == "" {
		return nil, tools.InvalidInput("title and body are required.")
	}

	today := date.Today(ctx)
	draft := Content{ClientID: input.ClientID, Title: strings.TrimSpace(input.Title), Body: input.Body, ExpiresOn: today.AddDays(30), DueDays: 30}
	if input.ExpiresOn != nil {
		if input.ExpiresOn.Before(today) {
			return nil, tools.InvalidInput("expires_on can't be in the past.")
		}
		draft.ExpiresOn = *input.ExpiresOn
	}
	if input.DueDays != nil {
		if *input.DueDays < 1 || *input.DueDays > 365 {
			return nil, tools.InvalidInput("due_days must be from 1 to 365.")
		}
		draft.DueDays = *input.DueDays
	}
	if input.ContractID != nil {
		contract, err := model.Find[contracts.Contract](ctx, *input.ContractID)
		if db.IsNotFound(err) {
			return nil, tools.NotFound("contract")
		} else if err != nil {
			return nil, err
		}
		if contract.ClientID != input.ClientID {
			return nil, tools.InvalidInput("contract_id belongs to another client.")
		}
		draft.ContractID = input.ContractID
	}
	for _, line := range input.Lines {
		draft.Lines = append(draft.Lines, invoicing.Line{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	var proposal Proposal
	if err := Save(ctx, &proposal, draft); err != nil {
		return nil, err
	}

	return map[string]any{"proposal": proposal}, nil
}

func sendTool(ctx context.Context, call tools.Invocation) (any, error) {
	proposal, err := find(ctx, call)
	if err != nil {
		return nil, err
	}

	switch err := Send(ctx, &proposal, call.User); {
	case errors.Is(err, ErrNotDraft):
		return nil, &tools.Error{Kind: tools.KindFailed, Message: proposal.Number + " is " + string(proposal.Status) + ", and only a draft can be sent."}
	case errors.Is(err, ErrExpiresInThePast), errors.Is(err, ErrContractClient), errors.Is(err, ErrContractClosed):
		return nil, &tools.Error{Kind: tools.KindFailed, Message: "Not sent: " + err.Error() + "."}
	case err != nil:
		return nil, err
	}

	return map[string]any{"proposal": proposal}, nil
}

package proposals

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/mailers"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/contracts"
	"tradehall/modules/invoicing"
)

func allTools() []tools.Tool {
	id := map[string]any{"type": "integer"}

	draftSchema := map[string]any{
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
	}

	return []tools.Tool{
		{
			Name: "proposals_list", Module: "proposals", Title: "List proposals",
			Description: "List proposals, newest first, with their status: draft, sent (waiting on the client), " +
				"accepted, declined, or withdrawn. A sent proposal past expires_on can no longer be accepted.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"client_id": id,
				"status":    map[string]any{"type": "string", "enum": []string{"draft", "sent", "accepted", "declined", "withdrawn"}},
			}},
			Permission: viewProposals, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "proposals_get", Module: "proposals", Title: "Get a proposal",
			Description: "One proposal with its Markdown text, pricing lines, and, once accepted, who accepted it and " +
				"the invoice it issued. " +
				"Its emails say when it was emailed, to whom, whether it arrived, and, with open and click tracking on, " +
				"when it was first opened and clicked (opens in machine_opens were Apple Mail's privacy protection, not a person reading).",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"proposal_id": id}, "required": []string{"proposal_id"}},
			Permission: viewProposals, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "proposals_draft", Module: "proposals", Title: "Draft a proposal",
			Description: "Save a draft proposal for a client: a Markdown scope, optional pricing lines, and an optional " +
				"contract (a draft or sent contract for the same client, from contracts_list). Nothing " +
				"is sent; staff review it, or send it with proposals_send. Accepting it issues an invoice " +
				"for the lines, due due_days later.",
			Schema:     draftSchema,
			Permission: manageProposals, Effect: tools.Write, Run: draftTool,
		},
		{
			Name: "proposals_send", Module: "proposals", Title: "Send a proposal",
			Description: "Send a draft proposal to the client, who is emailed a link to accept it in the portal. Its " +
				"contract goes with it. Confirm the text and amounts first.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"proposal_id": id}, "required": []string{"proposal_id"}},
			Permission: manageProposals, Effect: tools.Write, Run: sendTool,
		},
		{
			Name: "proposals_update", Module: "proposals", Title: "Change a draft proposal",
			Description: "Replace a draft proposal's text, pricing lines, dates, and contract. Send everything it " +
				"should hold, as for proposals_draft; lines left out are removed. Only a draft can change.",
			Schema:     withProposalID(draftSchema),
			Permission: manageProposals, Effect: tools.Write, Run: updateTool,
		},
		{
			Name: "proposals_withdraw", Module: "proposals", Title: "Withdraw a proposal",
			Description: "Take back a sent proposal the client hasn't answered. They can no longer accept it.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"proposal_id": id},
				"required":   []string{"proposal_id"},
			},
			Permission: manageProposals, Effect: tools.Write, Run: withdrawTool,
		},
	}
}

// withProposalID adds a required proposal_id to a draft's schema.
func withProposalID(schema map[string]any) map[string]any {
	properties := map[string]any{"proposal_id": map[string]any{"type": "integer"}}
	for key, value := range schema["properties"].(map[string]any) {
		properties[key] = value
	}

	return map[string]any{
		"type":       "object",
		"properties": properties,
		"required":   append([]string{"proposal_id"}, schema["required"].([]string)...),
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

	visible, err := visibleProposals(ctx, call.User, viewProposals)
	if err != nil {
		return nil, err
	}
	query := model.Query[Proposal]().Scope(visible).With("client").OrderByDesc("id").Limit(50)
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

func find(ctx context.Context, call tools.Invocation, permission string) (Proposal, error) {
	input, err := tools.Input[lookup](call)
	if err != nil {
		return Proposal{}, err
	}

	return toolProposal(ctx, call.User, input.ProposalID, permission)
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	proposal, err := find(ctx, call, viewProposals)
	if err != nil {
		return nil, err
	}
	lines, err := Lines(ctx, proposal)
	if err != nil {
		return nil, err
	}

	emails, err := mailers.ActivityFor(ctx, Tracked, proposal.ID)
	if err != nil {
		return nil, err
	}

	return map[string]any{"proposal": proposal, "lines": lines, "emails": emails}, nil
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
	draft, err := content(ctx, call.User, input)
	if err != nil {
		return nil, err
	}

	var proposal Proposal
	if err := Save(ctx, &proposal, draft); err != nil {
		return nil, err
	}

	return map[string]any{"proposal": proposal}, nil
}

type updateRequest struct {
	ProposalID   int64 `json:"proposal_id"`
	draftRequest `json:",inline"`
}

func updateTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[updateRequest](call)
	if err != nil {
		return nil, err
	}
	proposal, err := toolProposal(ctx, call.User, input.ProposalID, manageProposals)
	if err != nil {
		return nil, err
	}
	if proposal.Status != Draft {
		return nil, tools.InvalidInput(proposal.Number + " is " + string(proposal.Status) + ", and only a draft can change.")
	}
	draft, err := content(ctx, call.User, input.draftRequest)
	if err != nil {
		return nil, err
	}
	if err := Save(ctx, &proposal, draft); err != nil {
		return nil, err
	}

	return map[string]any{"proposal": proposal}, nil
}

// content checks a draft the model sent and fills in its defaults.
func content(ctx context.Context, user *models.User, input draftRequest) (Content, error) {
	if _, err := model.Find[models.Client](ctx, input.ClientID); db.IsNotFound(err) {
		return Content{}, tools.NotFound("client")
	} else if err != nil {
		return Content{}, err
	}
	if allowed, err := mayWriteFor(ctx, user, input.ClientID); err != nil {
		return Content{}, err
	} else if !allowed {
		return Content{}, tools.NotFound("client")
	}
	if strings.TrimSpace(input.Title) == "" || strings.TrimSpace(input.Body) == "" {
		return Content{}, tools.InvalidInput("title and body are required.")
	}

	today := date.Today(ctx)
	draft := Content{ClientID: input.ClientID, Title: strings.TrimSpace(input.Title), Body: input.Body, ExpiresOn: today.AddDays(30), DueDays: 30}
	if input.ExpiresOn != nil {
		if input.ExpiresOn.Before(today) {
			return Content{}, tools.InvalidInput("expires_on can't be in the past.")
		}
		draft.ExpiresOn = *input.ExpiresOn
	}
	if input.DueDays != nil {
		if *input.DueDays < 1 || *input.DueDays > 365 {
			return Content{}, tools.InvalidInput("due_days must be from 1 to 365.")
		}
		draft.DueDays = *input.DueDays
	}
	if input.ContractID != nil {
		contract, err := model.Find[contracts.Contract](ctx, *input.ContractID)
		if db.IsNotFound(err) {
			return Content{}, tools.NotFound("contract")
		} else if err != nil {
			return Content{}, err
		}
		if contract.ClientID != input.ClientID {
			return Content{}, tools.InvalidInput("contract_id belongs to another client.")
		}
		draft.ContractID = input.ContractID
	}
	for _, line := range input.Lines {
		draft.Lines = append(draft.Lines, invoicing.Line{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	return draft, nil
}

func sendTool(ctx context.Context, call tools.Invocation) (any, error) {
	proposal, err := find(ctx, call, manageProposals)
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

func withdrawTool(ctx context.Context, call tools.Invocation) (any, error) {
	proposal, err := find(ctx, call, manageProposals)
	if err != nil {
		return nil, err
	}
	if err := Withdraw(ctx, &proposal); errors.Is(err, ErrClosed) {
		return nil, tools.InvalidInput("Only a proposal waiting on the client can be withdrawn.")
	} else if err != nil {
		return nil, err
	}

	return map[string]any{"proposal": proposal}, nil
}

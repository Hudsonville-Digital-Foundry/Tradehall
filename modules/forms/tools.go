package forms

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	return []tools.Tool{
		{
			Name: "forms_list", Module: "forms", Title: "List intake forms",
			Description: "List the intake forms staff built, with their questions. Send one with forms_send.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{}},
			Permission:  viewRequests, Effect: tools.Read, Run: listFormsTool,
		},
		{
			Name: "forms_send", Module: "forms", Title: "Send a form to a client",
			Description: "Email a client's contacts a link to fill in a form in the portal. Attach it to one of the " +
				"client's records, such as a project, with record_type and record_id so answers can fill its fields.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"form_id":     map[string]any{"type": "integer"},
					"client_id":   map[string]any{"type": "integer"},
					"record_type": map[string]any{"type": "string", "description": "Such as project"},
					"record_id":   map[string]any{"type": "integer"},
					"due_on":      map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"message":     map[string]any{"type": "string", "description": "A note shown with the form and in the email"},
				},
				"required": []string{"form_id", "client_id"},
			},
			Permission: sendRequests, Effect: tools.Write, Run: sendTool,
		},
		{
			Name: "forms_list_requests", Module: "forms", Title: "List sent forms",
			Description: "List forms sent to or started by clients, newest first. Filter by client, by status (open or " +
				"submitted), or by an attached record.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"client_id":   map[string]any{"type": "integer"},
					"status":      map[string]any{"type": "string", "enum": []Status{Open, Submitted}},
					"record_type": map[string]any{"type": "string"},
					"record_id":   map[string]any{"type": "integer"},
				},
			},
			Permission: viewRequests, Effect: tools.Read, Run: listRequestsTool,
		},
		{
			Name: "forms_get_request", Module: "forms", Title: "Read a form's answers",
			Description: "A sent form with its questions and the client's answers by question key. A file " +
				"question's answer lists file names and sizes; table answers are rows of cells under the question's options.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"request_id": map[string]any{"type": "integer"}},
				"required":   []string{"request_id"},
			},
			Permission: viewRequests, Effect: tools.Read, Run: getRequestTool,
		},
		{
			Name: "forms_reopen_request", Module: "forms", Title: "Reopen a submitted form",
			Description: "Let the client change a form they already submitted, such as when an answer is missing. " +
				"Their answers stay filled in until they submit again. Nothing is emailed; tell them yourself.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"request_id": map[string]any{"type": "integer"}},
				"required":   []string{"request_id"},
			},
			Permission: sendRequests, Effect: tools.Write, Run: reopenRequestTool,
		},
	}
}

func listFormsTool(ctx context.Context, _ tools.Invocation) (any, error) {
	forms, err := model.Query[Form]().WhereNull("archived_at").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"forms": forms}, nil
}

type sendInput struct {
	FormID     int64      `json:"form_id"`
	ClientID   int64      `json:"client_id"`
	RecordType string     `json:"record_type"`
	RecordID   int64      `json:"record_id"`
	DueOn      *date.Date `json:"due_on"`
	Message    string     `json:"message"`
}

func sendTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[sendInput](call)
	if err != nil {
		return nil, err
	}
	form, err := model.Query[Form]().WhereEq("id", input.FormID).WhereNull("archived_at").First(ctx)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("form")
	} else if err != nil {
		return nil, err
	}

	if _, err := model.Find[models.Client](ctx, input.ClientID); db.IsNotFound(err) {
		return nil, tools.NotFound("client")
	} else if err != nil {
		return nil, err
	}
	if allowed, err := maySendTo(ctx, call.User, input.ClientID); err != nil {
		return nil, err
	} else if !allowed {
		return nil, tools.NotFound("client")
	}

	request := NewRequest{ClientID: input.ClientID, DueOn: input.DueOn, Message: input.Message}
	if input.RecordType != "" {
		request.Record = &Destination{Type: input.RecordType, ID: input.RecordID}
	}
	sent, err := Send(ctx, form, request, *call.User)
	if errors.Is(err, ErrNotAttachable) {
		return nil, tools.InvalidInput("record_type and record_id must name one of this client's records.")
	}
	if err != nil {
		return nil, err
	}

	return map[string]any{"request": sent}, nil
}

type requestFilter struct {
	ClientID   *int64  `json:"client_id"`
	Status     *Status `json:"status"`
	RecordType *string `json:"record_type"`
	RecordID   *int64  `json:"record_id"`
}

func listRequestsTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[requestFilter](call)
	if err != nil {
		return nil, err
	}

	visible, err := visibleRequests(ctx, call.User, viewRequests)
	if err != nil {
		return nil, err
	}
	query := model.Query[Request]().Scope(visible).OrderByDesc("id").Limit(100)
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.Status != nil {
		query = query.WhereEq("status", *input.Status)
	}
	if input.RecordType != nil {
		query = query.WhereEq("record_type", *input.RecordType)
	}
	if input.RecordID != nil {
		query = query.WhereEq("record_id", *input.RecordID)
	}
	requests, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}

	// The list is for finding a request; answers come with forms_get_request.
	summaries := make([]map[string]any, 0, len(requests))
	for _, request := range requests {
		summaries = append(summaries, map[string]any{
			"id": request.ID, "client_id": request.ClientID, "title": request.Title, "status": request.Status,
			"record_type": request.RecordType, "record_id": request.RecordID, "submitted_at": request.SubmittedAt,
		})
	}

	return map[string]any{"requests": summaries}, nil
}

type requestID struct {
	RequestID int64 `json:"request_id"`
}

func getRequestTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[requestID](call)
	if err != nil {
		return nil, err
	}
	request, err := toolRequest(ctx, call.User, input.RequestID, viewRequests)
	if err != nil {
		return nil, err
	}

	return map[string]any{"request": request}, nil
}

func reopenRequestTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[requestID](call)
	if err != nil {
		return nil, err
	}
	request, err := toolRequest(ctx, call.User, input.RequestID, sendRequests)
	if err != nil {
		return nil, err
	}
	if request.Status == Open {
		return nil, tools.InvalidInput("That form hasn't been submitted, so it's open already.")
	}
	if err := Reopen(ctx, &request); err != nil {
		return nil, err
	}

	return map[string]any{"request": request}, nil
}

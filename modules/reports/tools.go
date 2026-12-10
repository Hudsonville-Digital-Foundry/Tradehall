package reports

import (
	"context"
	"errors"

	"go.laravel.com/model"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	id := map[string]any{"type": "integer"}
	month := map[string]any{"type": "string", "description": "The month, such as 2026-11."}

	return []tools.Tool{
		{
			Name: "reports_list", Module: "reports", Title: "List client reports",
			Description: "Monthly client reports with their status (draft or sent). Filter by client_id, month, or status.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"client_id": id, "month": month, "status": map[string]any{"type": "string", "enum": []string{string(Draft), string(Sent)}},
			}},
			Permission: ViewPermission, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "reports_get", Module: "reports", Title: "Get a client report",
			Description: "One monthly report with its note and every section as the client will see it.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"report_id": id}, "required": []string{"report_id"}},
			Permission:  ViewPermission, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "reports_generate", Module: "reports", Title: "Generate client reports",
			Description: "Generate the month's draft report for one client, or rebuild its draft with fresh figures (the note stays). " +
				"Without client_id, generate drafts for every client you look after that has none for the month. Nothing is sent.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"client_id": id, "month": month}, "required": []string{"month"}},
			Permission: ManagePermission, Effect: tools.Write, Run: generateTool,
		},
		{
			Name: "reports_update", Module: "reports", Title: "Write a client report's note",
			Description: "Set the note at the top of a draft report, in Markdown, such as a summary of the month and what's next. An empty note removes it.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"report_id": id, "note": map[string]any{"type": "string"},
			}, "required": []string{"report_id", "note"}},
			Permission: ManagePermission, Effect: tools.Write, Run: updateTool,
		},
		{
			Name: "reports_send", Module: "reports", Title: "Send a client report",
			Description: "Email a draft report to the client's contacts and open it in their portal. This emails the client, so confirm with the user first.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"report_id": id}, "required": []string{"report_id"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: sendTool,
		},
		{
			Name: "reports_set_options", Module: "reports", Title: "Set client report options",
			Description: "Turn automatic sending on or off, or choose sections no report includes (skip, a list of section keys such as timesheets.hours). " +
				"With auto_send on, each report is emailed to the client as soon as it's generated on the first of the month, without review, so confirm with the user first. Send only what changes.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"auto_send": map[string]any{"type": "boolean"},
				"skip":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			}},
			Permission: ManagePermission, Effect: tools.Write, Run: optionsTool,
		},
	}
}

type request struct {
	ReportID int64    `json:"report_id"`
	ClientID *int64   `json:"client_id"`
	Month    string   `json:"month"`
	Status   string   `json:"status"`
	Note     *string  `json:"note"`
	AutoSend *bool    `json:"auto_send"`
	Skip     []string `json:"skip"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[request](call)
	if err != nil {
		return nil, err
	}
	query := model.Query[Report]().With("client").OrderByDesc("month").OrderBy("id")
	if call.User != nil {
		visible, err := visibleReports(ctx, call.User, ViewPermission)
		if err != nil {
			return nil, err
		}
		query = query.Scope(visible)
	}
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.Month != "" {
		query = query.WhereEq("month", input.Month)
	}
	if input.Status != "" {
		query = query.WhereEq("status", input.Status)
	}
	found, err := query.Limit(200).Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"reports": rows(found)}, nil
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[request](call)
	if err != nil {
		return nil, err
	}
	report, err := toolReport(ctx, call.User, input.ReportID, ViewPermission)
	if err != nil {
		return nil, err
	}

	return map[string]any{"report": detail(report)}, nil
}

func failed(err error) error {
	if errors.Is(err, ErrAlreadySent) || errors.Is(err, ErrNothingToReport) || errors.Is(err, ErrNoRecipients) {
		return &tools.Error{Kind: tools.KindFailed, Message: err.Error()}
	}

	return err
}

func generateTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[request](call)
	if err != nil {
		return nil, err
	}
	period, err := PeriodOf(input.Month)
	if err != nil {
		return nil, tools.InvalidInput(err.Error())
	}
	if input.ClientID == nil {
		query := model.Query[models.Client]().OrderBy("id")
		if call.User != nil {
			choices, err := access.ScopeClients(ctx, call.User, ManagePermission)
			if err != nil {
				return nil, err
			}
			query = query.Scope(choices)
		}
		clients, err := query.Get(ctx)
		if err != nil {
			return nil, err
		}
		result, err := GenerateAll(ctx, period, clients, false)
		if err != nil {
			return nil, err
		}

		return map[string]any{"generated": result}, nil
	}
	if _, err := model.Find[models.Client](ctx, *input.ClientID); err != nil {
		return nil, tools.NotFound("client")
	}
	if call.User != nil {
		if allowed, err := access.MayUseForClient(ctx, call.User, ManagePermission, *input.ClientID); err != nil {
			return nil, err
		} else if !allowed {
			return nil, tools.NotFound("client")
		}
	}
	report, err := Generate(ctx, *input.ClientID, period, call.User)
	if err != nil {
		return nil, failed(err)
	}

	return map[string]any{"report": detail(report)}, nil
}

func updateTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[request](call)
	if err != nil {
		return nil, err
	}
	report, err := toolReport(ctx, call.User, input.ReportID, ManagePermission)
	if err != nil {
		return nil, err
	}
	if input.Note != nil && len(*input.Note) > 20_000 {
		return nil, tools.InvalidInput("note is 20,000 characters at most.")
	}
	if report, err = SetNote(ctx, report, input.Note); err != nil {
		return nil, failed(err)
	}

	return map[string]any{"report": detail(report)}, nil
}

func sendTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[request](call)
	if err != nil {
		return nil, err
	}
	report, err := toolReport(ctx, call.User, input.ReportID, ManagePermission)
	if err != nil {
		return nil, err
	}
	if report, err = Send(ctx, report, call.User); err != nil {
		return nil, failed(err)
	}

	return map[string]any{"report": row(report)}, nil
}

func optionsTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[request](call)
	if err != nil {
		return nil, err
	}
	options, err := LoadOptions(ctx)
	if err != nil {
		return nil, err
	}
	if input.AutoSend != nil {
		options.AutoSend = *input.AutoSend
	}
	if input.Skip != nil {
		options.Skip = input.Skip
	}
	if err := SaveOptions(ctx, options); err != nil {
		return nil, err
	}

	return map[string]any{"options": options, "sections": SectionChoices(ctx)}, nil
}

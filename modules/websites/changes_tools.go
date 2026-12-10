package websites

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/access"
	"tradehall/core/tools"
	"tradehall/modules/invoicing"
)

func changeTools() []tools.Tool {
	id := map[string]any{"type": "integer"}
	changeID := map[string]any{"change_id": id}
	note := map[string]any{"type": "string"}
	hours := map[string]any{"type": []string{"number", "string"}}

	return []tools.Tool{
		{
			Name: "websites_list_changes", Module: "websites", Title: "List website change requests",
			Description: "Website change requests clients asked for, newest activity first, with status (requested, quoted, " +
				"in_progress, review, approved, live, declined, cancelled), billing (hours or quote), and hours logged. " +
				"By default only open ones; pass status \"all\" for every one, or client_id or website_id to narrow.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"client_id": id, "website_id": id,
				"status": map[string]any{"type": "string", "enum": []string{"open", "all", "requested", "quoted", "in_progress", "review", "approved", "live", "declined", "cancelled"}},
			}},
			Permission: ViewPermission, Effect: tools.Read, Run: listChangesTool,
		},
		{
			Name: "websites_get_change", Module: "websites", Title: "Get a website change request",
			Description: "One change request with what the client asked for, its full history (comments, internal notes, time, " +
				"previews, approvals), its quote, and the client's agreement hours this month.",
			Schema:     map[string]any{"type": "object", "properties": changeID, "required": []string{"change_id"}},
			Permission: ViewPermission, Effect: tools.Read, Run: getChangeTool,
		},
		{
			Name: "websites_request_change", Module: "websites", Title: "Record a website change request",
			Description: "Record a change a client asked for, such as by phone or email, on one of their websites. It shows in " +
				"the client's portal, where they follow it and approve the preview.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"website_id": id, "title": map[string]any{"type": "string", "description": "Short, such as \"Add holiday hours banner\"."},
				"details": map[string]any{"type": "string", "description": "What the client wants, in their words where possible."},
			}, "required": []string{"website_id", "title", "details"}},
			Permission: ChangesPermission, Effect: tools.Write, Run: requestChangeTool,
		},
		{
			Name: "websites_plan_change", Module: "websites", Title: "Take a website change on with plan hours",
			Description: "Start a small change as hourly work: time logged on it is covered first by the client's agreement's " +
				"included hours, and anything past them bills at the hourly rate. Withdraws a quote still waiting on the " +
				"client. The client sees the estimate and note in their portal. Check the plan's hours left with " +
				"websites_get_change first.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"change_id": id, "estimate_hours": hours, "note": map[string]any{"type": "string", "description": "Shown to the client."},
			}, "required": []string{"change_id"}},
			Permission: ChangesPermission, Effect: tools.Write, Run: planChangeTool,
		},
		{
			Name: "websites_quote_change", Module: "websites", Title: "Quote a website change",
			Description: "Price a bigger change with a quote, which is emailed to the client right away, so confirm the lines " +
				"and amounts with the user first. Accepting it in the portal issues its invoice and starts the work; " +
				"declining it marks the change declined.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"change_id":  id,
				"expires_on": map[string]any{"type": "string", "description": "YYYY-MM-DD. Defaults to 30 days from today."},
				"due_days":   map[string]any{"type": "integer", "minimum": 1, "maximum": 365, "description": "Defaults to 30."},
				"notes":      note,
				"lines": map[string]any{
					"type": "array", "minItems": 1,
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"description": map[string]any{"type": "string"}, "quantity": hours, "unit_price": hours,
						},
						"required": []string{"description", "quantity", "unit_price"},
					},
				},
			}, "required": []string{"change_id", "lines"}},
			Permission: ChangesPermission, Effect: tools.Write, Run: quoteChangeTool,
		},
		{
			Name: "websites_log_change_time", Module: "websites", Title: "Log time on a website change",
			Description: "Log hours spent on a change in progress. On a change taken on with plan hours this logs timesheet " +
				"time that bills on the client's next invoice after their included hours; on a quoted change it's kept " +
				"for the record only.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"change_id": id, "hours": map[string]any{"type": []string{"number", "string"}, "description": "Between 0.25 and 24."},
				"description": note, "worked_on": map[string]any{"type": "string", "description": "YYYY-MM-DD. Defaults to today."},
			}, "required": []string{"change_id", "hours"}},
			Permission: ChangesPermission, Effect: tools.Write, Run: logChangeTimeTool,
		},
		{
			Name: "websites_share_preview", Module: "websites", Title: "Share a website change preview",
			Description: "Send the client a link to preview a change and approve it or ask for revisions. This emails the " +
				"client, so confirm with the user first. Sharing again replaces the link.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"change_id": id, "preview_url": map[string]any{"type": "string"}, "note": map[string]any{"type": "string", "description": "Shown to the client."},
			}, "required": []string{"change_id", "preview_url"}},
			Permission: ChangesPermission, Effect: tools.Write, Run: sharePreviewTool,
		},
		{
			Name: "websites_publish_change", Module: "websites", Title: "Mark a website change live",
			Description: "Mark a change the client approved as live. Only approved changes can go live. This emails the " +
				"client, so confirm with the user that the change is really published first.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"change_id": id, "note": map[string]any{"type": "string", "description": "Shown to the client."},
			}, "required": []string{"change_id"}},
			Permission: ChangesPermission, Effect: tools.Write, Run: publishChangeTool,
		},
		{
			Name: "websites_comment_change", Module: "websites", Title: "Comment on a website change",
			Description: "Add a comment to a change's history. Unless internal is true the client sees it and it's emailed to " +
				"them, so confirm a client-facing comment with the user first.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"change_id": id, "body": map[string]any{"type": "string", "description": "Markdown."}, "internal": map[string]any{"type": "boolean"},
			}, "required": []string{"change_id", "body"}},
			Permission: ChangesPermission, Effect: tools.Write, Run: commentChangeTool,
		},
		{
			Name: "websites_cancel_change", Module: "websites", Title: "Cancel a website change",
			Description: "Call off a change that won't go ahead, withdrawing its quote if the client hasn't answered it. The " +
				"client sees it cancelled in their portal.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"change_id": id, "reason": map[string]any{"type": "string", "description": "Shown to the client."},
			}, "required": []string{"change_id"}},
			Permission: ChangesPermission, Effect: tools.Write, Run: cancelChangeTool,
		},
	}
}

// toolStep turns a step the change's status refuses into an error the model can read.
func toolStep(change ChangeRequest, err error) (any, error) {
	if IsChangeError(err) {
		return nil, tools.InvalidInput(err.Error())
	}
	if err != nil {
		return nil, err
	}

	return map[string]any{"change": changeRow(change)}, nil
}

type listChangesRequest struct {
	ClientID  *int64  `json:"client_id"`
	WebsiteID *int64  `json:"website_id"`
	Status    *string `json:"status"`
}

func listChangesTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[listChangesRequest](call)
	if err != nil {
		return nil, err
	}
	visible, err := visibleChanges(ctx, call.User, ViewPermission)
	if err != nil {
		return nil, err
	}
	query := model.Query[ChangeRequest]().Scope(visible).With("client").With("website").OrderByDesc("updated_at").OrderByDesc("id").Limit(100)
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.WebsiteID != nil {
		query = query.WhereEq("website_id", *input.WebsiteID)
	}
	switch {
	case input.Status != nil && *input.Status == "all":
	case input.Status != nil && *input.Status != "open":
		query = query.WhereEq("status", *input.Status)
	default:
		query = query.WhereNotIn("status", []any{string(Live), string(Cancelled)})
	}
	found, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"changes": changeRows(found)}, nil
}

type changeIDRequest struct {
	ChangeID int64 `json:"change_id"`
}

func getChangeTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[changeIDRequest](call)
	if err != nil {
		return nil, err
	}
	change, err := toolChange(ctx, call.User, input.ChangeID, ViewPermission)
	if err != nil {
		return nil, err
	}
	entries, err := history(ctx, change, false)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, len(entries))
	for i, entry := range entries {
		var author any
		if entry.User != nil {
			author = map[string]any{"id": entry.User.ID, "name": entry.User.Name, "is_client": entry.User.ClientID != nil}
		}
		rows[i] = map[string]any{
			"kind": entry.Kind, "body": entry.Body, "hours": entry.Hours, "preview_url": entry.PreviewURL,
			"quote_id": entry.QuoteID, "internal": entry.Internal, "at": entry.CreatedAt, "by": author,
		}
	}
	plans, err := planHours(ctx, change.ClientID)
	if err != nil {
		return nil, err
	}
	quote, err := quoteSummary(ctx, change)
	if err != nil {
		return nil, err
	}
	row := changeRow(change)
	row["details"] = change.Details

	return map[string]any{"change": row, "history": rows, "quote": quote, "plans": plans}, nil
}

type requestChangeRequest struct {
	WebsiteID int64  `json:"website_id"`
	Title     string `json:"title"`
	Details   string `json:"details"`
}

func requestChangeTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[requestChangeRequest](call)
	if err != nil {
		return nil, err
	}
	if input.Title == "" || len(input.Title) > 255 || input.Details == "" {
		return nil, tools.InvalidInput("title (255 characters at most) and details are required.")
	}
	website, err := toolWebsite(ctx, call.User, input.WebsiteID, ViewPermission)
	if err != nil {
		return nil, err
	}
	if call.User != nil {
		if allowed, err := access.MayUseForClient(ctx, call.User, ChangesPermission, website.ClientID); err != nil {
			return nil, err
		} else if !allowed {
			return nil, tools.NotFound("website")
		}
	}

	return toolStep(RequestChange(ctx, website, input.Title, input.Details, call.User))
}

type planChangeRequest struct {
	ChangeID int64            `json:"change_id"`
	Estimate *numeric.Decimal `json:"estimate_hours"`
	Note     *string          `json:"note"`
}

func planChangeTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[planChangeRequest](call)
	if err != nil {
		return nil, err
	}
	if input.Estimate != nil && input.Estimate.Sign() <= 0 {
		return nil, tools.InvalidInput("estimate_hours must be more than 0.")
	}
	change, err := toolChange(ctx, call.User, input.ChangeID, ChangesPermission)
	if err != nil {
		return nil, err
	}

	return toolStep(UseHours(ctx, change, input.Estimate, input.Note, call.User))
}

type quoteLine struct {
	Description string          `json:"description"`
	Quantity    numeric.Decimal `json:"quantity"`
	UnitPrice   numeric.Decimal `json:"unit_price"`
}

type quoteChangeRequest struct {
	ChangeID  int64       `json:"change_id"`
	ExpiresOn *date.Date  `json:"expires_on"`
	DueDays   *int        `json:"due_days"`
	Notes     *string     `json:"notes"`
	Lines     []quoteLine `json:"lines"`
}

func quoteChangeTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[quoteChangeRequest](call)
	if err != nil {
		return nil, err
	}
	change, err := toolChange(ctx, call.User, input.ChangeID, ChangesPermission)
	if err != nil {
		return nil, err
	}
	if call.User != nil {
		if allowed, err := access.MayUseForClient(ctx, call.User, manageQuotes, change.ClientID); err != nil {
			return nil, err
		} else if !allowed {
			return nil, tools.Denied("Sending quotes needs permission to manage invoices.")
		}
	}
	today := date.Today(ctx)
	draft := QuoteDraft{ExpiresOn: today.AddDays(30), DueDays: 30, Notes: blankNil(input.Notes)}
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
	for _, line := range input.Lines {
		if line.Description == "" || line.Quantity.Sign() < 0 || line.UnitPrice.Sign() < 0 {
			return nil, tools.InvalidInput("Each line needs a description, and quantity and unit_price can't be negative.")
		}
		draft.Lines = append(draft.Lines, invoicing.Line{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}
	change, quote, err := QuoteChange(ctx, change, draft, call.User)
	if IsChangeError(err) {
		return nil, tools.InvalidInput(err.Error())
	}
	if err != nil {
		return nil, err
	}

	return map[string]any{"change": changeRow(change), "quote": map[string]any{"id": quote.ID, "number": quote.Number, "total": quote.Total}}, nil
}

type changeTimeRequest struct {
	ChangeID    int64           `json:"change_id"`
	Hours       numeric.Decimal `json:"hours"`
	Description string          `json:"description"`
	WorkedOn    *date.Date      `json:"worked_on"`
}

func logChangeTimeTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[changeTimeRequest](call)
	if err != nil {
		return nil, err
	}
	if input.Hours.Cmp(numeric.MustParse("0.25")) < 0 || input.Hours.Cmp(numeric.FromInt(24)) > 0 {
		return nil, tools.InvalidInput("hours must be between 0.25 and 24.")
	}
	change, err := toolChange(ctx, call.User, input.ChangeID, ChangesPermission)
	if err != nil {
		return nil, err
	}
	if call.User == nil {
		return nil, tools.Denied("Logging time needs a signed-in person.")
	}
	if change.Billing != nil && *change.Billing == ByHours {
		if allowed, err := access.MayUseForClient(ctx, call.User, logTime, change.ClientID); err != nil {
			return nil, err
		} else if !allowed {
			return nil, tools.Denied("Logging plan hours needs permission to log time for this client.")
		}
	}
	today := date.Today(ctx)
	workedOn := today
	if input.WorkedOn != nil {
		if input.WorkedOn.After(today) {
			return nil, tools.InvalidInput("worked_on can't be in the future.")
		}
		workedOn = *input.WorkedOn
	}

	return toolStep(LogChangeTime(ctx, change, workedOn, input.Hours, input.Description, call.User))
}

type previewRequest struct {
	ChangeID   int64   `json:"change_id"`
	PreviewURL string  `json:"preview_url"`
	Note       *string `json:"note"`
}

func sharePreviewTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[previewRequest](call)
	if err != nil {
		return nil, err
	}
	change, err := toolChange(ctx, call.User, input.ChangeID, ChangesPermission)
	if err != nil {
		return nil, err
	}

	return toolStep(SharePreview(ctx, change, input.PreviewURL, input.Note, call.User))
}

type changeNoteRequest struct {
	ChangeID int64   `json:"change_id"`
	Note     *string `json:"note"`
	Reason   *string `json:"reason"`
}

func publishChangeTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[changeNoteRequest](call)
	if err != nil {
		return nil, err
	}
	change, err := toolChange(ctx, call.User, input.ChangeID, ChangesPermission)
	if err != nil {
		return nil, err
	}

	return toolStep(PublishChange(ctx, change, input.Note, call.User))
}

func cancelChangeTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[changeNoteRequest](call)
	if err != nil {
		return nil, err
	}
	change, err := toolChange(ctx, call.User, input.ChangeID, ChangesPermission)
	if err != nil {
		return nil, err
	}

	return toolStep(CancelChange(ctx, change, input.Reason, call.User))
}

type commentRequest struct {
	ChangeID int64  `json:"change_id"`
	Body     string `json:"body"`
	Internal bool   `json:"internal"`
}

func commentChangeTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[commentRequest](call)
	if err != nil {
		return nil, err
	}
	change, err := toolChange(ctx, call.User, input.ChangeID, ChangesPermission)
	if err != nil {
		return nil, err
	}
	entry, err := CommentOnChange(ctx, change, input.Body, input.Internal, call.User)
	if IsChangeError(err) {
		return nil, tools.InvalidInput(err.Error())
	}
	if err != nil {
		return nil, err
	}

	return map[string]any{"comment": map[string]any{"id": entry.ID, "body": entry.Body, "internal": entry.Internal, "at": entry.CreatedAt}}, nil
}

package assessments

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/agreements"
	"tradehall/modules/invoicing"
	"tradehall/modules/leads"
)

func allTools() []tools.Tool {
	id := map[string]any{"type": "integer"}

	return []tools.Tool{
		{
			Name: "assessments_list", Module: "assessments", Title: "List checkups",
			Description: "Tech Checkups, newest first, with how many items are answered and the findings by risk. " +
				"Pass client_id or lead_id for one business, or status (in_progress or completed).",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"client_id": id, "lead_id": id,
				"status": map[string]any{"type": "string", "enum": []string{string(InProgress), string(Completed)}},
			}},
			Permission: viewAssessments, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "assessments_get", Module: "assessments", Title: "Get a checkup",
			Description: "One Tech Checkup: its summary, every answer with the tech's notes, and its findings worst first, " +
				"each with the finding and recommendation to put in front of the client.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"assessment_id": id}, "required": []string{"assessment_id"}},
			Permission: viewAssessments, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "assessments_list_templates", Module: "assessments", Title: "List checkup checklists",
			Description: "The checklists a Tech Checkup can start from, with each item's key, prompt, and kind (check, " +
				"text, or number).",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: viewAssessments, Effect: tools.Read, Run: listTemplatesTool,
		},
		{
			Name: "assessments_create", Module: "assessments", Title: "Start a checkup",
			Description: "Start a Tech Checkup for a lead or a client from a checklist (assessments_list_templates; " +
				"the first active one when left out). performed_on defaults to today.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"lead_id": id, "client_id": id, "template_id": id,
				"performed_on": map[string]any{"type": "string", "description": "YYYY-MM-DD"},
			}},
			Permission: manageAssessments, Effect: tools.Write, Run: createTool,
		},
		{
			Name: "assessments_answer", Module: "assessments", Title: "Answer a checkup item",
			Description: "Record the answer to one checklist item, by its key from assessments_get. A check item " +
				"takes yes, no, unsure, or na; no and unsure become findings at the item's risk unless risk " +
				"says otherwise. note is the tech's own note; finding replaces the wording the client reads. " +
				"Leave out what shouldn't change.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"assessment_id": id,
				"key":           map[string]any{"type": "string"},
				"value":         map[string]any{"type": "string"},
				"note":          map[string]any{"type": "string"},
				"risk":          map[string]any{"type": "string", "enum": []string{"low", "medium", "high", "critical"}},
				"finding":       map[string]any{"type": "string"},
			}, "required": []string{"assessment_id", "key"}},
			Permission: manageAssessments, Effect: tools.Write, Run: answerTool,
		},
		{
			Name: "assessments_complete", Module: "assessments", Title: "Finish a checkup",
			Description: "Mark a checkup finished with an optional summary for the report, and move its lead to " +
				"checkup_done. Nothing is sent to the client.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"assessment_id": id, "summary": map[string]any{"type": "string"},
			}, "required": []string{"assessment_id"}},
			Permission: manageAssessments, Effect: tools.Write, Run: completeTool,
		},
		{
			Name: "assessments_share", Module: "assessments", Title: "Share a checkup report",
			Description: "Put a finished checkup's report in its client's portal, where their contacts can read it. " +
				"Confirm with the user first.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"assessment_id": id}, "required": []string{"assessment_id"}},
			Permission: manageAssessments, Effect: tools.Write, Run: shareTool,
		},
		{
			Name: "assessments_draft_proposal", Module: "assessments", Title: "Draft a proposal from a checkup",
			Description: "Draft a proposal from a finished checkup: its findings become the scope, plan_id (from " +
				"agreements_list_plans) the monthly agreement offered, and lines any one-time charges. A lead gets " +
				"a client record first. Nothing is sent; review it, then use proposals_send.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"assessment_id": id,
				"title":         map[string]any{"type": "string"},
				"intro":         map[string]any{"type": "string", "description": "An opening paragraph in Markdown."},
				"plan_id":       id,
				"quantity":      map[string]any{"type": "integer", "minimum": 1, "description": "Users or devices for a per-user or per-device plan."},
				"expires_on":    map[string]any{"type": "string", "description": "YYYY-MM-DD. Defaults to 30 days from today."},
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
			}, "required": []string{"assessment_id", "title"}},
			Permission: manageAssessments, Effect: tools.Write, Run: draftProposalTool,
		},
	}
}

type listRequest struct {
	ClientID *int64  `json:"client_id"`
	LeadID   *int64  `json:"lead_id"`
	Status   *string `json:"status"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[listRequest](call)
	if err != nil {
		return nil, err
	}
	visible, err := visibleAssessments(ctx, call.User, viewAssessments)
	if err != nil {
		return nil, err
	}
	query := model.Query[Assessment]().Scope(visible).With("user").OrderByDesc("performed_on").OrderByDesc("id").Limit(50)
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.LeadID != nil {
		query = query.WhereEq("lead_id", *input.LeadID)
	}
	if input.Status != nil && *input.Status != "" {
		query = query.WhereEq("status", *input.Status)
	}
	found, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := summaries(ctx, found)

	return map[string]any{"assessments": rows}, err
}

type getRequest struct {
	AssessmentID int64 `json:"assessment_id"`
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[getRequest](call)
	if err != nil {
		return nil, err
	}
	assessment, err := toolAssessment(ctx, call.User, input.AssessmentID, viewAssessments)
	if err != nil {
		return nil, err
	}
	answers, err := model.Query[Answer]().WhereEq("assessment_id", assessment.ID).Get(ctx)
	if err != nil {
		return nil, err
	}
	byKey := map[string]Answer{}
	for _, answer := range answers {
		byKey[answer.ItemKey] = answer
	}
	sections := []map[string]any{}
	for _, section := range assessment.Sections.V {
		items := []map[string]any{}
		for _, item := range section.Items {
			row := map[string]any{"key": item.Key, "prompt": item.Prompt, "kind": item.Kind}
			if answer, ok := byKey[item.Key]; ok {
				row["answer"], row["note"], row["risk"] = answer.Value, answer.Note, answer.Risk
			}
			items = append(items, row)
		}
		sections = append(sections, map[string]any{"title": section.Title, "items": items})
	}
	row := summary(assessment, answers)
	row["summary"], row["sections"], row["findings"] = assessment.Summary, sections, Findings(assessment, answers)

	return map[string]any{"assessment": row}, nil
}

func listTemplatesTool(ctx context.Context, _ tools.Invocation) (any, error) {
	templates, err := model.Query[Template]().WhereEq("active", true).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"templates": templates}, nil
}

type startRequest struct {
	LeadID      *int64     `json:"lead_id"`
	ClientID    *int64     `json:"client_id"`
	TemplateID  *int64     `json:"template_id"`
	PerformedOn *date.Date `json:"performed_on"`
}

func createTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[startRequest](call)
	if err != nil {
		return nil, err
	}

	template, err := model.Query[Template]().WhereEq("active", true).OrderBy("id").First(ctx)
	if input.TemplateID != nil {
		template, err = model.Find[Template](ctx, *input.TemplateID)
	}
	if db.IsNotFound(err) {
		return nil, tools.NotFound("checklist")
	} else if err != nil {
		return nil, err
	}

	subject := Subject{LeadID: input.LeadID, ClientID: input.ClientID}
	switch {
	case input.LeadID != nil:
		lead, err := model.Find[leads.Lead](ctx, *input.LeadID)
		if db.IsNotFound(err) {
			return nil, tools.NotFound("lead")
		} else if err != nil {
			return nil, err
		}
		subject.Company = lead.Company
		if subject.ClientID == nil {
			subject.ClientID = lead.ClientID
		}
	case input.ClientID != nil:
		client, err := model.Find[models.Client](ctx, *input.ClientID)
		if db.IsNotFound(err) {
			return nil, tools.NotFound("client")
		} else if err != nil {
			return nil, err
		}
		subject.Company = client.Name
	default:
		return nil, tools.InvalidInput("Give the lead_id or client_id the checkup is for.")
	}

	if allowed, err := mayStartFor(ctx, call.User, subject.ClientID); err != nil {
		return nil, err
	} else if !allowed {
		return nil, tools.NotFound("client")
	}

	on := date.Today(ctx)
	if input.PerformedOn != nil {
		on = *input.PerformedOn
	}
	assessment, err := Start(ctx, template, subject, on, call.User)
	if err != nil {
		return nil, err
	}

	return map[string]any{"assessment": brief(assessment)}, nil
}

func findAssessment(ctx context.Context, call tools.Invocation) (Assessment, error) {
	input, err := tools.Input[getRequest](call)
	if err != nil {
		return Assessment{}, err
	}
	return toolAssessment(ctx, call.User, input.AssessmentID, manageAssessments)
}

type answerRequest struct {
	Key     string  `json:"key"`
	Value   *string `json:"value"`
	Note    *string `json:"note"`
	Risk    *Risk   `json:"risk"`
	Finding *string `json:"finding"`
}

func answerTool(ctx context.Context, call tools.Invocation) (any, error) {
	assessment, err := findAssessment(ctx, call)
	if err != nil {
		return nil, err
	}
	input, err := tools.Input[answerRequest](call)
	if err != nil {
		return nil, err
	}
	item, ok := assessment.item(input.Key)
	if !ok {
		return nil, tools.InvalidInput("The checkup has no item with that key. assessments_get lists them.")
	}
	if item.Kind == KindCheck && input.Value != nil && *input.Value != "" && !slices.Contains(checkAnswers, *input.Value) {
		return nil, tools.InvalidInput("A check item's value is yes, no, unsure, or na.")
	}
	if input.Risk != nil && !slices.Contains(risks, *input.Risk) {
		return nil, tools.InvalidInput("risk must be low, medium, high, or critical.")
	}

	answer, err := Record(ctx, assessment, item.Key, Response{Value: input.Value, Note: input.Note, Risk: input.Risk, Finding: input.Finding})
	if err != nil {
		return nil, err
	}

	return map[string]any{"answer": answer}, nil
}

type completion struct {
	Summary *string `json:"summary"`
}

func completeTool(ctx context.Context, call tools.Invocation) (any, error) {
	assessment, err := findAssessment(ctx, call)
	if err != nil {
		return nil, err
	}
	input, err := tools.Input[completion](call)
	if err != nil {
		return nil, err
	}
	if assessment.Status == Completed {
		return nil, tools.InvalidInput("That checkup is already finished.")
	}
	if err := Complete(ctx, &assessment, input.Summary, call.User); err != nil {
		return nil, err
	}

	return map[string]any{"assessment": brief(assessment)}, nil
}

func shareTool(ctx context.Context, call tools.Invocation) (any, error) {
	assessment, err := findAssessment(ctx, call)
	if err != nil {
		return nil, err
	}
	switch {
	case assessment.Status != Completed:
		return nil, tools.InvalidInput("Finish the checkup before sharing its report.")
	case assessment.ClientID == nil:
		return nil, tools.InvalidInput("This checkup is for a lead with no client record, so there's no portal to share it in.")
	}
	if err := Share(ctx, &assessment, call.User); err != nil {
		return nil, err
	}

	return map[string]any{"assessment": brief(assessment)}, nil
}

type proposalRequest struct {
	Title     string     `json:"title"`
	Intro     *string    `json:"intro"`
	PlanID    *int64     `json:"plan_id"`
	Quantity  int        `json:"quantity"`
	ExpiresOn *date.Date `json:"expires_on"`
	Lines     []struct {
		Description string          `json:"description"`
		Quantity    numeric.Decimal `json:"quantity"`
		UnitPrice   numeric.Decimal `json:"unit_price"`
	} `json:"lines"`
}

func draftProposalTool(ctx context.Context, call tools.Invocation) (any, error) {
	if allowed, err := call.User.Can(ctx, writeProposals); err != nil {
		return nil, err
	} else if !allowed {
		return nil, tools.Denied("Drafting a proposal needs permission to write proposals.")
	}
	assessment, err := findAssessment(ctx, call)
	if err != nil {
		return nil, err
	}
	input, err := tools.Input[proposalRequest](call)
	if err != nil {
		return nil, err
	}
	if assessment.Status != Completed {
		return nil, tools.InvalidInput("Finish the checkup before writing its proposal.")
	}
	if strings.TrimSpace(input.Title) == "" {
		return nil, tools.InvalidInput("A proposal needs a title.")
	}

	today := date.Today(ctx)
	offer := Offer{Title: strings.TrimSpace(input.Title), Quantity: max(input.Quantity, 1), ExpiresOn: today.AddDays(30)}
	if input.ExpiresOn != nil {
		if input.ExpiresOn.Before(today) {
			return nil, tools.InvalidInput("expires_on can't be in the past.")
		}
		offer.ExpiresOn = *input.ExpiresOn
	}
	if input.Intro != nil {
		offer.Intro = strings.TrimSpace(*input.Intro)
	}
	if input.PlanID != nil {
		plan, err := model.Find[agreements.Plan](ctx, *input.PlanID)
		if db.IsNotFound(err) {
			return nil, tools.NotFound("plan")
		} else if err != nil {
			return nil, err
		}
		offer.Plan = &plan
	}
	for _, line := range input.Lines {
		offer.Lines = append(offer.Lines, invoicing.Line{Description: strings.TrimSpace(line.Description), Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	proposal, err := WriteProposal(ctx, &assessment, offer, call.User)
	if errors.Is(err, ErrNoSubject) {
		return nil, tools.InvalidInput(err.Error())
	} else if err != nil {
		return nil, err
	}

	return map[string]any{"proposal": proposal}, nil
}

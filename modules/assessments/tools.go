package assessments

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/tools"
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
	query := model.Query[Assessment]().With("user").OrderByDesc("performed_on").OrderByDesc("id").Limit(50)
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
	assessment, err := model.Query[Assessment]().With("user").WhereEq("id", input.AssessmentID).First(ctx)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("assessment")
	} else if err != nil {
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

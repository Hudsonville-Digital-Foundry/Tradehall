package assessments

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/files"
	"tradehall/core/lists"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/modules/leads"
	"tradehall/modules/proposals"
)

func assessmentPath(assessment Assessment) string {
	return fmt.Sprintf("/checkups/%d", assessment.ID)
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewAssessments); err != nil {
		return web.Fail(err)
	}
	visible, err := visibleAssessments(r, user, viewAssessments)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := access.ScopeClients(r, user, viewAssessments)
	if err != nil {
		return web.Fail(err)
	}
	client, err := lists.ClientFilter[Assessment](r, clients, "assessments.client_id")
	if err != nil {
		return web.Fail(err)
	}
	found, list, err := lists.Get(r, model.Query[Assessment]().Scope(visible).With("user"), lists.Spec[Assessment]{
		SearchPlaceholder: "Find a checkup by business or checklist",
		Search: func(q *model.Builder[Assessment], pattern string) *model.Builder[Assessment] {
			return q.WhereLike("assessments.company", pattern, false).OrWhereLike("assessments.name", pattern, false)
		},
		Sorts: map[string]string{
			"company": "lower(assessments.company)", "performed": "assessments.performed_on",
		},
		Sort: "performed", Direction: "desc", Tiebreak: "assessments.id",
		Filters: []lists.Filter[Assessment]{
			lists.Tabs(lists.Is[Assessment]("status", "Status", "assessments.status",
				lists.Option{Value: "", Label: "All"},
				lists.Option{Value: string(InProgress), Label: "Underway"},
				lists.Option{Value: string(Completed), Label: "Finished"},
			)),
			{
				Key: "for", Label: "For",
				Options: []lists.Option{{Value: "client", Label: "Clients"}, {Value: "lead", Label: "Leads"}},
				Apply: func(q *model.Builder[Assessment], value string) *model.Builder[Assessment] {
					if value == "lead" {
						return q.WhereNull("assessments.client_id")
					}

					return q.WhereNotNull("assessments.client_id")
				},
			},
			lists.Assignee[Assessment](user, "assessments.user_id", "Done by"),
			client,
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	rows, err := summaries(r, found)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, manageAssessments)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Assessments/Index", inertia.Props{"assessments": rows, "list": list, "can_manage": canManage})
}

// summaries gives each checkup its progress and finding counts, for lists.
func summaries(ctx context.Context, found []Assessment) ([]map[string]any, error) {
	rows := make([]map[string]any, len(found))
	if len(found) == 0 {
		return rows, nil
	}
	ids := make([]int64, len(found))
	for i, assessment := range found {
		ids[i] = assessment.ID
	}
	answers, err := model.Query[Answer]().WhereIn("assessment_id", ids).Get(ctx)
	if err != nil {
		return nil, err
	}
	byAssessment := map[int64][]Answer{}
	for _, answer := range answers {
		byAssessment[answer.AssessmentID] = append(byAssessment[answer.AssessmentID], answer)
	}
	for i, assessment := range found {
		rows[i] = summary(assessment, byAssessment[assessment.ID])
	}

	return rows, nil
}

func summary(assessment Assessment, answers []Answer) map[string]any {
	answered, total := Progress(assessment, answers)
	counts := map[Risk]int{}
	for _, finding := range Findings(assessment, answers) {
		counts[finding.Risk]++
	}
	var by *string
	if assessment.User != nil {
		by = &assessment.User.Name
	}

	return map[string]any{
		"id": assessment.ID, "name": assessment.Name, "company": assessment.Company, "lead_id": assessment.LeadID,
		"client_id": assessment.ClientID, "performed_on": assessment.PerformedOn, "status": assessment.Status,
		"completed_at": assessment.CompletedAt, "answered": answered, "total": total, "counts": counts, "by": by,
	}
}

type CreateQuery struct {
	Lead   *int64 `json:"lead"`
	Client *int64 `json:"client"`
}

func create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageAssessments); err != nil {
		return web.Fail(err)
	}
	query, err := r.Query[CreateQuery]()
	if err != nil {
		return web.Fail(err)
	}
	templates, err := model.Query[Template]().WhereEq("active", true).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	templateOptions := make([]map[string]any, len(templates))
	for i, template := range templates {
		templateOptions[i] = map[string]any{"id": template.ID, "name": template.Name, "description": template.Description, "items": template.ItemCount()}
	}
	open, err := model.Query[leads.Lead]().WhereIn("stage", []any{leads.NewLead, leads.CheckupBooked, leads.CheckupDone, leads.ProposalSent}).
		OrderBy("company").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	// Leads with a checkup booked come first: they're who a checkup is usually for.
	slices.SortStableFunc(open, func(a, b leads.Lead) int {
		return boolRank(b.Stage == leads.CheckupBooked) - boolRank(a.Stage == leads.CheckupBooked)
	})
	leadOptions := make([]map[string]any, len(open))
	for i, lead := range open {
		leadOptions[i] = map[string]any{"id": lead.ID, "company": lead.Company, "stage": lead.Stage, "stage_label": lead.Stage.Label()}
	}
	choices, err := access.ScopeClients(r, models.CurrentUser(r), manageAssessments)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := model.Query[models.Client]().Scope(choices).Scope(models.Unarchived).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	clientOptions := make([]map[string]any, len(clients))
	for i, client := range clients {
		clientOptions[i] = map[string]any{"id": client.ID, "name": client.Name}
	}

	return inertia.Render("Assessments/Create", inertia.Props{
		"templates": templateOptions, "leads": leadOptions, "clients": clientOptions, "today": date.Today(r),
		"lead_id": query.Lead, "client_id": query.Client,
	})
}

func boolRank(b bool) int {
	if b {
		return 1
	}

	return 0
}

type StartForm struct {
	TemplateID  int64     `json:"template_id"`
	LeadID      *int64    `json:"lead_id"`
	ClientID    *int64    `json:"client_id"`
	PerformedOn date.Date `json:"performed_on"`
}

func (f *StartForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TemplateID, rule.Required, model.Exists[Template]()),
		rule.Field(&f.LeadID, model.Exists[leads.Lead]()),
		rule.Field(&f.ClientID, model.Exists[models.Client]()),
		rule.Field(&f.PerformedOn, rule.Required),
	)
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageAssessments); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[StartForm]()
	if err != nil {
		return web.Fail(err)
	}
	template, err := model.Find[Template](r, input.TemplateID)
	if err != nil {
		return web.Fail(err)
	}
	subject := Subject{LeadID: input.LeadID, ClientID: input.ClientID}
	switch {
	case input.LeadID != nil:
		lead, err := model.Find[leads.Lead](r, *input.LeadID)
		if err != nil {
			return web.Fail(err)
		}
		subject.Company = lead.Company
		if subject.ClientID == nil {
			subject.ClientID = lead.ClientID
		}
	case input.ClientID != nil:
		client, err := model.Find[models.Client](r, *input.ClientID)
		if err != nil {
			return web.Fail(err)
		}
		subject.Company = client.Name
	default:
		return web.Back().WithError("lead_id", "Pick the lead or client the checkup is for.")
	}
	if allowed, err := mayStartFor(r, user, subject.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Back().WithError("client_id", "Pick a client you look after.")
	}
	assessment, err := Start(r, template, subject, input.PerformedOn, user)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(assessmentPath(assessment))
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewAssessments); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, viewAssessments)
	if err != nil {
		return web.Fail(err)
	}
	answers, err := model.Query[Answer]().WhereEq("assessment_id", assessment.ID).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	photos, err := model.Query[Photo]().WhereEq("assessment_id", assessment.ID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	byKey := map[string]Answer{}
	for _, answer := range answers {
		byKey[answer.ItemKey] = answer
	}
	canManage, err := access.Allows(r, user, manageAssessments, assessmentRecord(assessment))
	if err != nil {
		return web.Fail(err)
	}
	var lead map[string]any
	if assessment.LeadID != nil {
		if found, err := model.Find[leads.Lead](r, *assessment.LeadID); err == nil {
			lead = map[string]any{"id": found.ID, "company": found.Company, "stage": found.Stage, "stage_label": found.Stage.Label()}
		} else if !db.IsNotFound(err) {
			return web.Fail(err)
		}
	}

	canPropose := false
	if canManage {
		if canPropose, err = user.Can(r, writeProposals); err != nil {
			return web.Fail(err)
		}
	}
	var proposal map[string]any
	if assessment.ProposalID != nil {
		if found, err := model.Find[proposals.Proposal](r, *assessment.ProposalID); err == nil {
			proposal = map[string]any{"id": found.ID, "number": found.Number, "status": found.Status}
		} else if !db.IsNotFound(err) {
			return web.Fail(err)
		}
	}

	return inertia.Render("Assessments/Show", inertia.Props{
		"assessment": summary(assessment, answers), "summary": assessment.Summary, "summary_html": markdown.NoteOf(assessment.Summary), "sections": assessment.Sections.V,
		"answers": byKey, "photos": photos, "findings": Findings(assessment, answers), "lead": lead,
		"can_manage": canManage, "can_propose": canPropose, "risks": risks, "shared_at": assessment.SharedAt,
		"proposal": proposal,
	})
}

func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageAssessments); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, manageAssessments)
	if err != nil {
		return web.Fail(err)
	}
	if err := Delete(r, assessment); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Checkup deleted.")

	return web.Redirect("/checkups")
}

type AnswerForm struct {
	Value   *string `json:"value"`
	Note    *string `json:"note"`
	Risk    *Risk   `json:"risk"`
	Finding *string `json:"finding"`
}

func (f *AnswerForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Value, rule.Max(5_000)),
		rule.Field(&f.Note, rule.Max(5_000)),
		rule.Field(&f.Risk, rule.In(risks...)),
		rule.Field(&f.Finding, rule.Max(5_000)),
	)
}

// updateAnswer handles PUT /checkups/{assessment}/answers/{key}. Fields left out keep their value.
func updateAnswer(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageAssessments); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, manageAssessments)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[AnswerForm]()
	if err != nil {
		return web.Fail(err)
	}
	item, ok := assessment.item(r.PathValue("key"))
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if item.Kind == KindCheck && input.Value != nil && *input.Value != "" && !slices.Contains(checkAnswers, *input.Value) {
		return web.Back().WithError("value", "Answer yes, no, unsure, or not applicable.")
	}
	response := Response{Value: input.Value, Note: input.Note, Risk: input.Risk, Finding: input.Finding}
	if _, err := Record(r, assessment, item.Key, response); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

type CompletionForm struct {
	Summary *string `json:"summary"`
}

func (f *CompletionForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Summary, rule.Max(20_000)))
}

// storeCompletion handles POST /checkups/{assessment}/completion: the checkup is done.
func storeCompletion(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageAssessments); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, manageAssessments)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[CompletionForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := Complete(r, &assessment, input.Summary, user); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Checkup finished.")

	return web.Redirect(assessmentPath(assessment))
}

// destroyCompletion handles DELETE /checkups/{assessment}/completion: reopen a finished checkup.
func destroyCompletion(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageAssessments); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, manageAssessments)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &assessment, db.Values{"status": InProgress, "completed_at": nil}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Checkup reopened.")

	return web.Redirect(assessmentPath(assessment))
}

const maxPhotoKB = 15 * 1024

type PhotoForm struct {
	Photo   *web.Upload `json:"photo"`
	ItemKey *string     `json:"item_key"`
	Caption *string     `json:"caption"`
}

func (f *PhotoForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Photo, rule.Required, rule.Image, rule.Max(maxPhotoKB)),
		rule.Field(&f.ItemKey, rule.Max(100)),
		rule.Field(&f.Caption, rule.Max(255)),
	)
}

func storePhoto(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageAssessments); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, manageAssessments)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[PhotoForm]()
	if err != nil {
		return web.Fail(err)
	}
	if input.ItemKey != nil && *input.ItemKey != "" {
		if _, ok := assessment.item(*input.ItemKey); !ok {
			return web.Back().WithError("item_key", "The checkup has no such item.")
		}
	}
	file, err := input.Photo.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer file.Close()
	if _, err := AddPhoto(r, assessment, NewPhoto{
		Name: input.Photo.Name, Reader: file, ItemKey: blankToNil(input.ItemKey), Caption: blankToNil(input.Caption),
	}); errors.Is(err, ErrNotImage) {
		return web.Back().WithError("photo", "Add a JPEG, PNG, GIF, or WebP photo.")
	} else if err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func findPhoto(r *web.Request, assessment Assessment) (Photo, error) {
	return model.Query[Photo]().WhereEq("assessment_id", assessment.ID).WhereEq("id", r.PathValue("photo")).First(r)
}

func showPhoto(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), viewAssessments); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, viewAssessments)
	if err != nil {
		return web.Fail(err)
	}
	photo, err := findPhoto(r, assessment)
	if err != nil {
		return web.Fail(err)
	}
	if !slices.Contains(imageTypes, photo.ContentType) {
		return web.Abort(http.StatusNotFound)
	}
	disk, err := files.Uploads(r)
	if err != nil {
		return web.Fail(err)
	}

	return disk.Show(r, photo.Path, photo.ContentType)
}

func destroyPhoto(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageAssessments); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, manageAssessments)
	if err != nil {
		return web.Fail(err)
	}
	photo, err := findPhoto(r, assessment)
	if err != nil {
		return web.Fail(err)
	}
	if err := DeletePhoto(r, photo); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func clientTab(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewAssessments); err != nil {
		return web.Fail(err)
	}
	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := access.MayUseForClient(r, user, viewAssessments, client.ID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Fail(&web.Error{Status: http.StatusNotFound})
	}
	visible, err := visibleAssessments(r, user, viewAssessments)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Assessment]().Scope(visible).With("user").WhereEq("client_id", client.ID).OrderByDesc("performed_on").OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := summaries(r, found)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.MayUseForClient(r, user, manageAssessments, client.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Assessments/ClientTab", inertia.Props{"client": client, "assessments": rows, "can_manage": canManage})
}

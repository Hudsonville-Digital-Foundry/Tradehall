package assessments

import (
	"context"
	"fmt"
	"html/template"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/markdown"
	"tradehall/core/models"
)

func addReportColumns(ctx context.Context) error {
	return schema.Alter(ctx, "assessments", func(table *schema.Blueprint) {
		table.Timestamp("shared_at").Nullable()
		table.BigInteger("proposal_id").Nullable()
		table.BigInteger("plan_id").Nullable()
		table.Integer("plan_quantity").Nullable()
	})
}

// Readiness is how a checkup's answer stands against a question cyber insurers ask.
type Readiness string

const (
	Ready      Readiness = "ready"
	Gap        Readiness = "gap"
	Unverified Readiness = "unverified"
	NotNeeded  Readiness = "not_needed"
)

// InsuranceItem is one insurance question in the report.
type InsuranceItem struct {
	ItemKey string    `json:"item_key"`
	Section string    `json:"section"`
	Prompt  string    `json:"prompt"`
	Status  Readiness `json:"status"`
}

// ReportFinding is a finding as the client reads it: no tech notes.
type ReportFinding struct {
	ItemKey        string `json:"item_key"`
	Section        string `json:"section"`
	Risk           Risk   `json:"risk"`
	Insurance      bool   `json:"insurance"`
	Finding        string `json:"finding"`
	Recommendation string `json:"recommendation"`
}

// Report is what the client sees of a finished checkup. Tips, notes, and photos stay with staff.
type Report struct {
	ID          int64           `json:"id"`
	Name        string          `json:"name"`
	Company     string          `json:"company"`
	PerformedOn date.Date       `json:"performed_on"`
	PreparedBy  *string         `json:"prepared_by"`
	Summary     *string         `json:"summary"`
	SummaryHTML template.HTML   `json:"summary_html,omitzero"`
	Counts      map[Risk]int    `json:"counts"`
	Findings    []ReportFinding `json:"findings"`
	Insurance   []InsuranceItem `json:"insurance"`
	// InsuranceReady counts the insurance questions answered yes, out of those that apply.
	InsuranceReady int `json:"insurance_ready"`
	InsuranceTotal int `json:"insurance_total"`
}

// BuildReport turns a checkup's answers into its report.
func BuildReport(assessment Assessment, answers []Answer) Report {
	report := Report{
		ID: assessment.ID, Name: assessment.Name, Company: assessment.Company, PerformedOn: assessment.PerformedOn,
		Summary: assessment.Summary, SummaryHTML: markdown.NoteOf(assessment.Summary), Counts: map[Risk]int{}, Findings: []ReportFinding{}, Insurance: []InsuranceItem{},
	}
	if assessment.User != nil {
		report.PreparedBy = &assessment.User.Name
	}
	for _, finding := range Findings(assessment, answers) {
		report.Counts[finding.Risk]++
		text := finding.Finding
		if text == "" {
			text = finding.Prompt
		}
		report.Findings = append(report.Findings, ReportFinding{
			ItemKey: finding.ItemKey, Section: finding.Section, Risk: finding.Risk, Insurance: finding.Insurance,
			Finding: text, Recommendation: finding.Recommendation,
		})
	}

	byKey := map[string]Answer{}
	for _, answer := range answers {
		byKey[answer.ItemKey] = answer
	}
	for _, section := range assessment.Sections.V {
		for _, item := range section.Items {
			if !item.Insurance || item.Kind != KindCheck {
				continue
			}
			status := Unverified
			if answer, ok := byKey[item.Key]; ok && answer.Value != nil {
				switch *answer.Value {
				case Yes:
					status = Ready
				case No:
					status = Gap
				case NA:
					status = NotNeeded
				}
			}
			if status != NotNeeded {
				report.InsuranceTotal++
			}
			if status == Ready {
				report.InsuranceReady++
			}
			report.Insurance = append(report.Insurance, InsuranceItem{ItemKey: item.Key, Section: section.Title, Prompt: item.Prompt, Status: status})
		}
	}

	return report
}

func reportOf(ctx context.Context, assessment Assessment) (Report, error) {
	answers, err := model.Query[Answer]().WhereEq("assessment_id", assessment.ID).Get(ctx)
	if err != nil {
		return Report{}, err
	}

	return BuildReport(assessment, answers), nil
}

// showReport handles GET /checkups/{assessment}/report: the client's report, to print or save as a PDF.
func showReport(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), viewAssessments); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, viewAssessments)
	if err != nil {
		return web.Fail(err)
	}
	report, err := reportOf(r, assessment)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Assessments/Report", inertia.Props{"report": report, "back": assessmentPath(assessment)})
}

// storeSharing handles POST /checkups/{assessment}/sharing: show the report in the client's portal.
func storeSharing(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageAssessments); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, manageAssessments)
	if err != nil {
		return web.Fail(err)
	}
	if assessment.Status != Completed {
		return web.Back().WithError("sharing", "Finish the checkup before sharing its report.")
	}
	if assessment.ClientID == nil {
		return web.Back().WithError("sharing", "The lead isn't a client yet, so there's no portal to share with. Print the report instead.")
	}
	if err := Share(r, &assessment, user); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "The report is in the client's portal.")

	return web.Redirect(assessmentPath(assessment))
}

// destroySharing handles DELETE /checkups/{assessment}/sharing.
func destroySharing(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageAssessments); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, manageAssessments)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &assessment, db.Values{"shared_at": nil}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "The report is no longer in the portal.")

	return web.Redirect(assessmentPath(assessment))
}

// Share puts a finished checkup's report in its client's portal.
func Share(ctx context.Context, assessment *Assessment, by *models.User) error {
	if assessment.SharedAt != nil {
		return nil
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, assessment, db.Values{"shared_at": date.Now(ctx)}); err != nil {
			return err
		}

		return record(ctx, *assessment, by, fmt.Sprintf("Shared the %s report in the portal.", assessment.Name))
	})
}

// sharedCheckups are the finished checkups shared in the portal that the contact's portal access
// reaches.
func sharedCheckups(ctx context.Context, user *models.User) (*model.Builder[Assessment], error) {
	visible, err := visibleAssessments(ctx, user, portalCheckupsKey)
	if err != nil {
		return nil, err
	}

	return model.Query[Assessment]().Scope(visible).WhereEq("status", Completed).WhereNotNull("shared_at"), nil
}

// portalHasCheckups shows Checkups in the portal once a report is shared.
func portalHasCheckups(ctx context.Context, user *models.User) (bool, int, error) {
	shared, err := sharedCheckups(ctx, user)
	if err != nil {
		return false, 0, err
	}
	exists, err := shared.Exists(ctx)

	return exists, 0, err
}

func portalIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalCheckupsKey); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}
	shared, err := sharedCheckups(r, user)
	if err != nil {
		return web.Fail(err)
	}
	found, err := shared.With("user").OrderByDesc("performed_on").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]map[string]any, len(found))
	for i, assessment := range found {
		report, err := reportOf(r, assessment)
		if err != nil {
			return web.Fail(err)
		}
		rows[i] = map[string]any{
			"id": assessment.ID, "name": assessment.Name, "performed_on": assessment.PerformedOn, "counts": report.Counts,
			"insurance_ready": report.InsuranceReady, "insurance_total": report.InsuranceTotal,
		}
	}

	return inertia.Render("Assessments/Portal/Index", inertia.Props{"checkups": rows})
}

func portalAssessment(r *web.Request) (Assessment, *web.Response) {
	user := models.CurrentUser(r)
	if user.ClientID == nil {
		return Assessment{}, web.Abort(http.StatusNotFound)
	}
	shared, err := sharedCheckups(r, user)
	if err != nil {
		return Assessment{}, web.Fail(err)
	}
	assessment, err := shared.With("user").WhereEq("id", r.PathValue("assessment")).First(r)
	if db.IsNotFound(err) {
		return assessment, web.Abort(http.StatusNotFound)
	} else if err != nil {
		return assessment, web.Fail(err)
	}

	return assessment, nil
}

func portalShow(r *web.Request) *web.Response {
	assessment, failed := portalAssessment(r)
	if failed != nil {
		return failed
	}
	report, err := reportOf(r, assessment)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Assessments/Portal/Show", inertia.Props{"report": report})
}

func portalPrint(r *web.Request) *web.Response {
	assessment, failed := portalAssessment(r)
	if failed != nil {
		return failed
	}
	report, err := reportOf(r, assessment)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Assessments/Report", inertia.Props{"report": report, "back": fmt.Sprintf("/portal/checkups/%d", assessment.ID)})
}

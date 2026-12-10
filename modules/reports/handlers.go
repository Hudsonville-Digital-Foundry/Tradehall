package reports

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/lists"
	"tradehall/core/markdown"
	"tradehall/core/models"
)

type GenerateForm struct {
	ClientID *int64 `json:"client_id"`
	Month    string `json:"month"`
}

func (f *GenerateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Month, rule.Required, rule.Regex(`^\d{4}-(0[1-9]|1[0-2])$`)),
	)
}

type NoteForm struct {
	Note *string `json:"note"`
}

func (f *NoteForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Note, rule.Max(20_000)))
}

type OptionsForm struct {
	AutoSend bool     `json:"auto_send"`
	Skip     []string `json:"skip"`
}

func (f *OptionsForm) Rules() validation.Rules {
	return validation.For(f)
}

// row is a report as lists show it.
func row(report Report) map[string]any {
	return map[string]any{
		"id": report.ID, "client_id": report.ClientID, "client": report.Client, "month": report.Month,
		"label": report.Period().Label(), "status": report.Status, "generated_at": report.GeneratedAt,
		"sent_at": report.SentAt, "sections": len(report.Sections.V),
	}
}

func rows(found []Report) []map[string]any {
	out := make([]map[string]any, len(found))
	for i, report := range found {
		out[i] = row(report)
	}

	return out
}

// detail is a report with its note and sections, as the review page and the portal show it.
func detail(report Report) map[string]any {
	out := row(report)
	out["note"], out["note_html"], out["content"] = report.Note, markdown.NoteOf(report.Note), report.Sections.V

	return out
}

func manageableClients(r *web.Request) ([]models.Client, error) {
	choices, err := access.ScopeClients(r, models.CurrentUser(r), ManagePermission)
	if err != nil {
		return nil, err
	}

	return model.Query[models.Client]().Scope(choices).OrderBy("name").Get(r)
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	visible, err := visibleReports(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	months, err := model.Query[Report]().Scope(visible).Distinct().OrderByDesc("month").Pluck[string](r, "month")
	if err != nil {
		return web.Fail(err)
	}
	monthOptions := make([]lists.Option, 0, len(months))
	for _, month := range months {
		if period, err := PeriodOf(month); err == nil {
			monthOptions = append(monthOptions, lists.Option{Value: month, Label: period.Label()})
		}
	}
	clients, err := access.ScopeClients(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	client, err := lists.ClientFilter[Report](r, clients, "client_reports.client_id")
	if err != nil {
		return web.Fail(err)
	}
	found, list, err := lists.Get(r, model.Query[Report]().Scope(visible).With("client"), lists.Spec[Report]{
		SearchPlaceholder: "Find a client's report",
		Search: func(q *model.Builder[Report], pattern string) *model.Builder[Report] {
			return lists.OrClientNamed(q.WhereRaw("1 = 0"), "client_reports.client_id", pattern)
		},
		Sorts: map[string]string{"client": lists.ClientName("client_reports.client_id"), "month": "client_reports.month"},
		Sort:  "month", Direction: "desc", Tiebreak: "client_reports.id",
		Filters: []lists.Filter[Report]{
			lists.Tabs(lists.Is[Report]("status", "Status", "client_reports.status",
				lists.Option{Value: "", Label: "All"}, lists.Option{Value: string(Draft), Label: "Drafts"},
				lists.Option{Value: string(Sent), Label: "Sent"},
			)),
			lists.Is[Report]("month", "Month", "client_reports.month", monthOptions...),
			client,
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{
		"reports": rows(found), "list": list, "can_manage": canManage,
		"last_month": LastMonth(r).Month, "clients": []map[string]any{}, "options": Options{Skip: []string{}},
		"section_choices": SectionChoices(r),
	}
	if canManage {
		clients, err := manageableClients(r)
		if err != nil {
			return web.Fail(err)
		}
		options := make([]map[string]any, len(clients))
		for i, client := range clients {
			options[i] = map[string]any{"id": client.ID, "name": client.Name}
		}
		props["clients"] = options
		if props["options"], err = LoadOptions(r); err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("Reports/Index", props)
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[GenerateForm]()
	if err != nil {
		return web.Fail(err)
	}
	period, err := PeriodOf(input.Month)
	if err != nil {
		return web.Invalid("month", err.Error())
	}
	if input.ClientID == nil {
		clients, err := manageableClients(r)
		if err != nil {
			return web.Fail(err)
		}
		result, err := GenerateAll(r, period, clients, false)
		if err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "toast", fmt.Sprintf("%d reports generated for %s. %d clients had nothing to report.", result.Created, period.Label(), result.Empty))

		return web.Redirect("/reports?month=" + period.Month)
	}
	if allowed, err := access.MayUseForClient(r, user, ManagePermission, *input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}
	report, err := Generate(r, *input.ClientID, period, user)
	if errors.Is(err, ErrNothingToReport) || errors.Is(err, ErrAlreadySent) {
		return web.Invalid("month", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Report generated. Look it over, add a note, and send it.")

	return web.Redirect(reportPath(report))
}

func updateOptions(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[OptionsForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := SaveOptions(r, Options{AutoSend: input.AutoSend, Skip: input.Skip}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Saved.")

	return web.Redirect("/reports")
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	report, err := staffReport(r, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.Allows(r, user, ManagePermission, clientRecord(report.ClientID))
	if err != nil {
		return web.Fail(err)
	}
	recipients, err := models.Recipients(r, report.ClientID)
	if err != nil {
		return web.Fail(err)
	}
	to := make([]string, len(recipients))
	for i, recipient := range recipients {
		to[i] = recipient.MailAddress().Email
	}

	return inertia.Render("Reports/Show", inertia.Props{"report": detail(report), "can_manage": canManage, "recipients": to})
}

func update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	report, err := staffReport(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[NoteForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := SetNote(r, report, input.Note); errors.Is(err, ErrAlreadySent) {
		return web.Invalid("note", err.Error())
	} else if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Note saved.")

	return web.Redirect(reportPath(report))
}

func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	report, err := staffReport(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if err := Remove(r, report); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Report removed.")

	return web.Redirect("/reports")
}

func storeSend(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	report, err := staffReport(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := Send(r, report, user); errors.Is(err, ErrAlreadySent) || errors.Is(err, ErrNoRecipients) {
		return web.Back().WithError("send", err.Error())
	} else if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Report sent. The client can read it in their portal.")

	return web.Redirect(reportPath(report))
}

func clientTab(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := access.MayUseForClient(r, user, ViewPermission, client.ID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Abort(http.StatusNotFound)
	}
	found, err := model.Query[Report]().With("client").WhereEq("client_id", client.ID).OrderByDesc("month").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.MayUseForClient(r, user, ManagePermission, client.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Reports/ClientTab", inertia.Props{
		"client": client, "reports": rows(found), "can_manage": canManage, "last_month": LastMonth(r).Month,
	})
}

func portalReport(ctx context.Context, user *models.User) (func(*model.Builder[Report]) *model.Builder[Report], error) {
	return visibleReports(ctx, user, portalReports)
}

// portalIndex handles GET /portal/reports: the contact's sent reports, newest first.
func portalIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalReports); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := portalReport(r, user)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Report]().Scope(visible).With("client").WhereEq("status", string(Sent)).OrderByDesc("month").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Reports/Portal", inertia.Props{"reports": rows(found)})
}

// portalShow handles GET /portal/reports/{report}: one sent report.
func portalShow(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalReports); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := portalReport(r, user)
	if err != nil {
		return web.Fail(err)
	}
	report, err := model.Query[Report]().Scope(visible).With("client").WhereEq("status", string(Sent)).Find(r, r.PathValue("report"))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Reports/PortalShow", inertia.Props{"report": detail(report)})
}

package websites

import (
	"context"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/lists"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/modules/agreements"
	"tradehall/modules/invoicing"
	"tradehall/modules/timesheets"
)

const (
	manageQuotes = "invoicing.invoices.manage"
	logTime      = "timesheets.time.log"
)

type ChangeForm struct {
	WebsiteID int64  `json:"website_id"`
	Title     string `json:"title"`
	Details   string `json:"details"`
}

func (f *ChangeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.WebsiteID, rule.Required),
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.Details, rule.Required, rule.Max(20_000)),
	)
}

type HoursForm struct {
	Estimate *numeric.Decimal `json:"estimate_hours"`
	Note     *string          `json:"note"`
}

func (f *HoursForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Estimate, rule.DecimalBetween(0, 2), rule.Min(0.25), rule.Max(1_000)),
		rule.Field(&f.Note, rule.Max(20_000)),
	)
}

type ChangeQuoteForm struct {
	ExpiresOn date.Date           `json:"expires_on"`
	DueDays   int                 `json:"due_days"`
	Notes     *string             `json:"notes"`
	Lines     []invoicing.NewLine `json:"lines"`
}

func (f *ChangeQuoteForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ExpiresOn, rule.Required, rule.TodayOrAfter),
		rule.Field(&f.DueDays, rule.Required, rule.Min(1), rule.Max(365)),
		rule.Field(&f.Notes, rule.Max(20_000)),
		rule.Field(&f.Lines, rule.Required, rule.Max(100)),
	)
}

func (f ChangeQuoteForm) draft() QuoteDraft {
	draft := QuoteDraft{ExpiresOn: f.ExpiresOn, DueDays: f.DueDays, Notes: blankNil(f.Notes)}
	for _, line := range f.Lines {
		draft.Lines = append(draft.Lines, invoicing.Line{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	return draft
}

type ChangeTimeForm struct {
	WorkedOn    date.Date       `json:"worked_on"`
	Hours       numeric.Decimal `json:"hours"`
	Description string          `json:"description"`
}

func (f *ChangeTimeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.WorkedOn, rule.Required, rule.TodayOrBefore),
		rule.Field(&f.Hours, rule.Required, rule.DecimalBetween(0, 2), rule.Min(0.25), rule.Max(24)),
		rule.Field(&f.Description, rule.Max(200)),
	)
}

type PreviewForm struct {
	PreviewURL string  `json:"preview_url"`
	Note       *string `json:"note"`
}

func (f *PreviewForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.PreviewURL, rule.Required, rule.Max(2048)),
		rule.Field(&f.Note, rule.Max(20_000)),
	)
}

type NoteForm struct {
	Note *string `json:"note"`
}

func (f *NoteForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Note, rule.Max(20_000)))
}

type CommentForm struct {
	Body     string `json:"body"`
	Internal bool   `json:"internal"`
}

func (f *CommentForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Required, rule.Max(20_000)))
}

// changeFailed turns a step the change's status refuses into an error on the form, and anything
// else into a failure.
func changeFailed(err error, field string) *web.Response {
	if IsChangeError(err) {
		return web.Back().WithError(field, err.Error())
	}

	return web.Fail(err)
}

// changeRow is a change request as lists show it.
func changeRow(change ChangeRequest) map[string]any {
	row := map[string]any{
		"id": change.ID, "client_id": change.ClientID, "website_id": change.WebsiteID, "title": change.Title,
		"status": change.Status, "billing": change.Billing, "estimate_hours": roundHours(change.Estimate), "hours_logged": change.HoursLogged.Round(2),
		"preview_url": change.PreviewURL, "created_at": change.CreatedAt, "updated_at": change.UpdatedAt,
		"approved_at": change.ApprovedAt, "live_at": change.LiveAt, "client": nil, "website": nil,
	}
	if change.Client != nil {
		row["client"] = map[string]any{"id": change.Client.ID, "name": change.Client.Name}
	}
	if change.Website != nil {
		row["website"] = map[string]any{"id": change.Website.ID, "name": change.Website.Name, "url": change.Website.URL}
	}

	return row
}

func changeRows(found []ChangeRequest) []map[string]any {
	rows := make([]map[string]any, len(found))
	for i, change := range found {
		rows[i] = changeRow(change)
	}

	return rows
}

// waitingOnStaff are the statuses where the next step is the business's.
var waitingOnStaff = []string{string(Requested), string(InProgress), string(Approved), string(QuoteDeclined)}

func changeIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	visible, err := visibleChanges(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := access.ScopeClients(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	client, err := lists.ClientFilter[ChangeRequest](r, clients, "website_change_requests.client_id")
	if err != nil {
		return web.Fail(err)
	}
	status := lists.Filter[ChangeRequest]{
		Key: "status", Label: "Status", Tabs: true, Default: "open",
		Options: []lists.Option{
			{Value: "open", Label: "Open"}, {Value: "waiting", Label: "Waiting on client"}, {Value: "done", Label: "Done"}, {Value: "all", Label: "All"},
		},
		Apply: func(q *model.Builder[ChangeRequest], value string) *model.Builder[ChangeRequest] {
			switch value {
			case "waiting":
				return q.WhereIn("website_change_requests.status", []any{string(Quoted), string(InReview)})
			case "done":
				return q.WhereIn("website_change_requests.status", []any{string(Live), string(Cancelled)})
			case "all":
				return q
			default:
				return q.WhereNotIn("website_change_requests.status", []any{string(Live), string(Cancelled)})
			}
		},
	}
	shown, list, err := lists.Get(r, model.Query[ChangeRequest]().Scope(visible).With("client").With("website"), lists.Spec[ChangeRequest]{
		SearchPlaceholder: "Find a change, website, or client",
		Search: func(q *model.Builder[ChangeRequest], pattern string) *model.Builder[ChangeRequest] {
			q = q.WhereLike("website_change_requests.title", pattern, false).OrWhereLike("website_change_requests.details", pattern, false)

			return lists.OrClientNamed(q, "website_change_requests.client_id", pattern)
		},
		Sorts: map[string]string{
			"updated": "website_change_requests.updated_at", "created": "website_change_requests.created_at",
			"title": "lower(website_change_requests.title)", "client": lists.ClientName("website_change_requests.client_id"),
			"status": "case website_change_requests.status when 'requested' then 0 when 'approved' then 1 when 'in_progress' then 2 " +
				"when 'declined' then 3 when 'review' then 4 when 'quoted' then 5 when 'live' then 6 else 7 end",
		},
		Sort: "updated", Direction: "desc", Tiebreak: "website_change_requests.id",
		Filters: []lists.Filter[ChangeRequest]{status, client},
	})
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, ChangesPermission)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Websites/Changes/Index", inertia.Props{"changes": changeRows(shown), "list": list, "can_manage": canManage})
}

type ChangeCreateQuery struct {
	Website *int64 `json:"website"`
}

func changeCreate(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ChangesPermission); err != nil {
		return web.Fail(err)
	}
	query, err := r.Query[ChangeCreateQuery]()
	if err != nil {
		return web.Fail(err)
	}
	visible, err := visibleWebsites(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Website]().Scope(visible).With("client").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	options := []map[string]any{}
	for _, website := range found {
		if allowed, err := access.MayUseForClient(r, user, ChangesPermission, website.ClientID); err != nil {
			return web.Fail(err)
		} else if allowed {
			client := ""
			if website.Client != nil {
				client = website.Client.Name
			}
			options = append(options, map[string]any{"id": website.ID, "name": website.Name, "url": website.URL, "client": client})
		}
	}

	return inertia.Render("Websites/Changes/Create", inertia.Props{"websites": options, "website_id": query.Website})
}

func changeStore(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ChangesPermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[ChangeForm]()
	if err != nil {
		return web.Fail(err)
	}
	website, err := toolWebsite(r, user, input.WebsiteID, ViewPermission)
	if err != nil {
		return web.Invalid("website_id", "Pick a website you look after.")
	}
	if allowed, err := access.MayUseForClient(r, user, ChangesPermission, website.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("website_id", "Pick a website you look after.")
	}
	change, err := RequestChange(r, website, input.Title, input.Details, user)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Change request added.")

	return web.Redirect(changePath(change))
}

// planHours is each of the client's agreements with this month's support hours against what it
// includes, for deciding whether a change fits the plan.
func planHours(ctx context.Context, clientID int64) ([]map[string]any, error) {
	active, err := agreements.Active(ctx, clientID)
	if err != nil {
		return nil, err
	}
	plans := []map[string]any{}
	for _, agreement := range active {
		usage, err := agreements.CurrentUsage(ctx, agreement)
		if err != nil {
			return nil, err
		}
		left := agreement.IncludedHours.Sub(usage.Covered)
		if left.Sign() < 0 {
			left = numeric.FromInt(0)
		}
		plans = append(plans, map[string]any{
			"id": agreement.ID, "name": agreement.Name, "included_hours": agreement.IncludedHours.Round(2),
			"used_hours": usage.Hours.Round(2), "left_hours": left.Round(2),
		})
	}

	return plans, nil
}

// quoteSummary is the change's quote as its pages show it, or nil.
func quoteSummary(ctx context.Context, change ChangeRequest) (any, error) {
	if change.QuoteID == nil {
		return nil, nil
	}
	quote, err := model.Find[invoicing.Quote](ctx, *change.QuoteID)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"id": quote.ID, "number": quote.Number, "status": quote.Status, "total": quote.Total,
		"expires_on": quote.ExpiresOn, "invoice_id": quote.InvoiceID,
	}, nil
}

// entryRows are history entries as pages show them, with the author's name and notes in HTML.
func entryRows(entries []ChangeEntry) []map[string]any {
	rows := make([]map[string]any, len(entries))
	for i, entry := range entries {
		var author any
		if entry.User != nil {
			author = map[string]any{"id": entry.User.ID, "name": entry.User.Name, "is_client": entry.User.ClientID != nil}
		}
		rows[i] = map[string]any{
			"id": entry.ID, "kind": entry.Kind, "body_html": markdown.NoteOf(entry.Body), "hours": roundHours(entry.Hours),
			"preview_url": entry.PreviewURL, "internal": entry.Internal, "created_at": entry.CreatedAt, "author": author,
		}
	}

	return rows
}

func changeShow(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	change, err := staffChange(r, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	entries, err := history(r, change, false)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.Allows(r, user, ChangesPermission, changeRecord(change))
	if err != nil {
		return web.Fail(err)
	}
	canQuote, err := access.MayUseForClient(r, user, manageQuotes, change.ClientID)
	if err != nil {
		return web.Fail(err)
	}
	canLogTime := true
	if change.Billing != nil && *change.Billing == ByHours {
		if canLogTime, err = access.MayUseForClient(r, user, logTime, change.ClientID); err != nil {
			return web.Fail(err)
		}
	}
	plans, err := planHours(r, change.ClientID)
	if err != nil {
		return web.Fail(err)
	}
	quote, err := quoteSummary(r, change)
	if err != nil {
		return web.Fail(err)
	}
	row := changeRow(change)
	row["details_html"] = markdown.Note(change.Details)

	return inertia.Render("Websites/Changes/Show", inertia.Props{
		"change": row, "history": entryRows(entries), "plans": plans, "quote": quote,
		"can_manage": canManage, "can_quote": canManage && canQuote, "can_log_time": canManage && canLogTime,
		"hourly_rate": timesheets.Rate(r), "today": date.Today(r),
	})
}

// managedChange authorizes a staff step on the route's change request.
func managedChange(r *web.Request) (ChangeRequest, error) {
	if err := access.Authorize(r, models.CurrentUser(r), ChangesPermission); err != nil {
		return ChangeRequest{}, err
	}

	return staffChange(r, ChangesPermission)
}

func changeHours(r *web.Request) *web.Response {
	change, err := managedChange(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[HoursForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := UseHours(r, change, input.Estimate, input.Note, models.CurrentUser(r)); err != nil {
		return changeFailed(err, "hours")
	}
	inertia.Flash(r, "toast", "Started on plan hours.")

	return web.Redirect(changePath(change))
}

func changeQuote(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	change, err := managedChange(r)
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := access.MayUseForClient(r, user, manageQuotes, change.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Abort(http.StatusForbidden)
	}
	input, err := r.Validate[ChangeQuoteForm]()
	if err != nil {
		return web.Fail(err)
	}
	_, quote, err := QuoteChange(r, change, input.draft(), user)
	if err != nil {
		return changeFailed(err, "quote")
	}
	inertia.Flash(r, "toast", quote.Number+" sent.")

	return web.Redirect(changePath(change))
}

func changeTime(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	change, err := managedChange(r)
	if err != nil {
		return web.Fail(err)
	}
	if change.Billing != nil && *change.Billing == ByHours {
		if allowed, err := access.MayUseForClient(r, user, logTime, change.ClientID); err != nil {
			return web.Fail(err)
		} else if !allowed {
			return web.Abort(http.StatusForbidden)
		}
	}
	input, err := r.Validate[ChangeTimeForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := LogChangeTime(r, change, input.WorkedOn, input.Hours, input.Description, user); err != nil {
		return changeFailed(err, "hours")
	}
	inertia.Flash(r, "toast", "Time logged.")

	return web.Redirect(changePath(change))
}

func changePreview(r *web.Request) *web.Response {
	change, err := managedChange(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[PreviewForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !validURL(input.PreviewURL) {
		return web.Invalid("preview_url", "Enter the preview's address, such as https://preview.example.com.")
	}
	if _, err := SharePreview(r, change, input.PreviewURL, input.Note, models.CurrentUser(r)); err != nil {
		return changeFailed(err, "preview_url")
	}
	inertia.Flash(r, "toast", "Preview sent to the client.")

	return web.Redirect(changePath(change))
}

func changeLive(r *web.Request) *web.Response {
	change, err := managedChange(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[NoteForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := PublishChange(r, change, input.Note, models.CurrentUser(r)); err != nil {
		return changeFailed(err, "live")
	}
	inertia.Flash(r, "toast", "Marked live. The client has been told.")

	return web.Redirect(changePath(change))
}

func changeComment(r *web.Request) *web.Response {
	change, err := managedChange(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[CommentForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := CommentOnChange(r, change, input.Body, input.Internal, models.CurrentUser(r)); err != nil {
		return changeFailed(err, "body")
	}
	inertia.Flash(r, "toast", "Comment added.")

	return web.Redirect(changePath(change))
}

func changeCancel(r *web.Request) *web.Response {
	change, err := managedChange(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[NoteForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := CancelChange(r, change, input.Note, models.CurrentUser(r)); err != nil {
		return changeFailed(err, "cancel")
	}
	inertia.Flash(r, "toast", "Change request cancelled.")

	return web.Redirect(changePath(change))
}

// portalWebsiteChoices are the contact's websites they can ask for changes to.
func portalWebsiteChoices(r *web.Request, user *models.User) ([]Website, error) {
	visible, err := visibleWebsites(r, user, portalWebsites)
	if err != nil {
		return nil, err
	}
	found, err := model.Query[Website]().Scope(visible).WhereEq("portal_visible", true).OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}
	allowed := []Website{}
	for _, website := range found {
		if ok, err := access.Allows(r, user, portalChanges, websiteRecord(website)); err != nil {
			return nil, err
		} else if ok {
			allowed = append(allowed, website)
		}
	}

	return allowed, nil
}

// portalChangeIndex handles GET /portal/website-changes: the contact's change requests and a
// form to ask for another.
func portalChangeIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalChanges); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := visibleChanges(r, user, portalChanges)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[ChangeRequest]().Scope(visible).With("website").OrderByDesc("updated_at").OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	choices, err := portalWebsiteChoices(r, user)
	if err != nil {
		return web.Fail(err)
	}
	options := make([]map[string]any, len(choices))
	for i, website := range choices {
		options[i] = map[string]any{"id": website.ID, "name": website.Name, "url": website.URL}
	}

	return inertia.Render("Websites/Changes/Portal", inertia.Props{"changes": changeRows(found), "websites": options})
}

func portalChangeStore(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalChanges); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}
	input, err := r.Validate[ChangeForm]()
	if err != nil {
		return web.Fail(err)
	}
	choices, err := portalWebsiteChoices(r, user)
	if err != nil {
		return web.Fail(err)
	}
	var website *Website
	for i := range choices {
		if choices[i].ID == input.WebsiteID {
			website = &choices[i]
		}
	}
	if website == nil {
		return web.Invalid("website_id", "Pick one of your websites.")
	}
	change, err := RequestChange(r, *website, input.Title, input.Details, user)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Thanks. We've got your request.")

	return web.Redirect(portalChangePath(change))
}

// portalChangeShow handles GET /portal/website-changes/{change}: the request, its history without
// staff-only notes, its quote, and the preview to sign off on.
func portalChangeShow(r *web.Request) *web.Response {
	change, err := portalChange(r)
	if err != nil {
		return web.Fail(err)
	}
	entries, err := history(r, change, true)
	if err != nil {
		return web.Fail(err)
	}
	quote, err := quoteSummary(r, change)
	if err != nil {
		return web.Fail(err)
	}
	row := changeRow(change)
	row["details_html"] = markdown.Note(change.Details)
	row["client_may_cancel"] = change.ClientMayCancel()
	var plans []map[string]any
	if change.Billing != nil && *change.Billing == ByHours {
		if plans, err = planHours(r, change.ClientID); err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("Websites/Changes/PortalShow", inertia.Props{
		"change": row, "history": entryRows(entries), "quote": quote, "plans": plans,
	})
}

func portalChangeComment(r *web.Request) *web.Response {
	change, err := portalChange(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[CommentForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := CommentOnChange(r, change, input.Body, false, models.CurrentUser(r)); err != nil {
		return changeFailed(err, "body")
	}
	inertia.Flash(r, "toast", "Comment sent.")

	return web.Redirect(portalChangePath(change))
}

func portalChangeApprove(r *web.Request) *web.Response {
	change, err := portalChange(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[NoteForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := ApproveChange(r, change, input.Note, models.CurrentUser(r)); err != nil {
		return changeFailed(err, "approve")
	}
	inertia.Flash(r, "toast", "Approved. We'll let you know when it's live.")

	return web.Redirect(portalChangePath(change))
}

type RevisionsForm struct {
	Body string `json:"body"`
}

func (f *RevisionsForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Required, rule.Max(20_000)))
}

func portalChangeRevisions(r *web.Request) *web.Response {
	change, err := portalChange(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[RevisionsForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := RequestRevisions(r, change, input.Body, models.CurrentUser(r)); err != nil {
		return changeFailed(err, "body")
	}
	inertia.Flash(r, "toast", "Sent. We'll share a new preview when it's ready.")

	return web.Redirect(portalChangePath(change))
}

func portalChangeCancel(r *web.Request) *web.Response {
	change, err := portalChange(r)
	if err != nil {
		return web.Fail(err)
	}
	if !change.ClientMayCancel() {
		return web.Back().WithError("cancel", "Work has started on this change, so reply here to call it off.")
	}
	input, err := r.Validate[NoteForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := CancelChange(r, change, input.Note, models.CurrentUser(r)); err != nil {
		return changeFailed(err, "cancel")
	}
	inertia.Flash(r, "toast", "Request cancelled.")

	return web.Redirect(portalChangePath(change))
}

// roundHours shows hours with two places whichever database stored them.
func roundHours(hours *numeric.Decimal) *numeric.Decimal {
	if hours == nil {
		return nil
	}
	rounded := hours.Round(2)

	return &rounded
}

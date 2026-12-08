package leads

import (
	"errors"
	"fmt"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/fields"
	"tradehall/core/markdown"
	"tradehall/core/models"
)

type ListQuery struct {
	Stage   *string `json:"stage"`
	Partner *int64  `json:"partner"`
}

type LeadForm struct {
	Company     string     `json:"company"`
	ContactName *string    `json:"contact_name"`
	Email       *string    `json:"email"`
	Phone       *string    `json:"phone"`
	Source      Source     `json:"source"`
	PartnerID   *int64     `json:"partner_id"`
	FollowUpOn  *date.Date `json:"follow_up_on"`
	Notes       *string    `json:"notes"`
}

func (f *LeadForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Company, rule.Required, rule.Max(255)),
		rule.Field(&f.ContactName, rule.Max(255)),
		rule.Field(&f.Email, rule.Email, rule.Max(255)),
		rule.Field(&f.Phone, rule.Max(50)),
		rule.Field(&f.Source, rule.Required, rule.In(sources...)),
		rule.Field(&f.PartnerID, model.Exists[Partner]()),
		rule.Field(&f.Notes, rule.Max(20_000)),
	)
}

func (f LeadForm) details() Details {
	return Details{
		Company: f.Company, ContactName: f.ContactName, Email: f.Email, Phone: f.Phone,
		Source: f.Source, PartnerID: f.PartnerID, FollowUpOn: f.FollowUpOn, Notes: f.Notes,
	}
}

func leadPath(lead Lead) string {
	return fmt.Sprintf("/leads/%d", lead.ID)
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewLeads); err != nil {
		return web.Fail(err)
	}
	query, err := r.Query[ListQuery]()
	if err != nil {
		return web.Fail(err)
	}

	filters := fields.ListFrom(r.URL.Query())
	leads, err := fields.Apply(r, model.Query[Lead]().With("partner").With("client"), "lead", filters)
	if err != nil {
		return web.Fail(err)
	}
	switch {
	case query.Stage == nil || *query.Stage == "open":
		leads = leads.WhereIn("stage", openStageValues())
	case *query.Stage != "all":
		leads = leads.WhereEq("stage", *query.Stage)
	}
	if query.Partner != nil {
		leads = leads.WhereEq("partner_id", *query.Partner)
	}
	list, err := leads.OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.ListPageFor(r, "lead", filters, fields.IDs(list, func(l Lead) int64 { return l.ID }))
	if err != nil {
		return web.Fail(err)
	}
	counts, err := stageCounts(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, manageLeads)
	if err != nil {
		return web.Fail(err)
	}
	stage := "open"
	if query.Stage != nil {
		stage = *query.Stage
	}

	return inertia.Render("Leads/Index", inertia.Props{
		"leads":         list,
		"stage":         stage,
		"counts":        counts,
		"custom_fields": customFields,
		"can_manage":    canManage,
		"today":         date.Today(r),
	})
}

func stageCounts(r *web.Request) (map[Stage]int, error) {
	all, err := model.Query[Lead]().Get(r)
	if err != nil {
		return nil, err
	}
	counts := map[Stage]int{}
	for _, lead := range all {
		counts[lead.Stage]++
	}

	return counts, nil
}

func formProps(r *web.Request) (inertia.Props, error) {
	partners, err := model.Query[Partner]().OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}

	return inertia.Props{"partners": partners}, nil
}

type CreateQuery struct {
	Partner *int64 `json:"partner"`
}

func create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageLeads); err != nil {
		return web.Fail(err)
	}
	query, err := r.Query[CreateQuery]()
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["lead"] = nil
	props["partner_id"] = query.Partner

	return inertia.Render("Leads/Form", props)
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageLeads); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[LeadForm]()
	if err != nil {
		return web.Fail(err)
	}
	lead, err := Create(r, input.details(), user)
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", lead.Company+" added.")

	return web.Redirect(leadPath(lead))
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewLeads); err != nil {
		return web.Fail(err)
	}
	lead, err := model.Query[Lead]().With("partner").With("client").Find(r, r.PathValue("lead"))
	if err != nil {
		return web.Fail(err)
	}
	history, err := History(r, lead)
	if err != nil {
		return web.Fail(err)
	}
	for i, entry := range history {
		history[i].BodyHTML = markdown.Note(entry.Body)
	}
	canManage, err := user.Can(r, manageLeads)
	if err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.PanelFor(r, user, "lead", lead.ID)
	if err != nil {
		return web.Fail(err)
	}
	clients := []models.Client{}
	if canManage && lead.Stage.IsOpen() {
		if clients, err = model.Query[models.Client]().OrderBy("name").Get(r); err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("Leads/Show", inertia.Props{
		"lead":          lead,
		"notes_html":    markdown.NoteOf(lead.Notes),
		"history":       history,
		"clients":       clients,
		"can_manage":    canManage,
		"custom_fields": customFields,
		"today":         date.Today(r),
	})
}

func edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageLeads); err != nil {
		return web.Fail(err)
	}
	lead, err := model.FromRoute[Lead](r, "lead")
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["lead"] = lead
	props["partner_id"] = lead.PartnerID

	return inertia.Render("Leads/Form", props)
}

func update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageLeads); err != nil {
		return web.Fail(err)
	}
	lead, err := model.FromRoute[Lead](r, "lead")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[LeadForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := Update(r, &lead, input.details()); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Lead saved.")

	return web.Redirect(leadPath(lead))
}

func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageLeads); err != nil {
		return web.Fail(err)
	}
	lead, err := model.FromRoute[Lead](r, "lead")
	if err != nil {
		return web.Fail(err)
	}
	if lead.Stage == Won {
		return conflict("A won lead is part of its client's history, so it stays.")
	}
	if err := model.Delete(r, &lead); err != nil {
		return web.Fail(err)
	}
	if err := fields.Forget(r, "lead", lead.ID); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", lead.Company+" deleted.")

	return web.Redirect("/leads")
}

type StageForm struct {
	Stage Stage  `json:"stage"`
	Note  string `json:"note"`
}

func (f *StageForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Stage, rule.Required, rule.In(stages...)),
		rule.Field(&f.Note, rule.Max(5_000)),
	)
}

// moveStage handles POST /leads/{lead}/stage.
func moveStage(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageLeads); err != nil {
		return web.Fail(err)
	}
	lead, err := model.FromRoute[Lead](r, "lead")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[StageForm]()
	if err != nil {
		return web.Fail(err)
	}

	switch err := Move(r, &lead, input.Stage, input.Note, user); {
	case errors.Is(err, ErrClosed):
		return conflict("This lead was already won or lost.")
	case errors.Is(err, ErrUseConvert):
		return web.Back().WithError("stage", "Use Make a client to win a lead.")
	case errors.Is(err, ErrSameStage), errors.Is(err, ErrUnknownStage):
		return web.Back().WithError("stage", "Choose another stage.")
	case err != nil:
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Moved to "+lead.Stage.Label()+".")

	return web.Redirect(leadPath(lead))
}

type NoteForm struct {
	Body       string     `json:"body"`
	FollowUpOn *date.Date `json:"follow_up_on"`
	// SetFollowUp replaces the follow-up date with FollowUpOn, clearing it when that is empty.
	SetFollowUp bool `json:"set_follow_up"`
}

func (f *NoteForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Required, rule.Max(20_000)))
}

// storeNote handles POST /leads/{lead}/notes.
func storeNote(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageLeads); err != nil {
		return web.Fail(err)
	}
	lead, err := model.FromRoute[Lead](r, "lead")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[NoteForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := AddNote(r, &lead, input.Body, user); err != nil {
		return web.Fail(err)
	}
	if input.SetFollowUp && lead.Stage.IsOpen() {
		if err := SetFollowUp(r, &lead, input.FollowUpOn); err != nil {
			return web.Fail(err)
		}
	}

	inertia.Flash(r, "toast", "Note added.")

	return web.Redirect(leadPath(lead))
}

type ConversionForm struct {
	// ClientID links the lead to a client that already exists. Empty makes a new client.
	ClientID *int64 `json:"client_id"`
}

func (f *ConversionForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ClientID, model.Exists[models.Client]()))
}

// convert handles POST /leads/{lead}/conversion.
func convert(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageLeads); err != nil {
		return web.Fail(err)
	}
	if err := access.Authorize(r, user, "clients.manage"); err != nil {
		return web.Fail(err)
	}
	lead, err := model.FromRoute[Lead](r, "lead")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[ConversionForm]()
	if err != nil {
		return web.Fail(err)
	}

	client, err := Convert(r, &lead, input.ClientID, user)
	switch {
	case errors.Is(err, ErrClosed):
		return conflict("This lead was already won or lost.")
	case errors.Is(err, ErrClientTaken):
		return web.Back().WithError("client_id", "That client already came from another lead.")
	case err != nil:
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", lead.Company+" is now a client.")

	return web.Redirect(fmt.Sprintf("/clients/%d", client.ID))
}

func conflict(message string) *web.Response {
	return web.Fail(&web.Error{Status: http.StatusConflict, Message: message})
}

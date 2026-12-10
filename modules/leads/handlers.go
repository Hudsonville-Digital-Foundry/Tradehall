package leads

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/fields"
	"tradehall/core/lists"
	"tradehall/core/markdown"
	"tradehall/core/models"
)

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
	custom := fields.ListFrom(r.URL.Query())
	query, err := fields.Apply(r, model.Query[Lead]().With("partner").With("client"), "lead", custom)
	if err != nil {
		return web.Fail(err)
	}
	partners, err := model.Query[Partner]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	partnerOptions := []lists.Option{}
	for _, partner := range partners {
		partnerOptions = append(partnerOptions, lists.Option{Value: strconv.FormatInt(partner.ID, 10), Label: partner.Name})
	}
	stageOptions := []lists.Option{{Value: "open", Label: "Open"}}
	for _, stage := range stages {
		stageOptions = append(stageOptions, lists.Option{Value: string(stage), Label: stage.Label()})
	}
	stageOptions = append(stageOptions, lists.Option{Value: "", Label: "All"})
	sourceOptions := lists.Options(string(Referral), string(Website), string(Event), string(Outreach), string(Other))
	today := date.Today(r)
	leads, list, err := lists.Get(r, query, lists.Spec[Lead]{
		SearchPlaceholder: "Find a lead, contact, or email",
		Search: func(q *model.Builder[Lead], pattern string) *model.Builder[Lead] {
			return q.WhereLike("leads.company", pattern, false).OrWhereLike("leads.contact_name", pattern, false).
				OrWhereLike("leads.email", pattern, false).OrWhereLike("leads.phone", pattern, false)
		},
		Sorts: map[string]string{
			"company": "lower(leads.company)", "follow_up": "leads.follow_up_on",
			"stage_changed": "leads.stage_changed_at", "created": "leads.created_at",
		},
		Sort: "created", Direction: "desc", Tiebreak: "leads.id",
		Filters: []lists.Filter[Lead]{
			{
				Key: "stage", Label: "Stage", Default: "open", Tabs: true, Options: stageOptions,
				Apply: func(q *model.Builder[Lead], value string) *model.Builder[Lead] {
					if value == "open" {
						return q.WhereIn("leads.stage", openStageValues())
					}

					return q.WhereEq("leads.stage", value)
				},
			},
			lists.Is[Lead]("source", "Source", "leads.source", sourceOptions...),
			lists.Is[Lead]("partner", "Partner", "leads.partner_id", partnerOptions...),
			{
				Key: "follow_up", Label: "Follow up",
				Options: []lists.Option{{Value: "due", Label: "Due today or earlier"}, {Value: "none", Label: "Not set"}},
				Apply: func(q *model.Builder[Lead], value string) *model.Builder[Lead] {
					if value == "none" {
						return q.WhereNull("leads.follow_up_on")
					}

					return q.WhereNotNull("leads.follow_up_on").WhereLe("leads.follow_up_on", today)
				},
			},
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.ListPageFor(r, "lead", custom, fields.IDs(leads, func(l Lead) int64 { return l.ID }))
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, manageLeads)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Leads/Index", inertia.Props{
		"leads":         leads,
		"list":          list,
		"custom_fields": customFields,
		"can_manage":    canManage,
		"today":         date.Today(r),
	})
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

	return web.Back()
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

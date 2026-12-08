package leads

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	id := map[string]any{"type": "integer"}
	text := map[string]any{"type": "string"}
	stageNames := []string{"new", "checkup_booked", "checkup_done", "proposal_sent", "won", "lost"}
	leadID := map[string]any{"type": "object", "properties": map[string]any{"lead_id": id}, "required": []string{"lead_id"}}

	return []tools.Tool{
		{
			Name: "leads_list", Module: "leads", Title: "List leads",
			Description: "List leads, newest first. Stages run new, checkup_booked, checkup_done, proposal_sent, then won " +
				"(became a client) or lost. Without stage, only open leads are listed. follow_up_on is when to " +
				"contact them next.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"stage":      map[string]any{"type": "string", "enum": append([]string{"open", "all"}, stageNames...)},
				"partner_id": id,
			}},
			Permission: viewLeads, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "leads_get", Module: "leads", Title: "Get a lead",
			Description: "One lead with its referral partner and its history of notes and stage changes, newest first.",
			Schema:      leadID, Permission: viewLeads, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "leads_create", Module: "leads", Title: "Add a lead",
			Description: "Add a business that might become a client. Set partner_id (from leads_list_partners) when " +
				"someone referred them. notes is what they need, in their words where possible.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"company": text, "contact_name": text, "email": text, "phone": text,
				"source":       map[string]any{"type": "string", "enum": []string{"referral", "website", "event", "outreach", "other"}},
				"partner_id":   id,
				"follow_up_on": map[string]any{"type": "string", "description": "YYYY-MM-DD"},
				"notes":        text,
			}, "required": []string{"company"}},
			Permission: manageLeads, Effect: tools.Write, Run: createTool,
		},
		{
			Name: "leads_move", Module: "leads", Title: "Move a lead",
			Description: "Move an open lead to another stage: new, checkup_booked, checkup_done, proposal_sent, or lost. " +
				"note goes on its history; for lost it is the reason. To win a lead use leads_convert.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"lead_id": id,
				"stage":   map[string]any{"type": "string", "enum": []string{"new", "checkup_booked", "checkup_done", "proposal_sent", "lost"}},
				"note":    text,
			}, "required": []string{"lead_id", "stage"}},
			Permission: manageLeads, Effect: tools.Write, Run: moveTool,
		},
		{
			Name: "leads_add_note", Module: "leads", Title: "Add a note to a lead",
			Description: "Add a note to a lead's history, such as a call summary. Pass follow_up_on (YYYY-MM-DD) to set " +
				"when to contact them next, or an empty string to clear it.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"lead_id": id, "body": text, "follow_up_on": map[string]any{"type": "string"},
			}, "required": []string{"lead_id", "body"}},
			Permission: manageLeads, Effect: tools.Write, Run: noteTool,
		},
		{
			Name: "leads_convert", Module: "leads", Title: "Make a lead a client",
			Description: "Win a lead: it becomes a new client with its name, email, and phone, or is linked to an " +
				"existing client when client_id is given. Confirm with the user first.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"lead_id": id, "client_id": id}, "required": []string{"lead_id"}},
			Permission: manageLeads, Effect: tools.Write, Run: convertTool,
		},
		{
			Name: "leads_list_partners", Module: "leads", Title: "List referral partners",
			Description: "Referral partners (insurance agents, accountants, and others who send work) with how many " +
				"leads each referred, how many are open, and how many became clients.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: viewLeads, Effect: tools.Read, Run: listPartnersTool,
		},
		{
			Name: "leads_add_partner", Module: "leads", Title: "Add a referral partner",
			Description: "Add someone who refers work. kind is insurance, accounting, legal, banking, vendor, client, or other.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"name": text, "company": text, "email": text, "phone": text, "notes": text,
				"kind": map[string]any{"type": "string", "enum": []string{"insurance", "accounting", "legal", "banking", "vendor", "client", "other"}},
			}, "required": []string{"name"}},
			Permission: manageLeads, Effect: tools.Write, Run: addPartnerTool,
		},
		{
			Name: "leads_update", Module: "leads", Title: "Update a lead",
			Description: "Change a lead's details: company, contact, email, phone, source, referral partner, follow-up " +
				"date, or notes. Leave out what shouldn't change, and send an empty string to clear a field " +
				"(partner_id 0 clears the partner). Use leads_move to change its stage.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"lead_id": id, "company": text, "contact_name": text, "email": text, "phone": text, "notes": text,
				"source":       map[string]any{"type": "string", "enum": []string{"referral", "website", "event", "outreach", "other"}},
				"partner_id":   id,
				"follow_up_on": map[string]any{"type": "string", "description": "YYYY-MM-DD"},
			}, "required": []string{"lead_id"}},
			Permission: manageLeads, Effect: tools.Write, Run: updateTool,
		},
		{
			Name: "leads_update_partner", Module: "leads", Title: "Update a referral partner",
			Description: "Change a referral partner's name, company, kind, email, phone, or notes. Leave out what " +
				"shouldn't change, and send an empty string to clear a field.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"partner_id": id, "name": text, "company": text, "email": text, "phone": text, "notes": text,
				"kind": map[string]any{"type": "string", "enum": []string{"insurance", "accounting", "legal", "banking", "vendor", "client", "other"}},
			}, "required": []string{"partner_id"}},
			Permission: manageLeads, Effect: tools.Write, Run: updatePartnerTool,
		},
	}
}

type listFilter struct {
	Stage     *string `json:"stage"`
	PartnerID *int64  `json:"partner_id"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[listFilter](call)
	if err != nil {
		return nil, err
	}
	query := model.Query[Lead]().With("partner").OrderByDesc("id").Limit(100)
	switch {
	case input.Stage == nil || *input.Stage == "open":
		query = query.WhereIn("stage", openStageValues())
	case *input.Stage != "all":
		query = query.WhereEq("stage", *input.Stage)
	}
	if input.PartnerID != nil {
		query = query.WhereEq("partner_id", *input.PartnerID)
	}
	leads, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"leads": leads}, nil
}

type lookup struct {
	LeadID int64 `json:"lead_id"`
}

func find(ctx context.Context, call tools.Invocation) (Lead, error) {
	input, err := tools.Input[lookup](call)
	if err != nil {
		return Lead{}, err
	}
	lead, err := model.Query[Lead]().With("partner").Find(ctx, input.LeadID)
	if db.IsNotFound(err) {
		return lead, tools.NotFound("lead")
	}

	return lead, err
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	lead, err := find(ctx, call)
	if err != nil {
		return nil, err
	}
	history, err := History(ctx, lead)
	if err != nil {
		return nil, err
	}
	for i := range history {
		history[i].User = nil
	}

	return map[string]any{"lead": lead, "history": history}, nil
}

type createRequest struct {
	Company     string  `json:"company"`
	ContactName *string `json:"contact_name"`
	Email       *string `json:"email"`
	Phone       *string `json:"phone"`
	Source      Source  `json:"source"`
	PartnerID   *int64  `json:"partner_id"`
	FollowUpOn  *string `json:"follow_up_on"`
	Notes       *string `json:"notes"`
}

func createTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[createRequest](call)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Company) == "" {
		return nil, tools.InvalidInput("company is required.")
	}
	if input.Source != "" && !slices.Contains(sources, input.Source) {
		return nil, tools.InvalidInput("source must be referral, website, event, outreach, or other.")
	}
	if input.PartnerID != nil {
		if _, err := model.Find[Partner](ctx, *input.PartnerID); db.IsNotFound(err) {
			return nil, tools.NotFound("referral partner")
		} else if err != nil {
			return nil, err
		}
	}
	followUp, err := parseDay(input.FollowUpOn)
	if err != nil {
		return nil, err
	}

	lead, err := Create(ctx, Details{
		Company: strings.TrimSpace(input.Company), ContactName: input.ContactName, Email: input.Email, Phone: input.Phone,
		Source: input.Source, PartnerID: input.PartnerID, FollowUpOn: followUp, Notes: input.Notes,
	}, call.User)
	if err != nil {
		return nil, err
	}

	return map[string]any{"lead": lead}, nil
}

type moveRequest struct {
	Stage Stage  `json:"stage"`
	Note  string `json:"note"`
}

func moveTool(ctx context.Context, call tools.Invocation) (any, error) {
	lead, err := find(ctx, call)
	if err != nil {
		return nil, err
	}
	input, err := tools.Input[moveRequest](call)
	if err != nil {
		return nil, err
	}

	switch err := Move(ctx, &lead, input.Stage, strings.TrimSpace(input.Note), call.User); {
	case errors.Is(err, ErrClosed), errors.Is(err, ErrUseConvert), errors.Is(err, ErrSameStage), errors.Is(err, ErrUnknownStage):
		return nil, &tools.Error{Kind: tools.KindFailed, Message: "Not moved: " + err.Error() + "."}
	case err != nil:
		return nil, err
	}

	return map[string]any{"lead": lead}, nil
}

type noteRequest struct {
	Body       string  `json:"body"`
	FollowUpOn *string `json:"follow_up_on"`
}

func noteTool(ctx context.Context, call tools.Invocation) (any, error) {
	lead, err := find(ctx, call)
	if err != nil {
		return nil, err
	}
	input, err := tools.Input[noteRequest](call)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Body) == "" {
		return nil, tools.InvalidInput("body is required.")
	}
	followUp, err := parseDay(input.FollowUpOn)
	if err != nil {
		return nil, err
	}
	note, err := AddNote(ctx, &lead, strings.TrimSpace(input.Body), call.User)
	if err != nil {
		return nil, err
	}
	if input.FollowUpOn != nil && lead.Stage.IsOpen() {
		if err := SetFollowUp(ctx, &lead, followUp); err != nil {
			return nil, err
		}
	}

	return map[string]any{"note": note, "lead": lead}, nil
}

type convertRequest struct {
	ClientID *int64 `json:"client_id"`
}

func convertTool(ctx context.Context, call tools.Invocation) (any, error) {
	if ok, err := call.User.Can(ctx, "clients.manage"); err != nil {
		return nil, err
	} else if !ok {
		return nil, tools.Denied("Making a lead a client needs permission to manage clients.")
	}
	lead, err := find(ctx, call)
	if err != nil {
		return nil, err
	}
	input, err := tools.Input[convertRequest](call)
	if err != nil {
		return nil, err
	}

	client, err := Convert(ctx, &lead, input.ClientID, call.User)
	switch {
	case errors.Is(err, ErrClosed), errors.Is(err, ErrClientTaken):
		return nil, &tools.Error{Kind: tools.KindFailed, Message: "Not converted: " + err.Error() + "."}
	case db.IsNotFound(err):
		return nil, tools.NotFound("client")
	case err != nil:
		return nil, err
	}

	return map[string]any{"lead": lead, "client": client}, nil
}

func listPartnersTool(ctx context.Context, _ tools.Invocation) (any, error) {
	partners, err := model.Query[Partner]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	stats, err := StatsByPartner(ctx)
	if err != nil {
		return nil, err
	}
	rows := []partnerRow{}
	for _, partner := range partners {
		rows = append(rows, partnerRow{Partner: partner, Stats: stats[partner.ID]})
	}

	return map[string]any{"partners": rows}, nil
}

func addPartnerTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[PartnerForm](call)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Name) == "" {
		return nil, tools.InvalidInput("name is required.")
	}
	if input.Kind == "" {
		input.Kind = "other"
	}
	if !slices.Contains(partnerKinds, input.Kind) {
		return nil, tools.InvalidInput("kind must be insurance, accounting, legal, banking, vendor, client, or other.")
	}
	partner, err := AddPartner(ctx, input)
	if err != nil {
		return nil, err
	}

	return map[string]any{"partner": partner}, nil
}

// parseDay reads an optional YYYY-MM-DD; an empty string means no date.
func parseDay(value *string) (*date.Date, error) {
	if value == nil || *value == "" {
		return nil, nil
	}
	day, err := date.Parse(*value)
	if err != nil {
		return nil, tools.InvalidInput("dates are YYYY-MM-DD.")
	}

	return &day, nil
}

type updateRequest struct {
	Company     *string `json:"company"`
	ContactName *string `json:"contact_name"`
	Email       *string `json:"email"`
	Phone       *string `json:"phone"`
	Source      *Source `json:"source"`
	PartnerID   *int64  `json:"partner_id"`
	FollowUpOn  *string `json:"follow_up_on"`
	Notes       *string `json:"notes"`
}

func updateTool(ctx context.Context, call tools.Invocation) (any, error) {
	lead, err := find(ctx, call)
	if err != nil {
		return nil, err
	}
	input, err := tools.Input[updateRequest](call)
	if err != nil {
		return nil, err
	}

	details := Details{
		Company: lead.Company, ContactName: lead.ContactName, Email: lead.Email, Phone: lead.Phone,
		Source: lead.Source, PartnerID: lead.PartnerID, FollowUpOn: lead.FollowUpOn, Notes: lead.Notes,
	}
	if input.Company != nil {
		if strings.TrimSpace(*input.Company) == "" {
			return nil, tools.InvalidInput("A lead needs a company name.")
		}
		details.Company = strings.TrimSpace(*input.Company)
	}
	replace(&details.ContactName, input.ContactName)
	replace(&details.Email, input.Email)
	replace(&details.Phone, input.Phone)
	replace(&details.Notes, input.Notes)
	if input.Source != nil {
		if !slices.Contains(sources, *input.Source) {
			return nil, tools.InvalidInput("source must be referral, website, event, outreach, or other.")
		}
		details.Source = *input.Source
	}
	if input.PartnerID != nil {
		details.PartnerID = nil
		if *input.PartnerID != 0 {
			if _, err := model.Find[Partner](ctx, *input.PartnerID); db.IsNotFound(err) {
				return nil, tools.NotFound("referral partner")
			} else if err != nil {
				return nil, err
			}
			details.PartnerID = input.PartnerID
		}
	}
	if input.FollowUpOn != nil {
		if details.FollowUpOn, err = parseDay(input.FollowUpOn); err != nil {
			return nil, err
		}
	}

	lead.Partner = nil
	if err := Update(ctx, &lead, details); err != nil {
		return nil, err
	}

	return map[string]any{"lead": lead}, nil
}

// replace sets a nullable field the model sent, clearing it for an empty string.
func replace(field **string, value *string) {
	if value == nil {
		return
	}
	if trimmed := strings.TrimSpace(*value); trimmed != "" {
		*field = &trimmed
	} else {
		*field = nil
	}
}

type partnerUpdate struct {
	PartnerID int64   `json:"partner_id"`
	Name      *string `json:"name"`
	Company   *string `json:"company"`
	Kind      *string `json:"kind"`
	Email     *string `json:"email"`
	Phone     *string `json:"phone"`
	Notes     *string `json:"notes"`
}

func updatePartnerTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[partnerUpdate](call)
	if err != nil {
		return nil, err
	}
	partner, err := model.Find[Partner](ctx, input.PartnerID)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("referral partner")
	} else if err != nil {
		return nil, err
	}

	form := PartnerForm{Name: partner.Name, Company: partner.Company, Kind: partner.Kind, Email: partner.Email, Phone: partner.Phone, Notes: partner.Notes}
	if input.Name != nil {
		if strings.TrimSpace(*input.Name) == "" {
			return nil, tools.InvalidInput("A partner needs a name.")
		}
		form.Name = strings.TrimSpace(*input.Name)
	}
	if input.Kind != nil {
		if !slices.Contains(partnerKinds, *input.Kind) {
			return nil, tools.InvalidInput("kind must be insurance, accounting, legal, banking, vendor, client, or other.")
		}
		form.Kind = *input.Kind
	}
	replace(&form.Company, input.Company)
	replace(&form.Email, input.Email)
	replace(&form.Phone, input.Phone)
	replace(&form.Notes, input.Notes)

	if err := model.Update(ctx, &partner, form.values()); err != nil {
		return nil, err
	}

	return map[string]any{"partner": partner}, nil
}

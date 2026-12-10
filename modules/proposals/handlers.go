package proposals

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
	"tradehall/core/lists"
	"tradehall/core/mailers"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/modules/contracts"
	"tradehall/modules/invoicing"
)

type ListQuery struct {
	Client *int64 `json:"client"`
}

type ProposalForm struct {
	ClientID   int64               `json:"client_id"`
	Title      string              `json:"title"`
	Body       string              `json:"body"`
	ExpiresOn  date.Date           `json:"expires_on"`
	DueDays    int                 `json:"due_days"`
	ContractID *int64              `json:"contract_id"`
	Lines      []invoicing.NewLine `json:"lines"`
	// Send sends the proposal right away instead of saving a draft.
	Send bool `json:"send"`
}

func (f *ProposalForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.Body, rule.Required, rule.Max(200_000)),
		rule.Field(&f.ExpiresOn, rule.Required),
		rule.Field(&f.DueDays, rule.Required, rule.Min(1), rule.Max(365)),
		rule.Field(&f.ContractID, model.Exists[contracts.Contract]()),
		rule.Field(&f.Lines, rule.Max(100)),
	)
}

func (f ProposalForm) content() Content {
	draft := Content{ClientID: f.ClientID, Title: f.Title, Body: f.Body, ExpiresOn: f.ExpiresOn, DueDays: f.DueDays, ContractID: f.ContractID}
	for _, line := range f.Lines {
		draft.Lines = append(draft.Lines, invoicing.Line{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	return draft
}

func proposalPath(proposal Proposal) string {
	return fmt.Sprintf("/proposals/%d", proposal.ID)
}

func portalPath(proposal Proposal) string {
	return fmt.Sprintf("/portal/proposals/%d", proposal.ID)
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewProposals); err != nil {
		return web.Fail(err)
	}
	visible, err := visibleProposals(r, user, viewProposals)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := access.ScopeClients(r, user, viewProposals)
	if err != nil {
		return web.Fail(err)
	}
	client, err := lists.ClientFilter[Proposal](r, clients, "proposals.client_id")
	if err != nil {
		return web.Fail(err)
	}
	today := date.Today(r)
	custom := fields.ListFrom(r.URL.Query())
	query, err := fields.Apply(r, model.Query[Proposal]().Scope(visible).With("client"), "proposal", custom)
	if err != nil {
		return web.Fail(err)
	}
	found, list, err := lists.Get(r, query, lists.Spec[Proposal]{
		SearchPlaceholder: "Find by title, number, or client",
		Search: func(q *model.Builder[Proposal], pattern string) *model.Builder[Proposal] {
			q = q.WhereLike("proposals.title", pattern, false).OrWhereLike("proposals.number", pattern, false)

			return lists.OrClientNamed(q, "proposals.client_id", pattern)
		},
		Sorts: map[string]string{
			"title": "lower(proposals.title)", "number": "proposals.id", "client": lists.ClientName("proposals.client_id"),
			"expires": "proposals.expires_on", "total": "proposals.total",
		},
		Sort: "number", Direction: "desc", Tiebreak: "proposals.id",
		Filters: []lists.Filter[Proposal]{
			{
				Key: "status", Label: "Status", Tabs: true,
				Options: []lists.Option{
					{Value: "", Label: "All"}, {Value: string(Draft), Label: "Draft"}, {Value: "waiting", Label: "Waiting"},
					{Value: string(Accepted), Label: "Accepted"}, {Value: string(Declined), Label: "Declined"},
					{Value: "expired", Label: "Expired"}, {Value: string(Withdrawn), Label: "Withdrawn"},
				},
				Apply: func(q *model.Builder[Proposal], value string) *model.Builder[Proposal] {
					switch value {
					case "waiting":
						return q.WhereEq("proposals.status", Sent).WhereGe("proposals.expires_on", today)
					case "expired":
						return q.WhereEq("proposals.status", Sent).WhereLt("proposals.expires_on", today)
					}

					return q.WhereEq("proposals.status", value)
				},
			},
			client,
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.ListPageFor(r, "proposal", custom, fields.IDs(found, func(x Proposal) int64 { return x.ID }))
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, manageProposals)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Proposals/Index", inertia.Props{
		"proposals":     found,
		"list":          list,
		"custom_fields": customFields,
		"can_manage":    canManage,
		"today":         today,
	})
}

func formProps(r *web.Request) (inertia.Props, error) {
	choices, err := clientChoices(r, models.CurrentUser(r))
	if err != nil {
		return nil, err
	}
	clients, err := model.Query[models.Client]().Scope(choices).OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}
	open, err := model.Query[contracts.Contract]().
		WhereIn("client_id", model.Query[models.Client]().Scope(choices).Select("id")).
		WhereIn("status", []any{contracts.Draft, contracts.Sent, contracts.Signed}).
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return nil, err
	}
	for i := range open {
		open[i].Body = ""
	}

	return inertia.Props{"clients": clients, "contracts": open, "today": date.Today(r)}, nil
}

func create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageProposals); err != nil {
		return web.Fail(err)
	}
	query, err := r.Query[ListQuery]()
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["proposal"] = nil
	props["lines"] = []Line{}
	props["client_id"] = query.Client
	props["expires_on"] = date.Today(r).AddDays(30)

	return inertia.Render("Proposals/Form", props)
}

func store(r *web.Request) *web.Response {
	return save(r, Proposal{})
}

func edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageProposals); err != nil {
		return web.Fail(err)
	}
	proposal, err := staffProposal(r, manageProposals)
	if err != nil {
		return web.Fail(err)
	}
	if proposal.Status != Draft {
		return web.Redirect(proposalPath(proposal))
	}
	lines, err := Lines(r, proposal)
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["proposal"] = proposal
	props["lines"] = lines
	props["client_id"] = proposal.ClientID
	props["expires_on"] = proposal.ExpiresOn

	return inertia.Render("Proposals/Form", props)
}

func update(r *web.Request) *web.Response {
	proposal, err := staffProposal(r, manageProposals)
	if err != nil {
		return web.Fail(err)
	}

	return save(r, proposal)
}

// save stores a new or edited draft, and sends it when the form asks to.
func save(r *web.Request, proposal Proposal) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageProposals); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[ProposalForm]()
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}
	if input.ContractID != nil {
		contract, err := model.Find[contracts.Contract](r, *input.ContractID)
		if err != nil {
			return web.Fail(err)
		}
		if contract.ClientID != input.ClientID {
			return web.Back().WithError("contract_id", "Choose a contract for the same client.")
		}
	}

	if err := Save(r, &proposal, input.content()); errors.Is(err, ErrNotDraft) {
		return conflict("Only a draft can be edited.")
	} else if err != nil {
		return web.Fail(err)
	}
	if !input.Send {
		inertia.Flash(r, "toast", proposal.Number+" saved as a draft.")
		return web.Redirect(proposalPath(proposal))
	}

	return sent(r, &proposal, user)
}

func sent(r *web.Request, proposal *Proposal, user *models.User) *web.Response {
	switch err := Send(r, proposal, user); {
	case errors.Is(err, ErrNotDraft):
		return conflict("This proposal was already sent.")
	case errors.Is(err, ErrExpiresInThePast), errors.Is(err, ErrContractClient), errors.Is(err, ErrContractClosed):
		inertia.Flash(r, "toast", "Not sent: "+err.Error()+".")
	case err != nil:
		return web.Fail(err)
	default:
		inertia.Flash(r, "toast", proposal.Number+" sent.")
	}

	return web.Redirect(proposalPath(*proposal))
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewProposals); err != nil {
		return web.Fail(err)
	}
	proposal, err := staffProposal(r, viewProposals)
	if err != nil {
		return web.Fail(err)
	}
	lines, err := Lines(r, proposal)
	if err != nil {
		return web.Fail(err)
	}
	contract, err := attachedContract(r, proposal)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.Allows(r, user, manageProposals, proposalRecord(proposal))
	if err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.PanelFor(r, user, "proposal", proposal.ID)
	if err != nil {
		return web.Fail(err)
	}

	emails, err := mailers.ActivityFor(r, Tracked, proposal.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Proposals/Show", inertia.Props{
		"emails":        emails,
		"proposal":      proposal,
		"lines":         lines,
		"body_html":     markdown.HTML(proposal.Body),
		"contract":      contract,
		"can_manage":    canManage,
		"today":         date.Today(r),
		"custom_fields": customFields,
	})
}

func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageProposals); err != nil {
		return web.Fail(err)
	}
	proposal, err := staffProposal(r, manageProposals)
	if err != nil {
		return web.Fail(err)
	}
	if proposal.Status != Draft {
		return conflict("Only a draft can be deleted. Withdraw a sent proposal instead.")
	}
	if err := model.Delete(r, &proposal); err != nil {
		return web.Fail(err)
	}
	if err := fields.Forget(r, "proposal", proposal.ID); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", proposal.Number+" deleted.")

	return web.Redirect("/proposals")
}

func send(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageProposals); err != nil {
		return web.Fail(err)
	}
	proposal, err := staffProposal(r, manageProposals)
	if err != nil {
		return web.Fail(err)
	}

	return sent(r, &proposal, user)
}

func withdraw(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageProposals); err != nil {
		return web.Fail(err)
	}
	proposal, err := staffProposal(r, manageProposals)
	if err != nil {
		return web.Fail(err)
	}
	if err := Withdraw(r, &proposal); errors.Is(err, ErrClosed) {
		return conflict("Only a proposal waiting on the client can be withdrawn.")
	} else if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", proposal.Number+" withdrawn.")

	return web.Redirect(proposalPath(proposal))
}

func attachedContract(r *web.Request, proposal Proposal) (*contracts.Contract, error) {
	if proposal.ContractID == nil {
		return nil, nil
	}
	contract, err := model.Find[contracts.Contract](r, *proposal.ContractID)
	if err != nil {
		return nil, err
	}

	return &contract, nil
}

func conflict(message string) *web.Response {
	return web.Fail(&web.Error{Status: http.StatusConflict, Message: message})
}

func clientIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewProposals); err != nil {
		return web.Fail(err)
	}

	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := access.MayUseForClient(r, user, viewProposals, client.ID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Fail(&web.Error{Status: 404})
	}
	visible, err := visibleProposals(r, user, viewProposals)
	if err != nil {
		return web.Fail(err)
	}
	list, err := model.Query[Proposal]().Scope(visible).WhereEq("client_id", client.ID).OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := mayWriteFor(r, user, client.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Proposals/ClientTab", inertia.Props{
		"client":     client,
		"proposals":  list,
		"can_manage": canManage,
		"today":      date.Today(r),
	})
}

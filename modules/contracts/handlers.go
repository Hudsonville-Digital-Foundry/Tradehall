package contracts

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
	"tradehall/core/branding"
	"tradehall/core/fields"
	"tradehall/core/lists"
	"tradehall/core/mailers"
	"tradehall/core/markdown"
	"tradehall/core/models"
)

type ListQuery struct {
	Client *int64 `json:"client"`
}

type ContractForm struct {
	ClientID int64  `json:"client_id"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	// Send sends the contract right away instead of saving a draft.
	Send bool `json:"send"`
}

func (f *ContractForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.Body, rule.Required, rule.Max(200_000)),
	)
}

func contractPath(contract Contract) string {
	return fmt.Sprintf("/contracts/%d", contract.ID)
}

func portalPath(contract Contract) string {
	return fmt.Sprintf("/portal/contracts/%d", contract.ID)
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewContracts); err != nil {
		return web.Fail(err)
	}
	visible, err := visibleContracts(r, user, viewContracts)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := access.ScopeClients(r, user, viewContracts)
	if err != nil {
		return web.Fail(err)
	}
	client, err := lists.ClientFilter[Contract](r, clients, "contracts.client_id")
	if err != nil {
		return web.Fail(err)
	}
	custom := fields.ListFrom(r.URL.Query())
	query, err := fields.Apply(r, model.Query[Contract]().Scope(visible).With("client"), "contract", custom)
	if err != nil {
		return web.Fail(err)
	}
	found, list, err := lists.Get(r, query, lists.Spec[Contract]{
		SearchPlaceholder: "Find by title, number, or client",
		Search: func(q *model.Builder[Contract], pattern string) *model.Builder[Contract] {
			q = q.WhereLike("contracts.title", pattern, false).OrWhereLike("contracts.number", pattern, false)

			return lists.OrClientNamed(q, "contracts.client_id", pattern)
		},
		Sorts: map[string]string{
			"title": "lower(contracts.title)", "number": "contracts.id", "client": lists.ClientName("contracts.client_id"),
			"sent": "contracts.sent_at", "signed": "contracts.signed_at",
		},
		Sort: "number", Direction: "desc", Tiebreak: "contracts.id",
		Filters: []lists.Filter[Contract]{
			lists.Tabs(lists.Is[Contract]("status", "Status", "contracts.status",
				lists.Option{Value: "", Label: "All"}, lists.Option{Value: string(Draft), Label: "Draft"},
				lists.Option{Value: string(Sent), Label: "Waiting to sign"}, lists.Option{Value: string(Signed), Label: "Signed"},
				lists.Option{Value: string(Declined), Label: "Declined"}, lists.Option{Value: string(Withdrawn), Label: "Withdrawn"})),
			client,
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.ListPageFor(r, "contract", custom, fields.IDs(found, func(x Contract) int64 { return x.ID }))
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, manageContracts)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Contracts/Index", inertia.Props{
		"contracts":     found,
		"list":          list,
		"custom_fields": customFields,
		"can_manage":    canManage,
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
	templates, err := model.Query[Template]().OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}

	return inertia.Props{"clients": clients, "templates": templates, "today": date.Today(r)}, nil
}

func create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageContracts); err != nil {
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
	props["contract"] = nil
	props["client_id"] = query.Client

	return inertia.Render("Contracts/Form", props)
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageContracts); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[ContractForm]()
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}

	contract, err := CreateDraft(r, input.ClientID, input.Title, input.Body)
	if err != nil {
		return web.Fail(err)
	}
	if input.Send {
		if err := Send(r, &contract, user, true); err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "toast", contract.Number+" sent for signature.")
	} else {
		inertia.Flash(r, "toast", contract.Number+" saved as a draft.")
	}

	return web.Redirect(contractPath(contract))
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewContracts); err != nil {
		return web.Fail(err)
	}
	contract, err := staffContract(r, viewContracts)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.Allows(r, user, manageContracts, contractRecord(contract))
	if err != nil {
		return web.Fail(err)
	}
	sender, err := userName(r, contract.SentBy)
	if err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.PanelFor(r, user, "contract", contract.ID)
	if err != nil {
		return web.Fail(err)
	}

	emails, err := mailers.ActivityFor(r, Tracked, contract.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Contracts/Show", inertia.Props{
		"emails":        emails,
		"contract":      contract,
		"body_html":     markdown.HTML(contract.Body),
		"sent_by":       sender,
		"intact":        contract.Intact(),
		"can_manage":    canManage,
		"custom_fields": customFields,
	})
}

func edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageContracts); err != nil {
		return web.Fail(err)
	}
	contract, err := staffContract(r, manageContracts)
	if err != nil {
		return web.Fail(err)
	}
	if contract.Status != Draft {
		return web.Redirect(contractPath(contract))
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["contract"] = contract
	props["client_id"] = contract.ClientID

	return inertia.Render("Contracts/Form", props)
}

func update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageContracts); err != nil {
		return web.Fail(err)
	}
	contract, err := staffContract(r, manageContracts)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[ContractForm]()
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}

	if err := UpdateDraft(r, &contract, input.ClientID, input.Title, input.Body); errors.Is(err, ErrNotDraft) {
		return conflict("Only a draft can be edited.")
	} else if err != nil {
		return web.Fail(err)
	}
	if input.Send {
		if err := Send(r, &contract, user, true); err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "toast", contract.Number+" sent for signature.")
	} else {
		inertia.Flash(r, "toast", contract.Number+" saved.")
	}

	return web.Redirect(contractPath(contract))
}

func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageContracts); err != nil {
		return web.Fail(err)
	}
	contract, err := staffContract(r, manageContracts)
	if err != nil {
		return web.Fail(err)
	}
	if contract.Status != Draft {
		return conflict("Only a draft can be deleted. Withdraw a sent contract instead.")
	}
	if err := model.Delete(r, &contract); err != nil {
		return web.Fail(err)
	}
	if err := fields.Forget(r, "contract", contract.ID); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", contract.Number+" deleted.")

	return web.Redirect("/contracts")
}

func send(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageContracts); err != nil {
		return web.Fail(err)
	}
	contract, err := staffContract(r, manageContracts)
	if err != nil {
		return web.Fail(err)
	}
	if err := Send(r, &contract, user, true); errors.Is(err, ErrNotDraft) {
		return conflict("This contract was already sent.")
	} else if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", contract.Number+" sent for signature.")

	return web.Redirect(contractPath(contract))
}

func withdraw(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageContracts); err != nil {
		return web.Fail(err)
	}
	contract, err := staffContract(r, manageContracts)
	if err != nil {
		return web.Fail(err)
	}
	if err := Withdraw(r, &contract); errors.Is(err, ErrNotSent) {
		return conflict("Only a contract waiting on a signature can be withdrawn.")
	} else if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", contract.Number+" withdrawn.")

	return web.Redirect(contractPath(contract))
}

// printPage is the contract with its signing record, for printing or saving as PDF.
type printPage struct {
	Brand    branding.Brand
	Contract Contract
	Client   models.Client
	// Contact is who it's prepared for at the client, or nil.
	Contact *models.ClientContact
	Body    any
	SentBy  string
	Intact  bool
}

// printable is the contract and its signing record as a standalone page, for staff and the
// contract's own client.
func printable(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	contract, err := model.FromRoute[Contract](r, "contract")
	if err != nil {
		return web.Fail(err)
	}

	if user.IsStaff() {
		if err := access.AuthorizeRecord(r, user, viewContracts, contractRecord(contract)); err != nil {
			return web.Fail(err)
		}
	} else if contract.Status == Draft || contract.Status == Withdrawn {
		return web.Abort(http.StatusNotFound)
	} else if err := access.AuthorizeRecord(r, user, portalContracts, contractRecord(contract)); err != nil {
		return web.Fail(err)
	}

	client, err := model.Find[models.Client](r, contract.ClientID)
	if err != nil {
		return web.Fail(err)
	}
	brand, err := branding.Current(r)
	if err != nil {
		return web.Fail(err)
	}
	sender, err := userName(r, contract.SentBy)
	if err != nil {
		return web.Fail(err)
	}
	contact, err := models.ContactToAddress(r, client.ID, false)
	if err != nil {
		return web.Fail(err)
	}

	return web.View("contracts::print", printPage{
		Brand:    brand,
		Contract: contract,
		Client:   client,
		Contact:  contact,
		Body:     markdown.HTML(contract.Body),
		SentBy:   sender,
		Intact:   contract.Intact(),
	})
}

func userName(r *web.Request, id *int64) (string, error) {
	if id == nil {
		return "", nil
	}
	user, err := model.Find[models.User](r, *id)
	if err != nil {
		return "", err
	}

	return user.Name, nil
}

func conflict(message string) *web.Response {
	return web.Fail(&web.Error{Status: http.StatusConflict, Message: message})
}

func clientIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewContracts); err != nil {
		return web.Fail(err)
	}

	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := access.MayUseForClient(r, user, viewContracts, client.ID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Fail(&web.Error{Status: 404})
	}
	visible, err := visibleContracts(r, user, viewContracts)
	if err != nil {
		return web.Fail(err)
	}
	list, err := model.Query[Contract]().Scope(visible).WhereEq("client_id", client.ID).OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := mayWriteFor(r, user, client.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Contracts/ClientTab", inertia.Props{
		"client":     client,
		"contracts":  list,
		"can_manage": canManage,
		"today":      date.Today(r),
	})
}

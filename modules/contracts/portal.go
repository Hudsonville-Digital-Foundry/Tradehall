package contracts

import (
	"errors"
	"net/http"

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

// SignForm is a typed-name electronic signature with the signer's consent to sign electronically.
type SignForm struct {
	Name  string `json:"name"`
	Agree bool   `json:"agree"`
}

func (f *SignForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Min(2), rule.Max(120)),
		rule.Field(&f.Agree, rule.Accepted),
	)
}

type DeclineForm struct {
	Reason *string `json:"reason"`
}

func (f *DeclineForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Reason, rule.Max(2000)))
}

// SignatureFrom is the signature a signed-in contact gives with this request.
func SignatureFrom(r *web.Request, name string) Signature {
	return Signature{User: models.CurrentUser(r), Name: name, IP: r.IP(), UserAgent: r.UserAgent()}
}

// portalContract loads the route's contract when the signed-in contact's client can see it.
func portalContract(r *web.Request) (Contract, *web.Response) {
	contract, err := model.FromRoute[Contract](r, "contract")
	if err != nil {
		return contract, web.Fail(err)
	}
	user := models.CurrentUser(r)
	if user.IsStaff() || contract.Status == Draft || contract.Status == Withdrawn {
		return contract, web.Abort(http.StatusNotFound)
	}
	if err := access.AuthorizeRecord(r, user, portalContracts, contractRecord(contract)); err != nil {
		return contract, web.Fail(err)
	}

	return contract, nil
}

func portalIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalContracts); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}

	visible, err := access.Scope[Contract](r, user, portalContracts, contractResource)
	if err != nil {
		return web.Fail(err)
	}
	contracts, err := model.Query[Contract]().
		Scope(visible).
		WhereIn("status", []any{Sent, Signed, Declined}).
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Contracts/Portal/Index", inertia.Props{"contracts": contracts})
}

func portalShow(r *web.Request) *web.Response {
	contract, failed := portalContract(r)
	if failed != nil {
		return failed
	}
	if err := MarkViewed(r, &contract); err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.PortalPanelFor(r, "contract", contract.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Contracts/Portal/Show", inertia.Props{
		"contract":      contract,
		"body_html":     markdown.HTML(contract.Body),
		"signer":        models.CurrentUser(r).Name,
		"custom_fields": customFields,
	})
}

func portalSign(r *web.Request) *web.Response {
	contract, failed := portalContract(r)
	if failed != nil {
		return failed
	}
	input, err := r.Validate[SignForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = Sign(r, &contract, SignatureFrom(r, input.Name))
	switch {
	case errors.Is(err, ErrNotSent):
		inertia.Flash(r, "toast", "This contract can't be signed anymore.")
	case err != nil:
		return web.Fail(err)
	default:
		inertia.Flash(r, "toast", "Thank you. "+contract.Number+" is signed, and a copy is on its way to you.")
	}

	return web.Redirect(portalPath(contract))
}

func portalDecline(r *web.Request) *web.Response {
	contract, failed := portalContract(r)
	if failed != nil {
		return failed
	}
	input, err := r.Validate[DeclineForm]()
	if err != nil {
		return web.Fail(err)
	}

	reason := ""
	if input.Reason != nil {
		reason = *input.Reason
	}
	if err := Decline(r, &contract, reason); errors.Is(err, ErrNotSent) {
		inertia.Flash(r, "toast", "This contract can't be declined anymore.")
	} else if err != nil {
		return web.Fail(err)
	} else {
		inertia.Flash(r, "toast", contract.Number+" declined. Thanks for letting us know.")
	}

	return web.Redirect(portalPath(contract))
}

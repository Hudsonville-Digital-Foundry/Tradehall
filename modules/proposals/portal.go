package proposals

import (
	"errors"
	"fmt"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/fields"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/modules/contracts"
	"tradehall/modules/invoicing"
)

// portalProposal loads the route's proposal when the signed-in contact's client can see it.
func portalProposal(r *web.Request) (Proposal, *web.Response) {
	proposal, err := model.FromRoute[Proposal](r, "proposal")
	if err != nil {
		return proposal, web.Fail(err)
	}
	user := models.CurrentUser(r)
	if user.IsStaff() || proposal.Status == Draft || proposal.Status == Withdrawn {
		return proposal, web.Abort(http.StatusNotFound)
	}
	if err := access.AuthorizeRecord(r, user, portalProposals, proposalRecord(proposal)); err != nil {
		return proposal, web.Fail(err)
	}

	return proposal, nil
}

func portalIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalProposals); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}

	visible, err := access.Scope[Proposal](r, user, portalProposals, proposalResource)
	if err != nil {
		return web.Fail(err)
	}
	proposals, err := model.Query[Proposal]().
		Scope(visible).
		WhereIn("status", []any{Sent, Accepted, Declined}).
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Proposals/Portal/Index", inertia.Props{"proposals": proposals, "today": date.Today(r)})
}

func portalShow(r *web.Request) *web.Response {
	proposal, failed := portalProposal(r)
	if failed != nil {
		return failed
	}
	if err := MarkViewed(r, &proposal); err != nil {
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
	if contract != nil && contract.Status == contracts.Sent {
		if err := contracts.MarkViewed(r, contract); err != nil {
			return web.Fail(err)
		}
	}
	var contractHTML any
	if contract != nil {
		contractHTML = markdown.HTML(contract.Body)
	}
	customFields, err := fields.PortalPanelFor(r, "proposal", proposal.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Proposals/Portal/Show", inertia.Props{
		"proposal":      proposal,
		"lines":         lines,
		"body_html":     markdown.HTML(proposal.Body),
		"contract":      contract,
		"contract_html": contractHTML,
		"can_answer":    proposal.CanBeAnswered(date.Today(r)),
		"signer":        models.CurrentUser(r).Name,
		"today":         date.Today(r),
		"custom_fields": customFields,
	})
}

func portalAccept(r *web.Request) *web.Response {
	proposal, failed := portalProposal(r)
	if failed != nil {
		return failed
	}
	input, err := r.Validate[contracts.SignForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = Accept(r, &proposal, contracts.SignatureFrom(r, input.Name))
	switch {
	case errors.Is(err, ErrClosed), errors.Is(err, ErrExpired), errors.Is(err, ErrContractClosed),
		errors.Is(err, invoicing.ErrQuoteClosed), errors.Is(err, invoicing.ErrQuoteExpired), errors.Is(err, contracts.ErrNotSent):
		inertia.Flash(r, "toast", "This proposal can't be accepted anymore: "+err.Error()+". Please contact us.")
		return web.Redirect(portalPath(proposal))
	case err != nil:
		return web.Fail(err)
	}

	if proposal.InvoiceID != nil {
		inertia.Flash(r, "toast", fmt.Sprintf("Thank you. %s is accepted, and your first invoice is ready.", proposal.Number))
		return web.Redirect(fmt.Sprintf("/portal/invoices/%d", *proposal.InvoiceID))
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Thank you. %s is accepted.", proposal.Number))

	return web.Redirect(portalPath(proposal))
}

func portalDecline(r *web.Request) *web.Response {
	proposal, failed := portalProposal(r)
	if failed != nil {
		return failed
	}
	input, err := r.Validate[contracts.DeclineForm]()
	if err != nil {
		return web.Fail(err)
	}

	reason := ""
	if input.Reason != nil {
		reason = *input.Reason
	}
	if err := Decline(r, &proposal, models.CurrentUser(r), reason); errors.Is(err, ErrClosed) || errors.Is(err, ErrExpired) {
		inertia.Flash(r, "toast", "This proposal can't be declined anymore.")
	} else if err != nil {
		return web.Fail(err)
	} else {
		inertia.Flash(r, "toast", proposal.Number+" declined. Thanks for letting us know.")
	}

	return web.Redirect(portalPath(proposal))
}

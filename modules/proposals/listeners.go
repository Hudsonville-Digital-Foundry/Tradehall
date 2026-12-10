package proposals

import (
	"context"
	"fmt"

	"go.laravel.com/mail"
	"go.laravel.com/urls"

	"tradehall/core/activity"
	"tradehall/core/branding"
	"tradehall/core/catalog"
	"tradehall/core/mailers"
	"tradehall/core/models"
	"tradehall/core/signals"
)

// Tracked is what emails about proposals are filed under, for open and click tracking.
const Tracked = "proposal"

type SentMail struct {
	ProposalID int64
	Business   string
	Number     string
	Title      string
	Total      string
	Priced     bool
	Contract   bool
	ExpiresOn  string
	URL        string
}

func (m SentMail) Build() mail.Message {
	return mailers.Track(mail.Message{
		Subject: fmt.Sprintf("Proposal from %s: %s", m.Business, m.Title),
		View:    "proposals::mail.sent",
		Data:    m,
	}, Tracked, m.ProposalID)
}

func emailSent(ctx context.Context, e ProposalSent) error {
	recipients, err := models.Recipients(ctx, e.Proposal.ClientID)
	if err != nil || len(recipients) == 0 {
		return err
	}
	brand, err := branding.Current(ctx)
	if err != nil {
		return err
	}

	return mail.To(recipients...).Queue(ctx, SentMail{
		ProposalID: e.Proposal.ID,
		Business:   brand.Name,
		Number:     e.Proposal.Number,
		Title:      e.Proposal.Title,
		Total:      e.Proposal.Total.Round(2).String(),
		Priced:     e.Proposal.QuoteID != nil,
		Contract:   e.Proposal.ContractID != nil,
		ExpiresOn:  e.Proposal.ExpiresOn.Format("January 2, 2006"),
		URL:        urls.To(ctx, portalPath(e.Proposal)),
	})
}

func recordSent(ctx context.Context, e ProposalSent) error {
	return record(ctx, e.Proposal, fmt.Sprintf("Proposal %s (%s) sent", e.Proposal.Number, e.Proposal.Title))
}

func recordAccepted(ctx context.Context, e ProposalAccepted) error {
	return record(ctx, e.Proposal, fmt.Sprintf("Proposal %s accepted by %s", e.Proposal.Number, deref(e.Proposal.AcceptedName)))
}

func recordDeclined(ctx context.Context, e ProposalDeclined) error {
	return record(ctx, e.Proposal, fmt.Sprintf("Proposal %s declined", e.Proposal.Number))
}

func record(ctx context.Context, proposal Proposal, description string) error {
	_, err := activity.Record(ctx, activity.Entry{
		ClientID:        proposal.ClientID,
		Module:          "proposals",
		Description:     description,
		URL:             proposalPath(proposal),
		VisibleToClient: true,
	})

	return err
}

func publishSent(ctx context.Context, e ProposalSent) error {
	return catalog.Publish(ctx, "proposals.proposal_sent", &e.Proposal.ClientID, map[string]any{"proposal": e.Proposal})
}

func publishAccepted(ctx context.Context, e ProposalAccepted) error {
	return catalog.Publish(ctx, "proposals.proposal_accepted", &e.Proposal.ClientID, map[string]any{
		"proposal": e.Proposal, "contract": e.Contract, "invoice": e.Invoice,
	})
}

func publishDeclined(ctx context.Context, e ProposalDeclined) error {
	return catalog.Publish(ctx, "proposals.proposal_declined", &e.Proposal.ClientID, map[string]any{"proposal": e.Proposal})
}

func signalAccepted(ctx context.Context, e ProposalAccepted) error {
	summary := fmt.Sprintf("%s accepted proposal %s (\"%s\").", deref(e.Proposal.AcceptedName), e.Proposal.Number, e.Proposal.Title)
	data := map[string]any{"proposal_id": e.Proposal.ID, "client_id": e.Proposal.ClientID}
	if e.Contract != nil {
		summary += fmt.Sprintf(" They signed contract %s.", e.Contract.Number)
		data["contract_id"] = e.Contract.ID
	}
	if e.Invoice != nil {
		summary += fmt.Sprintf(" Invoice %s for $%s was issued.", e.Invoice.Number, e.Invoice.Total)
		data["invoice_id"] = e.Invoice.ID
	}

	return signals.Send(ctx, "proposals.proposal_accepted", &e.Proposal.ClientID, summary, data)
}

func signalDeclined(ctx context.Context, e ProposalDeclined) error {
	summary := fmt.Sprintf("The client declined proposal %s (\"%s\").", e.Proposal.Number, e.Proposal.Title)
	if e.Proposal.DeclineReason != nil {
		summary += " Their reason:\n\n" + *e.Proposal.DeclineReason
	}

	return signals.Send(ctx, "proposals.proposal_declined", &e.Proposal.ClientID, summary,
		map[string]any{"proposal_id": e.Proposal.ID, "client_id": e.Proposal.ClientID},
	)
}

func deref(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

package contracts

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

// Tracked is what emails about contracts are filed under, for open and click tracking.
const Tracked = "contract"

type SentMail struct {
	ContractID int64
	Business   string
	Number     string
	Title      string
	URL        string
}

func (m SentMail) Build() mail.Message {
	return mailers.Track(mail.Message{
		Subject: fmt.Sprintf("%s sent you %s to sign", m.Business, m.Title),
		View:    "contracts::mail.sent",
		Data:    m,
	}, Tracked, m.ContractID)
}

// SignedMail gives everyone at the client a copy of the signed contract and its signing record.
type SignedMail struct {
	Business string
	Number   string
	Title    string
	Signer   string
	SignedAt string
	URL      string
}

func (m SignedMail) Build() mail.Message {
	return mail.Message{
		Subject: fmt.Sprintf("Signed: %s (%s)", m.Title, m.Number),
		View:    "contracts::mail.signed",
		Data:    m,
	}
}

func emailSent(ctx context.Context, e ContractSent) error {
	if !e.Notify {
		return nil
	}
	recipients, err := models.Recipients(ctx, e.Contract.ClientID)
	if err != nil || len(recipients) == 0 {
		return err
	}
	brand, err := branding.Current(ctx)
	if err != nil {
		return err
	}

	return mail.To(recipients...).Queue(ctx, SentMail{
		ContractID: e.Contract.ID,
		Business:   brand.Name,
		Number:     e.Contract.Number,
		Title:      e.Contract.Title,
		URL:        urls.To(ctx, portalPath(e.Contract)),
	})
}

func emailSigned(ctx context.Context, e ContractSigned) error {
	recipients, err := models.Recipients(ctx, e.Contract.ClientID)
	if err != nil || len(recipients) == 0 {
		return err
	}
	brand, err := branding.Current(ctx)
	if err != nil {
		return err
	}

	return mail.To(recipients...).Queue(ctx, SignedMail{
		Business: brand.Name,
		Number:   e.Contract.Number,
		Title:    e.Contract.Title,
		Signer:   deref(e.Contract.SignerName),
		SignedAt: e.Contract.SignedAt.UTC().Format("January 2, 2006 at 15:04 UTC"),
		URL:      urls.To(ctx, fmt.Sprintf("/contracts/%d/print", e.Contract.ID)),
	})
}

func recordSent(ctx context.Context, e ContractSent) error {
	return record(ctx, e.Contract, fmt.Sprintf("Contract %s (%s) sent for signature", e.Contract.Number, e.Contract.Title))
}

func recordSigned(ctx context.Context, e ContractSigned) error {
	return record(ctx, e.Contract, fmt.Sprintf("Contract %s signed by %s", e.Contract.Number, deref(e.Contract.SignerName)))
}

func recordDeclined(ctx context.Context, e ContractDeclined) error {
	return record(ctx, e.Contract, fmt.Sprintf("Contract %s declined", e.Contract.Number))
}

func record(ctx context.Context, contract Contract, description string) error {
	_, err := activity.Record(ctx, activity.Entry{
		ClientID:        contract.ClientID,
		Module:          "contracts",
		Description:     description,
		URL:             contractPath(contract),
		VisibleToClient: true,
	})

	return err
}

func publishSent(ctx context.Context, e ContractSent) error {
	return catalog.Publish(ctx, "contracts.contract_sent", &e.Contract.ClientID, map[string]any{"contract": e.Contract})
}

func publishSigned(ctx context.Context, e ContractSigned) error {
	return catalog.Publish(ctx, "contracts.contract_signed", &e.Contract.ClientID, map[string]any{"contract": e.Contract})
}

func publishDeclined(ctx context.Context, e ContractDeclined) error {
	return catalog.Publish(ctx, "contracts.contract_declined", &e.Contract.ClientID, map[string]any{"contract": e.Contract})
}

func signalSigned(ctx context.Context, e ContractSigned) error {
	return signals.Send(ctx, "contracts.contract_signed", &e.Contract.ClientID,
		fmt.Sprintf("%s signed contract %s (\"%s\").", deref(e.Contract.SignerName), e.Contract.Number, e.Contract.Title),
		map[string]any{"contract_id": e.Contract.ID, "client_id": e.Contract.ClientID},
	)
}

func signalDeclined(ctx context.Context, e ContractDeclined) error {
	summary := fmt.Sprintf("The client declined contract %s (\"%s\").", e.Contract.Number, e.Contract.Title)
	if e.Contract.DeclineReason != nil {
		summary += " Their reason:\n\n" + *e.Contract.DeclineReason
	}

	return signals.Send(ctx, "contracts.contract_declined", &e.Contract.ClientID, summary,
		map[string]any{"contract_id": e.Contract.ID, "client_id": e.Contract.ClientID},
	)
}

func deref(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

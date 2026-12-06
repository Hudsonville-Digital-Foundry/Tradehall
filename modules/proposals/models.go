package proposals

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"

	"tradehall/core/models"
	"tradehall/modules/contracts"
	"tradehall/modules/invoicing"
)

type Status string

const (
	Draft Status = "draft"
	// Sent is a proposal waiting on the client. Past its expiry date it can no longer be accepted.
	Sent     Status = "sent"
	Accepted Status = "accepted"
	Declined Status = "declined"
	// Withdrawn is a sent proposal staff took back before the client answered.
	Withdrawn Status = "withdrawn"
)

// Proposal pitches work to a client: a written scope, optional pricing, and an optional contract.
// The client accepts it in the portal with a typed-name signature, which signs the contract and
// accepts the pricing's quote, so invoicing issues the invoice.
type Proposal struct {
	ID       int64  `json:"id"`
	ClientID int64  `json:"client_id"`
	Number   string `json:"number"`
	Title    string `json:"title"`
	// Body is Markdown.
	Body      string          `json:"body"`
	Status    Status          `json:"status" db:",default"`
	ExpiresOn date.Date       `json:"expires_on"`
	DueDays   int             `json:"due_days" db:",default"`
	Total     numeric.Decimal `json:"total" db:",default"`

	ContractID *int64 `json:"contract_id"`
	QuoteID    *int64 `json:"quote_id"`
	InvoiceID  *int64 `json:"invoice_id"`

	SentAt            *time.Time `json:"sent_at"`
	SentBy            *int64     `json:"sent_by"`
	ViewedAt          *time.Time `json:"viewed_at"`
	AnsweredAt        *time.Time `json:"answered_at"`
	AnsweredBy        *int64     `json:"answered_by"`
	AcceptedName      *string    `json:"accepted_name"`
	AcceptedIP        *string    `json:"accepted_ip" db:"accepted_ip"`
	AcceptedUserAgent *string    `json:"accepted_user_agent"`
	DeclineReason     *string    `json:"decline_reason"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
}

type Line struct {
	ID          int64           `json:"id"`
	ProposalID  int64           `json:"proposal_id"`
	Description string          `json:"description"`
	Quantity    numeric.Decimal `json:"quantity"`
	UnitPrice   numeric.Decimal `json:"unit_price"`
	Amount      numeric.Decimal `json:"amount"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

func (Line) TableName() string {
	return "proposal_lines"
}

func (p Proposal) IsExpired(today date.Date) bool {
	return p.Status == Sent && today.After(p.ExpiresOn)
}

func (p Proposal) CanBeAnswered(today date.Date) bool {
	return p.Status == Sent && !p.IsExpired(today)
}

type ProposalSent struct {
	Proposal Proposal
}

// ProposalAccepted is dispatched once the client accepts, after its contract is signed and its
// quote is invoiced. Contract and Invoice are nil when the proposal had none.
type ProposalAccepted struct {
	Proposal Proposal
	Contract *contracts.Contract
	Invoice  *invoicing.Invoice
}

type ProposalDeclined struct {
	Proposal Proposal
}

var (
	ErrNotDraft         = errors.New("only a draft proposal can be changed or sent")
	ErrClosed           = errors.New("this proposal was already answered or withdrawn")
	ErrExpired          = errors.New("this proposal has expired")
	ErrContractClient   = errors.New("the contract belongs to another client")
	ErrContractClosed   = errors.New("the contract was declined or withdrawn, so it can't go with a proposal")
	ErrExpiresInThePast = errors.New("the proposal's expiry date has passed")
)

func createProposalsTables(ctx context.Context) error {
	err := schema.Create(ctx, "proposals", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("number").Unique()
		table.String("title")
		table.Text("body")
		table.String("status").Default("draft")
		table.Date("expires_on")
		table.Integer("due_days").Default(30)
		table.Decimal("total", 12, 2).Default(0)
		table.ForeignID("contract_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("quote_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("invoice_id").Nullable().Constrained().NullOnDelete()
		table.Timestamp("sent_at").Nullable()
		table.ForeignID("sent_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("viewed_at").Nullable()
		table.Timestamp("answered_at").Nullable()
		table.ForeignID("answered_by").Nullable().References("users").NullOnDelete()
		table.String("accepted_name").Nullable()
		table.String("accepted_ip").Nullable()
		table.Text("accepted_user_agent").Nullable()
		table.Text("decline_reason").Nullable()
		table.Timestamps()

		table.Index("client_id", "status")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "proposal_lines", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("proposal_id").Constrained().CascadeOnDelete()
		table.String("description")
		table.Decimal("quantity", 10, 2)
		table.Decimal("unit_price", 12, 2)
		table.Decimal("amount", 12, 2)
		table.Timestamps()
	})
}

// Content is what staff write before sending.
type Content struct {
	ClientID   int64
	Title      string
	Body       string
	ExpiresOn  date.Date
	DueDays    int
	ContractID *int64
	Lines      []invoicing.Line
}

// Save creates a draft, or replaces a draft's content when proposal already exists.
func Save(ctx context.Context, proposal *Proposal, draft Content) error {
	if proposal.ID != 0 && proposal.Status != Draft {
		return ErrNotDraft
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		dueDays := draft.DueDays
		if dueDays <= 0 {
			dueDays = 30
		}
		values := db.Values{
			"client_id": draft.ClientID, "title": draft.Title, "body": draft.Body,
			"expires_on": draft.ExpiresOn, "due_days": dueDays, "contract_id": draft.ContractID,
		}

		if proposal.ID == 0 {
			count, err := model.Query[Proposal]().Count(ctx)
			if err != nil {
				return err
			}
			*proposal = Proposal{
				ClientID: draft.ClientID, Number: fmt.Sprintf("P-%05d", count+1), Title: draft.Title, Body: draft.Body,
				Status: Draft, ExpiresOn: draft.ExpiresOn, DueDays: dueDays, ContractID: draft.ContractID,
			}
			if err := model.Create(ctx, proposal); err != nil {
				return err
			}
		} else {
			if err := model.Update(ctx, proposal, values); err != nil {
				return err
			}
			if _, err := model.Query[Line]().WhereEq("proposal_id", proposal.ID).Delete(ctx); err != nil {
				return err
			}
		}

		total := numeric.FromInt(0)
		for _, line := range draft.Lines {
			amount := line.Quantity.Mul(line.UnitPrice)
			total = total.Add(amount)
			err := model.Create(ctx, &Line{
				ProposalID: proposal.ID, Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice, Amount: amount,
			})
			if err != nil {
				return err
			}
		}

		return model.Update(ctx, proposal, db.Values{"total": total})
	})
}

// Send puts the proposal in front of the client. Its pricing becomes a quote the client answers
// through the proposal, and a draft contract goes with it; neither is emailed on its own.
func Send(ctx context.Context, proposal *Proposal, by *models.User) error {
	if proposal.Status != Draft {
		return ErrNotDraft
	}
	today := date.Today(ctx)
	if proposal.ExpiresOn.Before(today) {
		return ErrExpiresInThePast
	}
	lines, err := Lines(ctx, *proposal)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		values := db.Values{"status": Sent, "sent_at": date.Now(ctx)}
		if by != nil {
			values["sent_by"] = by.ID
		}

		if proposal.ContractID != nil {
			contract, err := model.Find[contracts.Contract](ctx, *proposal.ContractID)
			if err != nil {
				return err
			}
			if contract.ClientID != proposal.ClientID {
				return ErrContractClient
			}
			switch contract.Status {
			case contracts.Draft:
				if err := contracts.Send(ctx, &contract, by, false); err != nil {
					return err
				}
			case contracts.Declined, contracts.Withdrawn:
				return ErrContractClosed
			}
		}

		if len(lines) > 0 {
			answerURL := portalPath(*proposal)
			draft := invoicing.QuoteDraft{
				ClientID: proposal.ClientID, IssuedOn: today, ExpiresOn: proposal.ExpiresOn, DueDays: proposal.DueDays,
				Notes: &proposal.Title, AnswerURL: &answerURL,
			}
			for _, line := range lines {
				draft.Lines = append(draft.Lines, invoicing.Line{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
			}
			quote, err := invoicing.SendQuote(ctx, draft)
			if err != nil {
				return err
			}
			values["quote_id"] = quote.ID
		}

		if err := model.Update(ctx, proposal, values); err != nil {
			return err
		}

		return event.Dispatch(ctx, ProposalSent{Proposal: *proposal})
	})
}

// Accept records the client's acceptance and signature. It signs the proposal's contract if it
// isn't signed yet, and accepts its quote, which issues the invoice.
func Accept(ctx context.Context, proposal *Proposal, signature contracts.Signature) error {
	if err := answerable(ctx, *proposal); err != nil {
		return err
	}
	name := strings.Join(strings.Fields(signature.Name), " ")
	if name == "" {
		return contracts.ErrNoSignName
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		accepted := ProposalAccepted{}
		values := db.Values{
			"status": Accepted, "answered_at": date.Now(ctx), "answered_by": signature.User.ID,
			"accepted_name": name, "accepted_ip": signature.IP, "accepted_user_agent": signature.UserAgent,
		}

		if proposal.ContractID != nil {
			contract, err := model.Find[contracts.Contract](ctx, *proposal.ContractID)
			if err != nil {
				return err
			}
			if contract.Status == contracts.Sent {
				if err := contracts.Sign(ctx, &contract, signature); err != nil {
					return err
				}
			} else if contract.Status != contracts.Signed {
				return ErrContractClosed
			}
			accepted.Contract = &contract
		}

		if proposal.QuoteID != nil {
			quote, err := model.Find[invoicing.Quote](ctx, *proposal.QuoteID)
			if err != nil {
				return err
			}
			invoice, err := invoicing.AcceptQuote(ctx, &quote, signature.User)
			if err != nil {
				return err
			}
			values["invoice_id"] = invoice.ID
			accepted.Invoice = &invoice
		}

		if err := model.Update(ctx, proposal, values); err != nil {
			return err
		}
		accepted.Proposal = *proposal

		return event.Dispatch(ctx, accepted)
	})
}

// Decline records that the client turned the proposal down, along with its quote and its
// unsigned contract.
func Decline(ctx context.Context, proposal *Proposal, by *models.User, reason string) error {
	if err := answerable(ctx, *proposal); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := closeAttached(ctx, *proposal, func(ctx context.Context, quote *invoicing.Quote) error {
			return invoicing.DeclineQuote(ctx, quote, by)
		}, func(ctx context.Context, contract *contracts.Contract) error {
			return contracts.Decline(ctx, contract, reason)
		}); err != nil {
			return err
		}

		values := db.Values{"status": Declined, "answered_at": date.Now(ctx), "answered_by": by.ID}
		if reason = strings.TrimSpace(reason); reason != "" {
			values["decline_reason"] = reason
		}
		if err := model.Update(ctx, proposal, values); err != nil {
			return err
		}

		return event.Dispatch(ctx, ProposalDeclined{Proposal: *proposal})
	})
}

// Withdraw takes back a proposal the client hasn't answered, with its quote and unsigned contract.
func Withdraw(ctx context.Context, proposal *Proposal) error {
	if proposal.Status != Sent {
		return ErrClosed
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		err := closeAttached(ctx, *proposal, invoicingWithdraw, func(ctx context.Context, contract *contracts.Contract) error {
			return contracts.Withdraw(ctx, contract)
		})
		if err != nil {
			return err
		}

		return model.Update(ctx, proposal, db.Values{"status": Withdrawn})
	})
}

func invoicingWithdraw(ctx context.Context, quote *invoicing.Quote) error {
	return invoicing.WithdrawQuote(ctx, quote)
}

// closeAttached closes the proposal's quote and contract where they're still open.
func closeAttached(
	ctx context.Context,
	proposal Proposal,
	closeQuote func(context.Context, *invoicing.Quote) error,
	closeContract func(context.Context, *contracts.Contract) error,
) error {
	if proposal.QuoteID != nil {
		quote, err := model.Find[invoicing.Quote](ctx, *proposal.QuoteID)
		if err != nil {
			return err
		}
		if quote.Status == invoicing.Sent {
			if err := closeQuote(ctx, &quote); err != nil && !errors.Is(err, invoicing.ErrQuoteExpired) {
				return err
			}
		}
	}
	if proposal.ContractID != nil {
		contract, err := model.Find[contracts.Contract](ctx, *proposal.ContractID)
		if err != nil {
			return err
		}
		if contract.Status == contracts.Sent {
			return closeContract(ctx, &contract)
		}
	}

	return nil
}

func answerable(ctx context.Context, proposal Proposal) error {
	if proposal.Status != Sent {
		return ErrClosed
	}
	if proposal.IsExpired(date.Today(ctx)) {
		return ErrExpired
	}

	return nil
}

// MarkViewed notes when the client first opened a sent proposal.
func MarkViewed(ctx context.Context, proposal *Proposal) error {
	if proposal.Status != Sent || proposal.ViewedAt != nil {
		return nil
	}

	return model.Update(ctx, proposal, db.Values{"viewed_at": date.Now(ctx)})
}

func Lines(ctx context.Context, proposal Proposal) ([]Line, error) {
	return model.Query[Line]().WhereEq("proposal_id", proposal.ID).OrderBy("id").Get(ctx)
}

package contracts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"tradehall/core/audit"
	"tradehall/core/models"
)

type Status string

const (
	Draft Status = "draft"
	// Sent is a contract waiting on the client's signature.
	Sent     Status = "sent"
	Signed   Status = "signed"
	Declined Status = "declined"
	// Withdrawn is a sent contract staff took back before the client signed it.
	Withdrawn Status = "withdrawn"
)

// Contract is an agreement a client signs in the portal by typing their name. Its title and body
// are fixed once it's sent, and signing records who signed, when, from where, and a SHA-256
// fingerprint of the exact text they agreed to.
type Contract struct {
	ID       int64  `json:"id"`
	ClientID int64  `json:"client_id"`
	Number   string `json:"number"`
	Title    string `json:"title"`
	// Body is Markdown.
	Body   string `json:"body"`
	Status Status `json:"status" db:",default"`

	SentAt   *time.Time `json:"sent_at"`
	SentBy   *int64     `json:"sent_by"`
	ViewedAt *time.Time `json:"viewed_at"`

	SignedAt        *time.Time `json:"signed_at"`
	SignerID        *int64     `json:"signer_id"`
	SignerName      *string    `json:"signer_name"`
	SignerEmail     *string    `json:"signer_email"`
	SignerIP        *string    `json:"signer_ip" db:"signer_ip"`
	SignerUserAgent *string    `json:"signer_user_agent"`
	DocumentHash    *string    `json:"document_hash"`

	DeclinedAt    *time.Time `json:"declined_at"`
	DeclineReason *string    `json:"decline_reason"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
}

// Template is reusable contract text. {client}, {business}, and {date} in it are filled in when a
// contract starts from it.
type Template struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Template) TableName() string {
	return "contract_templates"
}

// Fingerprint is the SHA-256 of the contract's title and body, the text a signer agrees to.
func (c Contract) Fingerprint() string {
	sum := sha256.Sum256([]byte(c.Title + "\n\n" + c.Body))

	return hex.EncodeToString(sum[:])
}

// Intact reports whether a signed contract's text still matches what was signed.
func (c Contract) Intact() bool {
	return c.DocumentHash != nil && *c.DocumentHash == c.Fingerprint()
}

// ContractSent is dispatched when a contract goes to the client. Notify is false when another
// record carries it to the client, such as a proposal, so the contract isn't emailed on its own.
type ContractSent struct {
	Contract Contract
	Notify   bool
}

type ContractSigned struct {
	Contract Contract
}

type ContractDeclined struct {
	Contract Contract
}

var (
	ErrNotDraft   = errors.New("only a draft contract can be changed or sent")
	ErrNotSent    = errors.New("this contract isn't waiting on a signature")
	ErrNoSignName = errors.New("type your full name to sign")
)

func createContractsTables(ctx context.Context) error {
	err := schema.Create(ctx, "contract_templates", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Text("body")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "contracts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("number").Unique()
		table.String("title")
		table.Text("body")
		table.String("status").Default("draft")
		table.Timestamp("sent_at").Nullable()
		table.ForeignID("sent_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("viewed_at").Nullable()
		table.Timestamp("signed_at").Nullable()
		table.ForeignID("signer_id").Nullable().References("users").NullOnDelete()
		table.String("signer_name").Nullable()
		table.String("signer_email").Nullable()
		table.String("signer_ip").Nullable()
		table.Text("signer_user_agent").Nullable()
		table.String("document_hash").Length(64).Nullable()
		table.Timestamp("declined_at").Nullable()
		table.Text("decline_reason").Nullable()
		table.Timestamps()

		table.Index("client_id", "status")
	})
}

// Fill replaces a template's placeholders for one client.
func Fill(body string, client models.Client, business string, today date.Date) string {
	return strings.NewReplacer(
		"{client}", client.Name,
		"{business}", business,
		"{date}", today.Format("January 2, 2006"),
	).Replace(body)
}

// CreateDraft saves a contract staff can still edit before sending.
func CreateDraft(ctx context.Context, clientID int64, title, body string) (Contract, error) {
	var contract Contract

	err := db.Transaction(ctx, func(ctx context.Context) error {
		count, err := model.Query[Contract]().Count(ctx)
		if err != nil {
			return err
		}

		contract = Contract{ClientID: clientID, Number: fmt.Sprintf("C-%05d", count+1), Title: title, Body: body, Status: Draft}

		return model.Create(ctx, &contract)
	})

	return contract, err
}

func UpdateDraft(ctx context.Context, contract *Contract, clientID int64, title, body string) error {
	if contract.Status != Draft {
		return ErrNotDraft
	}

	return model.Update(ctx, contract, db.Values{"client_id": clientID, "title": title, "body": body})
}

// Send puts a draft in front of the client to sign. From here its text can't change.
func Send(ctx context.Context, contract *Contract, by *models.User, notify bool) error {
	if contract.Status != Draft {
		return ErrNotDraft
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		values := db.Values{"status": Sent, "sent_at": date.Now(ctx)}
		if by != nil {
			values["sent_by"] = by.ID
		}
		if err := model.Update(ctx, contract, values); err != nil {
			return err
		}
		if err := auditContract(ctx, "contract.sent", "Sent", *contract, by, map[string]any{"emailed": notify}); err != nil {
			return err
		}

		return event.Dispatch(ctx, ContractSent{Contract: *contract, Notify: notify})
	})
}

// Signature is what an electronic signature records about the person signing.
type Signature struct {
	User      *models.User
	Name      string
	IP        string
	UserAgent string
}

// Sign records the client's electronic signature: their typed name, account, time, IP address,
// browser, and the fingerprint of the text they signed.
func Sign(ctx context.Context, contract *Contract, signature Signature) error {
	if contract.Status != Sent {
		return ErrNotSent
	}
	name := strings.Join(strings.Fields(signature.Name), " ")
	if name == "" {
		return ErrNoSignName
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		err := model.Update(ctx, contract, db.Values{
			"status":            Signed,
			"signed_at":         date.Now(ctx),
			"signer_id":         signature.User.ID,
			"signer_name":       name,
			"signer_email":      signature.User.Email,
			"signer_ip":         signature.IP,
			"signer_user_agent": signature.UserAgent,
			"document_hash":     contract.Fingerprint(),
		})
		if err != nil {
			return err
		}

		return event.Dispatch(ctx, ContractSigned{Contract: *contract})
	})
}

func Decline(ctx context.Context, contract *Contract, reason string) error {
	if contract.Status != Sent {
		return ErrNotSent
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		values := db.Values{"status": Declined, "declined_at": date.Now(ctx)}
		if reason = strings.TrimSpace(reason); reason != "" {
			values["decline_reason"] = reason
		}
		if err := model.Update(ctx, contract, values); err != nil {
			return err
		}

		return event.Dispatch(ctx, ContractDeclined{Contract: *contract})
	})
}

// Withdraw takes back a contract the client hasn't signed.
func Withdraw(ctx context.Context, contract *Contract) error {
	if contract.Status != Sent {
		return ErrNotSent
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, contract, db.Values{"status": Withdrawn}); err != nil {
			return err
		}

		return auditContract(ctx, "contract.withdrawn", "Withdrew", *contract, nil, nil)
	})
}

// auditContract records what happened to a contract in the audit log, such as "Sent contract
// C-00001 (Managed services) to Acme".
func auditContract(ctx context.Context, action, verb string, contract Contract, by *models.User, details map[string]any) error {
	summary := verb + " contract " + contract.Number + " (" + contract.Title + ")"
	if client, err := model.Find[models.Client](ctx, contract.ClientID); err == nil {
		summary += map[bool]string{true: " to ", false: " from "}[action == "contract.sent"] + client.Name
	}
	if details == nil {
		details = map[string]any{}
	}
	details["number"] = contract.Number

	return audit.Record(ctx, audit.Change{
		Action: action, Summary: summary, ClientID: &contract.ClientID,
		Subject: "contract", SubjectID: contract.ID, Details: details, Actor: by,
	})
}

// MarkViewed notes when the client first opened a sent contract, for the signing record.
func MarkViewed(ctx context.Context, contract *Contract) error {
	if contract.Status != Sent || contract.ViewedAt != nil {
		return nil
	}

	return model.Update(ctx, contract, db.Values{"viewed_at": date.Now(ctx)})
}

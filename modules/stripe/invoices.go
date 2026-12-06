package stripe

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"tradehall/core/activity"
	"tradehall/modules/invoicing"
)

type SyncStatus string

const (
	// Draft is a Stripe invoice still being built: its lines aren't all added, or it isn't
	// finalized.
	Draft         SyncStatus = "draft"
	Open          SyncStatus = "open"
	PaidOnStripe  SyncStatus = "paid"
	Void          SyncStatus = "void"
	Uncollectible SyncStatus = "uncollectible"
)

// SyncedInvoice links a Tradehall invoice to the Stripe invoice that collects it, and remembers how
// far building it got so a retry picks up where it stopped.
type SyncedInvoice struct {
	ID         int64      `json:"id"`
	InvoiceID  int64      `json:"invoice_id"`
	StripeID   string     `json:"stripe_id"`
	Status     SyncStatus `json:"status" db:",default"`
	LinesAdded int        `json:"lines_added" db:",default"`
	HostedURL  *string    `json:"hosted_url" db:"hosted_url"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (SyncedInvoice) TableName() string { return "stripe_invoices" }

func createStripeInvoicesTable(ctx context.Context) error {
	return schema.Create(ctx, "stripe_invoices", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("invoice_id").Unique().Constrained().CascadeOnDelete()
		table.String("stripe_id").Unique()
		table.String("status").Default("draft")
		table.Integer("lines_added").Default(0)
		table.Text("hosted_url").Nullable()
		table.Timestamps()
	})
}

// queueSync mirrors each new invoice on Stripe, which then emails and collects it.
func queueSync(ctx context.Context, e invoicing.InvoiceIssued) error {
	if !settingsReady(ctx) {
		return nil
	}

	_, err := queue.Dispatch(ctx, SyncInvoice{InvoiceID: e.Invoice.ID})

	return err
}

// SyncInvoice builds and finalizes the Stripe invoice for a Tradehall invoice. It is safe to run
// more than once.
type SyncInvoice struct {
	InvoiceID int64
}

func (SyncInvoice) JobName() string { return "stripe.sync-invoice" }

func (SyncInvoice) JobOptions() queue.Options {
	return queue.Options{Tries: 5, Backoff: []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}}
}

func (j SyncInvoice) Handle(ctx context.Context) error {
	invoice, err := model.Find[invoicing.Invoice](ctx, j.InvoiceID)
	if err != nil {
		return err
	}

	_, err = Sync(ctx, invoice)

	// Stripe refusing the invoice, such as Stripe Tax not finding the customer's address, won't
	// change on a retry. Tell staff, since the client got no email, and stop. The client's "Pay
	// online" tries again once it's fixed.
	var refused *Refused
	if errors.As(err, &refused) && refused.Status < 500 && refused.Status != http.StatusTooManyRequests {
		_, err = activity.Record(ctx, activity.Entry{
			ClientID:    invoice.ClientID,
			Module:      "stripe",
			Description: fmt.Sprintf("Stripe couldn't send %s: %s", invoice.Number, refused.Message),
			URL:         fmt.Sprintf("/invoices/%d", invoice.ID),
		})
	}

	return err
}

// Sync makes sure the invoice has a finalized Stripe invoice and returns the link to it. Stripe
// emails a finalized invoice to the client, or charges it to their saved card when they turned on
// autopay. A paid invoice is left as it is.
func Sync(ctx context.Context, invoice invoicing.Invoice) (SyncedInvoice, error) {
	synced, err := model.Query[SyncedInvoice]().WhereEq("invoice_id", invoice.ID).First(ctx)
	switch {
	case err == nil && synced.Status != Draft:
		return synced, nil
	case err == nil:
	case !db.IsNotFound(err):
		return synced, err
	case !invoice.IsOpen():
		return synced, nil
	default:
		if synced, err = createDraft(ctx, invoice); err != nil {
			return synced, err
		}
	}

	if !invoice.IsOpen() {
		return synced, nil
	}

	if err := addLines(ctx, invoice, &synced); err != nil {
		return synced, err
	}

	return synced, finalize(ctx, invoice, &synced)
}

func createDraft(ctx context.Context, invoice invoicing.Invoice) (SyncedInvoice, error) {
	var synced SyncedInvoice

	customer, err := customerFor(ctx, invoice.ClientID)
	if err != nil {
		return synced, err
	}

	config := settings(ctx)
	params := url.Values{
		"customer":                       {customer.CustomerID},
		"currency":                       {config.Currency},
		"number":                         {invoice.Number},
		"auto_advance":                   {"true"},
		"pending_invoice_items_behavior": {"exclude"},
		"metadata[tradehall_invoice_id]": {id(invoice.ID)},
	}
	if invoice.Notes != nil && *invoice.Notes != "" {
		params.Set("description", *invoice.Notes)
	}
	if config.Tax {
		params.Set("automatic_tax[enabled]", "true")
	}
	for i, method := range config.PaymentMethods {
		params.Set(fmt.Sprintf("payment_settings[payment_method_types][%d]", i), method)
	}

	card, err := autopayCard(ctx, customer)
	if err != nil {
		return synced, err
	}
	if card != "" {
		params.Set("collection_method", "charge_automatically")
		params.Set("default_payment_method", card)
	} else {
		params.Set("collection_method", "send_invoice")
		params.Set("days_until_due", strconv.Itoa(max(date.Today(ctx).DaysUntil(invoice.DueOn), 1)))
	}

	created, err := post(ctx, "/invoices", params, fmt.Sprintf("tradehall-invoice-%d", invoice.ID))
	if err != nil {
		return synced, err
	}
	stripeID, err := idOf(created)
	if err != nil {
		return synced, err
	}

	synced = SyncedInvoice{InvoiceID: invoice.ID, StripeID: stripeID, Status: Draft}

	return synced, model.Create(ctx, &synced)
}

// autopayCard is the saved card to charge when the client turned on autopay, or "".
func autopayCard(ctx context.Context, customer Customer) (string, error) {
	if !customer.Autopay {
		return "", nil
	}

	saved, err := cards(ctx, customer)
	if err != nil || len(saved) == 0 {
		return "", err
	}

	return saved[0].ID, nil
}

// addLines adds each line Stripe doesn't have yet as an invoice item. Stripe quantities are whole
// numbers, so each line goes over as its amount, with the quantity and price in the description.
func addLines(ctx context.Context, invoice invoicing.Invoice, synced *SyncedInvoice) error {
	lines, err := model.Query[invoicing.InvoiceLine]().WhereEq("invoice_id", invoice.ID).OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	customer, err := customerFor(ctx, invoice.ClientID)
	if err != nil {
		return err
	}

	for i := synced.LinesAdded; i < len(lines); i++ {
		line := lines[i]
		_, err := post(ctx, "/invoiceitems", url.Values{
			"customer":                            {customer.CustomerID},
			"invoice":                             {synced.StripeID},
			"currency":                            {settings(ctx).Currency},
			"amount":                              {strconv.FormatInt(cents(line.Amount), 10)},
			"description":                         {lineDescription(line)},
			"metadata[tradehall_invoice_line_id]": {id(line.ID)},
		}, fmt.Sprintf("tradehall-invoice-line-%d", line.ID))
		if err != nil {
			return err
		}

		if err := model.Update(ctx, synced, db.Values{"lines_added": i + 1}); err != nil {
			return err
		}
	}

	return nil
}

func lineDescription(line invoicing.InvoiceLine) string {
	if line.Quantity.Equal(numeric.FromInt(1)) {
		return line.Description
	}

	return fmt.Sprintf("%s (%s x $%s)", line.Description, trimZeros(line.Quantity), line.UnitPrice.Round(2))
}

func trimZeros(n numeric.Decimal) string {
	text := n.String()
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}

	return text
}

// finalize finalizes the Stripe invoice, which makes Stripe email or charge it, and stores the
// hosted page, the PDF, and any tax Stripe added.
func finalize(ctx context.Context, invoice invoicing.Invoice, synced *SyncedInvoice) error {
	finalized, err := post(ctx, "/invoices/"+synced.StripeID+"/finalize", url.Values{"auto_advance": {"true"}},
		fmt.Sprintf("tradehall-invoice-%d-finalize", invoice.ID))
	if err != nil {
		return err
	}

	hosted := finalized.String("hosted_invoice_url")
	if hosted == "" {
		return &web.Error{Status: http.StatusBadGateway, Message: "Stripe didn't return the invoice's page."}
	}

	status := Open
	if finalized.String("status") == "paid" {
		status = PaidOnStripe
	}
	if err := model.Update(ctx, synced, db.Values{"status": status, "hosted_url": hosted}); err != nil {
		return err
	}

	tax := number(finalized.Get("total")) - number(finalized.Get("total_excluding_tax"))
	if finalized.Get("total_excluding_tax") == nil {
		tax = 0
	}

	return invoicing.AttachDocument(ctx, &invoice, invoicing.Document{
		PDFURL: finalized.String("invoice_pdf"),
		Tax:    fromCents(max(tax, 0)),
	})
}

// markPaidOutOfBand tells Stripe about a payment recorded in Tradehall, such as a check, so Stripe
// stops reminding the client.
func markPaidOutOfBand(ctx context.Context, e invoicing.InvoicePaid) error {
	if !settingsReady(ctx) {
		return nil
	}

	synced, err := model.Query[SyncedInvoice]().WhereEq("invoice_id", e.Invoice.ID).First(ctx)
	if db.IsNotFound(err) || (err == nil && synced.Status != Open) {
		return nil
	} else if err != nil {
		return err
	}

	_, err = post(ctx, "/invoices/"+synced.StripeID+"/pay", url.Values{"paid_out_of_band": {"true"}},
		fmt.Sprintf("tradehall-invoice-%d-paid-out-of-band", e.Invoice.ID))
	if err != nil {
		return err
	}

	return model.Update(ctx, &synced, db.Values{"status": PaidOnStripe})
}

// syncedFor finds the link for a Stripe invoice object, or nil for an invoice Tradehall didn't
// make.
func syncedFor(ctx context.Context, stripeID string) (*SyncedInvoice, error) {
	if stripeID == "" {
		return nil, nil
	}

	synced, err := model.Query[SyncedInvoice]().WhereEq("stripe_id", stripeID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &synced, err
}

// settleStripeInvoice marks the Tradehall invoice paid once Stripe collected its Stripe invoice.
func settleStripeInvoice(ctx context.Context, object Object) error {
	synced, err := syncedFor(ctx, object.String("id"))
	if synced == nil || err != nil || synced.Status == PaidOnStripe {
		return err
	}

	// Mark the link first, so the InvoicePaid listener doesn't tell Stripe it was paid elsewhere.
	if err := model.Update(ctx, synced, db.Values{"status": PaidOnStripe}); err != nil {
		return err
	}

	invoice, err := model.Find[invoicing.Invoice](ctx, synced.InvoiceID)
	if err != nil || invoice.IsPaid() {
		return err
	}
	if err := invoicing.MarkPaid(ctx, &invoice); err != nil {
		return err
	}

	_, err = activity.Record(ctx, activity.Entry{
		ClientID:        invoice.ClientID,
		Module:          "stripe",
		Description:     invoice.Number + " paid online through Stripe",
		URL:             fmt.Sprintf("/invoices/%d", invoice.ID),
		VisibleToClient: true,
	})

	return err
}

// voidStripeInvoice voids the Tradehall invoice when its Stripe invoice is voided in the Stripe
// Dashboard.
func voidStripeInvoice(ctx context.Context, object Object) error {
	synced, err := syncedFor(ctx, object.String("id"))
	if synced == nil || err != nil || synced.Status == Void {
		return err
	}

	// Mark the link first, so the InvoiceVoided listener doesn't void it on Stripe again.
	if err := model.Update(ctx, synced, db.Values{"status": Void}); err != nil {
		return err
	}

	invoice, err := model.Find[invoicing.Invoice](ctx, synced.InvoiceID)
	if err != nil || !invoice.IsOpen() {
		return err
	}

	return invoicing.VoidInvoice(ctx, &invoice, "Voided in Stripe")
}

// voidOnStripe voids the Stripe invoice when staff void the invoice in Tradehall, so its hosted
// page stops taking payments and Stripe stops sending reminders. A draft that never went out is
// deleted.
func voidOnStripe(ctx context.Context, e invoicing.InvoiceVoided) error {
	if !settingsReady(ctx) {
		return nil
	}

	synced, err := model.Query[SyncedInvoice]().WhereEq("invoice_id", e.Invoice.ID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}

	switch synced.Status {
	case Draft:
		_, err = del(ctx, "/invoices/"+synced.StripeID)
	case Open:
		_, err = post(ctx, "/invoices/"+synced.StripeID+"/void", url.Values{}, fmt.Sprintf("tradehall-invoice-%d-void", e.Invoice.ID))
	default:
		return nil
	}
	if err != nil {
		return err
	}

	return model.Update(ctx, &synced, db.Values{"status": Void})
}

// recordStripeInvoiceEvent notes on the client's timeline what happened to a Stripe invoice that
// Tradehall doesn't track itself: a failed autopay charge or a write-off.
func recordStripeInvoiceEvent(ctx context.Context, kind string, object Object) error {
	synced, err := syncedFor(ctx, object.String("id"))
	if synced == nil || err != nil {
		return err
	}

	invoice, err := model.Find[invoicing.Invoice](ctx, synced.InvoiceID)
	if err != nil {
		return err
	}

	entry := activity.Entry{ClientID: invoice.ClientID, Module: "stripe", URL: fmt.Sprintf("/invoices/%d", invoice.ID)}
	switch kind {
	case "invoice.payment_failed":
		entry.Description = fmt.Sprintf("Automatic payment for %s failed. Stripe will try again, or you can pay it online.", invoice.Number)
		entry.VisibleToClient = true
	case "invoice.marked_uncollectible":
		entry.Description = invoice.Number + " was marked uncollectible in Stripe"
		err = model.Update(ctx, synced, db.Values{"status": Uncollectible})
	}
	if err != nil {
		return err
	}

	_, err = activity.Record(ctx, entry)

	return err
}

// recordCreditNote notes a credit note issued in Stripe on the client's timeline.
func recordCreditNote(ctx context.Context, note Object) error {
	stripeInvoice := note.String("invoice")
	if nested, ok := note.Get("invoice").(map[string]any); ok {
		stripeInvoice = Object(nested).String("id")
	}

	synced, err := syncedFor(ctx, stripeInvoice)
	if synced == nil || err != nil {
		return err
	}

	invoice, err := model.Find[invoicing.Invoice](ctx, synced.InvoiceID)
	if err != nil {
		return err
	}

	description := fmt.Sprintf("Credit of $%s issued on %s", fromCents(number(note.Get("total"))), invoice.Number)
	if noteNumber := note.String("number"); noteNumber != "" {
		description = fmt.Sprintf("Credit note %s for $%s issued on %s", noteNumber, fromCents(number(note.Get("total"))), invoice.Number)
	}
	_, err = activity.Record(ctx, activity.Entry{
		ClientID:        invoice.ClientID,
		Module:          "stripe",
		Description:     description,
		URL:             fmt.Sprintf("/invoices/%d", invoice.ID),
		VisibleToClient: true,
	})

	return err
}

func fromCents(amount int64) numeric.Decimal {
	return numeric.New(amount, 2)
}

func settingsReady(ctx context.Context) bool {
	return settings(ctx).SecretKey != ""
}

package websites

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
	"tradehall/modules/invoicing"
	"tradehall/modules/timesheets"
)

// ChangeStatus is where a website change request stands.
type ChangeStatus string

const (
	// Requested is a change the client asked for that staff haven't taken on yet.
	Requested ChangeStatus = "requested"
	// Quoted is a change waiting on the client to accept its quote.
	Quoted     ChangeStatus = "quoted"
	InProgress ChangeStatus = "in_progress"
	// InReview is a change with a preview link waiting on the client's sign-off.
	InReview ChangeStatus = "review"
	// Approved is a change the client signed off on, ready to go live.
	Approved ChangeStatus = "approved"
	Live     ChangeStatus = "live"
	// QuoteDeclined is a change whose quote the client turned down. Staff can quote it again,
	// take it on with plan hours, or cancel it.
	QuoteDeclined ChangeStatus = "declined"
	Cancelled     ChangeStatus = "cancelled"
)

// open says whether work on the change can still go on.
func (s ChangeStatus) open() bool {
	return s != Live && s != Cancelled
}

// ChangeBilling is how a change is paid for.
type ChangeBilling string

const (
	// ByHours is a small change billed as logged time, which the client's agreement covers first
	// with its included hours.
	ByHours ChangeBilling = "hours"
	// ByQuote is a bigger change priced up front. Accepting the quote issues its invoice, so time
	// logged on it is kept for the record and never billed again.
	ByQuote ChangeBilling = "quote"
)

// ChangeRequest is a change a client wants made to one of their websites. It runs from the ask,
// through hours or a quote, to a preview the client signs off on, to going live, and keeps its
// history in ChangeEntry rows.
type ChangeRequest struct {
	ID          int64            `json:"id"`
	ClientID    int64            `json:"client_id"`
	WebsiteID   int64            `json:"website_id"`
	Title       string           `json:"title"`
	Details     string           `json:"details"`
	Status      ChangeStatus     `json:"status"`
	Billing     *ChangeBilling   `json:"billing"`
	Estimate    *numeric.Decimal `json:"estimate_hours" db:"estimate_hours"`
	HoursLogged numeric.Decimal  `json:"hours_logged"`
	QuoteID     *int64           `json:"quote_id"`
	PreviewURL  *string          `json:"preview_url" db:"preview_url"`
	RequestedBy *int64           `json:"requested_by"`
	ApprovedBy  *int64           `json:"approved_by"`
	ApprovedAt  *time.Time       `json:"approved_at"`
	LiveAt      *time.Time       `json:"live_at"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`

	Website *Website       `json:"website,omitzero" model:"belongs_to"`
	Client  *models.Client `json:"client,omitzero" model:"belongs_to"`
}

func (ChangeRequest) TableName() string { return "website_change_requests" }

// EntryKind is what a line of a change request's history records.
type EntryKind string

const (
	EntryRequested     EntryKind = "requested"
	EntryComment       EntryKind = "comment"
	EntryHours         EntryKind = "hours"
	EntryQuoted        EntryKind = "quoted"
	EntryQuoteAccepted EntryKind = "quote_accepted"
	EntryQuoteDeclined EntryKind = "quote_declined"
	EntryTime          EntryKind = "time"
	EntryPreview       EntryKind = "preview"
	EntryRevisions     EntryKind = "revisions"
	EntryApproved      EntryKind = "approved"
	EntryLive          EntryKind = "live"
	EntryCancelled     EntryKind = "cancelled"
)

// ChangeEntry is one line of a change request's history: a comment, a decision, time logged, or a
// preview shared. Internal entries are for staff only.
type ChangeEntry struct {
	ID          int64            `json:"id"`
	ChangeID    int64            `json:"change_id" db:"change_id"`
	Kind        EntryKind        `json:"kind"`
	Body        *string          `json:"body"`
	Hours       *numeric.Decimal `json:"hours"`
	PreviewURL  *string          `json:"preview_url" db:"preview_url"`
	QuoteID     *int64           `json:"quote_id"`
	TimeEntryID *int64           `json:"time_entry_id"`
	UserID      *int64           `json:"user_id"`
	Internal    bool             `json:"internal"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`

	User *models.User `json:"user,omitzero" model:"belongs_to"`
}

func (ChangeEntry) TableName() string { return "website_change_entries" }

func createChangeTables(ctx context.Context) error {
	err := schema.Create(ctx, "website_change_requests", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.ForeignID("website_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.Text("details")
		table.String("status").Length(16).Default(string(Requested))
		table.String("billing").Length(16).Nullable()
		table.Decimal("estimate_hours", 6, 2).Nullable()
		table.Decimal("hours_logged", 8, 2).Default(0)
		table.ForeignID("quote_id").Nullable().Constrained().NullOnDelete()
		table.String("preview_url").Length(2048).Nullable()
		table.ForeignID("requested_by").Nullable().References("users").NullOnDelete()
		table.ForeignID("approved_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("approved_at").Nullable()
		table.Timestamp("live_at").Nullable()
		table.Timestamps()

		table.Index("client_id", "status")
		table.Index("status")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "website_change_entries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("change_id").References("website_change_requests").CascadeOnDelete()
		table.String("kind").Length(32)
		table.Text("body").Nullable()
		table.Decimal("hours", 6, 2).Nullable()
		table.String("preview_url").Length(2048).Nullable()
		table.ForeignID("quote_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("time_entry_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Boolean("internal").Default(false)
		table.Timestamps()

		table.Index("change_id", "created_at")
	})
}

// ChangeError is a step the change request's status doesn't allow, worded for the person or
// model that tried it.
type ChangeError struct{ Message string }

func (e *ChangeError) Error() string { return e.Message }

func refuse(format string, args ...any) error {
	return &ChangeError{Message: fmt.Sprintf(format, args...)}
}

// IsChangeError says whether err is a step the change's status doesn't allow.
func IsChangeError(err error) bool {
	var refused *ChangeError

	return errors.As(err, &refused)
}

var statusWords = map[ChangeStatus]string{
	Requested: "waiting to be picked up", Quoted: "waiting on its quote", InProgress: "in progress",
	InReview: "waiting on the client's sign-off", Approved: "approved and ready to go live", Live: "live",
	QuoteDeclined: "declined", Cancelled: "cancelled",
}

// ChangeRequested is dispatched when a client, or staff on their behalf, asks for a change.
type ChangeRequested struct {
	Change ChangeRequest
	By     *models.User
}

// ChangeQuoted is dispatched when a change is priced with a quote, after the quote is sent.
type ChangeQuoted struct {
	Change ChangeRequest
	Quote  invoicing.Quote
}

// ChangeStarted is dispatched when work on a change starts: staff took it on with plan hours,
// or the client accepted its quote.
type ChangeStarted struct {
	Change ChangeRequest
}

// PreviewShared is dispatched when staff send the client a preview to sign off on.
type PreviewShared struct {
	Change ChangeRequest
	Note   *string
}

// ChangeApproved is dispatched when the client signs off on a change's preview.
type ChangeApproved struct {
	Change ChangeRequest
	By     *models.User
	Note   *string
}

// RevisionsRequested is dispatched when the client asks for more work on a preview.
type RevisionsRequested struct {
	Change ChangeRequest
	By     *models.User
	Body   string
}

// ChangeLive is dispatched when staff publish an approved change.
type ChangeLive struct {
	Change ChangeRequest
	Note   *string
}

// ChangeCommented is dispatched for a comment on a change, internal ones included.
type ChangeCommented struct {
	Change ChangeRequest
	Entry  ChangeEntry
	By     *models.User
}

// ChangeCancelled is dispatched when a change is cancelled or its quote is declined.
type ChangeCancelled struct {
	Change ChangeRequest
	By     *models.User
	Reason *string
}

// RequestChange records a client's request for a change to one of their websites. by is the
// contact who asked, or the staff member who took it down for them.
func RequestChange(ctx context.Context, website Website, title, details string, by *models.User) (ChangeRequest, error) {
	change := ChangeRequest{
		ClientID: website.ClientID, WebsiteID: website.ID, Title: strings.TrimSpace(title),
		Details: strings.TrimSpace(details), Status: Requested, HoursLogged: numeric.FromInt(0), RequestedBy: userID(by),
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &change); err != nil {
			return err
		}

		return addEntry(ctx, change, ChangeEntry{Kind: EntryRequested}, by)
	})
	if err != nil {
		return change, err
	}
	change, err = loadChange(ctx, change.ID)
	if err != nil {
		return change, err
	}

	return change, event.Dispatch(ctx, ChangeRequested{Change: change, By: by})
}

// UseHours takes a change on as logged time, which the client's agreement covers first with its
// included hours. estimate tells the client roughly how many hours to expect. A quote still
// waiting on the client is withdrawn.
func UseHours(ctx context.Context, change ChangeRequest, estimate *numeric.Decimal, note *string, by *models.User) (ChangeRequest, error) {
	if change.Status != Requested && change.Status != Quoted && change.Status != QuoteDeclined {
		return change, refuse("This change is %s, so it can't be moved to plan hours.", statusWords[change.Status])
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := withdrawQuote(ctx, change); err != nil {
			return err
		}
		if err := model.Update(ctx, &change, db.Values{
			"status": string(InProgress), "billing": string(ByHours), "estimate_hours": estimate, "quote_id": nil, "updated_at": date.Now(ctx),
		}); err != nil {
			return err
		}

		return addEntry(ctx, change, ChangeEntry{Kind: EntryHours, Hours: estimate, Body: blankNil(note)}, by)
	})
	if err != nil {
		return change, err
	}
	change, err = loadChange(ctx, change.ID)
	if err != nil {
		return change, err
	}

	return change, event.Dispatch(ctx, ChangeStarted{Change: change})
}

// QuoteDraft is the price staff put on a bigger change.
type QuoteDraft struct {
	Lines     []invoicing.Line
	ExpiresOn date.Date
	DueDays   int
	Notes     *string
}

// QuoteChange prices a change with a quote, which invoicing emails to the client. Accepting it
// starts the work and issues its invoice; declining it marks the change declined.
func QuoteChange(ctx context.Context, change ChangeRequest, draft QuoteDraft, by *models.User) (ChangeRequest, invoicing.Quote, error) {
	var quote invoicing.Quote
	if change.Status != Requested && change.Status != Quoted && change.Status != QuoteDeclined {
		return change, quote, refuse("This change is %s, so it can't be quoted now.", statusWords[change.Status])
	}
	if len(draft.Lines) == 0 {
		return change, quote, refuse("A quote needs at least one line.")
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := withdrawQuote(ctx, change); err != nil {
			return err
		}
		var err error
		quote, err = invoicing.SendQuote(ctx, invoicing.QuoteDraft{
			ClientID: change.ClientID, IssuedOn: date.Today(ctx), ExpiresOn: draft.ExpiresOn, DueDays: draft.DueDays,
			Notes: draft.Notes, Lines: draft.Lines,
		})
		if err != nil {
			return err
		}
		if err := model.Update(ctx, &change, db.Values{
			"status": string(Quoted), "billing": string(ByQuote), "quote_id": quote.ID, "updated_at": date.Now(ctx),
		}); err != nil {
			return err
		}

		return addEntry(ctx, change, ChangeEntry{Kind: EntryQuoted, QuoteID: &quote.ID}, by)
	})
	if err != nil {
		return change, quote, err
	}
	change, err = loadChange(ctx, change.ID)
	if err != nil {
		return change, quote, err
	}

	return change, quote, event.Dispatch(ctx, ChangeQuoted{Change: change, Quote: quote})
}

// withdrawQuote takes back the change's quote if the client hasn't answered it yet.
func withdrawQuote(ctx context.Context, change ChangeRequest) error {
	if change.QuoteID == nil {
		return nil
	}
	quote, err := model.Find[invoicing.Quote](ctx, *change.QuoteID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil || quote.Status != invoicing.Sent {
		return err
	}

	return invoicing.WithdrawQuote(ctx, &quote)
}

// LogChangeTime records time spent on a change. On a change billed by hours it goes through
// timesheets, so the client's agreement covers it first and the rest bills at the hourly rate.
// On a quoted change it's kept for the record only, since the quote's invoice already bills it.
func LogChangeTime(ctx context.Context, change ChangeRequest, workedOn date.Date, hours numeric.Decimal, description string, by *models.User) (ChangeRequest, error) {
	if !change.Status.open() || change.Billing == nil || change.Status == Quoted || change.Status == QuoteDeclined {
		return change, refuse("This change is %s. Log time once it's in progress.", statusWords[change.Status])
	}
	description = strings.TrimSpace(description)
	if description == "" {
		description = change.Title
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		entry := ChangeEntry{Kind: EntryTime, Hours: &hours, Body: &description, Internal: *change.Billing == ByQuote}
		if *change.Billing == ByHours {
			logged, err := timesheets.Log(ctx, by, change.ClientID, workedOn, hours, fmt.Sprintf("Website change #%d: %s", change.ID, description))
			if err != nil {
				return err
			}
			entry.TimeEntryID = &logged.ID
		}
		if err := model.Update(ctx, &change, db.Values{"hours_logged": change.HoursLogged.Add(hours), "updated_at": date.Now(ctx)}); err != nil {
			return err
		}

		return addEntry(ctx, change, entry, by)
	})
	if err != nil {
		return change, err
	}

	return loadChange(ctx, change.ID)
}

// SharePreview sends the client a link to the finished change to sign off on before it goes live.
// Sharing again replaces the link, such as after revisions.
func SharePreview(ctx context.Context, change ChangeRequest, previewURL string, note *string, by *models.User) (ChangeRequest, error) {
	if change.Status != InProgress && change.Status != InReview {
		return change, refuse("This change is %s. Share a preview once work on it has started.", statusWords[change.Status])
	}
	previewURL = NormalizeURL(previewURL)
	if !validURL(previewURL) {
		return change, refuse("The preview link must be an http or https address.")
	}
	note = blankNil(note)
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, &change, db.Values{"status": string(InReview), "preview_url": previewURL, "updated_at": date.Now(ctx)}); err != nil {
			return err
		}

		return addEntry(ctx, change, ChangeEntry{Kind: EntryPreview, PreviewURL: &previewURL, Body: note}, by)
	})
	if err != nil {
		return change, err
	}
	change, err = loadChange(ctx, change.ID)
	if err != nil {
		return change, err
	}

	return change, event.Dispatch(ctx, PreviewShared{Change: change, Note: note})
}

// ApproveChange records the client's sign-off on the preview, which clears the change to go live.
func ApproveChange(ctx context.Context, change ChangeRequest, note *string, by *models.User) (ChangeRequest, error) {
	if change.Status != InReview {
		return change, refuse("This change is %s, so there's no preview to approve.", statusWords[change.Status])
	}
	note = blankNil(note)
	err := db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		if err := model.Update(ctx, &change, db.Values{"status": string(Approved), "approved_by": userID(by), "approved_at": now, "updated_at": now}); err != nil {
			return err
		}

		return addEntry(ctx, change, ChangeEntry{Kind: EntryApproved, Body: note, PreviewURL: change.PreviewURL}, by)
	})
	if err != nil {
		return change, err
	}
	change, err = loadChange(ctx, change.ID)
	if err != nil {
		return change, err
	}

	return change, event.Dispatch(ctx, ChangeApproved{Change: change, By: by, Note: note})
}

// RequestRevisions sends a previewed change back for more work, with what the client wants changed.
func RequestRevisions(ctx context.Context, change ChangeRequest, body string, by *models.User) (ChangeRequest, error) {
	if change.Status != InReview {
		return change, refuse("This change is %s, so there's no preview to send back.", statusWords[change.Status])
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return change, refuse("Say what should change.")
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, &change, db.Values{"status": string(InProgress), "updated_at": date.Now(ctx)}); err != nil {
			return err
		}

		return addEntry(ctx, change, ChangeEntry{Kind: EntryRevisions, Body: &body}, by)
	})
	if err != nil {
		return change, err
	}
	change, err = loadChange(ctx, change.ID)
	if err != nil {
		return change, err
	}

	return change, event.Dispatch(ctx, RevisionsRequested{Change: change, By: by, Body: body})
}

// PublishChange marks an approved change live. Only a change the client signed off on can go live.
func PublishChange(ctx context.Context, change ChangeRequest, note *string, by *models.User) (ChangeRequest, error) {
	if change.Status != Approved {
		return change, refuse("This change is %s. It goes live only after the client approves its preview.", statusWords[change.Status])
	}
	note = blankNil(note)
	err := db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		if err := model.Update(ctx, &change, db.Values{"status": string(Live), "live_at": now, "updated_at": now}); err != nil {
			return err
		}

		return addEntry(ctx, change, ChangeEntry{Kind: EntryLive, Body: note}, by)
	})
	if err != nil {
		return change, err
	}
	change, err = loadChange(ctx, change.ID)
	if err != nil {
		return change, err
	}

	return change, event.Dispatch(ctx, ChangeLive{Change: change, Note: note})
}

// CommentOnChange adds a comment to the change's history. Staff comments reach the client unless
// internal; a client's comment is never internal.
func CommentOnChange(ctx context.Context, change ChangeRequest, body string, internal bool, by *models.User) (ChangeEntry, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return ChangeEntry{}, refuse("Write a comment first.")
	}
	if by != nil && by.ClientID != nil {
		internal = false
	}
	entry := ChangeEntry{Kind: EntryComment, Body: &body, Internal: internal}
	if err := addEntry(ctx, change, entry, by); err != nil {
		return entry, err
	}
	entry, err := model.Query[ChangeEntry]().WhereEq("change_id", change.ID).OrderByDesc("id").First(ctx)
	if err != nil {
		return entry, err
	}
	if _, err := db.Table("website_change_requests").WhereEq("id", change.ID).Update(ctx, db.Values{"updated_at": date.Now(ctx)}); err != nil {
		return entry, err
	}

	return entry, event.Dispatch(ctx, ChangeCommented{Change: change, Entry: entry, By: by})
}

// CancelChange closes a change that won't go ahead, withdrawing its quote if the client hasn't
// answered it.
func CancelChange(ctx context.Context, change ChangeRequest, reason *string, by *models.User) (ChangeRequest, error) {
	if !change.Status.open() {
		return change, refuse("This change is already %s.", statusWords[change.Status])
	}
	reason = blankNil(reason)
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := withdrawQuote(ctx, change); err != nil {
			return err
		}
		if err := model.Update(ctx, &change, db.Values{"status": string(Cancelled), "updated_at": date.Now(ctx)}); err != nil {
			return err
		}

		return addEntry(ctx, change, ChangeEntry{Kind: EntryCancelled, Body: reason}, by)
	})
	if err != nil {
		return change, err
	}
	change, err = loadChange(ctx, change.ID)
	if err != nil {
		return change, err
	}

	return change, event.Dispatch(ctx, ChangeCancelled{Change: change, By: by, Reason: reason})
}

// ClientMayCancel says whether a contact can still call the change off: before any work starts.
func (c ChangeRequest) ClientMayCancel() bool {
	return c.Status == Requested || c.Status == Quoted || c.Status == QuoteDeclined
}

// quoteAnswered moves a quoted change on when the client accepts or declines its quote.
func quoteAnswered(ctx context.Context, quote invoicing.Quote, accepted bool) error {
	change, err := model.Query[ChangeRequest]().WhereEq("quote_id", quote.ID).WhereEq("status", string(Quoted)).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	status, kind := InProgress, EntryQuoteAccepted
	if !accepted {
		status, kind = QuoteDeclined, EntryQuoteDeclined
	}
	var by *models.User
	if quote.AnsweredBy != nil {
		if user, err := model.Find[models.User](ctx, *quote.AnsweredBy); err == nil {
			by = &user
		}
	}
	if err := model.Update(ctx, &change, db.Values{"status": string(status), "updated_at": date.Now(ctx)}); err != nil {
		return err
	}
	if err := addEntry(ctx, change, ChangeEntry{Kind: kind, QuoteID: &quote.ID}, by); err != nil {
		return err
	}
	change, err = loadChange(ctx, change.ID)
	if err != nil {
		return err
	}
	if accepted {
		return event.Dispatch(ctx, ChangeStarted{Change: change})
	}

	return event.Dispatch(ctx, ChangeCancelled{Change: change, By: by})
}

func quoteAccepted(ctx context.Context, e invoicing.QuoteAccepted) error {
	return quoteAnswered(ctx, e.Quote, true)
}

func quoteDeclined(ctx context.Context, e invoicing.QuoteDeclined) error {
	return quoteAnswered(ctx, e.Quote, false)
}

func addEntry(ctx context.Context, change ChangeRequest, entry ChangeEntry, by *models.User) error {
	entry.ChangeID, entry.UserID = change.ID, userID(by)

	return model.Create(ctx, &entry)
}

func loadChange(ctx context.Context, id int64) (ChangeRequest, error) {
	return model.Query[ChangeRequest]().With("website").With("client").Find(ctx, id)
}

// history is the change's entries, oldest first, without internal ones for a client.
func history(ctx context.Context, change ChangeRequest, forClient bool) ([]ChangeEntry, error) {
	query := model.Query[ChangeEntry]().With("user").WhereEq("change_id", change.ID)
	if forClient {
		query = query.WhereEq("internal", false)
	}

	return query.OrderBy("created_at").OrderBy("id").Get(ctx)
}

func changePath(change ChangeRequest) string {
	return fmt.Sprintf("/website-changes/%d", change.ID)
}

func portalChangePath(change ChangeRequest) string {
	return fmt.Sprintf("/portal/website-changes/%d", change.ID)
}

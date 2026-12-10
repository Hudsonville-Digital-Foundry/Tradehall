// Package audit is the staff audit log: who changed something sensitive, how, and when. Settings,
// integrations, people and roles, portal views, invoices, contracts, archived clients, agent
// approvals, and every AI tool that changes something write to it, so an owner can answer "who did
// that?" months later.
//
// Entries never hold secrets: details pass through Redact, which drops any value whose name looks
// like a password, token, key, or code, and summaries are written by the code that records them.
package audit

import (
	"context"
	"encoding/json/v2"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// How a change was made.
const (
	ViaWeb        = "web"
	ViaMCP        = "mcp"
	ViaAgent      = "agent"
	ViaAutomation = "automation"
	ViaSystem     = "system"
)

// SystemActor names changes nobody made by hand, such as a recurring invoice issued on schedule.
const SystemActor = "Tradehall"

// Entry is one line of the log. Actor is the person's name at the time, so the line still reads
// after the person is renamed or removed.
type Entry struct {
	ID          int64                    `json:"id"`
	UserID      *int64                   `json:"user_id"`
	Actor       string                   `json:"actor"`
	Via         string                   `json:"via"`
	Action      string                   `json:"action"`
	Summary     string                   `json:"summary"`
	ClientID    *int64                   `json:"client_id"`
	SubjectType *string                  `json:"subject_type"`
	SubjectID   *int64                   `json:"subject_id"`
	Tool        *string                  `json:"tool"`
	Details     *db.JSON[map[string]any] `json:"details"`
	IP          *string                  `json:"ip" db:"ip"`
	CreatedAt   time.Time                `json:"created_at"`
	UpdatedAt   time.Time                `json:"-"`
}

func (Entry) TableName() string { return "audit_log" }

// Migrate creates the log table, for core's migrations. Client and subject IDs aren't foreign keys,
// so a line outlives the record it's about.
func Migrate(ctx context.Context) error {
	return schema.Create(ctx, "audit_log", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("actor")
		table.String("via")
		table.String("action")
		table.Text("summary")
		table.BigInteger("client_id").Nullable()
		table.String("subject_type").Nullable()
		table.BigInteger("subject_id").Nullable()
		table.String("tool").Nullable()
		table.JSON("details").Nullable()
		table.String("ip").Nullable()
		table.Timestamps()

		table.Index("created_at")
		table.Index("action")
		table.Index("user_id")
		table.Index("client_id")
	})
}

// Change is what Record writes: an action key such as invoice.voided, and a sentence saying what
// happened, such as "Voided invoice INV-0042 for Acme".
type Change struct {
	Action  string
	Summary string
	// ClientID is the client the change is about, if any.
	ClientID *int64
	// Subject is the record changed, such as "invoice" and its ID.
	Subject   string
	SubjectID int64
	// Details hold anything else worth keeping. Record redacts them.
	Details map[string]any
	// Actor is who did it, when the context can't say: an approver, or staff ending a portal view
	// after the contact's sign-in replaced theirs.
	Actor *models.User
}

// Record writes a change to the log, with who made it and how from ctx.
func Record(ctx context.Context, change Change) error {
	entry := Entry{
		Action:   change.Action,
		Summary:  change.Summary,
		ClientID: change.ClientID,
		Via:      ViaSystem,
		Actor:    SystemActor,
	}
	if change.Subject != "" {
		entry.SubjectType = &change.Subject
		if change.SubjectID != 0 {
			entry.SubjectID = &change.SubjectID
		}
	}

	from := callerOf(ctx)
	user := change.Actor
	if user == nil {
		user = from.user
	}
	t := trackerOf(ctx)
	if user == nil && t != nil {
		user = t.user
	}
	if user != nil {
		entry.UserID, entry.Actor = &user.ID, user.Name
	}
	// Only a request carries a tracker, so a change with one was made on the web unless a tool
	// call says otherwise.
	if t != nil && t.user != nil {
		entry.Via = ViaWeb
	}
	if from.via != "" {
		entry.Via = from.via
	}
	if from.tool != "" {
		entry.Tool = &from.tool
	}
	if t != nil {
		t.recorded = true
		if t.ip != "" {
			entry.IP = &t.ip
		}
	}
	if details := Redact(change.Details); len(details) > 0 {
		entry.Details = new(db.NewJSON(details))
	}

	return model.Create(ctx, &entry)
}

type caller struct {
	user *models.User
	via  string
	tool string
}

type callerKey struct{}

func callerOf(ctx context.Context) caller {
	c, _ := ctx.Value(callerKey{}).(caller)

	return c
}

// Via marks ctx as acting through an agent, an automation, or an MCP client, for every change
// recorded under it.
func Via(ctx context.Context, via string) context.Context {
	c := callerOf(ctx)
	c.via = via

	return context.WithValue(ctx, callerKey{}, c)
}

// ViaOf is how ctx says changes are being made, or "" when it doesn't.
func ViaOf(ctx context.Context) string {
	return callerOf(ctx).via
}

// Calling marks ctx as running a tool for user, so changes recorded under it name them and the
// tool.
func Calling(ctx context.Context, user *models.User, tool string) context.Context {
	c := callerOf(ctx)
	c.user, c.tool = user, tool
	if c.via == "" {
		c.via = ViaMCP
	}

	return context.WithValue(ctx, callerKey{}, c)
}

// tracker notes whether anything was recorded under a context, so a request or a tool call that
// recorded its own entries doesn't add a generic one.
type tracker struct {
	recorded bool
	ip       string
	user     *models.User
}

type trackerKey struct{}

func trackerOf(ctx context.Context) *tracker {
	t, _ := ctx.Value(trackerKey{}).(*tracker)

	return t
}

// Tracked is a context under which the returned function reports whether anything was recorded.
// user is who is signed in to the request, and ip their address; leave them out to keep the ones
// ctx already carries.
func Tracked(ctx context.Context, user *models.User, ip string) (context.Context, func() bool) {
	t := &tracker{ip: ip, user: user}
	if parent := trackerOf(ctx); parent != nil {
		if t.ip == "" {
			t.ip = parent.ip
		}
		if t.user == nil {
			t.user = parent.user
		}
	}

	return context.WithValue(ctx, trackerKey{}, t), func() bool { return t.recorded }
}

// mostDetail is how long a detail string may be before it's cut, so one huge argument can't fill
// the log.
const mostDetail = 500

// Redact copies details without anything that might be a secret, and cuts long text.
func Redact(details map[string]any) map[string]any {
	if len(details) == 0 {
		return nil
	}
	clean := make(map[string]any, len(details))
	for name, value := range details {
		if Secret(name) {
			clean[name] = "[redacted]"
			continue
		}
		clean[name] = redactValue(value)
	}

	return clean
}

func redactValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		return Redact(v)
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = redactValue(item)
		}
		return out
	case string:
		if len(v) > mostDetail {
			return v[:mostDetail] + "…"
		}
		return v
	case nil, bool, float64, int, int64:
		return v
	default:
		// Anything else goes through JSON, so a struct's secret fields are redacted too.
		encoded, err := json.Marshal(v)
		if err != nil {
			return nil
		}
		var decoded any
		if json.Unmarshal(encoded, &decoded) != nil {
			return nil
		}
		return redactValue(decoded)
	}
}

// secretWords are parts of a name that mark its value as a secret.
var secretWords = []string{"password", "secret", "token", "passcode", "credential", "authorization", "cookie", "private", "otp", "recovery"}

// Secret says whether a value named name might be a secret: a password, token, key, or code.
func Secret(name string) bool {
	name = strings.ToLower(name)
	for _, word := range secretWords {
		if strings.Contains(name, word) {
			return true
		}
	}

	return name == "key" || name == "code" || name == "dsn" || strings.HasSuffix(name, "_key") || strings.HasSuffix(name, "apikey") ||
		strings.HasSuffix(name, "_code") || strings.HasSuffix(name, "_dsn")
}

// Unchanged notes that a request changed nothing worth a line, such as a form saved as it was, so
// no generic entry is added for it.
func Unchanged(ctx context.Context) {
	if t := trackerOf(ctx); t != nil {
		t.recorded = true
	}
}

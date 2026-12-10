// Package impersonation lets staff see the portal as one of a client's contacts, to check what the
// contact sees before answering them.
//
// A session starts read-only. Staff who hold access.ImpersonateWrite can switch it to act as the
// contact, which still can't pay, sign, accept, or change the contact's sign-in. Every session,
// switch, and change made while acting is logged.
package impersonation

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"tradehall/core/activity"
	"tradehall/core/audit"
	"tradehall/core/models"
)

// Modes of a session.
const (
	ViewOnly = "view"
	ActAs    = "act"
)

// How a session ended.
const (
	Returned  = "returned"
	SignedOut = "signed_out"
	TimedOut  = "timed_out"
)

var endings = map[string]string{Returned: "returned", SignedOut: "signed out", TimedOut: "timed out"}

// Length is how long a session lasts before it ends by itself.
const Length = time.Hour

const sessionKey = "impersonation"

// Impersonation is one session of a staff member viewing the portal as a contact.
type Impersonation struct {
	ID             int64      `json:"id"`
	ImpersonatorID int64      `json:"impersonator_id"`
	UserID         int64      `json:"user_id"`
	ClientID       int64      `json:"client_id"`
	Reason         string     `json:"reason"`
	Mode           string     `json:"mode"`
	ActReason      *string    `json:"act_reason"`
	ActStartedAt   *time.Time `json:"act_started_at"`
	EndsAt         time.Time  `json:"ends_at"`
	EndedAt        *time.Time `json:"ended_at"`
	EndedBy        *string    `json:"ended_by"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"-"`

	Impersonator *models.User   `json:"impersonator,omitzero" model:"belongs_to"`
	User         *models.User   `json:"user,omitzero" model:"belongs_to"`
	Client       *models.Client `json:"client,omitzero" model:"belongs_to"`
}

// Action is a change made while acting as the contact.
type Action struct {
	ID              int64     `json:"id"`
	ImpersonationID int64     `json:"impersonation_id"`
	Method          string    `json:"method"`
	Path            string    `json:"path"`
	Failed          bool      `json:"failed"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"-"`
}

func (Action) TableName() string { return "impersonation_actions" }

// Session is the session in progress, kept in the browser session alongside the contact's login.
type Session struct {
	ID               int64     `json:"id"`
	ImpersonatorID   int64     `json:"impersonator_id"`
	ImpersonatorName string    `json:"impersonator_name"`
	UserID           int64     `json:"user_id"`
	ContactName      string    `json:"contact_name"`
	ClientID         int64     `json:"client_id"`
	ClientName       string    `json:"client_name"`
	Mode             string    `json:"mode"`
	CanAct           bool      `json:"can_act"`
	EndsAt           time.Time `json:"ends_at"`
}

// Migrate creates the log tables, for core's migrations.
func Migrate(ctx context.Context) error {
	err := schema.Create(ctx, "impersonations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("impersonator_id").References("users").CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.Text("reason")
		table.String("mode")
		table.Text("act_reason").Nullable()
		table.Timestamp("act_started_at").Nullable()
		table.Timestamp("ends_at")
		table.Timestamp("ended_at").Nullable()
		table.String("ended_by").Nullable()
		table.Timestamps()

		table.Index("created_at")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "impersonation_actions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("impersonation_id").Constrained().CascadeOnDelete()
		table.String("method")
		table.String("path")
		table.Boolean("failed").Default(false)
		table.Timestamps()
	})
}

// ErrNotAContact refuses anyone but an active client contact who can sign in.
var ErrNotAContact = errors.New("only a client contact who can sign in can be viewed as")

// Start signs staff in as the contact, read-only, and logs it. canAct says whether they may switch
// to acting as the contact.
func Start(r *web.Request, staff, contact *models.User, reason string, canAct bool) error {
	if contact.IsStaff() || !contact.IsActive() || contact.IsServiceAccount() {
		return ErrNotAContact
	}

	now := date.Now(r)
	session := Impersonation{
		ImpersonatorID: staff.ID, UserID: contact.ID, ClientID: *contact.ClientID,
		Reason: reason, Mode: ViewOnly, EndsAt: now.Add(Length),
	}
	if err := model.Create(r, &session); err != nil {
		return err
	}
	if err := note(r, session, staff, "started viewing the portal as "+contact.Name+": "+reason); err != nil {
		return err
	}

	client, err := model.Find[models.Client](r, session.ClientID)
	if err != nil {
		return err
	}
	err = audit.Record(r, audit.Change{
		Action: "impersonation.started", Summary: "Started viewing the portal as " + contact.Name + " of " + client.Name,
		ClientID: &client.ID, Subject: "impersonation", SubjectID: session.ID, Actor: staff,
		Details: map[string]any{"reason": reason, "contact_id": contact.ID, "can_act": canAct},
	})
	if err != nil {
		return err
	}

	if err := auth.Login(r, contact, false); err != nil {
		return err
	}
	r.Session().Put(sessionKey, Session{
		ID: session.ID, ImpersonatorID: staff.ID, ImpersonatorName: staff.Name,
		UserID: contact.ID, ContactName: contact.Name, ClientID: client.ID, ClientName: client.Name,
		Mode: ViewOnly, CanAct: canAct, EndsAt: session.EndsAt,
	})

	return nil
}

// Current is the session in progress on r, if there is one.
func Current(r *web.Request) (Session, bool) {
	if !r.HasSession() {
		return Session{}, false
	}

	return r.Session().Value[Session](sessionKey)
}

// Act switches the session in progress to acting as the contact, and logs why.
func Act(r *web.Request, current Session, reason string) error {
	now := date.Now(r)
	_, err := model.Query[Impersonation]().WhereEq("id", current.ID).
		Update(r, map[string]any{"mode": ActAs, "act_reason": reason, "act_started_at": now, "updated_at": now})
	if err != nil {
		return err
	}
	session, err := model.Find[Impersonation](r, current.ID)
	if err != nil {
		return err
	}
	staff, err := model.Find[models.User](r, current.ImpersonatorID)
	if err != nil {
		return err
	}
	if err := note(r, session, &staff, "switched to acting as the contact: "+reason); err != nil {
		return err
	}
	err = audit.Record(r, audit.Change{
		Action: "impersonation.acting", Summary: "Switched to acting as " + current.ContactName + " of " + current.ClientName,
		ClientID: &current.ClientID, Subject: "impersonation", SubjectID: current.ID, Actor: &staff,
		Details: map[string]any{"reason": reason},
	})
	if err != nil {
		return err
	}

	current.Mode = ActAs
	r.Session().Put(sessionKey, current)

	return nil
}

// End finishes the session in progress and signs staff back in as themselves, or signs out if
// their own login was deactivated meanwhile.
func End(r *web.Request, current Session, how string) error {
	now := date.Now(r)
	_, err := model.Query[Impersonation]().WhereEq("id", current.ID).WhereNull("ended_at").
		Update(r, map[string]any{"ended_at": now, "ended_by": how, "updated_at": now})
	if err != nil {
		return err
	}
	r.Session().Forget(sessionKey)

	staff, err := model.Find[models.User](r, current.ImpersonatorID)
	if err == nil {
		err = audit.Record(r, audit.Change{
			Action: "impersonation.ended", Summary: "Stopped viewing the portal as " + current.ContactName + " (" + endings[how] + ")",
			ClientID: &current.ClientID, Subject: "impersonation", SubjectID: current.ID, Actor: &staff,
		})
		if err != nil {
			return err
		}
	}
	if err != nil || !staff.IsActive() {
		// A logout would rotate the contact's remember token and sign them out everywhere, so only
		// this browser's session goes.
		r.Session().Invalidate()

		return nil
	}

	return auth.Login(r, &staff, false)
}

// Record logs a change made while acting as the contact.
func Record(ctx context.Context, current Session, method, path string, failed bool) error {
	return model.Create(ctx, &Action{ImpersonationID: current.ID, Method: method, Path: path, Failed: failed})
}

func note(ctx context.Context, session Impersonation, staff *models.User, what string) error {
	_, err := activity.Record(ctx, activity.Entry{
		ClientID:    session.ClientID,
		UserID:      &staff.ID,
		Module:      "core",
		Description: staff.Name + " " + what,
	})

	return err
}

// Row is a session as the log shows it, with what it changed.
type Row struct {
	Impersonation
	Actions []Action `json:"actions"`
}

// Latest is the newest sessions with who, whom, and what changed, of one client's contacts when
// clientID isn't 0.
func Latest(ctx context.Context, limit int, clientID int64) ([]Row, error) {
	query := model.Query[Impersonation]().With("impersonator", "user", "client")
	if clientID != 0 {
		query = query.WhereEq("client_id", clientID)
	}
	sessions, err := query.OrderByDesc("id").Limit(limit).Get(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(sessions))
	for _, session := range sessions {
		ids = append(ids, session.ID)
	}
	actions := map[int64][]Action{}
	if len(ids) > 0 {
		found, err := model.Query[Action]().WhereIn("impersonation_id", ids).OrderBy("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, action := range found {
			actions[action.ImpersonationID] = append(actions[action.ImpersonationID], action)
		}
	}

	rows := make([]Row, 0, len(sessions))
	for _, session := range sessions {
		row := Row{Impersonation: session, Actions: actions[session.ID]}
		if row.Actions == nil {
			row.Actions = []Action{}
		}
		rows = append(rows, row)
	}

	return rows, nil
}

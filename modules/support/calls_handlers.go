package support

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/lists"
	"tradehall/core/live"
	"tradehall/core/models"
)

// callsBadge counts calls waiting in triage, and hides the page until the attendant is set up.
func callsBadge(ctx context.Context, _ *models.User) (bool, int, error) {
	waiting, err := model.Query[PhoneCall]().WhereEq("outcome", CallTriage).WhereNull("resolved_at").Count(ctx)
	if err != nil || waiting > 0 {
		return true, int(waiting), err
	}
	any, err := model.Query[PhoneCall]().Exists(ctx)
	if err != nil || any {
		return true, 0, err
	}
	_, on, err := callsOn(ctx)

	return on, 0, err
}

type listedCall struct {
	PhoneCall
	Formatted string `json:"formatted_phone"`
}

func withFormattedCalls(calls []PhoneCall) []listedCall {
	listed := make([]listedCall, 0, len(calls))
	for _, c := range calls {
		listed = append(listed, listedCall{PhoneCall: c, Formatted: models.FormatPhone(c.Phone)})
	}

	return listed
}

type listedBlock struct {
	BlockedNumber
	Formatted string `json:"formatted_phone"`
}

func blockedNumbers(ctx context.Context) ([]listedBlock, error) {
	blocks, err := model.Query[BlockedNumber]().OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	listed := make([]listedBlock, 0, len(blocks))
	for _, b := range blocks {
		listed = append(listed, listedBlock{BlockedNumber: b, Formatted: models.FormatPhone(b.Phone)})
	}

	return listed, nil
}

func callsIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageTickets); err != nil {
		return web.Fail(err)
	}

	waiting, err := model.Query[PhoneCall]().WhereEq("outcome", CallTriage).WhereNull("resolved_at").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	recent, list, err := lists.Get(r, model.Query[PhoneCall]().With("contact", "user").
		WhereRaw("(phone_calls.outcome <> ? or phone_calls.resolved_at is not null)", CallTriage), lists.Spec[PhoneCall]{
		SearchPlaceholder: "Find a caller, number, or what they needed",
		Search: func(q *model.Builder[PhoneCall], pattern string) *model.Builder[PhoneCall] {
			return q.WhereLike("phone_calls.caller_name", pattern, false).OrWhereLike("phone_calls.business", pattern, false).
				OrWhereLike("phone_calls.subject", pattern, false).OrWhereLike("phone_calls.summary", pattern, false).
				OrWhereLike("phone_calls.phone", pattern, false).
				OrWhereRaw("exists (select 1 from client_contacts search_contacts where search_contacts.id = phone_calls.contact_id and lower(search_contacts.name) like lower(?))", pattern)
		},
		Sorts: map[string]string{"when": "phone_calls.created_at", "length": "phone_calls.seconds"},
		Sort:  "when", Direction: "desc", Tiebreak: "phone_calls.id", PerPage: 50,
		Filters: []lists.Filter[PhoneCall]{
			lists.Is[PhoneCall]("direction", "Direction", "phone_calls.direction",
				lists.Option{Value: string(Incoming), Label: "Incoming"}, lists.Option{Value: string(Outgoing), Label: "Calls you made"}),
			lists.Is[PhoneCall]("outcome", "Result", "phone_calls.outcome",
				lists.Option{Value: string(CallForwarded), Label: "Rang you"}, lists.Option{Value: string(CallTicket), Label: "Ticket"},
				lists.Option{Value: string(CallTriage), Label: "Needed a client"}, lists.Option{Value: string(CallSpam), Label: "Spam"},
				lists.Option{Value: string(CallBlocked), Label: "Blocked"}, lists.Option{Value: string(CallEnded), Label: "Ended"},
				lists.Option{Value: string(CallDismissed), Label: "Dismissed"}, lists.Option{Value: string(CallOutgoing), Label: "Callback"}),
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	blocks, err := blockedNumbers(r)
	if err != nil {
		return web.Fail(err)
	}
	clients := []textClient{}
	if len(waiting) > 0 {
		if clients, err = clientsWithContacts(r); err != nil {
			return web.Fail(err)
		}
	}
	s, on, err := callsOn(r)
	if err != nil {
		return web.Fail(err)
	}
	canSetUp, err := user.Can(r, manageTexting)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Support/Calls", inertia.Props{
		"waiting":      live.Prop(withFormattedCalls(waiting), callsChannel, CallsChanged{}),
		"calls":        live.Prop(withFormattedCalls(recent), callsChannel, CallsChanged{}),
		"list":         live.Prop(list, callsChannel, CallsChanged{}),
		"blocked":      live.Prop(blocks, callsChannel, CallsChanged{}),
		"clients":      live.Prop(clients, callsChannel, CallsChanged{}),
		"on":           on,
		"can_call":     s.ForwardTo != "",
		"forward_to":   models.FormatPhone(s.ForwardTo),
		"can_set_up":   canSetUp,
		"attendant":    s.Name,
		"can_forward":  s.CanForward(date.Now(r)),
		"forward_note": s.forwardingHours(),
	})
}

func triageCall(r *web.Request) (PhoneCall, *web.Response) {
	call, err := model.FromRoute[PhoneCall](r, "call")
	if err != nil {
		return call, web.Fail(err)
	}
	if call.Outcome != CallTriage || call.ResolvedAt != nil {
		return call, web.Abort(http.StatusConflict)
	}

	return call, nil
}

// assignCall says who left a request from an unknown number, and puts it on a ticket.
func assignCall(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageTickets); err != nil {
		return web.Fail(err)
	}
	call, res := triageCall(r)
	if res != nil {
		return res
	}
	input, err := r.Validate[TextAssignment]()
	if err != nil {
		return web.Fail(err)
	}

	contact, ticket, err := AssignCall(r, call, input, user)
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", fmt.Sprintf("Saved %s on %s and opened ticket #%d.", models.FormatPhone(call.Phone), contact.Name, ticket.ID))

	return web.Redirect("/support/calls")
}

func dismissCall(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageTickets); err != nil {
		return web.Fail(err)
	}
	call, res := triageCall(r)
	if res != nil {
		return res
	}
	if err := DismissCall(r, call, user); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/support/calls")
}

type BlockForm struct {
	Phone  string `json:"phone"`
	Reason string `json:"reason"`
}

func (f *BlockForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Phone, rule.Required, rule.Max(40)),
		rule.Field(&f.Reason, rule.Max(255)),
	)
}

// storeBlock blocks a number's calls and texts.
func storeBlock(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageTickets); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[BlockForm]()
	if err != nil {
		return web.Fail(err)
	}
	block, err := BlockNumber(r, form.Phone, form.Reason, user)
	if err != nil {
		return web.Back().WithError("phone", "Enter a phone number with its area code.")
	}

	inertia.Flash(r, "toast", models.FormatPhone(block.Phone)+" is blocked. Its calls are refused and its texts set aside.")

	return web.Back()
}

func destroyBlock(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTickets); err != nil {
		return web.Fail(err)
	}
	block, err := model.FromRoute[BlockedNumber](r, "block")
	if err != nil {
		return web.Fail(err)
	}
	if err := UnblockNumber(r, block.Phone); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", models.FormatPhone(block.Phone)+" can call and text again.")

	return web.Back()
}

// ErrNoCallback is why a callback can't be placed.
var ErrNoCallback = errors.New("set the phone the attendant rings under Settings > Integrations > Phone calls first")

type twilioCallResource struct {
	SID    string `json:"sid"`
	Status string `json:"status"`
}

// CallBack rings the phone calls are forwarded to and, once it's answered, calls the client, so
// the client sees the support number.
func CallBack(ctx context.Context, raw string, contactID *int64, by *models.User) (PhoneCall, error) {
	phone, ok := models.PhoneNumber(raw)
	if !ok {
		return PhoneCall{}, errors.New("that isn't a phone number")
	}
	s, err := CurrentCallSettings(ctx)
	if err != nil {
		return PhoneCall{}, err
	}
	if s.ForwardTo == "" {
		return PhoneCall{}, ErrNoCallback
	}
	twilio, err := CurrentTextSettings(ctx)
	if err != nil {
		return PhoneCall{}, err
	}
	if !twilio.Ready() || twilio.From == "" {
		return PhoneCall{}, errors.New("Twilio isn't connected under Settings > Integrations")
	}
	if servicesOf(ctx).demo {
		return PhoneCall{}, errors.New("the demo doesn't place calls")
	}

	call := PhoneCall{Direction: Outgoing, Phone: phone, ContactID: contactID, UserID: &by.ID, Outcome: CallOutgoing, Status: "queued"}
	if contactID != nil {
		if contact, err := model.Find[models.ClientContact](ctx, *contactID); err == nil {
			call.CallerName = contact.Name
		}
	}
	if err := model.Create(ctx, &call); err != nil {
		return call, err
	}

	placed, err := twilioCall[twilioCallResource](ctx, twilio, http.MethodPost, "/Accounts/"+url.PathEscape(twilio.AccountSID)+"/Calls.json", url.Values{
		"To":             {s.ForwardTo},
		"From":           {twilio.From},
		"Url":            {callURL(ctx, callBridgePath, call)},
		"Method":         {"POST"},
		"StatusCallback": {publicURL(ctx, callStatusPath)},
		"Timeout":        {"25"},
	})
	if err != nil {
		now := date.Now(ctx)
		_, _ = db.Table("phone_calls").WhereEq("id", call.ID).Update(ctx, db.Values{"status": "failed", "detail": err.Error(), "resolved_at": now, "updated_at": now})
		return call, errors.Join(err, event.Dispatch(ctx, CallsChanged{}))
	}
	call.CallSID, call.Status = &placed.SID, placed.Status
	now := date.Now(ctx)
	call.ResolvedAt = &now
	call.Detail = "Called back by " + by.Name + "."

	return call, call.save(ctx)
}

// storeCallBridge is what staff hear when they answer a callback: then the client is dialed.
func storeCallBridge(r *web.Request) *web.Response {
	form, res := twilioForm(r)
	if res != nil {
		return res
	}
	call, res := callFor(r, form)
	if res != nil {
		return res
	}
	s, err := CurrentCallSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	twilio, err := CurrentTextSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	who := call.CallerName
	if who == "" {
		who = "the client"
	}

	// Staff with a passcode enter it before the client is rung, so a callback only goes through
	// once the person who started it has picked up.
	var caller models.User
	if call.UserID != nil {
		caller, err = model.Find[models.User](r, *call.UserID)
		if err != nil && !db.IsNotFound(err) {
			return web.Fail(err)
		}
	}
	if caller.CallPasscode != nil {
		query := r.URL.Query()
		entered := query.Get("entered") != ""
		if !entered || !caller.ChecksCallPasscode(form.Get("Digits")) {
			if entered && query.Get("retry") != "" {
				return respondTwiML((&twiml{}).say(s.Voice, "That passcode didn't work. The call back is cancelled.").hangup())
			}
			prompt, next := "To call "+who+", enter your passcode, then pound.", callURL(r, callBridgePath, call)+"&entered=1"
			if entered {
				prompt, next = "That passcode didn't work. Try again, then pound.", next+"&retry=1"
			}
			t := (&twiml{}).passcode(s.Voice, prompt, next)
			return respondTwiML(t.say(s.Voice, "The call back is cancelled.").hangup())
		}
	}

	t := (&twiml{}).say(s.Voice, "Calling "+who+" from the support number.")
	t.b.WriteString("<Dial" + attrs("callerId", twilio.From, "answerOnBridge", "true", "timeout", "30") + "><Number>" + escapeXML(call.Phone) + "</Number></Dial>")

	return respondTwiML(t)
}

type CallbackForm struct {
	Phone     string `json:"phone"`
	ContactID *int64 `json:"contact_id"`
}

func (f *CallbackForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Phone, rule.Required, rule.Max(40)),
		rule.Field(&f.ContactID, model.Exists[models.ClientContact]()),
	)
}

// storeCallback places a callback from a call, a contact, or a ticket.
func storeCallback(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageTickets); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[CallbackForm]()
	if err != nil {
		return web.Fail(err)
	}
	s, err := CurrentCallSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := CallBack(r, form.Phone, form.ContactID, user); err != nil {
		return web.Back().WithError("phone", "The call wasn't placed: "+err.Error()+".")
	}

	inertia.Flash(r, "toast", "Ringing "+models.FormatPhone(s.ForwardTo)+". Answer it and the client is called from the support number.")

	return web.Back()
}

// CallSettingsForm is Settings > Integrations > Phone calls.
type CallSettingsForm struct {
	Enabled      bool          `json:"enabled"`
	Name         string        `json:"name"`
	Voice        string        `json:"voice"`
	Greeting     string        `json:"greeting"`
	Tone         string        `json:"tone"`
	Instructions string        `json:"instructions"`
	ForwardTo    string        `json:"forward_to"`
	Timezone     string        `json:"timezone"`
	Hours        [7]CallWindow `json:"hours"`
	Model        string        `json:"model"`
}

func (f *CallSettingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(40)),
		rule.Field(&f.Voice, rule.Required, rule.In(CallVoices...)),
		rule.Field(&f.Greeting, rule.Max(400)),
		rule.Field(&f.Tone, rule.Max(400)),
		rule.Field(&f.Instructions, rule.Max(4000)),
		rule.Field(&f.ForwardTo, rule.Max(40)),
		rule.Field(&f.Timezone, rule.Required, rule.Max(64)),
		rule.Field(&f.Model, rule.Required, rule.In(CallModels...)),
	)
}

var callTimezones = []string{"America/Detroit", "America/New_York", "America/Indiana/Indianapolis", "America/Chicago", "America/Denver", "America/Phoenix", "America/Los_Angeles", "America/Anchorage", "Pacific/Honolulu"}

func editCallSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTexting); err != nil {
		return web.Fail(err)
	}
	s, err := CurrentCallSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	twilio, err := CurrentTextSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	s.ForwardTo = models.FormatPhone(s.ForwardTo)
	timezones := callTimezones
	if !slices.Contains(timezones, s.Timezone) {
		timezones = append([]string{s.Timezone}, timezones...)
	}

	return inertia.Render("Support/CallSettings", inertia.Props{
		"settings":   s,
		"twilio":     twilio.Ready() && twilio.From != "",
		"number":     models.FormatPhone(twilio.From),
		"webhook":    callWebhookURL(r),
		"voices":     CallVoices,
		"models":     CallModels,
		"timezones":  timezones,
		"claude":     claudeReady(r),
		"forwarding": s.forwardingHours(),
	})
}

func claudeReady(ctx context.Context) bool {
	assistant := core.RegistryFrom(ctx).Assistant()
	return assistant != nil && assistant.CanAsk(ctx)
}

func updateCallSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTexting); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[CallSettingsForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := time.LoadLocation(form.Timezone); err != nil {
		return web.Back().WithError("timezone", "Choose a time zone from the list.")
	}
	for _, w := range form.Hours {
		if !validCallWindow(w) {
			return web.Back().WithError("hours", "Each day needs a start before its end, or neither.")
		}
	}
	forward := ""
	if raw := strings.TrimSpace(form.ForwardTo); raw != "" {
		number, ok := models.PhoneNumber(raw)
		if !ok {
			return web.Back().WithError("forward_to", "Enter a phone number with its area code.")
		}
		forward = number
	}

	before, err := CurrentCallSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	twilio, err := CurrentTextSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	if form.Enabled && (!twilio.Ready() || twilio.From == "") {
		return web.Back().WithError("enabled", "Connect Twilio with a phone number under Settings > Integrations first.")
	}
	if forward != "" && forward == twilio.From {
		return web.Back().WithError("forward_to", "That's the support number itself. Enter the phone you answer.")
	}
	after := before
	after.Enabled, after.Name, after.Voice = form.Enabled, strings.TrimSpace(form.Name), form.Voice
	after.Greeting, after.Tone, after.Instructions = strings.TrimSpace(form.Greeting), strings.TrimSpace(form.Tone), strings.TrimSpace(form.Instructions)
	after.ForwardTo, after.Timezone, after.Hours, after.Model = forward, form.Timezone, form.Hours, form.Model

	if err := applyCallSettings(r, &before, &after); err != nil {
		return web.Back().WithError("enabled", "Twilio didn't take the change, so nothing was saved: "+err.Error())
	}
	if err := SaveCallSettings(r, after); err != nil {
		return web.Fail(err)
	}

	message := "Phone call settings saved."
	switch {
	case after.Enabled && !before.Enabled:
		message = "The attendant now answers calls to " + models.FormatPhone(twilio.From) + "."
	case !after.Enabled && before.Enabled:
		message = "The attendant no longer answers calls."
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect("/settings/calls")
}

func validCallWindow(w CallWindow) bool {
	if w.Start == "" && w.End == "" {
		return true
	}
	start, err := time.Parse("15:04", w.Start)
	if err != nil {
		return false
	}
	end, err := time.Parse("15:04", w.End)

	return err == nil && start.Before(end)
}

// CallBackTarget is who a ticket's Call back button rings.
type CallBackTarget struct {
	Phone     string `json:"phone"`
	Formatted string `json:"formatted"`
	Name      string `json:"name"`
	ContactID *int64 `json:"contact_id"`
}

// callBackTarget is the first of the ticket's people with a phone, when callbacks are set up.
func callBackTarget(ctx context.Context, ticket Ticket, canManage bool) (*CallBackTarget, error) {
	if !canManage {
		return nil, nil
	}
	s, err := CurrentCallSettings(ctx)
	if err != nil || s.ForwardTo == "" {
		return nil, err
	}
	people, err := ticketPeople(ctx, ticket)
	if err != nil {
		return nil, err
	}
	for _, person := range people {
		if phone, ok := person.Mobile(); ok {
			target := &CallBackTarget{Phone: phone, Formatted: models.FormatPhone(phone), Name: person.Name}
			if person.ID != 0 {
				target.ContactID = &person.ID
			}
			return target, nil
		}
	}

	return nil, nil
}

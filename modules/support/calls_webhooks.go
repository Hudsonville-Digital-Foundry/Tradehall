package support

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/branding"
	"tradehall/core/models"
)

const (
	callTurnPath    = "/support/twilio/voice/turn"
	callWhisperPath = "/support/twilio/voice/whisper"
	callAcceptPath  = "/support/twilio/voice/accept"
	callDialedPath  = "/support/twilio/voice/dialed"
	callBridgePath  = "/support/twilio/voice/bridge"
)

func callURL(ctx context.Context, path string, call PhoneCall) string {
	return publicURL(ctx, path+"?call="+strconv.FormatInt(call.ID, 10))
}

func respondTwiML(t *twiml) *web.Response {
	return web.Text(t.String()).WithHeader("Content-Type", "text/xml")
}

// storeCall answers a call to the Twilio number: it refuses blocked numbers and autodialers,
// then the attendant greets the caller.
func storeCall(r *web.Request) *web.Response {
	form, res := twilioForm(r)
	if res != nil {
		return res
	}
	t, err := receiveCall(r, form)
	if err != nil {
		return web.Fail(err)
	}

	return respondTwiML(t)
}

func receiveCall(ctx context.Context, form url.Values) (*twiml, error) {
	s, on, err := callsOn(ctx)
	if err != nil {
		return nil, err
	}
	sid := form.Get("CallSid")
	phone, ok := models.PhoneNumber(form.Get("From"))
	if !ok {
		phone = form.Get("From")
	}

	call, err := model.Query[PhoneCall]().WhereEq("call_sid", sid).First(ctx)
	if db.IsNotFound(err) {
		call = PhoneCall{Direction: Incoming, CallSID: &sid, Phone: phone, Verified: form.Get("StirVerstat"), Status: form.Get("CallStatus")}
		err = model.Create(ctx, &call)
	}
	if err != nil {
		return nil, err
	}

	t := &twiml{}
	if blocked, err := IsBlocked(ctx, phone); err != nil {
		return nil, err
	} else if blocked {
		return t.reject(), settleCall(ctx, &call, CallBlocked, "The number is blocked.")
	}
	if flood, err := calledTooOften(ctx, phone); err != nil {
		return nil, err
	} else if flood {
		return t.reject(), settleCall(ctx, &call, CallSpam, fmt.Sprintf("Called %d times in %d minutes, so it wasn't answered.", floodLimit, int(floodWindow.Minutes())))
	}

	if !on {
		// The number still points here after the attendant was turned off some other way.
		if s.ForwardTo != "" {
			twilio, err := CurrentTextSettings(ctx)
			if err != nil {
				return nil, err
			}
			t.b.WriteString("<Dial" + attrs("callerId", twilio.From, "timeout", "25") + ">" + escapeXML(s.ForwardTo) + "</Dial>")
			return t, settleCall(ctx, &call, CallEnded, "The attendant is off, so the call was forwarded.")
		}
		t.say(s.Voice, "Sorry, nobody can take your call right now. Please text this number and we'll get back to you.").hangup()
		return t, settleCall(ctx, &call, CallEnded, "The attendant is off, and nobody takes calls.")
	}

	greeting, err := greetingFor(ctx, &call, s)
	if err != nil {
		return nil, err
	}
	call.say(saidByAttendant, greeting)
	if err := call.save(ctx); err != nil {
		return nil, err
	}

	return t.listen(s.Voice, greeting, callURL(ctx, callTurnPath, call)), nil
}

func greetingFor(ctx context.Context, call *PhoneCall, s CallSettings) (string, error) {
	if greeting := strings.TrimSpace(s.Greeting); greeting != "" {
		return greeting, nil
	}
	brand, err := branding.Current(ctx)
	if err != nil {
		return "", err
	}
	contact, err := callerOf(ctx, call)
	if err != nil {
		return "", err
	}
	if contact != nil {
		first, _, _ := strings.Cut(contact.Name, " ")
		return fmt.Sprintf("Hi %s, thanks for calling %s. This is %s, the virtual assistant. How can I help?", first, brand.Name, s.Name), nil
	}

	return fmt.Sprintf("Thanks for calling %s. This is %s, the virtual assistant. Who am I speaking with, and how can I help?", brand.Name, s.Name), nil
}

// callFor finds the call a voice webhook is about, from its ?call= and Twilio's CallSid.
func callFor(r *web.Request, form url.Values) (PhoneCall, *web.Response) {
	id, _ := strconv.ParseInt(r.URL.Query().Get("call"), 10, 64)
	call, err := model.Find[PhoneCall](r, id)
	if db.IsNotFound(err) {
		return call, web.Abort(http.StatusNotFound)
	} else if err != nil {
		return call, web.Fail(err)
	}
	sid := form.Get("CallSid")
	if parent := form.Get("ParentCallSid"); parent != "" {
		sid = parent
	}
	if call.CallSID == nil || (*call.CallSID != sid && *call.CallSID != form.Get("CallSid")) {
		return call, web.Abort(http.StatusNotFound)
	}

	return call, nil
}

// storeCallTurn hears what the caller said and does what the attendant decides.
func storeCallTurn(r *web.Request) *web.Response {
	form, res := twilioForm(r)
	if res != nil {
		return res
	}
	call, res := callFor(r, form)
	if res != nil {
		return res
	}
	t, err := callTurn(r, &call, strings.TrimSpace(form.Get("SpeechResult")))
	if err != nil {
		return web.Fail(err)
	}

	return respondTwiML(t)
}

func callTurn(ctx context.Context, call *PhoneCall, said string) (*twiml, error) {
	s, err := CurrentCallSettings(ctx)
	if err != nil {
		return nil, err
	}
	t := &twiml{}
	if call.ResolvedAt != nil && call.Outcome != CallTriage {
		return t.hangup(), nil
	}

	if said == "" {
		call.Silences++
		if call.Silences >= 2 {
			if call.callerSpoke() {
				return wrapUp(ctx, call, s, t, "")
			}
			t.say(s.Voice, "I can't hear anything, so I'll let you go. Please call back or text this number. Goodbye.").hangup()
			return t, settleCall(ctx, call, CallEnded, "The caller said nothing.")
		}
		if err := call.save(ctx); err != nil {
			return nil, err
		}
		return t.listen(s.Voice, "Sorry, I didn't catch that. How can I help?", callURL(ctx, callTurnPath, *call)), nil
	}
	call.Silences = 0
	call.say(saidByCaller, said)

	c, err := loadCallContext(ctx, call, s)
	if err != nil {
		return nil, err
	}
	d, err := decide(ctx, call, c)
	if errors.Is(err, errNoAnswer) {
		// Without the attendant, ring a person when one can be rung, else take what was said.
		d = decision{Action: actTicket, Say: "Sorry, I'm having trouble on my end. I've passed along what you told me, and someone will get back to you.", Reason: "The attendant couldn't answer: " + err.Error()}
		if c.forward {
			d = decision{Action: actForward, Say: "One moment while I connect you.", Reason: d.Reason}
		}
	} else if err != nil {
		return nil, err
	}
	call.note(d)
	call.say(saidByAttendant, d.Say)

	switch d.Action {
	case actAsk:
		if err := call.save(ctx); err != nil {
			return nil, err
		}
		return t.listen(s.Voice, d.Say, callURL(ctx, callTurnPath, *call)), nil
	case actForward:
		twilio, err := CurrentTextSettings(ctx)
		if err != nil {
			return nil, err
		}
		call.Detail = d.Reason
		if err := call.save(ctx); err != nil {
			return nil, err
		}
		return t.say(s.Voice, d.Say).dial(s.ForwardTo, twilio.From, callURL(ctx, callDialedPath, *call), callURL(ctx, callWhisperPath, *call)), nil
	case actSpam:
		t.say(s.Voice, d.Say).hangup()
		return t, settleCall(ctx, call, CallSpam, d.Reason)
	case actEnd:
		t.say(s.Voice, d.Say).hangup()
		return t, settleCall(ctx, call, CallEnded, d.Reason)
	}

	return wrapUp(ctx, call, s, t, d.Say)
}

// wrapUp passes the caller's request to staff, says goodbye, and hangs up.
func wrapUp(ctx context.Context, call *PhoneCall, s CallSettings, t *twiml, said string) (*twiml, error) {
	ticket, err := fileCall(ctx, call, "")
	if err != nil {
		return nil, err
	}
	if said == "" {
		said = "I've passed along what you told me, and someone will get back to you."
	}
	if ticket != nil {
		said += fmt.Sprintf(" Your ticket number is %d.", ticket.ID)
	}

	return t.say(s.Voice, said+" Goodbye.").hangup(), nil
}

// fileCall puts the caller's request where staff see it: a ticket for a contact, else the Calls
// page. It returns the ticket, if one was opened or added to.
func fileCall(ctx context.Context, call *PhoneCall, note string) (*Ticket, error) {
	contact, err := callerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	if contact == nil {
		detail := "No contact has this number. Say who called, or dismiss it."
		if verificationFailed(call.Verified) {
			detail = "The carrier couldn't verify the caller ID, so it wasn't matched to a contact. Say who called, or dismiss it."
		}
		if note != "" {
			call.Summary = strings.TrimSpace(note + "\n\n" + call.Summary)
		}
		return nil, settleCall(ctx, call, CallTriage, detail)
	}

	var ticket Ticket
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if ticket, err = callTicket(ctx, call, contact, note); err != nil {
			return err
		}
		return settleCall(ctx, call, CallTicket, "")
	})

	return &ticket, err
}

// storeCallWhisper is what staff hear when they pick up a forwarded call, before the caller is
// put through.
func storeCallWhisper(r *web.Request) *web.Response {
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

	who := call.CallerName
	if who == "" {
		who = "an unknown caller"
	}
	if call.Business != "" {
		who += " at " + call.Business
	}
	about := call.Subject
	if about == "" {
		about = "no subject given"
	}
	prompt := fmt.Sprintf("Support call from %s, about %s.", who, about)
	locked, err := models.CallPasscodesInUse(r)
	if err != nil {
		return web.Fail(err)
	}
	t := &twiml{}
	if locked {
		t.passcode(s.Voice, prompt+" Enter your passcode, then pound, to take it.", callURL(r, callAcceptPath, call))
	} else {
		t.keypress(s.Voice, prompt+" Press 1 to take it.", callURL(r, callAcceptPath, call))
	}

	return respondTwiML(t.say(s.Voice, "Sending it to a ticket.").hangup())
}

// storeCallAccept puts the caller through once staff enter their passcode, or press 1 while
// nobody has set one. A wrong passcode gets one more try. Hanging up the staff leg leaves the
// caller to the attendant, which files the call.
func storeCallAccept(r *web.Request) *web.Response {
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
	locked, err := models.CallPasscodesInUse(r)
	if err != nil {
		return web.Fail(err)
	}

	if !locked {
		if form.Get("Digits") != "1" {
			return respondTwiML((&twiml{}).hangup())
		}
	} else {
		taker, err := models.StaffForCallPasscode(r, form.Get("Digits"))
		if err != nil {
			return web.Fail(err)
		}
		if taker == nil {
			if r.URL.Query().Get("retry") != "" {
				return respondTwiML((&twiml{}).say(s.Voice, "That passcode didn't work. Sending it to a ticket.").hangup())
			}
			retry := callURL(r, callAcceptPath, call) + "&retry=1"
			t := (&twiml{}).passcode(s.Voice, "That passcode didn't work. Try again, then pound.", retry)
			return respondTwiML(t.say(s.Voice, "Sending it to a ticket.").hangup())
		}
		call.UserID = &taker.ID
	}
	call.Status = "accepted"
	if err := call.save(r); err != nil {
		return web.Fail(err)
	}

	return respondTwiML(&twiml{})
}

// storeCallDialed hears how forwarding went. If nobody took the call, the request goes to staff.
func storeCallDialed(r *web.Request) *web.Response {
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

	t := &twiml{}
	if call.Status == "accepted" && form.Get("DialCallStatus") == "completed" {
		seconds, _ := strconv.Atoi(form.Get("DialCallDuration"))
		if err := settleCall(r, &call, CallForwarded, takenBy(r, call)+fmt.Sprintf("Talked for %d minutes.", (seconds+59)/60)); err != nil {
			return web.Fail(err)
		}
		return respondTwiML(t.hangup())
	}

	t, err = wrapUp(r, &call, s, t, "Sorry, nobody could pick up just now. I've passed along what you told me, and someone will get back to you.")
	if err != nil {
		return web.Fail(err)
	}

	return respondTwiML(t)
}

// storeCallStatus hears that a call ended. A caller who hung up mid-call still gets their request
// to staff, if they said anything.
func storeCallStatus(r *web.Request) *web.Response {
	form, res := twilioForm(r)
	if res != nil {
		return res
	}
	sid := form.Get("CallSid")
	call, err := model.Query[PhoneCall]().WhereEq("call_sid", sid).First(r)
	if db.IsNotFound(err) {
		return web.NoContent()
	} else if err != nil {
		return web.Fail(err)
	}

	if seconds, err := strconv.Atoi(form.Get("CallDuration")); err == nil {
		call.Seconds = seconds
	}
	if status := form.Get("CallStatus"); status != "" && call.Status != "accepted" {
		call.Status = status
	}
	if !callOver(form.Get("CallStatus")) || call.Outcome != CallInProgress {
		return saved(r, &call)
	}
	if call.Direction == Outgoing {
		return saved(r, &call)
	}
	if call.Status == "accepted" {
		if err := settleCall(r, &call, CallForwarded, takenBy(r, call)+fmt.Sprintf("Talked for about %d minutes.", (call.Seconds+59)/60)); err != nil {
			return web.Fail(err)
		}
		return web.NoContent()
	}
	if !call.callerSpoke() {
		if err := settleCall(r, &call, CallEnded, "Hung up before saying anything."); err != nil {
			return web.Fail(err)
		}
		return web.NoContent()
	}
	if _, err := fileCall(r, &call, "The caller hung up before the end of the call."); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func callOver(status string) bool {
	switch status {
	case "completed", "busy", "failed", "no-answer", "canceled":
		return true
	}
	return false
}

func saved(r *web.Request, call *PhoneCall) *web.Response {
	if err := call.save(r); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// takenBy names who entered their passcode to take a forwarded call, for its detail.
func takenBy(ctx context.Context, call PhoneCall) string {
	if call.UserID == nil {
		return ""
	}
	user, err := model.Find[models.User](ctx, *call.UserID)
	if err != nil {
		return ""
	}
	return "Taken by " + user.Name + ". "
}

package support

import (
	"context"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/live"
	"tradehall/core/models"
)

// Twilio reads the webhook's answer as TwiML. An empty response sends nothing back; Tradehall
// answers from the ticket instead.
const emptyTwiML = `<?xml version="1.0" encoding="UTF-8"?><Response></Response>`

// storeText receives a text from Twilio's incoming message webhook.
func storeText(r *web.Request) *web.Response {
	form, res := twilioForm(r)
	if res != nil {
		return res
	}

	in := IncomingText{SID: form.Get("MessageSid"), From: form.Get("From"), Body: form.Get("Body"), OptOutType: form.Get("OptOutType")}
	count, _ := strconv.Atoi(form.Get("NumMedia"))
	for i := range min(count, 10) {
		if link := form.Get(fmt.Sprintf("MediaUrl%d", i)); link != "" {
			in.Media = append(in.Media, link)
		}
	}
	if _, err := ReceiveText(r, in); err != nil {
		return web.Fail(err)
	}

	return web.Text(emptyTwiML).WithHeader("Content-Type", "text/xml")
}

// storeTextStatus receives Twilio's delivery updates for texts Tradehall sent.
func storeTextStatus(r *web.Request) *web.Response {
	form, res := twilioForm(r)
	if res != nil {
		return res
	}
	if err := recordTextStatus(r, form.Get("MessageSid"), form.Get("To"), form.Get("MessageStatus"), form.Get("ErrorCode")); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// twilioForm reads a webhook's form after checking Twilio signed it with the account's token.
func twilioForm(r *web.Request) (url.Values, *web.Response) {
	s, err := CurrentTextSettings(r)
	if err != nil {
		return nil, web.Fail(err)
	}
	if !s.Ready() {
		return nil, web.Abort(http.StatusNotFound)
	}
	r.Body = http.MaxBytesReader(nil, r.Body, 64*1024)
	if err := r.ParseForm(); err != nil {
		return nil, web.Abort(http.StatusBadRequest)
	}

	// Twilio signs the URL it was given: normally the one Settings > Text messages shows, built
	// from APP_URL, but a proxy in front may make the address the request arrived at the match.
	scheme := "https"
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = proto
	} else if r.TLS == nil {
		scheme = "http"
	}
	candidates := []string{
		strings.TrimSuffix(config.From(r).App.URL, "/") + r.URL.RequestURI(),
		urls.To(r, r.URL.RequestURI()),
		scheme + "://" + r.Host + r.URL.RequestURI(),
	}
	if !validTwilioSignature(s.AuthToken, r.Header.Get("X-Twilio-Signature"), candidates, r.PostForm) {
		return nil, web.Abort(http.StatusForbidden)
	}

	return r.PostForm, nil
}

// textsBadge counts texts waiting in triage, and hides the page until Twilio is set up.
func textsBadge(ctx context.Context, _ *models.User) (bool, int, error) {
	waiting, err := model.Query[TextMessage]().WhereIn("outcome", []Outcome{Triage, Conversed}).WhereNull("resolved_at").Count(ctx)
	if err != nil || waiting > 0 {
		return true, int(waiting), err
	}
	s, err := CurrentTextSettings(ctx)

	return s.Ready(), 0, err
}

type textClient struct {
	ID       int64                  `json:"id"`
	Name     string                 `json:"name"`
	Contacts []models.ClientContact `json:"contacts"`
}

// textThread is one number's texts in the inbox list.
type textThread struct {
	Phone     string                `json:"phone"`
	Formatted string                `json:"formatted_phone"`
	Contact   *models.ClientContact `json:"contact"`
	Last      listedText            `json:"last"`
	Unread    bool                  `json:"unread"`
	Waiting   bool                  `json:"waiting"`
}

// openThread is the conversation with the number picked in the inbox.
type openThread struct {
	textThread
	Client    *models.Client `json:"client"`
	Texts     []listedText   `json:"texts"`
	WaitingID *int64         `json:"waiting_id"`
	OptedOut  bool           `json:"opted_out"`
	Textable  bool           `json:"textable"`
}

// textsIndex is the inbox: one thread per number, newest first, with the picked one open to read
// and reply to.
func textsIndex(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTickets); err != nil {
		return web.Fail(err)
	}

	recent, err := model.Query[TextMessage]().With("contact", "user").OrderByDesc("id").Limit(1000).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	threads := []textThread{}
	at := map[string]int{}
	for _, text := range recent {
		i, seen := at[text.Phone]
		if !seen {
			i = len(threads)
			at[text.Phone] = i
			threads = append(threads, textThread{Phone: text.Phone, Formatted: models.FormatPhone(text.Phone), Last: withFormattedPhones([]TextMessage{text})[0]})
		}
		thread := &threads[i]
		if thread.Contact == nil && text.Contact != nil && text.Contact.ID != 0 {
			thread.Contact = text.Contact
		}
		if text.ResolvedAt == nil && text.Outcome == Conversed {
			thread.Unread = true
		}
		if text.ResolvedAt == nil && text.Outcome == Triage {
			thread.Waiting = true
		}
	}

	picked := r.URL.Query().Get("number")
	if picked == "" && len(threads) > 0 {
		picked = threads[0].Phone
	}
	var open *openThread
	if i, ok := at[picked]; ok {
		if open, err = loadThread(r, threads[i]); err != nil {
			return web.Fail(err)
		}
		if open.Contact != nil {
			if err := markConversationRead(r, []int64{open.Contact.ID}); err != nil {
				return web.Fail(err)
			}
			threads[i].Unread = false
		}
	}

	clients := []textClient{}
	if open != nil && open.WaitingID != nil {
		if clients, err = clientsWithContacts(r); err != nil {
			return web.Fail(err)
		}
	}
	s, err := CurrentTextSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	calls, err := CurrentCallSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	canSetUp, err := models.CurrentUser(r).Can(r, manageTexting)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Support/Texts", inertia.Props{
		"threads":    live.Prop(threads, textsChannel, TextsChanged{}),
		"thread":     live.Prop(open, textsChannel, TextsChanged{}),
		"clients":    live.Prop(clients, textsChannel, TextsChanged{}),
		"ready":      s.Ready(),
		"number":     models.FormatPhone(s.From),
		"can_set_up": canSetUp,
		"can_call":   calls.ForwardTo != "",
	})
}

func loadThread(ctx context.Context, thread textThread) (*openThread, error) {
	texts, err := model.Query[TextMessage]().With("contact", "user").WhereEq("phone", thread.Phone).OrderByDesc("id").Limit(200).Get(ctx)
	if err != nil {
		return nil, err
	}
	slices.Reverse(texts)
	open := &openThread{textThread: thread, Texts: withFormattedPhones(texts)}
	for _, text := range texts {
		if text.Outcome == Triage && text.ResolvedAt == nil {
			open.WaitingID = &text.ID
		}
	}
	if thread.Contact != nil {
		client, err := model.Find[models.Client](ctx, thread.Contact.ClientID)
		if err != nil && !db.IsNotFound(err) {
			return nil, err
		}
		if err == nil {
			open.Client = &client
		}
		_, open.Textable = thread.Contact.Mobile()
	}
	if open.OptedOut, err = optedOut(ctx, thread.Phone); err != nil {
		return nil, err
	}

	return open, nil
}

// InboxTextForm is a text sent from the inbox to the contact a thread belongs to.
type InboxTextForm struct {
	ContactID int64  `json:"contact_id"`
	Body      string `json:"body"`
}

func (f *InboxTextForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ContactID, rule.Required, model.Exists[models.ClientContact]()),
		rule.Field(&f.Body, rule.Required, rule.Max(textLimit)),
	)
}

func storeInboxText(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageTickets); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[InboxTextForm]()
	if err != nil {
		return web.Fail(err)
	}
	contact, err := model.Find[models.ClientContact](r, form.ContactID)
	if err != nil {
		return web.Fail(err)
	}
	text, err := SendClientText(r, contact, form.Body, user)
	if err != nil {
		var cant *ErrCantTextContact
		if errors.As(err, &cant) {
			return web.Back().WithError("body", cant.Reason)
		}
		return web.Fail(err)
	}

	return web.Redirect("/support/texts?number=" + url.QueryEscape(text.Phone))
}

type listedText struct {
	TextMessage
	Formatted string `json:"formatted_phone"`
}

func withFormattedPhones(texts []TextMessage) []listedText {
	listed := make([]listedText, 0, len(texts))
	for _, t := range texts {
		listed = append(listed, listedText{TextMessage: t, Formatted: models.FormatPhone(t.Phone)})
	}

	return listed
}

func clientsWithContacts(ctx context.Context) ([]textClient, error) {
	all, err := model.Query[models.Client]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	contacts, err := model.Query[models.ClientContact]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	clients := make([]textClient, 0, len(all))
	for _, client := range all {
		entry := textClient{ID: client.ID, Name: client.Name, Contacts: []models.ClientContact{}}
		for _, contact := range contacts {
			if contact.ClientID == client.ID {
				entry.Contacts = append(entry.Contacts, contact)
			}
		}
		clients = append(clients, entry)
	}

	return clients, nil
}

// TextAssignment says who sent a text from an unknown number: an existing contact, or a new
// contact at a client.
type TextAssignment struct {
	ContactID *int64 `json:"contact_id"`
	ClientID  *int64 `json:"client_id"`
	Name      string `json:"name"`
}

func (f *TextAssignment) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ContactID, model.Exists[models.ClientContact]()),
		rule.Field(&f.ClientID, rule.When(f.ContactID == nil, rule.Required), model.Exists[models.Client]()),
		rule.Field(&f.Name, rule.When(f.ContactID == nil, rule.Required), rule.Max(255)),
	)
}

func triageText(r *web.Request) (TextMessage, *web.Response) {
	text, err := model.FromRoute[TextMessage](r, "text")
	if err != nil {
		return text, web.Fail(err)
	}
	if text.Outcome != Triage || text.ResolvedAt != nil {
		return text, web.Abort(http.StatusConflict)
	}

	return text, nil
}

// assignText saves the number on the contact who sent it, so their next text finds them, and
// puts the text on a ticket.
func assignText(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageTickets); err != nil {
		return web.Fail(err)
	}
	text, res := triageText(r)
	if res != nil {
		return res
	}
	input, err := r.Validate[TextAssignment]()
	if err != nil {
		return web.Fail(err)
	}

	contact, err := AssignText(r, text, input, user)
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", fmt.Sprintf("Texts from %s now go to %s.", models.FormatPhone(text.Phone), contact.Name))

	return web.Redirect("/support/texts")
}

func dismissText(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageTickets); err != nil {
		return web.Fail(err)
	}
	text, res := triageText(r)
	if res != nil {
		return res
	}

	if err := DismissText(r, text, user); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/support/texts")
}

// editTextSettings sends the old Settings > Text messages page to the Twilio card.
func editTextSettings(r *web.Request) *web.Response {
	return web.Redirect("/settings/integrations#twilio").WithStatus(http.StatusMovedPermanently)
}

func invalidField(field, message string) *web.Response {
	var errs validation.Errors
	errs.Add(field, message)

	return web.Fail(&web.InputError{Fields: errs})
}

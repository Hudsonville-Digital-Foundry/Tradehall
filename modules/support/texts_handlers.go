package support

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/actions"
	"tradehall/core/access"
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
	waiting, err := model.Query[TextMessage]().WhereEq("outcome", Triage).WhereNull("resolved_at").Count(ctx)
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

func textsIndex(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTickets); err != nil {
		return web.Fail(err)
	}

	waiting, err := model.Query[TextMessage]().WhereEq("outcome", Triage).WhereNull("resolved_at").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	texts, err := model.Query[TextMessage]().With("contact", "user").
		WhereRaw("(outcome <> ? or resolved_at is not null)", Triage).
		OrderByDesc("id").Limit(100).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	s, err := CurrentTextSettings(r)
	if err != nil {
		return web.Fail(err)
	}

	clients := []textClient{}
	if len(waiting) > 0 {
		if clients, err = clientsWithContacts(r); err != nil {
			return web.Fail(err)
		}
	}
	canSetUp, err := models.CurrentUser(r).Can(r, manageTexting)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Support/Texts", inertia.Props{
		"waiting":    withFormattedPhones(waiting),
		"texts":      withFormattedPhones(texts),
		"clients":    clients,
		"ready":      s.Ready(),
		"number":     models.FormatPhone(s.From),
		"can_set_up": canSetUp,
	})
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

	var contact models.ClientContact
	if input.ContactID != nil {
		if contact, err = model.Find[models.ClientContact](r, *input.ContactID); err != nil {
			return web.Fail(err)
		}
		if contact.Phone == nil || strings.TrimSpace(*contact.Phone) == "" {
			phone := models.FormatPhone(text.Phone)
			if _, err := db.Table("client_contacts").WhereEq("id", contact.ID).Update(r, db.Values{"phone": phone, "updated_at": date.Now(r)}); err != nil {
				return web.Fail(err)
			}
			contact.Phone = &phone
		}
	} else {
		phone := models.FormatPhone(text.Phone)
		contact = models.ClientContact{ClientID: *input.ClientID, Name: input.Name, Phone: &phone}
		if err := actions.SaveContact(r, &contact, false, user); err != nil {
			return web.Fail(err)
		}
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		// Earlier texts from the number that are still waiting go on the ticket too, in order.
		pending, err := model.Query[TextMessage]().WhereEq("phone", text.Phone).WhereEq("outcome", Triage).WhereNull("resolved_at").OrderBy("id").Get(ctx)
		if err != nil {
			return err
		}
		for i := range pending {
			if err := routeText(ctx, &pending[i], &contact); err != nil {
				return err
			}
		}
		return nil
	})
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

	now := date.Now(r)
	_, err := db.Table("text_messages").WhereEq("id", text.ID).Update(r, db.Values{
		"outcome": Ignored, "detail": "Dismissed by " + user.Name + ".", "resolved_at": now, "media": "", "updated_at": now,
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/support/texts")
}

// TextSettingsForm is Settings > Text messages. An empty auth token keeps the saved one.
type TextSettingsForm struct {
	AccountSID          string `json:"account_sid"`
	AuthToken           string `json:"auth_token"`
	From                string `json:"from"`
	MessagingServiceSID string `json:"messaging_service_sid"`
}

func (f *TextSettingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.AccountSID, rule.Required, rule.StartsWith("AC"), rule.Size(34)),
		rule.Field(&f.AuthToken, rule.Max(100)),
		rule.Field(&f.From, rule.Max(30), rule.When(f.MessagingServiceSID == "", rule.Required)),
		rule.Field(&f.MessagingServiceSID, rule.When(f.MessagingServiceSID != "", rule.StartsWith("MG"), rule.Size(34))),
	)
}

func editTextSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTexting); err != nil {
		return web.Fail(err)
	}
	s, err := CurrentTextSettings(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Support/TextSettings", inertia.Props{
		"settings":    s,
		"ready":       s.Ready(),
		"webhook_url": textWebhookURL(r),
		"status_url":  textStatusURL(r),
	})
}

func updateTextSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTexting); err != nil {
		return web.Fail(err)
	}
	current, err := CurrentTextSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	if current.FromEnv {
		return invalidField("account_sid", "The environment sets TWILIO_ACCOUNT_SID, so text messaging can't be changed here.")
	}
	input, err := r.Validate[TextSettingsForm]()
	if err != nil {
		return web.Fail(err)
	}

	s := TextSettings{
		AccountSID:          strings.TrimSpace(input.AccountSID),
		AuthToken:           strings.TrimSpace(input.AuthToken),
		MessagingServiceSID: strings.TrimSpace(input.MessagingServiceSID),
	}
	if input.From != "" {
		number, ok := models.PhoneNumber(input.From)
		if !ok {
			return invalidField("from", "Enter the Twilio number with its area code, such as (616) 555-0100 or +16165550100.")
		}
		s.From = number
	}
	if s.AuthToken == "" && s.AccountSID == current.AccountSID {
		s.AuthToken = current.AuthToken
	}
	if s.AuthToken == "" {
		return invalidField("auth_token", "Enter the account's auth token.")
	}
	if s.AccountSID != current.AccountSID || s.AuthToken != current.AuthToken {
		if err := CheckTextSettings(r, s); err != nil {
			return invalidField("account_sid", "Twilio didn't accept these, so nothing was saved: "+err.Error())
		}
	}
	if err := SaveTextSettings(r, s); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Text message settings saved.")

	return web.Redirect("/settings/texts")
}

type TextTest struct {
	To string `json:"to"`
}

func (f *TextTest) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.To, rule.Required, rule.Max(30)))
}

// testTextSettings texts a phone now, without the queue, so the page can say what Twilio said.
func testTextSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTexting); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[TextTest]()
	if err != nil {
		return web.Fail(err)
	}
	to, ok := models.PhoneNumber(input.To)
	if !ok {
		return invalidField("to", "Enter a phone number with its area code.")
	}
	s, err := CurrentTextSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	if !s.Ready() {
		return invalidField("to", "Save the Twilio account and number first.")
	}
	if servicesOf(r).demo {
		return invalidField("to", "The demo doesn't send texts.")
	}

	if _, err := sendTwilio(r, s, to, "This is a test text from Tradehall. Clients can text this number to open a ticket."); err != nil {
		return invalidField("to", "The test text didn't send: "+err.Error())
	}
	inertia.Flash(r, "toast", "Twilio took the test text for "+models.FormatPhone(to)+". If it doesn't arrive, check the number's A2P 10DLC registration.")

	return web.Back()
}

func invalidField(field, message string) *web.Response {
	var errs validation.Errors
	errs.Add(field, message)

	return web.Fail(&web.InputError{Fields: errs})
}

package support

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"

	"tradehall/core"
	"tradehall/core/branding"
	"tradehall/core/deliveries"
	"tradehall/core/models"
	"tradehall/core/settings"
)

// Twilio's REST API. Tradehall talks to it directly, not through Laravel's sms package, which only
// sends through Telnyx and doesn't hand back the message ID that delivery updates refer to.
const twilioAPI = "https://api.twilio.com/2010-04-01"

const textSettingsKey = "support.texts"

// TextSettings is the Twilio account and number clients text. The environment's TWILIO_* values,
// when set, win over what the Twilio card on Settings > Integrations saved.
type TextSettings struct {
	AccountSID          string `json:"account_sid"`
	AuthToken           string `json:"-"`
	From                string `json:"from"`
	MessagingServiceSID string `json:"messaging_service_sid"`

	HasAuthToken bool `json:"has_auth_token"`
	FromEnv      bool `json:"from_env"`
}

// Ready says whether Tradehall can receive and send texts.
func (s TextSettings) Ready() bool {
	return s.AccountSID != "" && s.AuthToken != "" && (s.From != "" || s.MessagingServiceSID != "")
}

type storedTextSettings struct {
	AccountSID          string `json:"account_sid"`
	AuthToken           string `json:"auth_token"`
	From                string `json:"from"`
	MessagingServiceSID string `json:"messaging_service_sid"`
}

// CurrentTextSettings reads the environment's Twilio account, else the saved one.
func CurrentTextSettings(ctx context.Context) (TextSettings, error) {
	if env := servicesOf(ctx).twilio; env.AccountSID != "" {
		env.FromEnv = true
		env.HasAuthToken = env.AuthToken != ""
		return env, nil
	}

	saved, _, err := settings.Get[storedTextSettings](ctx, textSettingsKey)
	if err != nil {
		return TextSettings{}, err
	}
	current := TextSettings{AccountSID: saved.AccountSID, From: saved.From, MessagingServiceSID: saved.MessagingServiceSID}
	if saved.AuthToken != "" {
		if current.AuthToken, err = crypt.DecryptString(ctx, saved.AuthToken); err != nil {
			return TextSettings{}, fmt.Errorf("support: the saved Twilio auth token no longer decrypts (was APP_KEY changed?): %w", err)
		}
	}
	current.HasAuthToken = current.AuthToken != ""

	return current, nil
}

// SaveTextSettings stores the Twilio card on Settings > Integrations, encrypting the auth token.
func SaveTextSettings(ctx context.Context, s TextSettings) error {
	token := ""
	if s.AuthToken != "" {
		sealed, err := crypt.EncryptString(ctx, s.AuthToken)
		if err != nil {
			return err
		}
		token = sealed
	}

	return settings.Put(ctx, textSettingsKey, storedTextSettings{
		AccountSID: s.AccountSID, AuthToken: token, From: s.From, MessagingServiceSID: s.MessagingServiceSID,
	})
}

func forgetTextSettings(ctx context.Context) error {
	return settings.Forget(ctx, textSettingsKey)
}

// TwilioRefused is an error Twilio answered with.
type TwilioRefused struct {
	Status  int
	Code    int
	Message string
}

func (e *TwilioRefused) Error() string {
	if e.Code != 0 {
		return fmt.Sprintf("%s (Twilio error %d)", e.Message, e.Code)
	}
	return e.Message
}

// lasting says whether sending again can't help, so the job stops retrying.
func (e *TwilioRefused) lasting() bool {
	return e.Status < 500 && e.Status != http.StatusTooManyRequests
}

// Twilio's error for a number that replied STOP.
const twilioUnsubscribed = 21610

type twilioMessage struct {
	SID          string `json:"sid"`
	Status       string `json:"status"`
	ErrorCode    *int   `json:"error_code"`
	ErrorMessage string `json:"error_message"`
}

type twilioError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func twilioCall[T any](ctx context.Context, s TextSettings, method, path string, form url.Values) (T, error) {
	return twilioRequest[T](ctx, s, method, twilioAPI+path, form)
}

// twilioRequest calls any of Twilio's APIs, such as Messaging's, by full URL.
func twilioRequest[T any](ctx context.Context, s TextSettings, method, target string, form url.Values) (T, error) {
	var out T
	client := httpclient.BasicAuth(s.AccountSID, s.AuthToken).Timeout(20 * time.Second)
	switch {
	case form != nil && method == http.MethodGet:
		client = client.Query(form)
	case form != nil:
		client = client.Form(form)
	}
	response, err := client.Send(ctx, method, target)
	if err != nil {
		return out, fmt.Errorf("couldn't reach Twilio: %w", err)
	}
	if !response.Successful() {
		refused := &TwilioRefused{Status: response.Status, Message: fmt.Sprintf("Twilio answered %d.", response.Status)}
		if detail, err := response.JSON[twilioError](); err == nil && detail.Message != "" {
			refused.Code, refused.Message = detail.Code, detail.Message
		}
		return out, refused
	}

	return response.JSON[T]()
}

// CheckTextSettings signs in to the account, so a typo is caught before it's saved.
func CheckTextSettings(ctx context.Context, s TextSettings) error {
	_, err := twilioCall[map[string]any](ctx, s, http.MethodGet, "/Accounts/"+url.PathEscape(s.AccountSID)+".json", nil)

	return err
}

func sendTwilio(ctx context.Context, s TextSettings, to, body string) (twilioMessage, error) {
	form := url.Values{"To": {to}, "Body": {body}, "StatusCallback": {textStatusURL(ctx)}}
	if s.MessagingServiceSID != "" {
		form.Set("MessagingServiceSid", s.MessagingServiceSID)
	} else {
		form.Set("From", s.From)
	}

	return twilioCall[twilioMessage](ctx, s, http.MethodPost, "/Accounts/"+url.PathEscape(s.AccountSID)+"/Messages.json", form)
}

// TwilioSignature is the X-Twilio-Signature Twilio sends with a webhook to url with these form
// values: HMAC-SHA1 of the URL followed by each parameter's name and value, sorted by name.
func TwilioSignature(authToken, url string, form url.Values) string {
	keys := make([]string, 0, len(form))
	for key := range form {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	mac := hmac.New(sha1.New, []byte(authToken))
	mac.Write([]byte(url))
	for _, key := range keys {
		for _, value := range form[key] {
			mac.Write([]byte(key + value))
		}
	}

	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func validTwilioSignature(authToken, given string, urls []string, form url.Values) bool {
	if given == "" || authToken == "" {
		return false
	}
	for _, u := range urls {
		if subtle.ConstantTimeCompare([]byte(TwilioSignature(authToken, u, form)), []byte(given)) == 1 {
			return true
		}
	}

	return false
}

// textMedia downloads the photos and files of a text, which Twilio serves to the account only.
// It returns the files it got and the links it couldn't import.
func textMedia(ctx context.Context, links string) ([]NewAttachment, []string, error) {
	if links == "" {
		return nil, nil, nil
	}
	s, err := CurrentTextSettings(ctx)
	if err != nil {
		return nil, nil, err
	}

	var files []NewAttachment
	var skipped []string
	for i, link := range strings.Split(links, "\n") {
		if len(files) >= maxAttachments || !strings.HasPrefix(link, twilioAPI+"/") {
			skipped = append(skipped, link)
			continue
		}
		response, err := httpclient.BasicAuth(s.AccountSID, s.AuthToken).Timeout(30*time.Second).Get(ctx, link)
		if err != nil || !response.Successful() {
			skipped = append(skipped, link)
			continue
		}
		data := response.Body
		if len(data) == 0 || len(data) > maxAttachmentKB*1024 {
			skipped = append(skipped, link)
			continue
		}
		files = append(files, NewAttachment{Name: mediaName(i, response.Header.Get("Content-Type")), Data: data})
	}

	return files, skipped, nil
}

func mediaName(i int, contentType string) string {
	extension := ".bin"
	media, _, _ := mime.ParseMediaType(contentType)
	switch media {
	case "image/jpeg":
		extension = ".jpg"
	default:
		if found, _ := mime.ExtensionsByType(media); len(found) > 0 {
			extension = found[0]
		}
	}

	return fmt.Sprintf("text-%d%s", i+1, extension)
}

// queueText records a text to send and hands it to the queue.
func queueText(ctx context.Context, phone string, ticketID, userID *int64, body string) error {
	message := TextMessage{Direction: Outgoing, Phone: phone, Body: body, Status: TextQueued, TicketID: ticketID, UserID: userID}
	if err := model.Create(ctx, &message); err != nil {
		return err
	}
	_, err := queue.Dispatch(ctx, SendText{MessageID: message.ID})

	return err
}

// SendText sends a recorded text through Twilio. It sends only a text still queued, so a retry
// after Twilio took it doesn't text twice.
type SendText struct {
	MessageID int64
}

func (SendText) JobName() string { return "support.send-text" }

func (SendText) JobOptions() queue.Options {
	return queue.Options{Tries: 5, Backoff: []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute}}
}

func (j SendText) Handle(ctx context.Context) error {
	message, err := model.Find[TextMessage](ctx, j.MessageID)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	if message.Status != TextQueued || message.TwilioSID != nil {
		return nil
	}

	fail := func(detail string) error {
		_, err := db.Table("text_messages").WhereEq("id", message.ID).Update(ctx, db.Values{"status": TextFailed, "detail": detail, "updated_at": date.Now(ctx)})
		return err
	}
	if out, err := optedOut(ctx, message.Phone); err != nil {
		return err
	} else if out {
		return fail("They replied STOP, so it wasn't texted.")
	}
	s, err := CurrentTextSettings(ctx)
	if err != nil {
		return err
	}
	if !s.Ready() {
		return fail("Twilio isn't connected under Settings > Integrations.")
	}
	if servicesOf(ctx).demo {
		return fail("Held: the demo doesn't send texts.")
	}

	sent, err := sendTwilio(ctx, s, message.Phone, message.Body)
	var refused *TwilioRefused
	if errors.As(err, &refused) && refused.lasting() {
		if refused.Code == twilioUnsubscribed {
			if err := optOut(ctx, message.Phone); err != nil {
				return err
			}
			return fail("They replied STOP, so Twilio won't text them.")
		}
		return fail(refused.Error())
	}
	if err != nil {
		return err
	}

	status := TextStatus(sent.Status)
	if status == "" || status == "accepted" || status == "scheduled" || status == "sending" {
		status = TextSent
	}
	_, err = db.Table("text_messages").WhereEq("id", message.ID).Update(ctx, db.Values{"twilio_sid": sent.SID, "status": status, "updated_at": date.Now(ctx)})

	return err
}

// textReply texts a staff reply to everyone who texted the ticket.
func textReply(ctx context.Context, e TicketReplied) error {
	if !e.Author.IsStaff() {
		return nil
	}
	phones, err := textedPhones(ctx, e.Ticket.ID)
	if err != nil || len(phones) == 0 {
		return err
	}

	body, err := replyText(ctx, e)
	if err != nil {
		return err
	}
	for _, phone := range phones {
		if err := queueText(ctx, phone, &e.Ticket.ID, &e.Author.ID, body); err != nil {
			return err
		}
	}

	return nil
}

// Twilio takes up to 1,600 characters; a long reply is cut a little short of that so the
// signature still fits.
const textLimit = 1400

func replyText(ctx context.Context, e TicketReplied) (string, error) {
	brand, err := branding.Current(ctx)
	if err != nil {
		return "", err
	}
	body := strings.TrimSpace(e.Reply.Body)
	if len([]rune(body)) > textLimit {
		body = strings.TrimSpace(string([]rune(body)[:textLimit])) + "… (cut short)"
	}
	if n := len(e.Reply.Attachments); n > 0 {
		body += fmt.Sprintf("\n\n(%d file%s attached to the ticket. Ask us to email %s.)", n, plural(n), map[bool]string{true: "it", false: "them"}[n == 1])
	}
	first, _, _ := strings.Cut(e.Author.Name, " ")

	return fmt.Sprintf("%s\n\n- %s, %s (#%d)", body, first, brand.Name, e.Ticket.ID), nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// recordTextStatus applies a delivery update Twilio posted for a text it sent.
func recordTextStatus(ctx context.Context, sid, to, status, errorCode string) error {
	switch TextStatus(status) {
	case TextSent, TextDelivered, TextFailed, TextUndelivered:
	default:
		return nil
	}
	detail := ""
	if errorCode != "" {
		detail = "Twilio error " + errorCode + ": " + twilioErrorHint(errorCode)
	}
	values := db.Values{"status": status, "updated_at": date.Now(ctx)}
	if detail != "" {
		values["detail"] = detail
	}
	if _, err := db.Table("text_messages").WhereEq("twilio_sid", sid).WhereEq("direction", Outgoing).Update(ctx, values); err != nil {
		return err
	}

	// Sign-in codes have no text_messages row, so the number comes from the callback itself.
	if phone, ok := models.PhoneNumber(to); ok {
		if err := deliveries.Record(ctx, deliveries.Text, phone, status, detail, date.Now(ctx)); err != nil {
			return err
		}
		if errorCode == strconv.Itoa(twilioUnsubscribed) {
			return optOut(ctx, phone)
		}
	}

	return nil
}

func twilioErrorHint(code string) string {
	switch code {
	case "30034":
		return "the number isn't registered for A2P 10DLC yet, so carriers blocked it."
	case "30007":
		return "the carrier filtered it as spam."
	case "30003", "30005":
		return "the phone is off or the number doesn't exist."
	case "30006":
		return "the number can't receive texts, such as a landline."
	case "21610":
		return "they replied STOP."
	}

	return "see twilio.com/docs/api/errors/" + code + "."
}

const (
	textWebhookPath = "/support/twilio/sms"
	textStatusPath  = "/support/twilio/status"
)

// The webhook addresses are built from APP_URL, the public address Twilio reaches.
func textWebhookURL(ctx context.Context) string { return publicURL(ctx, textWebhookPath) }
func textStatusURL(ctx context.Context) string  { return publicURL(ctx, textStatusPath) }

func publicURL(ctx context.Context, path string) string {
	if base := config.From(ctx).App.URL; base != "" {
		return strings.TrimSuffix(base, "/") + path
	}
	return urls.To(ctx, path)
}

// CanText makes support core's Texter, so client contacts can get sign-in codes by text.
func (s *Support) CanText(ctx context.Context) (bool, error) {
	settings, err := CurrentTextSettings(ctx)

	return settings.Ready() && !s.demo, err
}

// TextNow sends a text straight away and keeps no record of it, since sign-in codes shouldn't sit
// on the Texts page.
func (s *Support) TextNow(ctx context.Context, to, body string) error {
	if out, err := optedOut(ctx, to); err != nil {
		return err
	} else if out {
		return core.ErrOptedOut
	}
	settings, err := CurrentTextSettings(ctx)
	if err != nil {
		return err
	}
	if !settings.Ready() || s.demo {
		return core.ErrCantText
	}

	_, err = sendTwilio(ctx, settings, to, body)
	var refused *TwilioRefused
	if errors.As(err, &refused) && refused.Code == twilioUnsubscribed {
		if err := optOut(ctx, to); err != nil {
			return err
		}
		return core.ErrOptedOut
	}

	return err
}

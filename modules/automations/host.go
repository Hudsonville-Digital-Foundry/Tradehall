package automations

// What a script can do: the tradehall object's http.fetch, mail.send, tools.call, and log. In a
// dry run, everything that would change something or leave Tradehall is recorded instead of done.

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"html/template"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	lmail "go.laravel.com/mail"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/audit"
	"tradehall/core/branding"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/core/netguard"
	"tradehall/core/tools"
)

// Limits on one run, so a script can't flood a service, an inbox, or the log.
const (
	maxFetches     = 10
	maxEmails      = 5
	maxToolCalls   = 25
	maxLogLines    = 200
	maxLogLine     = 2000
	maxRequestBody = 64 << 10
	// maxResponseBody is how much of an HTTP response a script receives.
	maxResponseBody = 256 << 10
	// maxEventBytes is the largest event a script receives.
	maxEventBytes = 64 << 10
)

type host struct {
	ctx     context.Context
	account *models.User
	// allowed are the domains the version may reach.
	allowed  []string
	clientID *int64
	dry      bool

	logs  []string
	calls []Call
	count map[string]int
	// secrets holds values the run has used, to redact them from what the script receives.
	secrets map[string]string
	// performed is true once the run did something it can't take back, so it isn't retried.
	performed bool
}

func newHost(ctx context.Context, account *models.User, allowed []string, clientID *int64, dry bool) *host {
	return &host{
		ctx: ctx, account: account, allowed: allowed, clientID: clientID, dry: dry,
		logs: []string{}, calls: []Call{}, count: map[string]int{}, secrets: map[string]string{},
	}
}

func (h *host) Log(line string) {
	if len(h.logs) >= maxLogLines {
		return
	}
	if len(line) > maxLogLine {
		line = truncate(line, maxLogLine) + " …"
	}
	h.logs = append(h.logs, h.redact(line))
}

func (h *host) record(call Call) {
	call.Summary = h.redact(call.Summary)
	call.Error = h.redact(call.Error)
	h.calls = append(h.calls, call)
	if call.Performed {
		h.performed = true
	}
}

// refuse records a call the script wasn't allowed to make and returns the error it sees.
func (h *host) refuse(call Call, message string) error {
	call.Error = message
	h.record(call)

	return fmt.Errorf("%s", message)
}

func (h *host) limit(kind string, most int) error {
	h.count[kind]++
	if h.count[kind] > most {
		return fmt.Errorf("a run may make at most %d %s calls", most, kind)
	}

	return nil
}

type fetchRequest struct {
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	JSON    jsontext.Value    `json:"json"`
	Body    *string           `json:"body"`
	// Secret sends the named secret as a bearer token.
	Secret string `json:"secret"`
}

type fetchResponse struct {
	Status    int               `json:"status"`
	OK        bool              `json:"ok"`
	Headers   map[string]string `json:"headers"`
	Text      string            `json:"text"`
	JSON      jsontext.Value    `json:"json"`
	Truncated bool              `json:"truncated,omitempty"`
	DryRun    bool              `json:"dry_run,omitempty"`
}

func (h *host) Fetch(raw jsontext.Value) (any, error) {
	if err := h.limit("http", maxFetches); err != nil {
		return nil, err
	}

	var request fetchRequest
	if err := json.Unmarshal(raw, &request); err != nil {
		return nil, fmt.Errorf("http.fetch options are invalid: %v", err)
	}
	method := strings.ToUpper(cmpOr(request.Method, http.MethodGet))
	call := Call{Kind: "http", Summary: method + " " + request.URL, Secret: request.Secret}

	target, err := url.Parse(request.URL)
	if err != nil || target.Scheme != "https" || target.Host == "" {
		return nil, h.refuse(call, "http.fetch only calls https:// addresses.")
	}
	call.Domain = target.Hostname()
	if !slices.Contains([]string{"GET", "POST", "PUT", "PATCH", "DELETE"}, method) {
		return nil, h.refuse(call, "http.fetch supports GET, POST, PUT, PATCH, and DELETE.")
	}
	if !domainAllowed(h.allowed, call.Domain) {
		return nil, h.refuse(call, fmt.Sprintf("%s isn't one of this automation's allowed domains.", call.Domain))
	}

	headers := map[string]string{}
	for name, value := range request.Headers {
		filled, names, err := h.fillSecrets(value)
		if err != nil {
			return nil, h.refuse(call, err.Error())
		}
		if len(names) > 0 && call.Secret == "" {
			call.Secret = strings.Join(names, ", ")
		}
		headers[name] = filled
	}
	if request.Secret != "" {
		value, err := h.secret(request.Secret)
		if err != nil {
			return nil, h.refuse(call, err.Error())
		}
		headers["Authorization"] = "Bearer " + value
	}

	client := httpclient.Headers(headers).
		Timeout(15 * time.Second).
		Transport(netguard.Shared()).
		CheckRedirect(func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 || req.URL.Scheme != "https" || !domainAllowed(h.allowed, req.URL.Hostname()) {
				return http.ErrUseLastResponse
			}
			return nil
		})
	switch {
	case len(request.JSON) > 0 && string(request.JSON) != "null":
		if len(request.JSON) > maxRequestBody {
			return nil, h.refuse(call, "The request body is larger than 64 KB.")
		}
		client = client.Body(request.JSON, "application/json")
	case request.Body != nil:
		if len(*request.Body) > maxRequestBody {
			return nil, h.refuse(call, "The request body is larger than 64 KB.")
		}
		client = client.Body([]byte(*request.Body), cmpOr(headers["Content-Type"], "text/plain"))
	}

	if h.dry {
		h.record(call)
		return fetchResponse{Status: 200, OK: true, Headers: map[string]string{}, JSON: jsontext.Value("null"), DryRun: true}, nil
	}

	response, err := client.Send(h.ctx, method, target.String())
	if err != nil {
		call.Performed = true
		return nil, h.refuse(call, "The request failed: "+err.Error())
	}
	call.Performed = true
	call.Summary = fmt.Sprintf("%s → %d", call.Summary, response.Status)
	h.record(call)

	return h.answer(response), nil
}

func (h *host) answer(response *httpclient.Response) fetchResponse {
	body := response.Body
	truncated := len(body) > maxResponseBody
	if truncated {
		body = body[:maxResponseBody]
	}
	text := h.redact(strings.ToValidUTF8(string(body), ""))

	headers := map[string]string{}
	for name := range response.Header {
		headers[strings.ToLower(name)] = h.redact(response.Header.Get(name))
	}

	answer := fetchResponse{
		Status: response.Status, OK: response.Successful(), Headers: headers, Text: text,
		JSON: jsontext.Value("null"), Truncated: truncated,
	}
	if !truncated && strings.Contains(headers["content-type"], "json") && jsontext.Value(text).IsValid() {
		answer.JSON = jsontext.Value(text)
	}

	return answer
}

// domainAllowed reports whether host is one of the allowed domains or a subdomain of one.
func domainAllowed(allowed []string, host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, domain := range allowed {
		domain = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(domain), "*."))
		if domain != "" && (host == domain || strings.HasSuffix(host, "."+domain)) {
			return true
		}
	}

	return false
}

func (h *host) secret(name string) (string, error) {
	if value, ok := h.secrets[name]; ok {
		return value, nil
	}

	secret, err := model.Query[Secret]().WhereEq("name", name).First(h.ctx)
	if db.IsNotFound(err) && h.dry {
		// A dry run records the call and lists the missing secret, so a draft can be reviewed
		// before its secrets are stored.
		return "", nil
	}
	if db.IsNotFound(err) {
		return "", fmt.Errorf("There's no secret named %s. Add it under Settings, Automation secrets.", name)
	}
	if err != nil {
		return "", err
	}
	h.secrets[name] = secret.Value.Value

	return secret.Value.Value, nil
}

// fillSecrets replaces each {{secret:name}} in a header value with the secret's value.
func (h *host) fillSecrets(value string) (string, []string, error) {
	names := []string{}
	for {
		start := strings.Index(value, "{{secret:")
		if start < 0 {
			return value, names, nil
		}
		end := strings.Index(value[start:], "}}")
		if end < 0 {
			return value, names, nil
		}
		name := strings.TrimSpace(value[start+len("{{secret:") : start+end])
		secret, err := h.secret(name)
		if err != nil {
			return "", nil, err
		}
		names = append(names, name)
		value = value[:start] + secret + value[start+end+2:]
	}
}

// redact hides every secret value the run has used.
func (h *host) redact(text string) string {
	for name, value := range h.secrets {
		if len(value) >= 4 {
			text = strings.ReplaceAll(text, value, "[secret "+name+"]")
		}
	}

	return text
}

type mailMessage struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
}

// Mail queues a plain email. to is "client" (the event's client's contacts), "owner" (the
// business's support address, or staff who can manage automations), or an email address.
func (h *host) Mail(raw jsontext.Value) (any, error) {
	if err := h.limit("mail", maxEmails); err != nil {
		return nil, err
	}

	var message mailMessage
	if err := json.Unmarshal(raw, &message); err != nil {
		return nil, fmt.Errorf("mail.send options are invalid: %v", err)
	}
	message.Subject = strings.TrimSpace(message.Subject)
	call := Call{Kind: "mail", Summary: fmt.Sprintf("Email %s: %q", message.To, message.Subject)}
	if message.Subject == "" || len(message.Subject) > 200 {
		return nil, h.refuse(call, "mail.send needs a subject of at most 200 characters.")
	}
	if len(message.Text) > 20000 {
		return nil, h.refuse(call, "mail.send's text can be at most 20,000 characters.")
	}

	if h.dry && h.clientID == nil && strings.EqualFold(strings.TrimSpace(message.To), "client") {
		// An example event has no real client to look up.
		call.Summary = fmt.Sprintf("Email the client: %q", message.Subject)
		h.record(call)
		return map[string]any{"queued": false, "dry_run": true, "to": []string{}}, nil
	}

	recipients, err := h.recipients(message.To)
	if err != nil {
		return nil, h.refuse(call, err.Error())
	}
	if len(recipients) == 0 {
		return nil, h.refuse(call, fmt.Sprintf("There's no address to send to for %q.", message.To))
	}
	addresses := []string{}
	for _, recipient := range recipients {
		addresses = append(addresses, recipient.MailAddress().Email)
	}
	call.Summary = fmt.Sprintf("Email %s: %q", strings.Join(addresses, ", "), message.Subject)

	if h.dry {
		h.record(call)
		return map[string]any{"queued": false, "dry_run": true, "to": addresses}, nil
	}

	brand, err := branding.Current(h.ctx)
	if err != nil {
		return nil, err
	}
	err = lmail.To(recipients...).Queue(h.ctx, MessageMail{
		Business: brand.Name, Subject: message.Subject, Text: h.redact(message.Text),
	})
	if err != nil {
		return nil, h.refuse(call, "The email couldn't be queued: "+err.Error())
	}
	call.Performed = true
	h.record(call)

	return map[string]any{"queued": true, "to": addresses}, nil
}

func (h *host) recipients(to string) ([]lmail.Recipient, error) {
	switch strings.ToLower(strings.TrimSpace(to)) {
	case "client":
		if h.clientID == nil {
			return nil, fmt.Errorf("This event has no client to email.")
		}
		return models.Recipients(h.ctx, *h.clientID)
	case "owner":
		return ownerRecipients(h.ctx)
	}

	address, err := mail.ParseAddress(to)
	if err != nil {
		return nil, fmt.Errorf("to must be \"client\", \"owner\", or an email address.")
	}

	return []lmail.Recipient{lmail.Addr(address.Address, address.Name)}, nil
}

// ownerRecipients is the business's support address, or else every active staff member who can
// manage automations.
func ownerRecipients(ctx context.Context) ([]lmail.Recipient, error) {
	brand, err := branding.Current(ctx)
	if err != nil {
		return nil, err
	}
	if brand.SupportEmail != nil && *brand.SupportEmail != "" {
		return []lmail.Recipient{lmail.Addr(*brand.SupportEmail, brand.Name)}, nil
	}

	return managers(ctx)
}

func managers(ctx context.Context) ([]lmail.Recipient, error) {
	staff, err := model.Query[models.User]().WhereNull("client_id").WhereNull("deactivated_at").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	recipients := []lmail.Recipient{}
	for _, person := range staff {
		if person.IsServiceAccount() {
			continue
		}
		allowed, err := person.Can(ctx, Permission)
		if err != nil {
			return nil, err
		}
		if allowed {
			recipients = append(recipients, person.MailAddress())
		}
	}

	return recipients, nil
}

// Tool runs one of Tradehall's tools as the automation's account. In a dry run, tools that only
// read run for real, and tools that change something are recorded.
func (h *host) Tool(name string, arguments jsontext.Value) (any, error) {
	if err := h.limit("tool", maxToolCalls); err != nil {
		return nil, err
	}

	registry := core.RegistryFrom(h.ctx)
	call := Call{Kind: "tool", Tool: name, Summary: name + " " + truncate(string(arguments), 300)}
	tool, ok := registry.Tool(name)
	if !ok {
		return nil, h.refuse(call, tools.UnknownTool(name).Error())
	}
	if tool.Effect == tools.Write && h.dry {
		allowed := h.account.IsStaff()
		if allowed && tool.Permission != "" {
			var err error
			if allowed, err = h.account.Can(h.ctx, tool.Permission); err != nil {
				return nil, err
			}
		}
		if !allowed {
			return nil, h.refuse(call, fmt.Sprintf("The automation's role doesn't allow %s.", name))
		}
		h.record(call)
		return map[string]any{"dry_run": true}, nil
	}

	value, err := registry.Call(audit.Via(h.ctx, audit.ViaAutomation), h.account, name, tools.Invocation{Arguments: arguments})
	call.Performed = tool.Effect == tools.Write
	if err != nil {
		return nil, h.refuse(call, err.Error())
	}
	h.record(call)

	return value, nil
}

func truncate(text string, most int) string {
	if len(text) <= most {
		return text
	}
	for most > 0 && !utf8.RuneStart(text[most]) {
		most--
	}

	return text[:most]
}

func cmpOr(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}

// MessageMail is an email a script sends.
type MessageMail struct {
	Business string
	Subject  string
	Text     string
}

// TextHTML is the message rendered from Markdown for the email.
func (m MessageMail) TextHTML() template.HTML {
	return markdown.Note(m.Text)
}

func (m MessageMail) Build() lmail.Message {
	return lmail.Message{Subject: m.Subject, View: "automations::mail.message", Data: m}
}

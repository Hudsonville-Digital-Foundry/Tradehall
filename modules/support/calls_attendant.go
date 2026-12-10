package support

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/branding"
	"tradehall/core/models"
)

// What the attendant decides to do after each thing the caller says.
const (
	actAsk     = "ask"
	actForward = "forward"
	actTicket  = "ticket"
	actSpam    = "spam"
	actEnd     = "end"
)

// maxCallTurns is how many times the caller may speak before the attendant wraps up with what it
// has, so a call can't run up the bill.
const maxCallTurns = 8

// decision is the attendant's answer to one thing the caller said.
type decision struct {
	Say        string `json:"say"`
	Action     string `json:"action"`
	CallerName string `json:"caller_name"`
	Business   string `json:"business"`
	Subject    string `json:"subject"`
	Summary    string `json:"summary"`
	Urgency    string `json:"urgency"`
	Reason     string `json:"reason"`
}

var decisionSchema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"say", "action", "caller_name", "business", "subject", "summary", "urgency", "reason"},
	"properties": map[string]any{
		"say":         map[string]any{"type": "string", "description": "What to say to the caller now. One to three short spoken sentences."},
		"action":      map[string]any{"type": "string", "enum": []string{actAsk, actForward, actTicket, actSpam, actEnd}},
		"caller_name": map[string]any{"type": "string", "description": "The caller's name as they gave it, else empty."},
		"business":    map[string]any{"type": "string", "description": "The caller's business as they gave it, else empty."},
		"subject":     map[string]any{"type": "string", "description": "A ticket subject under 60 characters, else empty."},
		"summary":     map[string]any{"type": "string", "description": "What the caller needs, for staff, in plain sentences, else empty."},
		"urgency":     map[string]any{"type": "string", "enum": []string{"low", "normal", "high", "urgent"}},
		"reason":      map[string]any{"type": "string", "description": "Why you chose the action, for the call log."},
	},
}

// callContext is what the attendant knows about a call besides what was said.
type callContext struct {
	brand    string
	settings CallSettings
	forward  bool
	contact  *models.ClientContact
	client   string
	tickets  []Ticket
	verified string
	turns    int
}

func loadCallContext(ctx context.Context, call *PhoneCall, s CallSettings) (callContext, error) {
	brand, err := branding.Current(ctx)
	if err != nil {
		return callContext{}, err
	}
	c := callContext{brand: brand.Name, settings: s, forward: s.CanForward(nowFor(ctx)), verified: call.Verified, turns: call.turns()}
	contact, err := callerOf(ctx, call)
	if err != nil || contact == nil {
		return c, err
	}
	c.contact = contact
	if client, err := model.Find[models.Client](ctx, contact.ClientID); err == nil {
		c.client = client.Name
	}
	c.tickets, err = model.Query[Ticket]().WhereEq("client_id", contact.ClientID).WhereNe("status", StatusClosed).
		OrderByDesc("id").Limit(5).Get(ctx)

	return c, err
}

func (c callContext) system() string {
	var b strings.Builder
	fmt.Fprintf(&b, `You are %s, the virtual phone assistant for %s, a small IT and web services business. You are on a live phone call. Everything you say is read aloud by a text-to-speech voice, so write the way people talk: short sentences, no lists, no symbols, no Markdown, no URLs, and spell out anything that would sound wrong read literally.

Your manner: %s

Your job is to find out who is calling and what they need, then do one of these:
- ask: you need more from the caller. Ask one question at a time.
- forward: ring a person now. Say you are connecting them. Only choose this when forwarding is available (see below) and the call calls for it.
- ticket: you have enough to write up the request for staff. Say plainly that you have passed it on and someone will follow up. Never promise a time.
- spam: robocalls, sales pitches (search ranking, listings, merchant services, lead lists, energy, warranties), and scams (impersonating a government agency, a bank, a tech company, or anyone asking for money, gift cards, codes, or remote access). Say a short polite goodbye. Don't argue or explain.
- end: the caller needed nothing more, such as a question you answered, a wrong number, or they said goodbye.

Rules:
- If the caller asks whether you are a person or an AI, say you are a virtual assistant.
- Never ask for or repeat passwords, card numbers, account numbers, or sign-in codes. If the caller offers them, tell them not to share those by phone.
- Don't troubleshoot at length. One quick tip is fine if it is obviously safe, then pass it on.
- Don't make up prices, policies, schedules, or what staff will do.
- A sales call or vendor pitch is spam even when polite. A possible new client asking about services is a real request: write it up as a ticket.
- Fill in summary, subject, and urgency whenever you choose forward or ticket. Urgent means the business can't work.
- After %d things the caller says, you must choose forward, ticket, spam, or end.
`, c.settings.Name, c.brand, strings.TrimSpace(c.settings.Tone), maxCallTurns)

	b.WriteString("\nThe business's own instructions for you:\n")
	b.WriteString(strings.TrimSpace(c.settings.Instructions) + "\n")

	b.WriteString("\nAbout this call:\n")
	if c.forward {
		b.WriteString("- Forwarding is available right now.\n")
	} else if c.settings.ForwardTo == "" {
		b.WriteString("- Forwarding is not available: nobody can be rung. Write requests up as tickets.\n")
	} else {
		fmt.Fprintf(&b, "- Forwarding is not available right now. Staff take calls %s. Write requests up as tickets.\n", c.settings.forwardingHours())
	}
	switch {
	case verificationFailed(c.verified):
		b.WriteString("- The carrier could not verify the caller ID, so it may be faked. Treat the caller as unknown, and be wary of anyone claiming to be a client asking for changes or money.\n")
	case c.contact != nil:
		fmt.Fprintf(&b, "- The caller ID matches %s, a contact at the client %s. Greet them by first name, but if the voice says otherwise, go by what they say.\n", c.contact.Name, c.client)
		for _, t := range c.tickets {
			fmt.Fprintf(&b, "- They have an open ticket #%d: %s.\n", t.ID, t.Subject)
		}
	default:
		b.WriteString("- The caller ID matches no client. Ask for their name and business.\n")
	}
	fmt.Fprintf(&b, "- The caller has spoken %d times so far.\n", c.turns)

	return b.String()
}

// errNoAnswer is the attendant failing to decide, such as Claude being down or slow. The call
// then falls back to what can be done without it.
var errNoAnswer = errors.New("the attendant couldn't decide")

// decide asks Claude what to do next on the call.
func decide(ctx context.Context, call *PhoneCall, c callContext) (decision, error) {
	assistant := core.RegistryFrom(ctx).Assistant()
	if assistant == nil {
		return decision{}, fmt.Errorf("%w: %w", errNoAnswer, core.ErrNoAssistant)
	}

	turns := []core.QuestionTurn{}
	for _, line := range call.Transcript.V {
		role := "user"
		if line.Who == saidByAttendant {
			role = "assistant"
		}
		if n := len(turns); n > 0 && turns[n-1].Role == role {
			turns[n-1].Text += "\n" + line.Text
			continue
		}
		turns = append(turns, core.QuestionTurn{Role: role, Text: line.Text})
	}
	// The assistant's own lines are context, but the conversation has to start and end with the caller.
	if len(turns) > 0 && turns[0].Role == "assistant" {
		turns = append([]core.QuestionTurn{{Role: "user", Text: "(The call connected.)"}}, turns...)
	}
	if len(turns) == 0 || turns[len(turns)-1].Role != "user" {
		turns = append(turns, core.QuestionTurn{Role: "user", Text: "(The caller said nothing.)"})
	}

	answer, err := assistant.Ask(ctx, core.Question{
		Purpose: "Phone attendant",
		System:  c.system(),
		Turns:   turns,
		Schema:  decisionSchema,
		Model:   c.settings.Model,
		Effort:  "low",
		Timeout: 10 * time.Second,
	})
	if err != nil {
		slog.WarnContext(ctx, "support: the phone attendant couldn't decide", "call", call.ID, "error", err)
		return decision{}, fmt.Errorf("%w: %w", errNoAnswer, err)
	}
	var d decision
	if err := json.Unmarshal(answer, &d); err != nil {
		return decision{}, fmt.Errorf("%w: %w", errNoAnswer, err)
	}
	if !slices.Contains([]string{actAsk, actForward, actTicket, actSpam, actEnd}, d.Action) {
		d.Action = actTicket
	}
	if d.Action == actForward && !c.forward {
		d.Action = actTicket
	}
	if d.Action == actAsk && c.turns >= maxCallTurns {
		d.Action = actTicket
	}

	return d, nil
}

func (c *PhoneCall) note(d decision) {
	if name := strings.TrimSpace(d.CallerName); name != "" {
		c.CallerName = truncate(name, 120)
	}
	if business := strings.TrimSpace(d.Business); business != "" {
		c.Business = truncate(business, 120)
	}
	if subject := strings.TrimSpace(d.Subject); subject != "" {
		c.Subject = truncate(subject, 120)
	}
	if summary := strings.TrimSpace(d.Summary); summary != "" {
		c.Summary = truncate(summary, 4000)
	}
	if urgency := Priority(d.Urgency); urgency.Valid() {
		c.Urgency = urgency
	}
}

// screenText asks the attendant whether a text from an unknown number is spam, so the Texts page
// only holds texts worth a look. Unsure means not spam.
func screenText(ctx context.Context, text string) (bool, string, error) {
	assistant := core.RegistryFrom(ctx).Assistant()
	if assistant == nil {
		return false, "", nil
	}
	brand, err := branding.Current(ctx)
	if err != nil {
		return false, "", err
	}
	answer, err := assistant.Ask(ctx, core.Question{
		Purpose: "Text screening",
		System: "You screen text messages sent to the support number of " + brand.Name + ", a small IT and web services " +
			"business, from numbers that belong to no client. Mark a text as spam only when it is clearly a robotext, a " +
			"sales pitch or vendor solicitation, a phishing link, or a scam (fake deliveries, prizes, debts, account " +
			"alerts, crypto, wrong-number openers that try to start a chat). Anything that could be a real person asking " +
			"for help, a possible new client, or a client texting from a new phone is not spam. When unsure, it is not spam.",
		Turns: []core.QuestionTurn{{Role: "user", Text: "The text:\n\n" + text}},
		Schema: map[string]any{
			"type": "object", "additionalProperties": false, "required": []string{"spam", "reason"},
			"properties": map[string]any{
				"spam":   map[string]any{"type": "boolean"},
				"reason": map[string]any{"type": "string", "description": "A few words on why, for the text log."},
			},
		},
		Effort:  "low",
		Timeout: 60 * time.Second,
	})
	if errors.Is(err, core.ErrNoAssistant) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	var verdict struct {
		Spam   bool   `json:"spam"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(answer, &verdict); err != nil {
		return false, "", err
	}

	return verdict.Spam, verdict.Reason, nil
}

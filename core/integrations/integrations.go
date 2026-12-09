// Package integrations is the contract behind Settings > Integrations: one card per outside
// service, such as Stripe, Twilio, SendGrid, or Claude, where the owner pastes a key, Tradehall
// checks it and sets up the service's webhooks itself, and every change is written to a log.
//
// A module offers cards through core.Module's Integrations method. Each card keeps its own
// settings, usually with core/settings and its secrets encrypted with crypt, so the module reads
// them the way it always has. Values set in the environment win over saved ones and lock the card.
package integrations

import (
	"context"
	"errors"
	"strings"
)

// Integration is one card on Settings > Integrations.
type Integration struct {
	// Key names the card in its URL and in the log, such as "stripe". Keep it stable.
	Key  string `json:"key"`
	Name string `json:"name"`
	// Summary is one line on what connecting does.
	Summary string `json:"summary"`
	// Icon names one of the icons in resources/js/lib/icons.ts.
	Icon string `json:"icon"`
	// Permission, when set, is needed besides access.Integrations to see and change the card.
	Permission string `json:"-"`
	// EnvVar is the environment variable that, when set, wins over the card and locks it.
	EnvVar string `json:"env_var"`
	// Guide is the short setup steps the card shows before connecting. Keep each to a sentence or
	// two of plain text.
	Guide []string `json:"guide"`
	// DocsURL links to the longer setup guide.
	DocsURL string  `json:"docs_url"`
	Fields  []Field `json:"fields"`
	// TestInput, when set, is one optional value the Test button sends, such as a phone to text.
	TestInput *Field `json:"test_input"`
	// ManageHref, when set, is a page of the module's own where the connection is managed, such as
	// a list of several tokens. The card then links there instead of showing a form, and Connect
	// and Disconnect may be nil.
	ManageHref  string `json:"manage_href"`
	ManageLabel string `json:"manage_label"`

	// Status reads what's connected now.
	Status func(ctx context.Context) (Status, error) `json:"-"`
	// Connect checks the values, saves them, and sets up the service's side, such as a webhook.
	// Secret fields left empty mean "keep the saved one". Return a *FieldError to point at a field.
	// The message says what was done, for the toast and the log.
	Connect func(ctx context.Context, values Values) (message string, err error) `json:"-"`
	// Test checks the saved connection still works. input is TestInput's value, possibly empty.
	Test func(ctx context.Context, input string) (message string, err error) `json:"-"`
	// Disconnect undoes Connect, removing what it set up on the service's side where it can.
	Disconnect func(ctx context.Context) (message string, err error) `json:"-"`
}

// FieldKind is how a field is entered.
type FieldKind string

const (
	Text FieldKind = "text"
	// Secret fields are never sent back to the page once saved.
	Secret   FieldKind = "secret"
	Checkbox FieldKind = "checkbox"
)

type Field struct {
	Key         string    `json:"key"`
	Label       string    `json:"label"`
	Kind        FieldKind `json:"kind"`
	Hint        string    `json:"hint"`
	Placeholder string    `json:"placeholder"`
	// Optional fields may be left empty.
	Optional bool `json:"optional"`
}

// Values are a card's submitted fields, by key. Checkboxes are "true" or "".
type Values map[string]string

// Get is the trimmed value of key.
func (v Values) Get(key string) string {
	return strings.TrimSpace(v[key])
}

// Bool reads a checkbox.
func (v Values) Bool(key string) bool {
	return v.Get(key) == "true"
}

// Status is what a card shows about the connection.
type Status struct {
	Connected bool `json:"connected"`
	// FromEnv is true when the environment sets the connection, so the card can't change it.
	FromEnv bool `json:"from_env"`
	// Account names what's connected, such as "Hudsonville Digital (live)".
	Account string `json:"account"`
	// Values are the saved non-secret fields, to fill the form.
	Values Values `json:"values"`
	// Saved names the secret fields that have a saved value.
	Saved map[string]bool `json:"saved"`
	// Facts are short lines about what was set up, such as the webhook's address.
	Facts []Fact `json:"facts"`
}

type Fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// FieldError is a value the service or a check refused, shown under that field.
type FieldError struct {
	Field   string
	Message string
}

func (e *FieldError) Error() string { return e.Message }

// Refuse returns a *FieldError for field.
func Refuse(field, message string) error {
	return &FieldError{Field: field, Message: message}
}

// ErrFromEnv is the error a card returns when the environment sets its connection.
var ErrFromEnv = errors.New("the environment sets this connection, so it can't be changed here")

// Hint shows the last four characters of a secret, such as "…a1b2", so the owner can tell which
// key is saved without it being shown again.
func Hint(secret string) string {
	if len(secret) < 12 {
		return ""
	}

	return "…" + secret[len(secret)-4:]
}

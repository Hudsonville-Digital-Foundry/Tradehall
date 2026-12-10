package support

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"

	"tradehall/core/settings"
)

const callSettingsKey = "support.calls"

// CallWindow is one day's forwarding hours, as "15:04". Empty means no forwarding that day.
type CallWindow struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// CallSettings set up the attendant that answers the Twilio number's calls.
type CallSettings struct {
	// Enabled points the Twilio number's calls at the attendant.
	Enabled bool `json:"enabled"`
	// Name is what the attendant calls itself.
	Name string `json:"name"`
	// Voice is the Twilio text-to-speech voice.
	Voice string `json:"voice"`
	// Greeting is the first thing callers hear. Empty uses one built from the business and name.
	Greeting string `json:"greeting"`
	// Tone is the attendant's manner, in a few words.
	Tone string `json:"tone"`
	// Instructions are what the business wants it to know: what to forward, what to tell people.
	Instructions string `json:"instructions"`
	// ForwardTo is the phone the attendant rings when a caller needs a person. Empty never rings.
	ForwardTo string        `json:"forward_to"`
	Timezone  string        `json:"timezone"`
	Hours     [7]CallWindow `json:"hours"`
	Model     string        `json:"model"`
	// PreviousVoiceURL is where the number's calls went before the attendant took them, so
	// turning it off puts them back.
	PreviousVoiceURL string `json:"previous_voice_url"`
}

// CallVoices are the voices offered. Twilio bills neural voices by the character, which is a few
// cents a month for an attendant.
var CallVoices = []string{"Polly.Joanna-Neural", "Polly.Matthew-Neural", "Polly.Ruth-Neural", "Polly.Stephen-Neural", "Polly.Danielle-Neural", "Polly.Gregory-Neural"}

// CallModels are the Claude models the attendant can run on. Haiku answers fastest.
var CallModels = []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"}

func defaultCallSettings() CallSettings {
	weekday := CallWindow{Start: "09:00", End: "17:00"}

	return CallSettings{
		Name:     "Sam",
		Voice:    CallVoices[0],
		Tone:     "Warm, calm, and plain-spoken. Short sentences, no jargon.",
		Timezone: "America/Detroit",
		Hours:    [7]CallWindow{{}, weekday, weekday, weekday, weekday, weekday, {}},
		Model:    CallModels[0],
		Instructions: "Ring me for anything urgent: a business that can't work because email, internet, " +
			"phones, or payments are down. Also ring me when a client asks for me by name and won't leave a " +
			"message. Everything else becomes a ticket.",
	}
}

// CurrentCallSettings reads the attendant's settings, with defaults for a new install.
func CurrentCallSettings(ctx context.Context) (CallSettings, error) {
	saved, ok, err := settings.Get[CallSettings](ctx, callSettingsKey)
	if err != nil || !ok {
		return defaultCallSettings(), err
	}
	defaults := defaultCallSettings()
	if saved.Name == "" {
		saved.Name = defaults.Name
	}
	if !slices.Contains(CallVoices, saved.Voice) {
		saved.Voice = defaults.Voice
	}
	if !slices.Contains(CallModels, saved.Model) {
		saved.Model = defaults.Model
	}
	if _, err := time.LoadLocation(saved.Timezone); err != nil || saved.Timezone == "" {
		saved.Timezone = defaults.Timezone
	}

	return saved, nil
}

// SaveCallSettings stores the attendant's settings.
func SaveCallSettings(ctx context.Context, s CallSettings) error {
	return settings.Put(ctx, callSettingsKey, s)
}

// CanForward says whether the attendant may ring ForwardTo right now.
func (s CallSettings) CanForward(now time.Time) bool {
	if s.ForwardTo == "" {
		return false
	}
	zone, err := time.LoadLocation(s.Timezone)
	if err != nil {
		zone = time.UTC
	}
	local := now.In(zone)
	window := s.Hours[local.Weekday()]
	if window.Start == "" || window.End == "" {
		return false
	}
	clock := local.Format("15:04")

	return clock >= window.Start && clock < window.End
}

// forwardingHours describes the hours for the attendant to tell callers.
func (s CallSettings) forwardingHours() string {
	days := []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	var parts []string
	for i, w := range s.Hours {
		if w.Start == "" || w.End == "" {
			continue
		}
		start, _ := time.Parse("15:04", w.Start)
		end, _ := time.Parse("15:04", w.End)
		parts = append(parts, days[i]+" "+start.Format("3:04 PM")+" to "+end.Format("3:04 PM"))
	}
	if len(parts) == 0 {
		return "never"
	}

	return strings.Join(parts, "; ") + " (" + s.Timezone + ")"
}

const (
	callWebhookPath = "/support/twilio/voice"
	callStatusPath  = "/support/twilio/voice/status"
)

func callWebhookURL(ctx context.Context) string { return publicURL(ctx, callWebhookPath) }

type twilioVoiceNumber struct {
	SID         string `json:"sid"`
	VoiceURL    string `json:"voice_url"`
	VoiceMethod string `json:"voice_method"`
}

// pointCallsAt sends the number's calls to target and returns where they went before. An empty
// target with previous puts back what was there.
func pointCallsAt(ctx context.Context, s TextSettings, target string) (string, error) {
	number, err := findNumber(ctx, s)
	if err != nil {
		return "", err
	}
	path := "/Accounts/" + url.PathEscape(s.AccountSID) + "/IncomingPhoneNumbers/" + url.PathEscape(number.SID) + ".json"
	current, err := twilioCall[twilioVoiceNumber](ctx, s, http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}
	form := url.Values{"VoiceUrl": {target}, "VoiceMethod": {"POST"}, "StatusCallback": {""}}
	if target != "" && strings.HasPrefix(target, publicURL(ctx, "")) {
		form.Set("StatusCallback", publicURL(ctx, callStatusPath))
		form.Set("StatusCallbackMethod", "POST")
	}
	if _, err := twilioCall[twilioVoiceNumber](ctx, s, http.MethodPost, path, form); err != nil {
		return "", err
	}

	return current.VoiceURL, nil
}

// applyCallSettings points the number's calls at the attendant when it's on, and back where they
// went before when it's turned off.
func applyCallSettings(ctx context.Context, before, after *CallSettings) error {
	if before.Enabled == after.Enabled {
		return nil
	}
	s, err := CurrentTextSettings(ctx)
	if err != nil {
		return err
	}
	if after.Enabled {
		previous, err := pointCallsAt(ctx, s, callWebhookURL(ctx))
		if err != nil {
			return err
		}
		if previous != callWebhookURL(ctx) {
			after.PreviousVoiceURL = previous
		}
		return nil
	}
	_, err = pointCallsAt(ctx, s, after.PreviousVoiceURL)
	after.PreviousVoiceURL = ""

	return err
}

// callsOn says whether the attendant is answering: it's turned on and Twilio is connected.
func callsOn(ctx context.Context) (CallSettings, bool, error) {
	calls, err := CurrentCallSettings(ctx)
	if err != nil {
		return calls, false, err
	}
	twilio, err := CurrentTextSettings(ctx)
	if err != nil {
		return calls, false, err
	}

	return calls, calls.Enabled && twilio.Ready() && twilio.From != "", nil
}

func nowFor(ctx context.Context) time.Time { return date.Now(ctx) }

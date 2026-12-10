package agents

import (
	"context"
	"strings"

	"go.laravel.com/schema"
)

// Personality is how an agent comes across when it writes: its tone, how much it says, and how it
// signs off. The agent's name is its own field, since its staff account carries it too. An empty
// personality adds nothing to the agent's prompt.
type Personality struct {
	Tone    string `json:"tone"`
	Length  string `json:"length"`
	SignOff string `json:"sign_off"`
	Notes   string `json:"notes"`
}

// Choice is one option for a personality setting, with the words the agent's prompt gets for it.
type Choice struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Hint    string `json:"hint"`
	Example string `json:"example,omitempty"`
	prompt  string
}

var Tones = []Choice{
	{
		Key: "friendly", Label: "Friendly", Hint: "Warm and approachable, like a helpful neighbor.",
		Example: "Thanks for letting us know! Sorry the printer is acting up again. Let's get you sorted.",
		prompt:  "Warm, friendly, and approachable. Use plain words and contractions, and show you care about the person's problem.",
	},
	{
		Key: "professional", Label: "Professional", Hint: "Polished and courteous, for any client.",
		Example: "Thank you for reaching out. We've received your request about the printer and are looking into it.",
		prompt:  "Polished, courteous, and professional. Friendly without being casual; no slang or jokes.",
	},
	{
		Key: "casual", Label: "Casual", Hint: "Relaxed and conversational, for clients you know well.",
		Example: "Hey! Printer giving you trouble again? No worries, we're on it.",
		prompt:  "Relaxed and conversational, the way you'd talk to a regular customer you know well. Keep it respectful.",
	},
	{
		Key: "direct", Label: "Direct", Hint: "Plain and to the point, no small talk.",
		Example: "Got it. The printer is offline. Restart it and tell us if it comes back.",
		prompt:  "Plain and to the point. Skip small talk and pleasantries, and lead with what matters.",
	},
}

var Lengths = []Choice{
	{Key: "brief", Label: "Brief", Hint: "A few sentences at most.", prompt: "Keep everything short: a few sentences at most, and only what the reader needs."},
	{Key: "balanced", Label: "Balanced", Hint: "Enough detail to be clear.", prompt: "Give enough detail to be clear and no more."},
	{Key: "thorough", Label: "Thorough", Hint: "Explains steps and reasons.", prompt: "Be thorough: explain the steps and the reasons behind them, so nothing is left unclear."},
}

func keys(choices []Choice) []string {
	out := []string{""}
	for _, choice := range choices {
		out = append(out, choice.Key)
	}

	return out
}

func promptFor(choices []Choice, key string) string {
	for _, choice := range choices {
		if choice.Key == key {
			return choice.prompt
		}
	}

	return ""
}

// prompt is the personality as a section of the agent's system prompt, or "" when it has none.
func (p Personality) prompt() string {
	lines := []string{}
	if tone := promptFor(Tones, p.Tone); tone != "" {
		lines = append(lines, "- Tone: "+tone)
	}
	if length := promptFor(Lengths, p.Length); length != "" {
		lines = append(lines, "- Length: "+length)
	}
	if signOff := strings.TrimSpace(p.SignOff); signOff != "" {
		lines = append(lines, "- When you write to a client, such as a ticket reply, sign off as: "+signOff)
	}
	if notes := strings.TrimSpace(p.Notes); notes != "" {
		lines = append(lines, "- More about how you come across: "+notes)
	}
	if len(lines) == 0 {
		return ""
	}

	return "How you come across in everything you write, to staff and clients alike. Your instructions win " +
		"where they say otherwise, and an internal note can be plainer than a reply. If anyone asks whether " +
		"you're a person, say you're an AI assistant.\n" + strings.Join(lines, "\n")
}

func addPersonality(ctx context.Context) error {
	return schema.Alter(ctx, "agents", func(table *schema.Blueprint) {
		table.JSON("personality").Default("{}")
	})
}

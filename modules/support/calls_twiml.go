package support

import (
	"encoding/xml"
	"strings"
)

// twiml builds the TwiML a voice webhook answers with.
type twiml struct {
	b strings.Builder
}

func escapeXML(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))

	return b.String()
}

func attrs(pairs ...string) string {
	var b strings.Builder
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] == "" {
			continue
		}
		b.WriteString(" " + pairs[i] + `="` + escapeXML(pairs[i+1]) + `"`)
	}

	return b.String()
}

func (t *twiml) say(voice, text string) *twiml {
	if text = strings.TrimSpace(text); text != "" {
		t.b.WriteString("<Say" + attrs("voice", voice) + ">" + escapeXML(text) + "</Say>")
	}
	return t
}

// listen asks a question and posts what the caller says to action. Twilio posts an empty
// SpeechResult when they say nothing, so silence comes back too.
func (t *twiml) listen(voice, prompt, action string) *twiml {
	t.b.WriteString("<Gather" + attrs("input", "speech", "action", action, "method", "POST", "speechTimeout", "auto",
		"speechModel", "phone_call", "enhanced", "true", "language", "en-US", "actionOnEmptyResult", "true", "timeout", "6") + ">")
	t.say(voice, prompt)
	t.b.WriteString("</Gather>")

	return t
}

// keypress asks for one digit and posts it to action.
func (t *twiml) keypress(voice, prompt, action string) *twiml {
	t.b.WriteString("<Gather" + attrs("input", "dtmf", "numDigits", "1", "timeout", "8", "action", action, "method", "POST") + ">")
	t.say(voice, prompt)
	t.b.WriteString("</Gather>")

	return t
}

// passcode asks for digits ended with # and posts them to action.
func (t *twiml) passcode(voice, prompt, action string) *twiml {
	t.b.WriteString("<Gather" + attrs("input", "dtmf", "finishOnKey", "#", "timeout", "10", "action", action, "method", "POST") + ">")
	t.say(voice, prompt)
	t.b.WriteString("</Gather>")

	return t
}

// dial rings number, showing callerID, and plays whisper's TwiML to whoever answers before the
// caller is connected. action hears how it went.
func (t *twiml) dial(number, callerID, action, whisper string) *twiml {
	t.b.WriteString("<Dial" + attrs("callerId", callerID, "timeout", "20", "action", action, "method", "POST", "answerOnBridge", "true") + ">")
	t.b.WriteString("<Number" + attrs("url", whisper, "method", "POST") + ">" + escapeXML(number) + "</Number></Dial>")

	return t
}

func (t *twiml) hangup() *twiml {
	t.b.WriteString("<Hangup/>")
	return t
}

func (t *twiml) reject() *twiml {
	t.b.WriteString(`<Reject reason="rejected"/>`)
	return t
}

func (t *twiml) String() string {
	return `<?xml version="1.0" encoding="UTF-8"?><Response>` + t.b.String() + `</Response>`
}

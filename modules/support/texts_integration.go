package support

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"tradehall/core/integrations"
	"tradehall/core/models"
)

const twilioMessagingAPI = "https://messaging.twilio.com/v1"

func (*Support) Integrations() []integrations.Integration {
	return []integrations.Integration{{
		Key:        "twilio",
		Name:       "Twilio",
		Summary:    "Clients text your number to open and answer tickets, staff replies go back by text, and contacts can get sign-in codes by text.",
		Icon:       "message-square",
		Permission: manageTexting,
		EnvVar:     "TWILIO_ACCOUNT_SID",
		Guide: []string{
			"In Twilio, buy a local number and register it for A2P 10DLC under Messaging > Regulatory compliance (Low Volume Standard with an EIN, or Sole Proprietor without). US carriers block business texts from unregistered numbers.",
			"Your website needs a privacy policy that says how people opt in to texts and that mobile numbers aren't shared for marketing.",
			"Paste the Account SID and Auth token from the Twilio console's home page, and the number. Tradehall checks them and points the number's incoming messages at itself.",
			"Save a phone on each client contact who will text. Texts from numbers no contact has wait on the Texts page.",
		},
		DocsURL: "https://github.com/Hudsonville-Digital-Foundry/tradehall/blob/main/docs/text-messages.md",
		Fields: []integrations.Field{
			{Key: "account_sid", Label: "Account SID", Kind: integrations.Text, Placeholder: "AC…", Hint: "Starts with AC."},
			{Key: "auth_token", Label: "Auth token", Kind: integrations.Secret, Hint: "Next to the Account SID."},
			{Key: "from", Label: "Twilio number", Kind: integrations.Text, Placeholder: "(616) 555-0100", Hint: "The number clients text."},
			{Key: "messaging_service_sid", Label: "Messaging service SID", Kind: integrations.Text, Placeholder: "MG…", Optional: true, Hint: "Only if your 10DLC campaign is on a messaging service. Starts with MG."},
		},
		TestInput:  &integrations.Field{Key: "to", Label: "Text this phone", Kind: integrations.Text, Placeholder: "(616) 555-0123", Optional: true, Hint: "Leave empty to check the account and webhook without texting."},
		Status:     twilioStatus,
		Connect:    connectTwilio,
		Test:       testTwilio,
		Disconnect: disconnectTwilio,
	}}
}

func twilioStatus(ctx context.Context) (integrations.Status, error) {
	s, err := CurrentTextSettings(ctx)
	if err != nil {
		return integrations.Status{}, err
	}
	status := integrations.Status{
		Connected: s.Ready(),
		FromEnv:   s.FromEnv,
		Values:    integrations.Values{"account_sid": s.AccountSID, "messaging_service_sid": s.MessagingServiceSID},
		Saved:     map[string]bool{"auth_token": s.HasAuthToken},
	}
	if s.From != "" {
		status.Values["from"] = models.FormatPhone(s.From)
	}
	if s.Ready() {
		number := models.FormatPhone(s.From)
		if s.From == "" {
			number = s.MessagingServiceSID
		}
		status.Account = number + " on " + s.AccountSID
		status.Facts = []integrations.Fact{
			{Label: "Incoming texts", Value: textWebhookURL(ctx)},
			{Label: "Delivery updates", Value: textStatusURL(ctx)},
		}
	}

	return status, nil
}

func connectTwilio(ctx context.Context, values integrations.Values) (string, error) {
	current, err := CurrentTextSettings(ctx)
	if err != nil {
		return "", err
	}
	if current.FromEnv {
		return "", integrations.ErrFromEnv
	}

	s := TextSettings{
		AccountSID:          values.Get("account_sid"),
		AuthToken:           values.Get("auth_token"),
		MessagingServiceSID: values.Get("messaging_service_sid"),
	}
	if !strings.HasPrefix(s.AccountSID, "AC") || len(s.AccountSID) != 34 {
		return "", integrations.Refuse("account_sid", "The Account SID is 34 characters and starts with AC.")
	}
	if s.MessagingServiceSID != "" && (!strings.HasPrefix(s.MessagingServiceSID, "MG") || len(s.MessagingServiceSID) != 34) {
		return "", integrations.Refuse("messaging_service_sid", "A messaging service SID is 34 characters and starts with MG.")
	}
	if from := values.Get("from"); from != "" {
		number, ok := models.PhoneNumber(from)
		if !ok {
			return "", integrations.Refuse("from", "Enter the Twilio number with its area code, such as (616) 555-0100 or +16165550100.")
		}
		s.From = number
	} else if s.MessagingServiceSID == "" {
		return "", integrations.Refuse("from", "Enter the number clients text.")
	}
	if s.AuthToken == "" && s.AccountSID == current.AccountSID {
		s.AuthToken = current.AuthToken
	}
	if s.AuthToken == "" {
		return "", integrations.Refuse("auth_token", "Enter the account's auth token.")
	}
	if err := CheckTextSettings(ctx, s); err != nil {
		return "", integrations.Refuse("account_sid", "Twilio didn't accept these, so nothing was saved: "+err.Error())
	}
	if err := pointAtTradehall(ctx, s, textWebhookURL(ctx)); err != nil {
		return "", integrations.Refuse("from", "The account works, but Tradehall couldn't set up incoming texts, so nothing was saved: "+err.Error())
	}
	if err := SaveTextSettings(ctx, s); err != nil {
		return "", err
	}

	return "Twilio is connected. Texts to the number now open tickets.", nil
}

type twilioNumber struct {
	SID       string `json:"sid"`
	SmsURL    string `json:"sms_url"`
	SmsMethod string `json:"sms_method"`
}

// findNumber looks up the account's number, so its webhook can be set.
func findNumber(ctx context.Context, s TextSettings) (twilioNumber, error) {
	found, err := twilioCall[struct {
		Numbers []twilioNumber `json:"incoming_phone_numbers"`
	}](ctx, s, http.MethodGet, "/Accounts/"+url.PathEscape(s.AccountSID)+"/IncomingPhoneNumbers.json", url.Values{"PhoneNumber": {s.From}})
	if err != nil {
		return twilioNumber{}, err
	}
	if len(found.Numbers) == 0 {
		return twilioNumber{}, fmt.Errorf("%s isn't a number on this Twilio account", models.FormatPhone(s.From))
	}

	return found.Numbers[0], nil
}

// pointAtTradehall sends the number's incoming texts, and the messaging service's when there is
// one, to target. An empty target clears them.
func pointAtTradehall(ctx context.Context, s TextSettings, target string) error {
	method := "POST"
	if s.From != "" {
		number, err := findNumber(ctx, s)
		if err != nil {
			return err
		}
		path := "/Accounts/" + url.PathEscape(s.AccountSID) + "/IncomingPhoneNumbers/" + url.PathEscape(number.SID) + ".json"
		if _, err := twilioCall[twilioNumber](ctx, s, http.MethodPost, path, url.Values{"SmsUrl": {target}, "SmsMethod": {method}}); err != nil {
			return err
		}
	}
	if s.MessagingServiceSID != "" {
		service := twilioMessagingAPI + "/Services/" + url.PathEscape(s.MessagingServiceSID)
		if _, err := twilioRequest[map[string]any](ctx, s, http.MethodPost, service, url.Values{"InboundRequestUrl": {target}, "InboundMethod": {method}}); err != nil {
			return err
		}
	}

	return nil
}

func testTwilio(ctx context.Context, input string) (string, error) {
	s, err := CurrentTextSettings(ctx)
	if err != nil {
		return "", err
	}
	if !s.Ready() {
		return "", errors.New("Twilio isn't connected")
	}
	if err := CheckTextSettings(ctx, s); err != nil {
		return "", err
	}
	message := "Twilio accepted the account."
	if s.From != "" {
		number, err := findNumber(ctx, s)
		if err != nil {
			return "", err
		}
		if number.SmsURL != textWebhookURL(ctx) && s.MessagingServiceSID == "" {
			return "", fmt.Errorf("the number's incoming texts go to %q, not Tradehall; connect again to fix it", number.SmsURL)
		}
		message = "Twilio accepted the account, and the number's incoming texts come to Tradehall."
	}
	if input == "" {
		return message, nil
	}

	to, ok := models.PhoneNumber(input)
	if !ok {
		return "", integrations.Refuse("to", "Enter a phone number with its area code.")
	}
	if servicesOf(ctx).demo {
		return "", integrations.Refuse("to", "The demo doesn't send texts.")
	}
	if _, err := sendTwilio(ctx, s, to, "This is a test text from Tradehall. Clients can text this number to open a ticket."); err != nil {
		return "", integrations.Refuse("to", "The test text didn't send: "+err.Error())
	}

	return "Twilio took the test text for " + models.FormatPhone(to) + ". If it doesn't arrive, check the number's A2P 10DLC registration.", nil
}

func disconnectTwilio(ctx context.Context) (string, error) {
	s, err := CurrentTextSettings(ctx)
	if err != nil {
		return "", err
	}
	if s.FromEnv {
		return "", integrations.ErrFromEnv
	}

	note := ""
	if s.Ready() && s.From != "" {
		if number, err := findNumber(ctx, s); err == nil && number.SmsURL == textWebhookURL(ctx) {
			if err := pointAtTradehall(ctx, TextSettings{AccountSID: s.AccountSID, AuthToken: s.AuthToken, From: s.From}, ""); err != nil {
				note = " Clear the number's incoming message webhook in Twilio yourself: " + err.Error()
			}
		}
	}
	if err := forgetTextSettings(ctx); err != nil {
		return "", err
	}

	return "Twilio is disconnected. Texts to the number no longer reach Tradehall." + note, nil
}

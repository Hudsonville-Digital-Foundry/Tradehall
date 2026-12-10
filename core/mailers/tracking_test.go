package mailers

import (
	"encoding/json"
	"testing"
)

func TestSendGridHosts(t *testing.T) {
	for host, want := range map[string]bool{
		"smtp.sendgrid.net":  true,
		"SMTP.SendGrid.net.": true,
		"sendgrid.net":       true,
		"smtp.mailgun.org":   false,
		"notsendgrid.net":    false,
		"":                   false,
	} {
		if got := sendGridHost(host); got != want {
			t.Errorf("sendGridHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestSMTPAPICarriesTagsAndTracking(t *testing.T) {
	header := smtpAPI(&plan{opens: true, tags: map[string]string{recordTag: "invoice", messageTag: "abc"}})
	var got struct {
		UniqueArgs map[string]string `json:"unique_args"`
		Filters    map[string]struct {
			Settings map[string]int `json:"settings"`
		} `json:"filters"`
	}
	if err := json.Unmarshal([]byte(header), &got); err != nil {
		t.Fatal(err)
	}
	if got.UniqueArgs[recordTag] != "invoice" || got.UniqueArgs[messageTag] != "abc" ||
		got.Filters["opentrack"].Settings["enable"] != 1 || got.Filters["clicktrack"].Settings["enable"] != 0 {
		t.Errorf("X-SMTPAPI %s", header)
	}

	// A sign-in email over SMTP only turns click tracking off.
	if header := smtpAPI(&plan{}); json.Unmarshal([]byte(header), &got) != nil || got.Filters["clicktrack"].Settings["enable"] != 0 {
		t.Errorf("X-SMTPAPI %s", header)
	}
}

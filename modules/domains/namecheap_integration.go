package domains

import (
	"context"
	"errors"
	"fmt"
	"net"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/integrations"
	stored "tradehall/core/settings"
)

func namecheapIntegration() integrations.Integration {
	return integrations.Integration{
		Key:        "namecheap",
		Name:       "Namecheap",
		Summary:    "Sync domains registered at Namecheap into Domains: expiry dates, auto-renew, and each TLD's renewal price for billing.",
		Icon:       "globe",
		Permission: ManagePermission,
		Guide: []string{
			"Namecheap only turns API access on for accounts with 20 or more domains, $50 or more in account balance, or $50 or more spent in the last two years. Ask Namecheap support if yours doesn't qualify yet.",
			"In Namecheap, open Profile › Tools › Business & Dev Tools › Namecheap API Access, turn it on, and copy the API key.",
			"On the same page, whitelist this server's public IPv4 address. Leave the address below empty and Tradehall fills in the one it reaches Namecheap from.",
			"Paste your Namecheap user name and API key here. Tradehall reads your domain list to check them before saving, then syncs every six hours. It never renews, buys, or changes anything at Namecheap.",
		},
		DocsURL: "https://hudsonville-digital-foundry.github.io/tradehall/docs/domains/#connecting-namecheap",
		Fields: []integrations.Field{
			{Key: "username", Label: "Namecheap user name", Kind: integrations.Text, Hint: "The name you sign in to Namecheap with."},
			{Key: "api_key", Label: "API key", Kind: integrations.Secret, Hint: "From Namecheap API Access. Stored encrypted."},
			{Key: "client_ip", Label: "This server's IP address", Kind: integrations.Text, Optional: true, Placeholder: "203.0.113.10", Hint: "The IPv4 address whitelisted at Namecheap. Leave empty to detect it."},
			{Key: "api_user", Label: "API user", Kind: integrations.Text, Optional: true, Hint: "Only when the API key belongs to a different user than the account, such as a reseller's."},
			{Key: "sandbox", Label: "Use Namecheap's sandbox", Kind: integrations.Checkbox, Optional: true, Hint: "For testing with a sandbox.namecheap.com account."},
		},
		Status:     namecheapStatus,
		Connect:    connectNamecheap,
		Test:       testNamecheap,
		Disconnect: disconnectNamecheap,
	}
}

func namecheapStatus(ctx context.Context) (integrations.Status, error) {
	saved, err := savedNamecheap(ctx)
	if err != nil {
		return integrations.Status{}, err
	}
	result := integrations.Status{
		Connected: saved.ready(),
		Values: integrations.Values{
			"username": saved.Username, "api_user": saved.APIUser, "client_ip": saved.ClientIP, "sandbox": boolValue(saved.Sandbox),
		},
		Saved: map[string]bool{"api_key": saved.APIKey != ""},
	}
	if !result.Connected {
		return result, nil
	}
	result.Account = saved.Username + " (key " + integrations.Hint(saved.APIKey) + ")"
	if saved.Sandbox {
		result.Account += ", sandbox"
	}
	count, err := model.Query[Domain]().WhereEq("registrar", string(Namecheap)).Count(ctx)
	if err != nil {
		return result, err
	}
	result.Facts = []integrations.Fact{
		{Label: "Whitelisted address", Value: saved.ClientIP},
		{Label: "Domains", Value: plural(int(count), "domain")},
	}
	last, err := model.Query[NamecheapSync]().OrderByDesc("id").First(ctx)
	switch {
	case err == nil && last.FinishedAt != nil:
		fact := "Succeeded " + last.FinishedAt.Format("Jan 2, 3:04 PM")
		if last.Status == Failed && last.Error != nil {
			fact = "Failed: " + *last.Error
		}
		result.Facts = append(result.Facts, integrations.Fact{Label: "Last sync", Value: fact})
	case err != nil && !db.IsNotFound(err):
		return result, err
	}

	return result, nil
}

func connectNamecheap(ctx context.Context, values integrations.Values) (string, error) {
	c := namecheapConnection{
		Username: values.Get("username"), APIUser: values.Get("api_user"), APIKey: values.Get("api_key"),
		ClientIP: values.Get("client_ip"), Sandbox: values.Bool("sandbox"),
	}
	if c.APIKey == "" {
		// Changing the other fields keeps the saved key.
		saved, err := savedNamecheap(ctx)
		if err != nil {
			return "", err
		}
		c.APIKey = saved.APIKey
	}
	if c.Username == "" {
		return "", integrations.Refuse("username", "Enter your Namecheap user name.")
	}
	if c.APIKey == "" {
		return "", integrations.Refuse("api_key", "Paste the API key from Namecheap API Access.")
	}
	if c.ClientIP == "" {
		ip, err := publicIP(ctx)
		if err != nil {
			return "", integrations.Refuse("client_ip", "Tradehall "+err.Error()+".")
		}
		c.ClientIP = ip
	} else if ip := net.ParseIP(c.ClientIP); ip == nil || ip.To4() == nil {
		return "", integrations.Refuse("client_ip", "Enter an IPv4 address, such as 203.0.113.10. Namecheap's whitelist takes only IPv4.")
	}

	listed, err := listNamecheap(ctx, c)
	if err != nil {
		var refused *NamecheapError
		switch {
		case errors.As(err, &refused) && refused.whitelist():
			return "", integrations.Refuse("client_ip", fmt.Sprintf(
				"Namecheap refused requests from %s, so nothing was saved. Whitelist that address under Namecheap API Access, then connect again.", c.ClientIP))
		case errors.As(err, &refused) && refused.key():
			return "", integrations.Refuse("api_key", "Namecheap didn't accept the user name and key, so nothing was saved: "+refused.Message+
				". Check that API access is on for the account.")
		case errors.As(err, &refused):
			return "", integrations.Refuse("username", err.Error()+". Nothing was saved.")
		}
		return "", integrations.Refuse("username", "Couldn't reach Namecheap, so nothing was saved: "+err.Error())
	}
	if err := saveNamecheap(ctx, c); err != nil {
		return "", err
	}
	if _, err := QueueNamecheap(ctx, "connected", nil); err != nil {
		return "", err
	}

	return fmt.Sprintf("Namecheap is connected and lists %s. They're syncing into Domains now.", plural(len(listed), "domain")), nil
}

func testNamecheap(ctx context.Context, _ string) (string, error) {
	listed, err := listNamecheap(ctx, currentNamecheap(ctx))
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("Namecheap answered with %s.", plural(len(listed), "domain")), nil
}

func disconnectNamecheap(ctx context.Context) (string, error) {
	if err := stored.Forget(ctx, namecheapKey); err != nil {
		return "", err
	}

	return "Namecheap is disconnected. Its domains stay in Domains but stop syncing. Turn off API access in Namecheap if you won't use it.", nil
}

func boolValue(b bool) string {
	if b {
		return "true"
	}

	return ""
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", n, noun)
}

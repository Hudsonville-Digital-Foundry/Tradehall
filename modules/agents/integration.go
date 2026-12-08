package agents

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/httpclient"

	"tradehall/core/integrations"
	"tradehall/core/settings"
)

const (
	keySetting = "agents.anthropic"
	modelsURL  = "https://api.anthropic.com/v1/models?limit=1"
)

type storedKey struct {
	APIKey string `json:"api_key"`
}

// apiKey is the Claude API key in use: ANTHROPIC_API_KEY when set, otherwise the one Settings >
// Integrations saved. A saved key that no longer decrypts counts as none.
func apiKey(ctx context.Context) string {
	if env := servicesOf(ctx).apiKey; env != "" {
		return env
	}
	key, err := savedKey(ctx)
	if err != nil {
		slog.WarnContext(ctx, "agents: ignoring the saved Claude API key", "error", err)
	}

	return key
}

func savedKey(ctx context.Context) (string, error) {
	saved, ok, err := settings.Get[storedKey](ctx, keySetting)
	if err != nil || !ok || saved.APIKey == "" {
		return "", err
	}
	key, err := crypt.DecryptString(ctx, saved.APIKey)
	if err != nil {
		return "", fmt.Errorf("the saved Claude API key no longer decrypts (was APP_KEY changed?): %w", err)
	}

	return key, nil
}

func (*Agents) Integrations() []integrations.Integration {
	return []integrations.Integration{{
		Key:        "anthropic",
		Name:       "Claude",
		Summary:    "Agents, the chat assistant, and automation drafts run on Anthropic's Claude API.",
		Icon:       "bot",
		Permission: Permission,
		EnvVar:     "ANTHROPIC_API_KEY",
		Guide: []string{
			"In the Claude Console (platform.claude.com), open API keys and create a key for Tradehall.",
			"Set a monthly spend limit under Limits, since agents bill per use.",
			"Paste the key here. Tradehall checks it before saving.",
		},
		DocsURL: "https://github.com/Hudsonville-Digital-Foundry/tradehall/blob/main/docs/ai-and-mcp.md",
		Fields: []integrations.Field{
			{Key: "api_key", Label: "API key", Kind: integrations.Secret, Placeholder: "sk-ant-…", Hint: "Starts with sk-ant-."},
		},
		Status:     claudeStatus,
		Connect:    connectClaude,
		Test:       testClaude,
		Disconnect: disconnectClaude,
	}}
}

func claudeStatus(ctx context.Context) (integrations.Status, error) {
	if servicesOf(ctx).apiKey != "" {
		return integrations.Status{Connected: true, FromEnv: true, Account: "ANTHROPIC_API_KEY"}, nil
	}
	key, err := savedKey(ctx)
	if err != nil {
		return integrations.Status{}, err
	}
	status := integrations.Status{Connected: key != "", Saved: map[string]bool{"api_key": key != ""}}
	if key != "" {
		status.Account = "API key " + integrations.Hint(key)
	}

	return status, nil
}

func connectClaude(ctx context.Context, values integrations.Values) (string, error) {
	if servicesOf(ctx).apiKey != "" {
		return "", integrations.ErrFromEnv
	}
	key := values.Get("api_key")
	if key == "" {
		return "", integrations.Refuse("api_key", "Paste a Claude API key.")
	}
	if err := checkKey(ctx, key); err != nil {
		return "", integrations.Refuse("api_key", "Anthropic didn't accept the key, so nothing was saved: "+err.Error())
	}
	sealed, err := crypt.EncryptString(ctx, key)
	if err != nil {
		return "", err
	}
	if err := settings.Put(ctx, keySetting, storedKey{APIKey: sealed}); err != nil {
		return "", err
	}

	return "Claude is connected. Agents can run.", nil
}

func testClaude(ctx context.Context, _ string) (string, error) {
	key := apiKey(ctx)
	if key == "" {
		return "", errors.New("Claude isn't connected")
	}
	if err := checkKey(ctx, key); err != nil {
		return "", err
	}

	return "The Claude API accepted the key.", nil
}

func disconnectClaude(ctx context.Context) (string, error) {
	if servicesOf(ctx).apiKey != "" {
		return "", integrations.ErrFromEnv
	}
	if err := settings.Forget(ctx, keySetting); err != nil {
		return "", err
	}

	return "Claude is disconnected. Agents stop until you connect it again. Revoke the key in the Claude Console if you won't use it.", nil
}

// checkKey lists one model, which any working key may do and which costs nothing.
func checkKey(ctx context.Context, key string) error {
	response, err := httpclient.Header("x-api-key", key).
		Header("anthropic-version", apiVersion).
		Timeout(15*time.Second).
		Get(ctx, modelsURL)
	if err != nil {
		return fmt.Errorf("couldn't reach the Claude API: %w", err)
	}
	if response.Status == http.StatusUnauthorized || response.Status == http.StatusForbidden {
		return errors.New("the key is wrong or was revoked")
	}
	if !response.Successful() {
		return fmt.Errorf("the Claude API answered %d", response.Status)
	}

	return nil
}

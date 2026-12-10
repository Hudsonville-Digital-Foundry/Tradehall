package agents

// A small client for the Claude Messages API. It goes through Laravel's HTTP client, which lets
// tests fake Claude with httpclienttest.

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/httpclient"

	"tradehall/core/tools"
)

const (
	messagesURL  = "https://api.anthropic.com/v1/messages"
	apiVersion   = "2026-10-21"
	fallbackBeta = "server-side-fallback-2026-07-01"
	DefaultModel = "claude-opus-5-5"
)

// fallbackModels accept fallbacks: "default", which re-runs a declined request on a model the API
// picks instead of failing the run.
var fallbackModels = []string{"claude-opus-5-5", "claude-opus-5", "claude-sonnet-5-5", "claude-fable-5-2", "claude-fable-5-1"}

var (
	Models  = []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"}
	Efforts = []string{"low", "medium", "high"}
)

type claudeRequest struct {
	Model    string
	Effort   string
	System   string
	Tools    []map[string]any
	Messages []jsontext.Value
}

// claudeMessage is the part of a Messages API response a run reads.
type claudeMessage struct {
	Model      string           `json:"model"`
	Content    []jsontext.Value `json:"content"`
	StopReason string           `json:"stop_reason"`
	Usage      struct {
		InputTokens              int `json:"input_tokens"`
		OutputTokens             int `json:"output_tokens"`
		CacheReadInputTokens     int `json:"cache_read_input_tokens"`
		CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	} `json:"usage"`
}

type block struct {
	Type  string         `json:"type"`
	Text  string         `json:"text"`
	ID    jsontext.Value `json:"id"`
	Name  string         `json:"name"`
	Input jsontext.Value `json:"input"`
}

// createMessage sends one turn. A refusal from the API comes back as a failure message, so the run
// can record it; err is for Tradehall's own errors.
func createMessage(ctx context.Context, request claudeRequest) (message claudeMessage, failure string, err error) {
	key := apiKey(ctx)
	if key == "" {
		return message, "Claude isn't connected, so agents can't run. Connect it under Settings > Integrations.", nil
	}

	body := map[string]any{
		"model":         request.Model,
		"max_tokens":    16000,
		"system":        request.System,
		"tools":         request.Tools,
		"messages":      request.Messages,
		"output_config": map[string]any{"effort": request.Effort},
		"cache_control": map[string]any{"type": "ephemeral"},
	}
	client := httpclient.Header("x-api-key", key).
		Header("anthropic-version", apiVersion).
		Timeout(5 * time.Minute)
	if slices.Contains(fallbackModels, request.Model) {
		body["fallbacks"] = "default"
		client = client.Header("anthropic-beta", fallbackBeta)
	}

	response, err := client.JSON(body).Post(ctx, messagesURL)
	if err != nil {
		return message, "Couldn't reach the Claude API: " + err.Error(), nil
	}

	if !response.Successful() {
		problem, _ := response.JSON[struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}]()
		details := problem.Error.Message
		if details == "" {
			details = "no details"
		}

		return message, fmt.Sprintf("The Claude API answered %d: %s", response.Status, details), nil
	}

	message, err = response.JSON[claudeMessage]()
	if err != nil {
		return message, "The Claude API sent a response Tradehall couldn't read.", nil
	}

	return message, "", nil
}

// toolDefinition is the definition Claude receives for a Tradehall tool.
func toolDefinition(tool tools.Tool) map[string]any {
	return map[string]any{"name": tool.Name, "description": tool.Description, "input_schema": tool.Schema}
}

func blocksOf(message claudeMessage) []block {
	blocks := []block{}
	for _, raw := range message.Content {
		var b block
		if err := jsonUnmarshal(raw, &b); err == nil {
			blocks = append(blocks, b)
		}
	}

	return blocks
}

func textOf(message claudeMessage) string {
	texts := []string{}
	for _, b := range blocksOf(message) {
		if b.Type == "text" {
			texts = append(texts, b.Text)
		}
	}

	return strings.Join(texts, "\n\n")
}

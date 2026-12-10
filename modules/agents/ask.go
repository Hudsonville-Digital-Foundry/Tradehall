package agents

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/httpclient"

	"tradehall/core"
)

// AskModel is what core.Question uses when it names no model. Quick questions, such as whether a
// text is spam, are simple, so they go to the cheapest model.
const AskModel = "claude-haiku-5-5"

// CanAsk says whether Claude is connected.
func (*Agents) CanAsk(ctx context.Context) bool { return configured(ctx) }

// Ask makes agents core's Assistant: one Messages API turn whose answer follows the question's
// JSON schema. It has no tools and keeps no run, since the caller waits on the answer.
func (*Agents) Ask(ctx context.Context, q core.Question) ([]byte, error) {
	key := apiKey(ctx)
	if key == "" {
		return nil, core.ErrNoAssistant
	}
	if q.Model == "" {
		q.Model = AskModel
	}
	if blocked, err := allowed(ctx, nil); err != nil || blocked != "" {
		if err != nil {
			return nil, err
		}
		return nil, ErrBudgetSpent
	}
	purpose := q.Purpose
	if purpose == "" {
		purpose = "Quick question"
	}
	if q.Effort == "" {
		q.Effort = "low"
	}
	if q.Timeout == 0 {
		q.Timeout = 30 * time.Second
	}

	messages := make([]map[string]any, 0, len(q.Turns))
	for _, turn := range q.Turns {
		messages = append(messages, map[string]any{"role": turn.Role, "content": turn.Text})
	}
	body := map[string]any{
		"model":      q.Model,
		"max_tokens": 4000,
		"system":     q.System,
		"messages":   messages,
		"output_config": map[string]any{
			"effort": q.Effort,
			"format": map[string]any{"type": "json_schema", "schema": q.Schema},
		},
	}
	client := httpclient.Header("x-api-key", key).Header("anthropic-version", apiVersion).Timeout(q.Timeout)
	if slices.Contains(fallbackModels, q.Model) {
		body["fallbacks"] = "default"
		client = client.Header("anthropic-beta", fallbackBeta)
	}

	response, err := client.JSON(body).Post(ctx, messagesURL)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach the Claude API: %w", err)
	}
	if !response.Successful() {
		return nil, fmt.Errorf("the Claude API answered %d", response.Status)
	}
	message, err := response.JSON[claudeMessage]()
	if err != nil {
		return nil, err
	}
	if err := record(ctx, spend{Purpose: purpose, Model: q.Model}, message); err != nil {
		return nil, err
	}
	switch message.StopReason {
	case "refusal":
		return nil, errors.New("Claude declined to answer")
	case "max_tokens":
		return nil, errors.New("Claude's answer was cut off")
	}
	answer := textOf(message)
	if answer == "" {
		return nil, errors.New("Claude sent an empty answer")
	}

	return []byte(answer), nil
}

package agents

import (
	"context"
	"fmt"
	"unicode"
	"unicode/utf8"

	"tradehall/core/notify"
	"tradehall/core/tools"
)

// approvalKind notifies people who approve agents' actions that one is waiting.
const approvalKind = "agents.approval_needed"

func (*Agents) Notifications() []notify.Kind {
	return []notify.Kind{{Key: approvalKind, Label: "An agent asks for approval", Permission: Permission}}
}

func notifyApproval(ctx context.Context, agent Agent, tool tools.Tool, run AgentRun) error {
	return notify.Send(ctx, notify.Note{
		Kind:     approvalKind,
		Title:    agent.Name + " needs your OK",
		Body:     fmt.Sprintf("It wants to %s. Nothing happens until someone approves it.", lowerFirst(tool.Title)),
		Path:     fmt.Sprintf("/agent-runs/%d", run.ID),
		ClientID: run.ClientID,
	})
}

func lowerFirst(text string) string {
	if text == "" {
		return "use a tool"
	}

	first, size := utf8.DecodeRuneInString(text)

	return string(unicode.ToLower(first)) + text[size:]
}

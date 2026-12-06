package chat

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/models"
	"tradehall/modules/agents"
)

// contextMessages is how many of a thread's latest messages an agent reads.
const contextMessages = 40

// respond starts each agent the message is addressed to, unless it is already answering the
// thread: it picks the message up when it finishes.
func respond(ctx context.Context, thread Thread, message Message) error {
	members, err := agentMembers(ctx, thread.ID)
	if err != nil || len(members) == 0 {
		return err
	}
	if message.UserID == nil || slices.ContainsFunc(members, func(agent agents.Agent) bool { return agent.UserID == *message.UserID }) {
		return nil
	}

	for _, agent := range members {
		if !addressedTo(thread, message, agent) {
			continue
		}
		busy, err := model.Query[Reply]().WhereEq("thread_id", thread.ID).WhereEq("agent_id", agent.ID).
			WhereEq("done", false).Exists(ctx)
		if err != nil {
			return err
		}
		if busy {
			continue
		}
		if err := startReply(ctx, thread, agent, message); err != nil {
			return err
		}
	}

	return nil
}

// agentMembers are the thread's agents that may answer now.
func agentMembers(ctx context.Context, threadID int64) ([]agents.Agent, error) {
	options, err := Current(ctx)
	if err != nil || !options.Agents || !agentsInstalled(ctx) || !agents.Configured(ctx) {
		return nil, err
	}

	ids, err := db.Table("chat_members").WhereEq("thread_id", threadID).Pluck[int64](ctx, "user_id")
	if err != nil {
		return nil, err
	}
	found, err := agents.ForAccounts(ctx, ids)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(found, func(agent agents.Agent) bool { return !agent.Active }), nil
}

func agentsInstalled(ctx context.Context) bool {
	return slices.ContainsFunc(core.RegistryFrom(ctx).Modules(), func(module core.Module) bool {
		return module.Manifest().ID == "agents"
	})
}

// addressedTo: an agent answers when mentioned, and in the thread it was started with, answers
// every message that doesn't mention only other people.
func addressedTo(thread Thread, message Message, agent agents.Agent) bool {
	if message.Kind != Said {
		return false
	}
	if slices.Contains(message.Mentions.V, agent.UserID) {
		return true
	}

	return thread.AgentUserID != nil && *thread.AgentUserID == agent.UserID && len(message.Mentions.V) == 0
}

func startReply(ctx context.Context, thread Thread, agent agents.Agent, through Message) error {
	input, err := transcript(ctx, thread, agent, through)
	if err != nil {
		return err
	}

	_, err = agents.StartChat(ctx, agent, input, through.UserID, func(run agents.AgentRun) error {
		reply := Reply{ThreadID: thread.ID, AgentID: agent.ID, AgentRunID: &run.ID, ThroughMessageID: through.ID}
		if err := model.Create(ctx, &reply); err != nil {
			return err
		}

		return touch(ctx, thread.ID)
	})

	return err
}

// transcript is the task an agent gets: who is in the thread and its latest messages.
func transcript(ctx context.Context, thread Thread, agent agents.Agent, through Message) (string, error) {
	members, err := membersOf(ctx, thread.ID)
	if err != nil {
		return "", err
	}
	messages, err := model.Query[Message]().WhereEq("thread_id", thread.ID).Where("id", "<=", through.ID).
		OrderByDesc("id").Limit(contextMessages).Get(ctx)
	if err != nil {
		return "", err
	}
	slices.Reverse(messages)

	names := map[int64]string{}
	others := []string{}
	for _, member := range members {
		names[member.UserID] = member.User.Name
		if member.UserID != agent.UserID {
			others = append(others, member.User.Name)
		}
	}

	actionIDs := []int64{}
	for _, message := range messages {
		if message.AgentActionID != nil {
			actionIDs = append(actionIDs, *message.AgentActionID)
		}
	}
	actions, err := agents.ActionsByID(ctx, actionIDs)
	if err != nil {
		return "", err
	}

	title := "a chat thread"
	if thread.Title != nil {
		title = fmt.Sprintf("the chat thread %q", *thread.Title)
	}

	var text strings.Builder
	fmt.Fprintf(&text, "You are in %s with %s. People mention you as @%s.\n\nThe latest messages, oldest first:\n\n",
		title, list(others), agent.Name)
	for _, message := range messages {
		at := message.CreatedAt.UTC().Format("Jan 2 15:04 UTC")
		switch message.Kind {
		case Notice:
			fmt.Fprintf(&text, "[%s] (%s)\n", at, message.Body)
		case Approval:
			fmt.Fprintf(&text, "[%s] (%s)\n", at, approvalLine(ctx, message, actions, names))
		default:
			fmt.Fprintf(&text, "[%s] %s: %s\n", at, nameOf(names, message.UserID), message.Body)
		}
	}
	fmt.Fprintf(&text, "\nAnswer %s's latest message to you, from %s.", nameOf(names, through.UserID),
		through.CreatedAt.UTC().Format("Jan 2 15:04 UTC"))

	return text.String(), nil
}

func approvalLine(ctx context.Context, message Message, actions []agents.AgentAction, names map[int64]string) string {
	i := slices.IndexFunc(actions, func(action agents.AgentAction) bool { return action.ID == *message.AgentActionID })
	if i < 0 {
		return "an approval request that no longer exists"
	}
	action := actions[i]

	decider := "someone"
	if action.DecidedBy != nil {
		decider = nameOf(names, action.DecidedBy)
		if decider == "someone" {
			if person, err := model.Find[models.User](ctx, *action.DecidedBy); err == nil {
				decider = person.Name
			}
		}
	}

	switch action.Status {
	case agents.Pending:
		return fmt.Sprintf("%s asked to use %s, waiting for approval", nameOf(names, message.UserID), action.Tool)
	case agents.Rejected:
		return fmt.Sprintf("%s declined %s's request to use %s", decider, nameOf(names, message.UserID), action.Tool)
	case agents.ActionFailed:
		return fmt.Sprintf("%s approved %s, but it failed", decider, action.Tool)
	}

	return fmt.Sprintf("%s approved %s, and it was done", decider, action.Tool)
}

func nameOf(names map[int64]string, id *int64) string {
	if id == nil {
		return "someone"
	}
	if name, ok := names[*id]; ok {
		return name
	}

	return "someone"
}

// postAgentReply posts what an agent said when its chat run finishes, then has it answer any
// message addressed to it that arrived while it worked.
func postAgentReply(ctx context.Context, finished agents.RunFinished) error {
	reply, ok, err := replyFor(ctx, finished.Run)
	if err != nil || !ok {
		return err
	}
	agent, err := model.Find[agents.Agent](ctx, reply.AgentID)
	if err != nil {
		return err
	}

	run := finished.Run
	switch {
	case run.Status == agents.Completed && run.Output != nil && strings.TrimSpace(*run.Output) != "":
		_, err = add(ctx, reply.ThreadID, &agent.UserID, Said, *run.Output, nil, nil)
	case run.Status == agents.RunFailed:
		problem := "something went wrong"
		if run.Error != nil {
			problem = *run.Error
		}
		_, err = add(ctx, reply.ThreadID, nil, Notice, fmt.Sprintf("%s couldn't answer: %s", agent.Name, problem), nil, nil)
	}
	if err != nil {
		return err
	}

	if _, err := model.Query[Reply]().WhereEq("id", reply.ID).Update(ctx, db.Values{"done": true}); err != nil {
		return err
	}
	if err := touch(ctx, reply.ThreadID); err != nil {
		return err
	}

	return answerWaiting(ctx, reply, agent)
}

func answerWaiting(ctx context.Context, reply Reply, agent agents.Agent) error {
	thread, err := model.Find[Thread](ctx, reply.ThreadID)
	if err != nil {
		return err
	}
	if member, err := model.Query[Member]().WhereEq("thread_id", thread.ID).WhereEq("user_id", agent.UserID).Exists(ctx); err != nil || !member {
		return err
	}
	others, err := agentMembers(ctx, thread.ID)
	if err != nil || !slices.ContainsFunc(others, func(other agents.Agent) bool { return other.ID == agent.ID }) {
		return err
	}

	since, err := model.Query[Message]().WhereEq("thread_id", thread.ID).Where("id", ">", reply.ThroughMessageID).
		WhereEq("kind", Said).OrderByDesc("id").Get(ctx)
	if err != nil {
		return err
	}
	for _, message := range since {
		if message.UserID == nil || slices.ContainsFunc(others, func(other agents.Agent) bool { return other.UserID == *message.UserID }) {
			continue
		}
		if addressedTo(thread, message, agent) {
			return startReply(ctx, thread, agent, message)
		}
	}

	return nil
}

// postApprovalRequests shows an agent's paused requests in its thread, with what it said about
// them.
func postApprovalRequests(ctx context.Context, requested agents.ActionsRequested) error {
	reply, ok, err := replyFor(ctx, requested.Run)
	if err != nil || !ok {
		return err
	}
	agent, err := model.Find[agents.Agent](ctx, reply.AgentID)
	if err != nil {
		return err
	}

	if note := strings.TrimSpace(requested.Note); note != "" {
		if _, err := add(ctx, reply.ThreadID, &agent.UserID, Said, note, nil, nil); err != nil {
			return err
		}
	}
	registry := core.RegistryFrom(ctx)
	for _, action := range requested.Actions {
		title := action.Tool
		if tool, ok := registry.Tool(action.Tool); ok {
			title = tool.Title
		}
		if _, err := add(ctx, reply.ThreadID, &agent.UserID, Approval, title, nil, &action.ID); err != nil {
			return err
		}
	}

	return nil
}

// touchDecidedApproval updates open copies of a thread when someone decides on a request in it,
// from the thread or from the agents page.
func touchDecidedApproval(ctx context.Context, decided agents.ActionDecided) error {
	threadIDs, err := db.Table("chat_messages").WhereEq("agent_action_id", decided.Action.ID).Pluck[int64](ctx, "thread_id")
	if err != nil {
		return err
	}
	for _, id := range threadIDs {
		if err := touch(ctx, id); err != nil {
			return err
		}
	}

	return nil
}

func replyFor(ctx context.Context, run agents.AgentRun) (Reply, bool, error) {
	if run.Trigger != agents.Chat {
		return Reply{}, false, nil
	}
	reply, err := model.Query[Reply]().WhereEq("agent_run_id", run.ID).First(ctx)
	if db.IsNotFound(err) {
		return reply, false, nil
	}

	return reply, err == nil, err
}

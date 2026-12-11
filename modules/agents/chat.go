package agents

import (
	"context"
	"encoding/json/jsontext"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"tradehall/core"
	"tradehall/core/models"
)

// RunFinished fires when a run completes or fails.
type RunFinished struct {
	Run AgentRun
}

// ActionsRequested fires when a chat run pauses for approval. Note is any text the agent wrote in
// the same turn, such as why it wants to make the change.
type ActionsRequested struct {
	Run     AgentRun
	Actions []AgentAction
	Note    string
}

// ActionDecided fires when a person approves or rejects an action.
type ActionDecided struct {
	Action AgentAction
}

// StartChat starts a run that answers people in a chat. link runs after the run is recorded and
// before it is queued, so the caller can tie the run to its thread before it can finish.
func StartChat(ctx context.Context, agent Agent, input string, startedBy *int64, link func(AgentRun) error) (AgentRun, error) {
	run := AgentRun{
		AgentID:    agent.ID,
		Trigger:    Chat,
		StartedBy:  startedBy,
		Input:      input,
		Transcript: db.NewJSON([]jsontext.Value{}),
	}
	if err := model.Create(ctx, &run); err != nil {
		return run, err
	}
	if err := link(run); err != nil {
		return run, err
	}

	_, err := queue.Dispatch(ctx, RunAgent{RunID: run.ID})

	return run, err
}

// ForAccounts returns the agents that work as these staff accounts.
func ForAccounts(ctx context.Context, userIDs []int64) ([]Agent, error) {
	if len(userIDs) == 0 {
		return []Agent{}, nil
	}

	return model.Query[Agent]().WhereIn("user_id", userIDs).Get(ctx)
}

// Available returns the active agents people can bring into a chat.
func Available(ctx context.Context) ([]Agent, error) {
	if !configured(ctx) {
		return []Agent{}, nil
	}

	return model.Query[Agent]().WhereEq("active", true).OrderBy("name").Get(ctx)
}

func RunsByID(ctx context.Context, ids []int64) ([]AgentRun, error) {
	if len(ids) == 0 {
		return []AgentRun{}, nil
	}

	return model.Query[AgentRun]().WhereIn("id", ids).Get(ctx)
}

func ActionsByID(ctx context.Context, ids []int64) ([]AgentAction, error) {
	if len(ids) == 0 {
		return []AgentAction{}, nil
	}

	return model.Query[AgentAction]().WhereIn("id", ids).Get(ctx)
}

// CanDecide reports whether a person may approve or reject the action: anyone who sets up agents,
// or anyone who could use the tool themselves.
func CanDecide(ctx context.Context, user *models.User, action AgentAction) (bool, error) {
	if !user.IsStaff() || !user.IsActive() {
		return false, nil
	}
	if manages, err := user.Can(ctx, Permission); err != nil || manages {
		return manages, err
	}

	tool, ok := core.RegistryFrom(ctx).Tool(action.Tool)
	if !ok {
		return false, nil
	}
	if tool.Permission == "" {
		return true, nil
	}

	return user.Can(ctx, tool.Permission)
}

// pause leaves a chat run waiting for people to decide on the actions it asked for.
func pause(ctx context.Context, run *AgentRun, results []PendingResult, note string) error {
	err := model.Update(ctx, run, db.Values{"status": Waiting, "pending_results": db.NewJSON(results)})
	if err != nil {
		return err
	}

	ids := []int64{}
	for _, result := range results {
		if result.ActionID != nil {
			ids = append(ids, *result.ActionID)
		}
	}
	actions, err := model.Query[AgentAction]().WhereIn("id", ids).OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}
	paused, err := model.Find[AgentRun](ctx, run.ID)
	if err != nil {
		return err
	}

	return event.Dispatch(ctx, ActionsRequested{Run: paused, Actions: actions, Note: note})
}

func finished(ctx context.Context, runID int64) error {
	run, err := model.Find[AgentRun](ctx, runID)
	if err != nil {
		return err
	}

	return event.Dispatch(ctx, RunFinished{Run: run})
}

func decided(ctx context.Context, action AgentAction) error {
	if err := event.Dispatch(ctx, ActionDecided{Action: action}); err != nil {
		return err
	}

	return resume(ctx, action.AgentRunID)
}

// resume answers a waiting run's tool calls once every action it asked for is decided, and queues
// it to carry on.
func resume(ctx context.Context, runID int64) error {
	run, err := model.Find[AgentRun](ctx, runID)
	if err != nil {
		return err
	}
	if run.Status != Waiting || run.PendingResults == nil {
		return nil
	}

	results := run.PendingResults.V
	for i, result := range results {
		if result.ActionID == nil {
			continue
		}
		action, err := model.Find[AgentAction](ctx, *result.ActionID)
		if err != nil {
			return err
		}

		switch action.Status {
		case Pending:
			return nil
		case Rejected:
			results[i].Content = fmt.Sprintf("%s declined this action, so it did NOT happen. Don't try it again unless "+
				"someone asks.", deciderName(ctx, action))
		default:
			if action.Result != nil {
				results[i].Content = string(action.Result.V)
			}
			results[i].IsError = action.Status == ActionFailed
		}
	}

	transcript := append(run.Transcript.V, toolResults(results))
	resumed, err := model.Query[AgentRun]().WhereEq("id", run.ID).WhereEq("status", Waiting).
		Update(ctx, db.Values{"status": Queued, "transcript": db.NewJSON(transcript), "pending_results": nil})
	if err != nil || resumed == 0 {
		return err
	}
	if err := event.Dispatch(ctx, RunChanged{RunID: run.ID}); err != nil {
		return err
	}

	_, err = queue.Dispatch(ctx, RunAgent{RunID: run.ID})

	return err
}

func deciderName(ctx context.Context, action AgentAction) string {
	if action.DecidedBy != nil {
		if person, err := model.Find[models.User](ctx, *action.DecidedBy); err == nil {
			return person.Name
		}
	}

	return "A person"
}

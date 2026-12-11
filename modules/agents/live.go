package agents

import (
	"context"
	"fmt"

	"go.laravel.com/broadcast"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"tradehall/core/live"
	"tradehall/core/models"
)

var runsChannel = broadcast.Private("agents.runs")

// RunChanged is broadcast when a run starts, moves along, waits on a person, or finishes, and when
// someone decides on one of its requests, so the Agents pages and an open run reload.
type RunChanged struct {
	RunID int64 `json:"run_id"`
}

func (e RunChanged) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{runsChannel, runChannel(e.RunID)}
}

func (RunChanged) BroadcastNow() bool { return true }

func runChannel(id int64) broadcast.Channel {
	return broadcast.Private(fmt.Sprintf("agents.runs.%d", id))
}

func (*Agents) LiveChannels() []live.Channel {
	return []live.Channel{
		{Pattern: "agents.runs", Allow: mayManage},
		{Pattern: "agents.runs.{run}", Allow: mayManage},
	}
}

func mayManage(ctx context.Context, user *models.User, _ map[string]string) (bool, error) {
	if !user.IsStaff() {
		return false, nil
	}

	return user.Can(ctx, Permission)
}

func runCreated(ctx context.Context, e model.Created[AgentRun]) error {
	return event.Dispatch(ctx, RunChanged{RunID: e.Model.ID})
}

func runUpdated(ctx context.Context, e model.Updated[AgentRun]) error {
	return event.Dispatch(ctx, RunChanged{RunID: e.Model.ID})
}

func actionCreated(ctx context.Context, e model.Created[AgentAction]) error {
	return event.Dispatch(ctx, RunChanged{RunID: e.Model.AgentRunID})
}

func actionUpdated(ctx context.Context, e model.Updated[AgentAction]) error {
	return event.Dispatch(ctx, RunChanged{RunID: e.Model.AgentRunID})
}

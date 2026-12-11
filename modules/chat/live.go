package chat

import (
	"context"
	"fmt"
	"strconv"

	"go.laravel.com/broadcast"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"tradehall/core/live"
	"tradehall/core/models"
)

// ThreadChanged is broadcast when a thread gets a message, an agent starts or finishes work in it,
// or someone decides on a request in it. Open copies of the thread reload, and so do its members'
// thread lists and Chat badges.
type ThreadChanged struct {
	ThreadID  int64   `json:"thread_id"`
	MemberIDs []int64 `json:"-"`
}

func (e ThreadChanged) BroadcastOn() []broadcast.Channel {
	channels := []broadcast.Channel{threadChannel(e.ThreadID)}
	for _, id := range e.MemberIDs {
		channels = append(channels, userChannel(id))
	}

	return channels
}

func (ThreadChanged) BroadcastNow() bool { return true }

func threadChannel(id int64) broadcast.Channel {
	return broadcast.Private(fmt.Sprintf("chat.threads.%d", id))
}

func userChannel(id int64) broadcast.Channel {
	return broadcast.Private(fmt.Sprintf("chat.users.%d", id))
}

func (*Chat) LiveChannels() []live.Channel {
	return []live.Channel{
		{Pattern: "chat.threads.{thread}", Allow: func(ctx context.Context, user *models.User, params map[string]string) (bool, error) {
			if ok, err := mayChat(ctx, user); !ok || err != nil {
				return false, err
			}

			return model.Query[Member]().WhereEq("thread_id", params["thread"]).WhereEq("user_id", user.ID).Exists(ctx)
		}},
		{Pattern: "chat.users.{user}", Allow: func(ctx context.Context, user *models.User, params map[string]string) (bool, error) {
			if params["user"] != strconv.FormatInt(user.ID, 10) {
				return false, nil
			}

			return mayChat(ctx, user)
		}},
	}
}

// LiveNavigation keeps the Chat badge current as messages arrive.
func (*Chat) LiveNavigation(user *models.User) []live.Follow {
	return []live.Follow{{Channel: userChannel(user.ID), Event: ThreadChanged{}}}
}

func mayChat(ctx context.Context, user *models.User) (bool, error) {
	if !user.IsStaff() {
		return false, nil
	}

	return user.Can(ctx, UsePermission)
}

// changed tells open copies of the thread, and its members' lists, that something changed.
func changed(ctx context.Context, threadID int64) error {
	members, err := model.Query[Member]().WhereEq("thread_id", threadID).Pluck[int64](ctx, "user_id")
	if err != nil {
		return err
	}

	return event.Dispatch(ctx, ThreadChanged{ThreadID: threadID, MemberIDs: members})
}

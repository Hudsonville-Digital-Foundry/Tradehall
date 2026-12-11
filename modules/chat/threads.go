package chat

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
)

// NewThread is what a person starts a thread with.
type NewThread struct {
	Title string
	// Agent is the account of the agent the thread is with, if any.
	Agent *models.User
	Staff []models.User
	Body  string
}

// Start creates a thread with its starter and the people and agent they chose, and posts the
// first message.
func Start(ctx context.Context, by *models.User, start NewThread) (Thread, error) {
	thread := Thread{CreatedBy: &by.ID}
	if title := strings.TrimSpace(start.Title); title != "" {
		thread.Title = &title
	}
	if start.Agent != nil {
		thread.AgentUserID = &start.Agent.ID
	}

	ids := []int64{by.ID}
	for _, person := range start.Staff {
		ids = append(ids, person.ID)
	}
	if start.Agent != nil {
		ids = append(ids, start.Agent.ID)
	}

	err := db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Create(tx, &thread); err != nil {
			return err
		}
		for _, id := range uniq(ids) {
			if err := model.Create(tx, &Member{ThreadID: thread.ID, UserID: id}); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return thread, err
	}

	if _, err := Post(ctx, thread, by, start.Body); err != nil {
		return thread, err
	}

	return model.Find[Thread](ctx, thread.ID)
}

// Post adds a person's message to the thread and asks the agents it's addressed to to answer.
func Post(ctx context.Context, thread Thread, author *models.User, body string) (Message, error) {
	members, err := membersOf(ctx, thread.ID)
	if err != nil {
		return Message{}, err
	}

	message, err := add(ctx, thread.ID, &author.ID, Said, body, mentioned(body, members, author.ID), nil)
	if err != nil {
		return message, err
	}
	if err := markRead(ctx, thread.ID, author.ID, message.ID); err != nil {
		return message, err
	}

	return message, respond(ctx, thread, message)
}

// AddMembers adds people and agents to the thread and says so in it.
func AddMembers(ctx context.Context, thread Thread, by *models.User, people []models.User) error {
	members, err := membersOf(ctx, thread.ID)
	if err != nil {
		return err
	}

	added := []string{}
	for _, person := range people {
		if slices.ContainsFunc(members, func(member Member) bool { return member.UserID == person.ID }) {
			continue
		}
		if err := model.Create(ctx, &Member{ThreadID: thread.ID, UserID: person.ID}); err != nil {
			return err
		}
		added = append(added, person.Name)
	}
	if len(added) == 0 {
		return nil
	}

	_, err = add(ctx, thread.ID, nil, Notice, fmt.Sprintf("%s added %s.", by.Name, list(added)), nil, nil)

	return err
}

// Remove takes a member out of the thread and says so in it.
func Remove(ctx context.Context, thread Thread, by *models.User, member Member) error {
	if _, err := model.Query[Member]().WhereEq("id", member.ID).Delete(ctx); err != nil {
		return err
	}

	text := fmt.Sprintf("%s removed %s.", by.Name, member.User.Name)
	if member.UserID == by.ID {
		text = by.Name + " left."
	}
	_, err := add(ctx, thread.ID, nil, Notice, text, nil, nil)

	return err
}

// add records a message and moves the thread's latest message to it.
func add(ctx context.Context, threadID int64, userID *int64, kind Kind, body string, mentions []int64, actionID *int64) (Message, error) {
	if mentions == nil {
		mentions = []int64{}
	}
	message := Message{
		ThreadID:      threadID,
		UserID:        userID,
		Kind:          kind,
		Body:          body,
		Mentions:      db.NewJSON(mentions),
		AgentActionID: actionID,
	}
	if err := model.Create(ctx, &message); err != nil {
		return message, err
	}

	_, err := model.Query[Thread]().WhereEq("id", threadID).
		Update(ctx, db.Values{"last_message_id": message.ID, "last_message_at": message.CreatedAt})
	if err != nil {
		return message, err
	}

	return message, changed(ctx, threadID)
}

// touch tells open copies of the thread that something changed, such as an agent starting work.
func touch(ctx context.Context, threadID int64) error {
	if _, err := model.Query[Thread]().WhereEq("id", threadID).Update(ctx, db.Values{"updated_at": date.Now(ctx)}); err != nil {
		return err
	}

	return changed(ctx, threadID)
}

func markRead(ctx context.Context, threadID, userID, messageID int64) error {
	_, err := model.Query[Member]().WhereEq("thread_id", threadID).WhereEq("user_id", userID).
		Where("last_read_message_id", "<", messageID).
		Update(ctx, db.Values{"last_read_message_id": messageID})

	return err
}

func membersOf(ctx context.Context, threadID int64) ([]Member, error) {
	return model.Query[Member]().With("user").WhereEq("thread_id", threadID).OrderBy("id").Get(ctx)
}

// unreadThreads counts the user's threads with messages they haven't seen.
func unreadThreads(ctx context.Context, userID int64) (int, error) {
	count, err := db.Table("chat_members").
		Join("chat_threads", "chat_threads.id", "=", "chat_members.thread_id").
		WhereEq("chat_members.user_id", userID).
		WhereColumn("chat_threads.last_message_id", ">", "chat_members.last_read_message_id").
		Count(ctx)

	return int(count), err
}

// mentioned returns the members other than the author that the text names with @, longest name
// first so "@Sam Lee" isn't taken for "@Sam".
func mentioned(text string, members []Member, authorID int64) []int64 {
	candidates := slices.Clone(members)
	slices.SortFunc(candidates, func(a, b Member) int { return len(b.User.Name) - len(a.User.Name) })

	lower := strings.ToLower(text)
	taken := make([]bool, len(lower))
	ids := []int64{}
	for _, member := range candidates {
		if member.UserID == authorID || member.User == nil {
			continue
		}
		handle := "@" + strings.ToLower(member.User.Name)
		for from := 0; ; {
			i := strings.Index(lower[from:], handle)
			if i < 0 {
				break
			}
			i += from
			end := i + len(handle)
			from = end
			if taken[i] || !endsName(lower, end) {
				continue
			}
			for j := i; j < end; j++ {
				taken[j] = true
			}
			ids = append(ids, member.UserID)
			break
		}
	}

	return ids
}

func endsName(text string, at int) bool {
	if at >= len(text) {
		return true
	}
	next, _ := utf8.DecodeRuneInString(text[at:])

	return !unicode.IsLetter(next) && !unicode.IsDigit(next)
}

func list(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	}

	return strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1]
}

func uniq(ids []int64) []int64 {
	slices.Sort(ids)

	return slices.Compact(ids)
}

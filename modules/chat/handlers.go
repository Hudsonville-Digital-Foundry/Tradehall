package chat

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/live"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/core/settings"
	"tradehall/modules/agents"
)

// historyLength is how many of a thread's latest messages the page shows.
const historyLength = 200

var errNotFound = errors.New("chat not found")

// staff checks the person may chat and that chat is on. Chat that is off answers 404.
func staff(r *web.Request) (*models.User, error) {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, UsePermission); err != nil {
		return nil, err
	}
	options, err := Current(r)
	if err != nil {
		return nil, err
	}
	if !options.Enabled {
		return nil, errNotFound
	}

	return user, nil
}

// membership finds the thread in the route, if the person is in it. Other threads answer 404.
func membership(r *web.Request) (*models.User, Thread, error) {
	user, err := staff(r)
	if err != nil {
		return nil, Thread{}, err
	}
	thread, err := model.FromRoute[Thread](r, "thread")
	if err != nil {
		return nil, thread, err
	}
	member, err := model.Query[Member]().WhereEq("thread_id", thread.ID).WhereEq("user_id", user.ID).Exists(r)
	if err != nil {
		return nil, thread, err
	}
	if !member {
		return nil, thread, errNotFound
	}

	return user, thread, nil
}

func fail(err error) *web.Response {
	if errors.Is(err, errNotFound) {
		return web.Abort(http.StatusNotFound)
	}

	return web.Fail(err)
}

type threadSummary struct {
	ID            int64      `json:"id"`
	Title         string     `json:"title"`
	WithAgent     bool       `json:"with_agent"`
	Preview       string     `json:"preview"`
	LastMessageAt *time.Time `json:"last_message_at"`
	Unread        bool       `json:"unread"`
}

type person struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	IsAgent bool   `json:"is_agent"`
}

func index(r *web.Request) *web.Response {
	user, err := staff(r)
	if err != nil {
		return fail(err)
	}
	threads, err := summaries(r, user)
	if err != nil {
		return fail(err)
	}
	staffList, agentList, err := choices(r, user, nil)
	if err != nil {
		return fail(err)
	}

	return inertia.Render("Chat/Index", inertia.Props{
		"threads": live.Prop(threads, userChannel(user.ID), ThreadChanged{}),
		"staff":   staffList,
		"agents":  agentList,
	})
}

// summaries are the person's threads, latest first.
func summaries(r *web.Request, user *models.User) ([]threadSummary, error) {
	memberships, err := model.Query[Member]().WhereEq("user_id", user.ID).Get(r)
	if err != nil {
		return nil, err
	}
	readThrough := map[int64]int64{}
	ids := []int64{}
	for _, member := range memberships {
		readThrough[member.ThreadID] = member.LastReadMessageID
		ids = append(ids, member.ThreadID)
	}
	if len(ids) == 0 {
		return []threadSummary{}, nil
	}

	threads, err := model.Query[Thread]().WhereIn("id", ids).OrderByDesc("last_message_id").Limit(100).Get(r)
	if err != nil {
		return nil, err
	}
	names, err := memberNames(r, ids)
	if err != nil {
		return nil, err
	}
	lastIDs := []int64{}
	for _, thread := range threads {
		lastIDs = append(lastIDs, thread.LastMessageID)
	}
	latest, err := model.Query[Message]().WhereIn("id", lastIDs).Get(r)
	if err != nil {
		return nil, err
	}

	list := []threadSummary{}
	for _, thread := range threads {
		summary := threadSummary{
			ID:            thread.ID,
			Title:         titleOf(thread, names[thread.ID], user.ID),
			WithAgent:     thread.AgentUserID != nil,
			LastMessageAt: thread.LastMessageAt,
			Unread:        thread.LastMessageID > readThrough[thread.ID],
		}
		if i := slices.IndexFunc(latest, func(m Message) bool { return m.ID == thread.LastMessageID }); i >= 0 {
			summary.Preview = preview(latest[i], names[thread.ID])
		}
		list = append(list, summary)
	}

	return list, nil
}

// memberNames maps each thread to its members' names by account.
func memberNames(r *web.Request, threadIDs []int64) (map[int64]map[int64]string, error) {
	members, err := model.Query[Member]().With("user").WhereIn("thread_id", threadIDs).OrderBy("id").Get(r)
	if err != nil {
		return nil, err
	}

	names := map[int64]map[int64]string{}
	for _, member := range members {
		if names[member.ThreadID] == nil {
			names[member.ThreadID] = map[int64]string{}
		}
		names[member.ThreadID][member.UserID] = member.User.Name
	}

	return names, nil
}

// titleOf names an untitled thread after the other people in it.
func titleOf(thread Thread, names map[int64]string, viewerID int64) string {
	if thread.Title != nil {
		return *thread.Title
	}

	others := []string{}
	for id, name := range names {
		if id != viewerID {
			others = append(others, name)
		}
	}
	slices.Sort(others)
	if len(others) == 0 {
		return "Just you"
	}

	return list(others)
}

func preview(message Message, names map[int64]string) string {
	text := strings.Join(strings.Fields(message.Body), " ")
	if message.Kind == Approval {
		text = "Wants approval: " + text
	}
	if message.Kind == Said && message.UserID != nil {
		text = nameOf(names, message.UserID) + ": " + text
	}
	if runes := []rune(text); len(runes) > 120 {
		return string(runes[:119]) + "…"
	}

	return text
}

// choices are the staff who can chat and the agents the person may bring in, leaving out
// accounts already in the thread.
func choices(r *web.Request, user *models.User, exclude []int64) ([]person, []person, error) {
	accounts, err := model.Query[models.User]().WhereNull("client_id").WhereNull("deactivated_at").
		WhereNotIn("id", append(exclude, user.ID)).OrderBy("name").Get(r)
	if err != nil {
		return nil, nil, err
	}

	staffList := []person{}
	for _, account := range accounts {
		if account.IsServiceAccount() {
			continue
		}
		allowed, err := account.Can(r, UsePermission)
		if err != nil {
			return nil, nil, err
		}
		if allowed {
			staffList = append(staffList, person{ID: account.ID, Name: account.Name})
		}
	}

	agentList := []person{}
	if ok, err := canBringAgents(r, user); err != nil || !ok {
		return staffList, agentList, err
	}
	available, err := agents.Available(r)
	if err != nil {
		return nil, nil, err
	}
	for _, agent := range available {
		if !slices.Contains(exclude, agent.UserID) {
			agentList = append(agentList, person{ID: agent.UserID, Name: agent.Name, IsAgent: true})
		}
	}

	return staffList, agentList, nil
}

func canBringAgents(r *web.Request, user *models.User) (bool, error) {
	options, err := Current(r)
	if err != nil || !options.Agents || !agentsInstalled(r) || !agents.Configured(r) {
		return false, err
	}

	return user.Can(r, AgentsPermission)
}

type ThreadForm struct {
	Title   string  `json:"title"`
	AgentID int64   `json:"agent_id"`
	UserIDs []int64 `json:"user_ids"`
	Body    string  `json:"body"`
}

func (f *ThreadForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Max(120)),
		rule.Field(&f.Body, rule.Required, rule.Max(20000)),
	)
}

func store(r *web.Request) *web.Response {
	user, err := staff(r)
	if err != nil {
		return fail(err)
	}
	form, err := r.Validate[ThreadForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.AgentID == 0 && len(form.UserIDs) == 0 {
		return web.Invalid("user_ids", "Choose someone to chat with.")
	}

	staffList, agentList, err := choices(r, user, nil)
	if err != nil {
		return fail(err)
	}
	start := NewThread{Title: form.Title, Body: form.Body}
	people, invalid := pick(r, form.UserIDs, staffList)
	if invalid != nil {
		return invalid
	}
	start.Staff = people
	if form.AgentID != 0 {
		agent, invalid := pick(r, []int64{form.AgentID}, agentList)
		if invalid != nil {
			return invalid
		}
		start.Agent = &agent[0]
	}

	thread, err := Start(r, user, start)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/chat/%d", thread.ID))
}

// pick loads the chosen accounts, refusing any the person can't choose.
func pick(r *web.Request, ids []int64, allowed []person) ([]models.User, *web.Response) {
	for _, id := range ids {
		if !slices.ContainsFunc(allowed, func(p person) bool { return p.ID == id }) {
			return nil, web.Invalid("user_ids", "One of the people you chose can't join this chat.")
		}
	}
	if len(ids) == 0 {
		return []models.User{}, nil
	}

	accounts, err := model.Query[models.User]().WhereIn("id", ids).Get(r)
	if err != nil {
		return nil, web.Fail(err)
	}

	return accounts, nil
}

type messageView struct {
	ID   int64  `json:"id"`
	Kind Kind   `json:"kind"`
	Body string `json:"body"`
	// HTML is a message someone wrote, rendered from Markdown.
	HTML      *template.HTML `json:"html"`
	Author    *person        `json:"author"`
	Mine      bool           `json:"mine"`
	CreatedAt time.Time      `json:"created_at"`
	Approval  *approvalOf    `json:"approval"`
}

type approvalOf struct {
	ID        int64               `json:"id"`
	Tool      string              `json:"tool"`
	Arguments jsontext.Value      `json:"arguments"`
	Status    agents.ActionStatus `json:"status"`
	Result    *jsontext.Value     `json:"result"`
	DecidedBy *string             `json:"decided_by"`
	CanDecide bool                `json:"can_decide"`
}

func show(r *web.Request) *web.Response {
	user, thread, err := membership(r)
	if err != nil {
		return fail(err)
	}

	members, err := membersOf(r, thread.ID)
	if err != nil {
		return web.Fail(err)
	}
	if err := markRead(r, thread.ID, user.ID, thread.LastMessageID); err != nil {
		return web.Fail(err)
	}

	memberIDs := []int64{}
	for _, member := range members {
		memberIDs = append(memberIDs, member.UserID)
	}
	agentAccounts, err := agentsAmong(r, memberIDs)
	if err != nil {
		return web.Fail(err)
	}

	people := []person{}
	names := map[int64]string{}
	for _, member := range members {
		_, isAgent := agentAccounts[member.UserID]
		people = append(people, person{ID: member.UserID, Name: member.User.Name, IsAgent: isAgent})
		names[member.UserID] = member.User.Name
	}

	changes := threadChannel(thread.ID)

	return inertia.Render("Chat/Show", inertia.Props{
		"thread": live.Prop(map[string]any{
			"id":            thread.ID,
			"title":         titleOf(thread, names, user.ID),
			"agent_user_id": thread.AgentUserID,
			"created_by":    thread.CreatedBy,
		}, changes, ThreadChanged{}),
		"members": live.Prop(people, changes, ThreadChanged{}),
		"messages": inertia.Lazy(func(context.Context) ([]messageView, error) {
			return history(r, user, thread, agentAccounts)
		}).LiveOn(changes, ThreadChanged{}),
		"working": inertia.Lazy(func(context.Context) ([]string, error) { return working(r, thread) }).LiveOn(changes, ThreadChanged{}),
		"threads": inertia.Lazy(func(context.Context) ([]threadSummary, error) { return summaries(r, user) }).
			LiveOn(userChannel(user.ID), ThreadChanged{}),
		"invite": inertia.Lazy(func(context.Context) (map[string][]person, error) {
			staffList, agentList, err := choices(r, user, memberIDs)
			return map[string][]person{"staff": staffList, "agents": agentList}, err
		}).LiveOn(changes, ThreadChanged{}),
	})
}

// agentsAmong maps the accounts that belong to agents to their agent.
func agentsAmong(r *web.Request, userIDs []int64) (map[int64]agents.Agent, error) {
	found := map[int64]agents.Agent{}
	if !agentsInstalled(r) {
		return found, nil
	}
	list, err := agents.ForAccounts(r, userIDs)
	for _, agent := range list {
		found[agent.UserID] = agent
	}

	return found, err
}

func history(r *web.Request, user *models.User, thread Thread, agentAccounts map[int64]agents.Agent) ([]messageView, error) {
	messages, err := model.Query[Message]().WhereEq("thread_id", thread.ID).OrderByDesc("id").Limit(historyLength).Get(r)
	if err != nil {
		return nil, err
	}
	slices.Reverse(messages)

	authorIDs, actionIDs := []int64{}, []int64{}
	for _, message := range messages {
		if message.UserID != nil {
			authorIDs = append(authorIDs, *message.UserID)
		}
		if message.AgentActionID != nil {
			actionIDs = append(actionIDs, *message.AgentActionID)
		}
	}
	authors, err := model.Query[models.User]().WhereIn("id", uniq(authorIDs)).Get(r)
	if err != nil {
		return nil, err
	}
	actions, err := agentActions(r, actionIDs)
	if err != nil {
		return nil, err
	}
	deciders, err := deciderNames(r, actions)
	if err != nil {
		return nil, err
	}

	views := []messageView{}
	for _, message := range messages {
		view := messageView{ID: message.ID, Kind: message.Kind, Body: message.Body, CreatedAt: message.CreatedAt}
		if message.UserID != nil {
			view.Mine = *message.UserID == user.ID
			if i := slices.IndexFunc(authors, func(a models.User) bool { return a.ID == *message.UserID }); i >= 0 {
				_, isAgent := agentAccounts[authors[i].ID]
				view.Author = &person{ID: authors[i].ID, Name: authors[i].Name, IsAgent: isAgent}
				if message.Kind == Said {
					html := markdown.Note(message.Body)
					if isAgent {
						html = markdown.HTML(message.Body)
					}
					view.HTML = &html
				}
			}
		}
		if message.AgentActionID != nil {
			if i := slices.IndexFunc(actions, func(a agents.AgentAction) bool { return a.ID == *message.AgentActionID }); i >= 0 {
				if view.Approval, err = approvalView(r, user, actions[i], deciders); err != nil {
					return nil, err
				}
			}
		}
		views = append(views, view)
	}

	return views, nil
}

func agentActions(r *web.Request, ids []int64) ([]agents.AgentAction, error) {
	if !agentsInstalled(r) {
		return []agents.AgentAction{}, nil
	}

	return agents.ActionsByID(r, ids)
}

func deciderNames(r *web.Request, actions []agents.AgentAction) (map[int64]string, error) {
	ids := []int64{}
	for _, action := range actions {
		if action.DecidedBy != nil {
			ids = append(ids, *action.DecidedBy)
		}
	}
	names := map[int64]string{}
	if len(ids) == 0 {
		return names, nil
	}

	people, err := model.Query[models.User]().WhereIn("id", uniq(ids)).Get(r)
	for _, p := range people {
		names[p.ID] = p.Name
	}

	return names, err
}

func approvalView(r *web.Request, user *models.User, action agents.AgentAction, deciders map[int64]string) (*approvalOf, error) {
	view := &approvalOf{ID: action.ID, Tool: action.Tool, Arguments: action.Arguments.V, Status: action.Status}
	if action.Result != nil {
		view.Result = &action.Result.V
	}
	if action.DecidedBy != nil {
		if name, ok := deciders[*action.DecidedBy]; ok {
			view.DecidedBy = &name
		}
	}
	if action.Status == agents.Pending {
		var err error
		if view.CanDecide, err = agents.CanDecide(r, user, action); err != nil {
			return nil, err
		}
	}

	return view, nil
}

// working names the agents answering the thread now, leaving out those waiting for approval.
func working(r *web.Request, thread Thread) ([]string, error) {
	replies, err := model.Query[Reply]().WhereEq("thread_id", thread.ID).WhereEq("done", false).Get(r)
	if err != nil || len(replies) == 0 {
		return []string{}, err
	}

	runIDs := []int64{}
	for _, reply := range replies {
		if reply.AgentRunID != nil {
			runIDs = append(runIDs, *reply.AgentRunID)
		}
	}
	runs, err := agents.RunsByID(r, runIDs)
	if err != nil {
		return nil, err
	}
	agentIDs := []int64{}
	for _, run := range runs {
		if run.Status == agents.Queued || run.Status == agents.Running {
			agentIDs = append(agentIDs, run.AgentID)
		}
	}
	if len(agentIDs) == 0 {
		return []string{}, nil
	}

	return model.Query[agents.Agent]().WhereIn("id", uniq(agentIDs)).OrderBy("name").Pluck[string](r, "name")
}

type MessageForm struct {
	Body string `json:"body"`
}

func (f *MessageForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Required, rule.Max(20000)))
}

func storeMessage(r *web.Request) *web.Response {
	user, thread, err := membership(r)
	if err != nil {
		return fail(err)
	}
	form, err := r.Validate[MessageForm]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := Post(r, thread, user, strings.TrimSpace(form.Body)); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

type MembersForm struct {
	UserIDs []int64 `json:"user_ids"`
}

func storeMembers(r *web.Request) *web.Response {
	user, thread, err := membership(r)
	if err != nil {
		return fail(err)
	}
	form, err := r.Bind[MembersForm]()
	if err != nil {
		return web.Fail(err)
	}
	if len(form.UserIDs) == 0 {
		return web.Invalid("user_ids", "Choose someone to add.")
	}

	existing, err := db.Table("chat_members").WhereEq("thread_id", thread.ID).Pluck[int64](r, "user_id")
	if err != nil {
		return web.Fail(err)
	}
	staffList, agentList, err := choices(r, user, existing)
	if err != nil {
		return web.Fail(err)
	}
	people, invalid := pick(r, form.UserIDs, append(staffList, agentList...))
	if invalid != nil {
		return invalid
	}

	if err := AddMembers(r, thread, user, people); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// destroyMember lets a person leave, the thread's starter remove people, and anyone remove an
// agent.
func destroyMember(r *web.Request) *web.Response {
	user, thread, err := membership(r)
	if err != nil {
		return fail(err)
	}
	userID, err := strconv.ParseInt(r.PathValue("user"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	member, err := model.Query[Member]().With("user").WhereEq("thread_id", thread.ID).WhereEq("user_id", userID).First(r)
	if err != nil {
		return web.Fail(err)
	}

	agentAccounts, err := agentsAmong(r, []int64{member.UserID})
	if err != nil {
		return web.Fail(err)
	}
	_, isAgent := agentAccounts[member.UserID]
	starter := thread.CreatedBy != nil && *thread.CreatedBy == user.ID
	if member.UserID != user.ID && !starter && !isAgent {
		return web.Abort(http.StatusForbidden)
	}

	if err := Remove(r, thread, user, member); err != nil {
		return web.Fail(err)
	}
	if member.UserID == user.ID {
		return web.Redirect("/chat")
	}

	return web.Back()
}

type Decision struct {
	Approve bool `json:"approve"`
}

// decide approves or declines an agent's request in the thread, for a member who may.
func decide(r *web.Request) *web.Response {
	user, thread, err := membership(r)
	if err != nil {
		return fail(err)
	}
	actionID, err := strconv.ParseInt(r.PathValue("action"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	inThread, err := model.Query[Message]().WhereEq("thread_id", thread.ID).WhereEq("agent_action_id", actionID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	found, err := agentActions(r, []int64{actionID})
	if err != nil {
		return web.Fail(err)
	}
	if !inThread || len(found) == 0 {
		return web.Abort(http.StatusNotFound)
	}
	action := found[0]

	allowed, err := agents.CanDecide(r, user, action)
	if err != nil {
		return web.Fail(err)
	}
	if !allowed {
		return web.Abort(http.StatusForbidden)
	}
	decision, err := r.Bind[Decision]()
	if err != nil {
		return web.Fail(err)
	}

	if decision.Approve {
		err = agents.Approve(r, &action, user)
	} else {
		err = agents.Reject(r, &action, user)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func editSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	options, err := Current(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Chat/Settings", inertia.Props{
		"settings":          options,
		"agents_configured": agentsInstalled(r) && agents.Configured(r),
	})
}

func updateSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[Options]()
	if err != nil {
		return web.Fail(err)
	}
	if err := settings.Put(r, optionsKey, form); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Chat settings saved.")

	return web.Back()
}

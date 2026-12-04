package agents

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/signals"
	"tradehall/core/tools"
)

func index(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	agents, err := model.Query[Agent]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	pending, err := model.Query[AgentAction]().With("agent").WhereEq("status", Pending).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	runs, err := model.Query[AgentRun]().With("agent").OrderByDesc("id").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Agents/Index", inertia.Props{
		"agents":     agents,
		"pending":    pending,
		"runs":       runs,
		"configured": configured(r),
	})
}

func create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	return formPage(r, nil)
}

func edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	agent, err := model.FromRoute[Agent](r, "agent")
	if err != nil {
		return web.Fail(err)
	}

	return formPage(r, &agent)
}

func formPage(r *web.Request, agent *Agent) *web.Response {
	registry := core.RegistryFrom(r)
	summaries := []tools.Summary{}
	for _, tool := range registry.Tools() {
		summaries = append(summaries, tool.Summary())
	}
	roles, err := model.Query[models.Role]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	var roleID *int64
	if agent != nil {
		account, err := model.Find[models.User](r, agent.UserID)
		if err != nil {
			return web.Fail(err)
		}
		roleID = account.RoleID
	}

	return inertia.Render("Agents/Form", inertia.Props{
		"agent":   agent,
		"role_id": roleID,
		"roles":   roles,
		"tools":   summaries,
		"signals": registry.Signals(),
		"presets": Presets(),
		"models":  Models,
		"efforts": Efforts,
	})
}

type ToolChoice struct {
	Name     string `json:"name"`
	Approval bool   `json:"approval"`
}

type AgentForm struct {
	Name         string       `json:"name"`
	Description  string       `json:"description"`
	RoleID       int64        `json:"role_id"`
	Model        string       `json:"model"`
	Effort       string       `json:"effort"`
	Instructions string       `json:"instructions"`
	Tools        []ToolChoice `json:"tools"`
	Signals      []string     `json:"signals"`
	Intake       bool         `json:"intake"`
	Active       bool         `json:"active"`
}

func (f *AgentForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Description, rule.Max(500)),
		rule.Field(&f.RoleID, rule.Required, model.Exists[models.Role]()),
		rule.Field(&f.Model, rule.Required, rule.In(Models...)),
		rule.Field(&f.Effort, rule.Required, rule.In(Efforts...)),
		rule.Field(&f.Instructions, rule.Required, rule.Max(20000)),
	)
}

func (f *AgentForm) description() *string {
	if text := strings.TrimSpace(f.Description); text != "" {
		return &text
	}

	return nil
}

// checked returns the tools as stored, after checking every name and signal against what the
// installed modules offer. Read-only tools never wait for approval.
func checked(r *web.Request, form *AgentForm) ([]AgentTool, *web.Response) {
	registry := core.RegistryFrom(r)

	known := registry.Signals()
	for _, key := range form.Signals {
		if !slices.ContainsFunc(known, func(kind signals.Kind) bool { return kind.Key == key }) {
			return nil, web.Invalid("signals", "One of the signals isn't offered by an installed module.")
		}
	}

	chosen := []AgentTool{}
	for _, choice := range form.Tools {
		tool, ok := registry.Tool(choice.Name)
		if !ok {
			return nil, web.Invalid("tools", "One of the tools isn't offered by an installed module.")
		}
		chosen = append(chosen, AgentTool{Name: choice.Name, Approval: choice.Approval && tool.Effect == tools.Write})
	}

	return chosen, nil
}

func signalsOf(form *AgentForm) []string {
	if form.Signals == nil {
		return []string{}
	}

	return form.Signals
}

func store(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[AgentForm]()
	if err != nil {
		return web.Fail(err)
	}
	chosen, invalid := checked(r, &form)
	if invalid != nil {
		return invalid
	}

	account := models.User{
		Name:   form.Name,
		Email:  "agent-" + strings.ToLower(str.Random(16)) + "@agents.tradehall.invalid",
		RoleID: &form.RoleID,
	}
	if account.Password, err = hash.Make(r, str.Random(48)); err != nil {
		return web.Fail(err)
	}

	agent := Agent{
		Name:         form.Name,
		Description:  form.description(),
		Model:        form.Model,
		Effort:       form.Effort,
		Instructions: form.Instructions,
		Tools:        db.NewJSON(chosen),
		Signals:      db.NewJSON(signalsOf(&form)),
		Active:       form.Active,
	}
	if form.Intake {
		key := str.Random(32)
		agent.IntakeKey = &key
	}

	err = db.Transaction(r, func(tx context.Context) error {
		if err := model.Create(tx, &account); err != nil {
			return err
		}
		agent.UserID = account.ID

		return model.Create(tx, &agent)
	})
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Agent created.")

	return web.Redirect(fmt.Sprintf("/agents/%d", agent.ID))
}

func update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	agent, err := model.FromRoute[Agent](r, "agent")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[AgentForm]()
	if err != nil {
		return web.Fail(err)
	}
	chosen, invalid := checked(r, &form)
	if invalid != nil {
		return invalid
	}

	intakeKey := agent.IntakeKey
	switch {
	case !form.Intake:
		intakeKey = nil
	case intakeKey == nil:
		key := str.Random(32)
		intakeKey = &key
	}

	err = db.Transaction(r, func(tx context.Context) error {
		account, err := model.Find[models.User](tx, agent.UserID)
		if err != nil {
			return err
		}
		if err := model.Update(tx, &account, db.Values{"name": form.Name, "role_id": form.RoleID}); err != nil {
			return err
		}

		return model.Update(tx, &agent, db.Values{
			"name":         form.Name,
			"description":  form.description(),
			"model":        form.Model,
			"effort":       form.Effort,
			"instructions": form.Instructions,
			"tools":        db.NewJSON(chosen),
			"signals":      db.NewJSON(signalsOf(&form)),
			"intake_key":   intakeKey,
			"active":       form.Active,
		})
	})
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Agent saved.")

	return web.Redirect(fmt.Sprintf("/agents/%d", agent.ID))
}

type toolSetting struct {
	Name     string        `json:"name"`
	Title    string        `json:"title"`
	Effect   *tools.Effect `json:"effect"`
	Approval bool          `json:"approval"`
	Allowed  bool          `json:"allowed"`
}

func show(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	agent, err := model.FromRoute[Agent](r, "agent")
	if err != nil {
		return web.Fail(err)
	}
	account, err := model.Query[models.User]().With("role").WhereEq("id", agent.UserID).First(r)
	if err != nil {
		return web.Fail(err)
	}
	usable, err := toolsFor(r, agent, &account)
	if err != nil {
		return web.Fail(err)
	}

	registry := core.RegistryFrom(r)
	settings := []toolSetting{}
	for _, setting := range agent.Tools.V {
		entry := toolSetting{
			Name:     setting.Name,
			Title:    setting.Name,
			Approval: setting.Approval,
			Allowed:  slices.ContainsFunc(usable, func(tool tools.Tool) bool { return tool.Name == setting.Name }),
		}
		if tool, ok := registry.Tool(setting.Name); ok {
			entry.Title = tool.Title
			entry.Effect = &tool.Effect
		}
		settings = append(settings, entry)
	}

	runs, err := model.Query[AgentRun]().WhereEq("agent_id", agent.ID).OrderByDesc("id").Limit(25).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	var role, intakeURL *string
	if account.Role != nil {
		role = &account.Role.Name
	}
	if agent.IntakeKey != nil {
		address := urls.To(r, "/intake/"+*agent.IntakeKey)
		intakeURL = &address
	}

	return inertia.Render("Agents/Show", inertia.Props{
		"agent":      agent,
		"intake_url": intakeURL,
		"role":       role,
		"tools":      settings,
		"runs":       runs,
		"configured": configured(r),
	})
}

type NewRun struct {
	Input string `json:"input"`
}

func (f *NewRun) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Input, rule.Required, rule.Max(20000)))
}

// storeRun starts an agent by hand with a task.
func storeRun(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, Permission); err != nil {
		return web.Fail(err)
	}

	agent, err := model.FromRoute[Agent](r, "agent")
	if err != nil {
		return web.Fail(err)
	}
	task, err := r.Validate[NewRun]()
	if err != nil {
		return web.Fail(err)
	}
	if !configured(r) {
		return web.Invalid("input", "Set ANTHROPIC_API_KEY before running agents.")
	}

	run, err := startRun(r, agent, start{Trigger: Manual, StartedBy: &user.ID, Input: task.Input})
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/agent-runs/%d", run.ID))
}

func showRun(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	id, err := r.PathInt("run")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	run, err := model.Query[AgentRun]().With("agent").With("client").WhereEq("id", id).First(r)
	if err != nil {
		return web.Fail(err)
	}
	actions, err := model.Query[AgentAction]().WhereEq("agent_run_id", run.ID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Agents/Run", inertia.Props{"run": run, "actions": actions})
}

type Decision struct {
	Approve bool `json:"approve"`
}

// decide records a person's answer to an agent's queued action: approved actions run as the agent.
func decide(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, Permission); err != nil {
		return web.Fail(err)
	}

	action, err := model.FromRoute[AgentAction](r, "action")
	if err != nil {
		return web.Fail(err)
	}
	decision, err := r.Bind[Decision]()
	if err != nil {
		return web.Fail(err)
	}

	if decision.Approve {
		err = Approve(r, &action, user)
	} else {
		err = Reject(r, &action, user)
	}
	if err != nil {
		return web.Fail(err)
	}

	switch action.Status {
	case Done:
		inertia.Flash(r, "toast", "Approved and done.")
	case ActionFailed:
		inertia.Flash(r, "toast", "Approved, but the action failed. See its result.")
	default:
		inertia.Flash(r, "toast", "Rejected.")
	}

	return web.Back()
}

// intake is the public endpoint a website form posts to. Each submission becomes a run of the
// agent that owns the key. It takes JSON or a form post with name, email, phone, company, and
// message.
func intake(r *web.Request) *web.Response {
	agent, err := model.Query[Agent]().WhereEq("intake_key", r.PathValue("key")).First(r)
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	if !agent.Active || !configured(r) {
		return web.Abort(http.StatusServiceUnavailable)
	}

	payload, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	fields := parseIntake(payload)
	field := func(name string) string {
		value := []rune(strings.TrimSpace(fields[name]))
		return string(value[:min(len(value), 5000)])
	}

	message := field("message")
	if message == "" || (field("email") == "" && field("phone") == "") {
		return web.JSON(map[string]string{"error": "Send a message and an email or phone number."}).
			WithStatus(http.StatusUnprocessableEntity)
	}

	_, err = startRun(r, agent, start{
		Trigger: Intake,
		Input: fmt.Sprintf("A new inquiry came in through the website intake form.\n\n"+
			"Name: %s\nEmail: %s\nPhone: %s\nCompany: %s\n\nMessage:\n%s",
			field("name"), field("email"), field("phone"), field("company"), message),
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]bool{"received": true}).WithStatus(http.StatusAccepted)
}

func parseIntake(payload []byte) map[string]string {
	fields := map[string]string{}

	var object map[string]any
	if json.Unmarshal(payload, &object) == nil {
		for key, value := range object {
			if text, ok := value.(string); ok {
				fields[key] = text
			}
		}
		return fields
	}

	values, _ := url.ParseQuery(string(payload))
	for key := range values {
		fields[key] = values.Get(key)
	}

	return fields
}

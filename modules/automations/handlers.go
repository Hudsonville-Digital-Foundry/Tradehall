package automations

import (
	"context"
	"fmt"
	"html/template"
	"net/http"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/catalog"
	"tradehall/core/lists"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/modules/agents"
)

const starterCode = `export default async function (event, tradehall) {
  tradehall.log("Received", event.key);
}
`

// trigger is an event offered in the automation form.
type trigger struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Example     string `json:"example"`
}

func triggers(ctx context.Context) []trigger {
	list := []trigger{}
	for _, kind := range core.RegistryFrom(ctx).Events() {
		list = append(list, trigger{Key: kind.Key, Label: kind.Label, Description: kind.Description, Example: examplePayload(ctx, kind)})
	}

	return list
}

func roles(ctx context.Context) ([]models.Role, error) {
	return model.Query[models.Role]().OrderBy("name").Get(ctx)
}

func index(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	triggerList := triggers(r)
	triggerOptions := make([]lists.Option, len(triggerList))
	for i, t := range triggerList {
		triggerOptions[i] = lists.Option{Value: t.Key, Label: t.Label}
	}
	automations, list, err := lists.Get(r, model.Query[Automation](), lists.Spec[Automation]{
		SearchPlaceholder: "Find an automation",
		Search: func(q *model.Builder[Automation], pattern string) *model.Builder[Automation] {
			return q.WhereLike("automations.name", pattern, false)
		},
		Sorts: map[string]string{"name": "lower(automations.name)", "updated": "automations.updated_at"},
		Sort:  "name", Tiebreak: "automations.id", PerPage: -1,
		Filters: []lists.Filter[Automation]{
			lists.Is[Automation]("status", "Status", "automations.status",
				lists.Option{Value: string(Active), Label: "Active"}, lists.Option{Value: string(Paused), Label: "Paused"}),
			lists.Is[Automation]("trigger", "Runs on", "automations.trigger", triggerOptions...),
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	drafts, err := model.Query[Draft]().With("requester").WhereIn("status", []DraftStatus{Drafting, Ready}).
		OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	runs, err := model.Query[Run]().With("automation").OrderByDesc("id").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	roleList, err := roles(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Automations/Index", inertia.Props{
		"automations": automations,
		"list":        list,
		"drafts":      drafts,
		"runs":        runs,
		"roles":       roleList,
		"triggers":    triggerList,
		"ai":          agents.Configured(r),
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

	automation, err := withLive(r)
	if err != nil {
		return web.Fail(err)
	}

	return formPage(r, &automation)
}

func withLive(r *web.Request) (Automation, error) {
	automation, err := model.FromRoute[Automation](r, "automation")
	if err != nil {
		return automation, err
	}

	return automation, model.Load(r, &automation, "version", "user")
}

func formPage(r *web.Request, automation *Automation) *web.Response {
	roleList, err := roles(r)
	if err != nil {
		return web.Fail(err)
	}
	secrets, err := model.Query[Secret]().OrderBy("name").Pluck[string](r, "name")
	if err != nil {
		return web.Fail(err)
	}

	var roleID *int64
	if automation != nil && automation.User != nil {
		roleID = automation.User.RoleID
	}

	return inertia.Render("Automations/Form", inertia.Props{
		"automation": automation,
		"role_id":    roleID,
		"roles":      roleList,
		"triggers":   triggers(r),
		"secrets":    secrets,
		"guide":      ScriptGuide,
		"starter":    starterCode,
	})
}

type AutomationForm struct {
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	RoleID         int64    `json:"role_id"`
	Trigger        string   `json:"trigger"`
	Code           string   `json:"code"`
	AllowedDomains []string `json:"allowed_domains"`
}

func (f *AutomationForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Description, rule.Max(500)),
		rule.Field(&f.RoleID, rule.Required, model.Exists[models.Role]()),
		rule.Field(&f.Trigger, rule.Required, rule.Max(100)),
		rule.Field(&f.Code, rule.Required, rule.Max(50000)),
	)
}

func (f *AutomationForm) description() *string {
	if text := strings.TrimSpace(f.Description); text != "" {
		return &text
	}

	return nil
}

// spec checks the trigger, domains, and script, and returns them as a version.
func (f *AutomationForm) spec(r *web.Request) (Spec, *web.Response) {
	if _, ok := core.RegistryFrom(r).Event(f.Trigger); !ok {
		return Spec{}, web.Invalid("trigger", "Pick an event an installed module publishes.")
	}
	domains, err := cleanDomains(f.AllowedDomains)
	if err != nil {
		return Spec{}, web.Invalid("allowed_domains", err.Error())
	}
	if err := options(r).engine.Check(f.Code); err != nil {
		return Spec{}, web.Invalid("code", err.Error())
	}

	user := models.CurrentUser(r)

	return Spec{Trigger: f.Trigger, Code: f.Code, AllowedDomains: domains, Source: Written, CreatedBy: &user.ID}, nil
}

func store(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[AutomationForm]()
	if err != nil {
		return web.Fail(err)
	}
	spec, invalid := form.spec(r)
	if invalid != nil {
		return invalid
	}

	var automation Automation
	err = db.Transaction(r, func(tx context.Context) error {
		automation, err = createAutomation(tx, form.Name, form.description(), form.RoleID, spec)
		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Automation created. It's live.")

	return web.Redirect(fmt.Sprintf("/automations/%d", automation.ID))
}

func update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	automation, err := withLive(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[AutomationForm]()
	if err != nil {
		return web.Fail(err)
	}
	spec, invalid := form.spec(r)
	if invalid != nil {
		return invalid
	}

	saved := false
	err = db.Transaction(r, func(tx context.Context) error {
		account, err := model.Find[models.User](tx, automation.UserID)
		if err != nil {
			return err
		}
		if err := model.Update(tx, &account, db.Values{"name": form.Name, "role_id": form.RoleID}); err != nil {
			return err
		}
		if err := model.Update(tx, &automation, db.Values{"name": form.Name, "description": form.description()}); err != nil {
			return err
		}
		if !changes(automation.Version, spec) {
			return nil
		}
		saved = true
		_, err = saveVersion(tx, &automation, spec)

		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	if saved {
		inertia.Flash(r, "toast", "Saved as a new version. It's live.")
	} else {
		inertia.Flash(r, "toast", "Automation saved.")
	}

	return web.Redirect(fmt.Sprintf("/automations/%d", automation.ID))
}

func show(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	automation, err := withLive(r)
	if err != nil {
		return web.Fail(err)
	}
	account, err := model.Query[models.User]().With("role").WhereEq("id", automation.UserID).First(r)
	if err != nil {
		return web.Fail(err)
	}
	versions, err := model.Query[Version]().With("creator").WhereEq("automation_id", automation.ID).
		OrderByDesc("number").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	runs, err := model.Query[Run]().With("version").WhereEq("automation_id", automation.ID).
		OrderByDesc("id").Limit(25).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	events, labels, err := samples(r, automation.Trigger, 10)
	if err != nil {
		return web.Fail(err)
	}
	choices := []map[string]any{}
	for i, e := range events {
		if e.ID != 0 {
			choices = append(choices, map[string]any{"id": e.ID, "label": labels[i]})
		}
	}
	roleList, err := roles(r)
	if err != nil {
		return web.Fail(err)
	}

	var role *string
	if account.Role != nil {
		role = &account.Role.Name
	}
	label := automation.Trigger
	if kind, ok := core.RegistryFrom(r).Event(automation.Trigger); ok {
		label = kind.Label
	}

	return inertia.Render("Automations/Show", inertia.Props{
		"automation":    automation,
		"trigger_label": label,
		"role":          role,
		"role_id":       account.RoleID,
		"roles":         roleList,
		"versions":      versions,
		"runs":          runs,
		"events":        choices,
		"ai":            agents.Configured(r),
	})
}

type StatusForm struct {
	Status Status `json:"status"`
}

func (f *StatusForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Status, rule.Required, rule.In(Active, Paused)))
}

// updateStatus pauses or resumes an automation. Resuming clears the failure count.
func updateStatus(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	automation, err := model.FromRoute[Automation](r, "automation")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[StatusForm]()
	if err != nil {
		return web.Fail(err)
	}

	values := db.Values{"status": form.Status}
	if form.Status == Active {
		values["consecutive_failures"], values["paused_reason"] = 0, nil
	}
	if err := model.Update(r, &automation, values); err != nil {
		return web.Fail(err)
	}

	if form.Status == Active {
		inertia.Flash(r, "toast", "Resumed.")
	} else {
		inertia.Flash(r, "toast", "Paused. It won't run until you resume it.")
	}

	return web.Back()
}

type LiveVersionForm struct {
	VersionID int64 `json:"version_id"`
}

// updateLiveVersion makes another version live, such as rolling back to one that worked.
func updateLiveVersion(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	automation, err := model.FromRoute[Automation](r, "automation")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[LiveVersionForm]()
	if err != nil {
		return web.Fail(err)
	}
	version, err := model.Query[Version]().WhereEq("automation_id", automation.ID).WhereEq("id", form.VersionID).First(r)
	if db.IsNotFound(err) {
		return web.Invalid("version_id", "That version isn't one of this automation's.")
	}
	if err != nil {
		return web.Fail(err)
	}
	if err := makeLive(r, &automation, version); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", fmt.Sprintf("Version %d is live.", version.Number))

	return web.Back()
}

type TestRunForm struct {
	EventID *int64 `json:"event_id"`
}

// storeTestRun replays the live version on a past event, or the trigger's example, with nothing
// sent or changed, and shows what it did.
func storeTestRun(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, Permission); err != nil {
		return web.Fail(err)
	}

	automation, err := model.FromRoute[Automation](r, "automation")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[TestRunForm]()
	if err != nil {
		return web.Fail(err)
	}
	if automation.VersionID == nil {
		return web.Invalid("event_id", "This automation has no live version to test.")
	}

	eventID := form.EventID
	if eventID != nil {
		exists, err := model.Query[Event]().WhereEq("id", *eventID).WhereEq("key", automation.Trigger).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			return web.Invalid("event_id", "Pick one of the trigger's recent events.")
		}
	}

	run := Run{
		AutomationID: automation.ID, VersionID: *automation.VersionID, EventID: eventID, DryRun: true,
		StartedBy: &user.ID, Logs: db.NewJSON([]string{}), Calls: db.NewJSON([]Call{}),
	}
	if err := model.Create(r, &run); err != nil {
		return web.Fail(err)
	}
	if err := Execute(r, &run); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/automation-runs/%d", run.ID))
}

func showRun(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	id, err := r.PathInt("run")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	run, err := model.Query[Run]().With("automation").With("version").With("event").WhereEq("id", id).First(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Automations/Run", inertia.Props{"run": run})
}

// Drafts

type DraftForm struct {
	Prompt       string `json:"prompt"`
	RoleID       int64  `json:"role_id"`
	AutomationID *int64 `json:"automation_id"`
}

func (f *DraftForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Prompt, rule.Required, rule.Max(5000)),
		rule.Field(&f.RoleID, rule.Required, model.Exists[models.Role]()),
	)
}

// storeDraft asks the drafting agent to write an automation from a description, or a new version
// of an existing one. A revision keeps the automation's role.
func storeDraft(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, Permission); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[DraftForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !agents.Configured(r) {
		return web.Invalid("prompt", "Connect Claude under Settings > Integrations to have an agent draft automations.")
	}

	draft := Draft{
		Prompt: strings.TrimSpace(form.Prompt), RoleID: form.RoleID, RequestedBy: user.ID,
		AllowedDomains: db.NewJSON([]string{}),
	}
	if form.AutomationID != nil {
		automation, err := model.Query[Automation]().With("user").WhereEq("id", *form.AutomationID).First(r)
		if db.IsNotFound(err) {
			return web.Invalid("prompt", "That automation no longer exists.")
		}
		if err != nil {
			return web.Fail(err)
		}
		if automation.User == nil || automation.User.RoleID == nil {
			return web.Invalid("prompt", "Give the automation a role before revising it.")
		}
		draft.AutomationID, draft.RoleID = &automation.ID, *automation.User.RoleID
	}

	if err := model.Create(r, &draft); err != nil {
		return web.Fail(err)
	}
	if err := requestDraft(r, &draft, user); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/automation-drafts/%d", draft.ID))
}

func showDraft(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	id, err := r.PathInt("draft")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	draft, err := model.Query[Draft]().With("requester").With("role").With("automation").WhereEq("id", id).First(r)
	if err != nil {
		return web.Fail(err)
	}

	var agentRun *map[string]any
	if draft.AgentRunID != nil {
		run, err := model.Find[agents.AgentRun](r, *draft.AgentRunID)
		if err != nil && !db.IsNotFound(err) {
			return web.Fail(err)
		}
		if err == nil {
			summary := map[string]any{
				"id": run.ID, "status": run.Status, "output": run.Output, "output_html": run.OutputHTML(), "error": run.Error,
			}
			agentRun = &summary
		}
	}

	var live *Version
	if draft.Automation != nil && draft.Automation.VersionID != nil {
		version, err := model.Find[Version](r, *draft.Automation.VersionID)
		if err != nil {
			return web.Fail(err)
		}
		live = &version
	}

	var label *string
	if draft.Trigger != nil {
		if kind, ok := core.RegistryFrom(r).Event(*draft.Trigger); ok {
			label = &kind.Label
		}
	}

	return inertia.Render("Automations/Draft", inertia.Props{
		"draft":         draft,
		"prompt_html":   markdown.Note(draft.Prompt),
		"notes_html":    markdown.NoteOf(draft.Notes),
		"trigger_label": label,
		"live":          live,
		"agent_run":     agentRun,
		"summary_html":  summaryHTML(draft),
		"ai":            agents.Configured(r),
	})
}

func summaryHTML(draft Draft) *template.HTML {
	if draft.Summary == nil {
		return nil
	}
	html := markdown.HTML(*draft.Summary)

	return &html
}

type Decision struct {
	Decision string `json:"decision"`
	Notes    string `json:"notes"`
}

func (f *Decision) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Decision, rule.Required, rule.In("approve", "revise", "discard")),
		rule.Field(&f.Notes, rule.Max(5000)),
	)
}

// decideDraft approves a draft, sends it back to the agent with notes, or discards it. Only a
// person can approve: agents and other service accounts are refused, so a draft can never approve
// itself.
func decideDraft(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, Permission); err != nil {
		return web.Fail(err)
	}
	if user.IsServiceAccount() {
		return web.Abort(http.StatusForbidden)
	}

	draft, err := model.FromRoute[Draft](r, "draft")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Decision]()
	if err != nil {
		return web.Fail(err)
	}
	if draft.Status == Approved || draft.Status == Discarded {
		return web.Invalid("decision", fmt.Sprintf("This draft was already %s.", draft.Status))
	}

	switch form.Decision {
	case "approve":
		if draft.Status != Ready {
			return web.Invalid("decision", "The agent hasn't finished this draft yet.")
		}
		automation, err := approve(r, &draft, user)
		if err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "toast", "Approved. The automation is live.")

		return web.Redirect(fmt.Sprintf("/automations/%d", automation.ID))

	case "revise":
		notes := strings.TrimSpace(form.Notes)
		if notes == "" {
			return web.Invalid("notes", "Tell the agent what to change.")
		}
		if !agents.Configured(r) {
			return web.Invalid("notes", "Connect Claude under Settings > Integrations to have an agent revise drafts.")
		}
		if err := model.Update(r, &draft, db.Values{"status": Drafting, "notes": notes}); err != nil {
			return web.Fail(err)
		}
		if err := requestDraft(r, &draft, user); err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "toast", "Sent back to the agent with your notes.")

	default:
		err := model.Update(r, &draft, db.Values{"status": Discarded, "decided_by": user.ID, "decided_at": date.Now(r)})
		if err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "toast", "Draft discarded.")

		return web.Redirect("/automations")
	}

	return web.Back()
}

// exampleEvent is the trigger's catalog example, for a test run when nothing has happened yet.
func exampleEvent(ctx context.Context, key string) (Event, error) {
	kind, ok := core.RegistryFrom(ctx).Event(key)
	if !ok {
		kind = catalog.Kind{Key: key}
	}
	payload, err := payloadOf(ctx, key, nil, kind.Example, date.Now(ctx), false)

	return Event{Key: key, Payload: db.NewJSON(payload)}, err
}

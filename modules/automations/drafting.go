package automations

// The rule builder: an owner describes a rule, an agent drafts it with the tools below, Tradehall
// replays the draft against recent events, and a person approves it. The agent can only draft;
// approving happens on the draft's page and needs automations.manage.

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/catalog"
	"tradehall/core/models"
	"tradehall/core/settings"
	"tradehall/core/tools"
	"tradehall/modules/agents"
)

// ScriptGuide is the script API, for the agent that drafts automations and the editor's help.
const ScriptGuide = `An automation's script is JavaScript (ES2020, no modules, no npm packages) that exports one function:

export default async function (event, tradehall) {
  // event is the JSON payload of the trigger: its records (such as event.invoice), event.client
  // ({id, name, email, phone} or null), event.key, and event.occurred_at.
}

The tradehall object is the only way to reach anything outside the script:
- tradehall.tools.call(name, args) runs one of Tradehall's tools as the automation's own account and returns its result. The account's role decides which tools work.
- tradehall.http.fetch(url, {method, headers, json, body, secret}) calls an https:// URL on one of the automation's allowed domains and returns {status, ok, headers, text, json}. secret: "name" sends the named secret as a bearer token; a header value may also contain {{secret:name}}. Scripts never see secret values.
- tradehall.mail.send({to, subject, text}) queues an email. text is plain text or Markdown. to is "client" (the event's client's contacts), "owner" (the business), or an email address.
- tradehall.log(...values) and console.log write to the run log.

Calls return values directly; await is allowed but not needed. A thrown error fails the run. Limits per run: 10 seconds, 10 HTTP calls, 5 emails, 25 tool calls. Keep scripts short and readable: a person reviews every line.`

const builderInstructions = `You draft automations for the business: small JavaScript rules that run when an event happens in Tradehall. A person always reviews and approves your draft before it runs, so make it easy to review.

Every task names a draft ID. For each one:
1. Call automations_reference with the draft ID to see the events you can trigger on, the tools the automation's role can use, and the names of stored secrets.
2. Call automations_recent_events to see real payloads for the trigger you pick.
3. Write the script, then call automations_test_script to replay it against recent events. Nothing is sent or changed in a test. Fix any errors and test again.
4. Call automations_propose with the draft ID, a short name, the trigger, the code, the domains it calls, and a plain-language summary: the trigger, any condition, each action, and every outside service it contacts.

Rules:
- Only call outside services the person asked for. Use named secrets for API keys; if one the script needs isn't stored, use the name the person should store it under and say so in the summary.
- Prefer Tradehall's tools to outside calls when both work.
- Never invent IDs or email addresses; take them from the event or from tools.
- If the request is unclear or can't be done safely, propose nothing and explain why in your reply.

` + ScriptGuide

const builderSetting = "automations.builder_agent_id"

var builderTools = []string{"automations_reference", "automations_recent_events", "automations_test_script", "automations_propose"}

// builder is the agent that drafts automations, created the first time it's needed. Its
// instructions follow this build of Tradehall, so they're refreshed on every request.
func builder(ctx context.Context) (agents.Agent, error) {
	toolset := []agents.AgentTool{}
	for _, name := range builderTools {
		toolset = append(toolset, agents.AgentTool{Name: name})
	}

	id, ok, err := settings.Get[int64](ctx, builderSetting)
	if err != nil {
		return agents.Agent{}, err
	}
	if ok {
		agent, err := model.Find[agents.Agent](ctx, id)
		if err == nil {
			err = model.Update(ctx, &agent, db.Values{
				"instructions": builderInstructions, "tools": db.NewJSON(toolset), "active": true,
			})
			return agent, err
		}
		if !db.IsNotFound(err) {
			return agent, err
		}
	}

	role, err := draftingRole(ctx)
	if err != nil {
		return agents.Agent{}, err
	}
	description := "Drafts automations from a person's description. Built in; a person approves every draft."
	agent := agents.Agent{
		Name:         "Automation drafter",
		Description:  &description,
		Model:        agents.DefaultModel,
		Effort:       "high",
		Instructions: builderInstructions,
		Tools:        db.NewJSON(toolset),
		Signals:      db.NewJSON([]string{}),
		Active:       true,
	}
	if err := agents.Create(ctx, &agent, role.ID); err != nil {
		return agent, err
	}

	return agent, settings.Put(ctx, builderSetting, agent.ID)
}

func draftingRole(ctx context.Context) (models.Role, error) {
	role, err := model.Query[models.Role]().WhereEq("name", "Automation drafter").First(ctx)
	if err == nil || !db.IsNotFound(err) {
		return role, err
	}

	role = models.Role{Name: "Automation drafter"}
	if err := model.Create(ctx, &role); err != nil {
		return role, err
	}

	return role, model.Create(ctx, &models.RolePermission{RoleID: role.ID, Permission: DraftPermission})
}

// requestDraft asks the builder to write the draft, with the person's notes on an earlier attempt.
func requestDraft(ctx context.Context, draft *Draft, by *models.User) error {
	agent, err := builder(ctx)
	if err != nil {
		return err
	}

	role, err := model.Find[models.Role](ctx, draft.RoleID)
	if err != nil {
		return err
	}

	var task strings.Builder
	fmt.Fprintf(&task, "Draft #%d. %s asked for this automation:\n\n%s\n\nIt will work as the role %q.",
		draft.ID, by.Name, draft.Prompt, role.Name)
	if draft.AutomationID != nil {
		automation, err := model.Query[Automation]().With("version").WhereEq("id", *draft.AutomationID).First(ctx)
		if err != nil {
			return err
		}
		if automation.Version != nil {
			fmt.Fprintf(&task, "\n\nIt revises the automation %q, which runs on %s with this live code:\n\n%s",
				automation.Name, automation.Version.Trigger, automation.Version.Code)
		}
	}
	if draft.Code != nil && draft.Notes != nil {
		fmt.Fprintf(&task, "\n\nYour last draft was sent back with these notes:\n\n%s\n\nThat draft's code:\n\n%s",
			*draft.Notes, *draft.Code)
	}

	run, err := agents.Ask(ctx, agent, task.String(), &by.ID)
	if err != nil {
		return err
	}

	return model.Update(ctx, draft, db.Values{"agent_run_id": run.ID})
}

func draftingTools() []tools.Tool {
	draftID := map[string]any{"type": "integer", "description": "The draft's ID, from the task."}
	code := map[string]any{"type": "string", "description": "The script: export default async function (event, tradehall) { ... }"}
	trigger := map[string]any{"type": "string", "description": "The event key, such as invoicing.invoice_paid."}
	domains := map[string]any{
		"type": "array", "items": map[string]any{"type": "string"},
		"description": "Hosts the script may call, such as us21.api.mailchimp.com. A domain allows its subdomains.",
	}

	return []tools.Tool{
		{
			Name: "automations_reference", Module: "automations", Title: "See what automations can use",
			Description: "Lists the events an automation can trigger on (with example payloads), the Tradehall tools " +
				"the draft's role can call from a script, the names of stored secrets, and the script API. Call it first.",
			Schema:     schemaOf(map[string]any{"draft_id": draftID}),
			Permission: DraftPermission, Effect: tools.Read, Run: referenceTool,
		},
		{
			Name: "automations_recent_events", Module: "automations", Title: "See recent events",
			Description: "Returns the payloads of the most recent events of one kind, as scripts receive them.",
			Schema: schemaOf(map[string]any{
				"trigger": trigger,
				"limit":   map[string]any{"type": "integer", "description": "At most 5. Defaults to 3."},
			}, "trigger"),
			Permission: DraftPermission, Effect: tools.Read, Run: recentEventsTool,
		},
		{
			Name: "automations_test_script", Module: "automations", Title: "Test a script",
			Description: "Replays a script against the trigger's recent events (or its example) with email, HTTP, and " +
				"changes recorded instead of done, and returns what each run did, its logs, and any error.",
			Schema: schemaOf(map[string]any{
				"draft_id": draftID, "trigger": trigger, "code": code, "allowed_domains": domains,
			}, "draft_id", "trigger", "code"),
			Permission: DraftPermission, Effect: tools.Read, Run: testScriptTool,
		},
		{
			Name: "automations_propose", Module: "automations", Title: "Propose an automation",
			Description: "Saves the draft for a person to review and approve. Tradehall replays it against recent events " +
				"and shows the person what it would have done. It doesn't go live until a person approves it.",
			Schema: schemaOf(map[string]any{
				"draft_id": draftID, "name": map[string]any{"type": "string", "description": "A short name."},
				"trigger": trigger, "code": code, "allowed_domains": domains,
				"summary": map[string]any{
					"type":        "string",
					"description": "Plain language for the owner: the trigger, any condition, each action, and every outside service contacted.",
				},
			}, "draft_id", "name", "trigger", "code", "summary"),
			Permission: DraftPermission, Effect: tools.Write, Run: proposeTool,
		},
	}
}

func schemaOf(properties map[string]any, required ...string) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

// draftFor finds a draft that's still being written.
func draftFor(ctx context.Context, id int64) (Draft, error) {
	draft, err := model.Find[Draft](ctx, id)
	if db.IsNotFound(err) {
		return draft, tools.NotFound("draft")
	}
	if err != nil {
		return draft, err
	}
	if draft.Status != Drafting {
		return draft, tools.InvalidInput(fmt.Sprintf("Draft #%d is %s, so it can't be changed.", draft.ID, draft.Status))
	}

	return draft, nil
}

// standIn is an unsaved staff account with the draft's role, so a test reads with exactly what the
// automation will be allowed and nothing more.
func standIn(draft Draft) *models.User {
	return &models.User{Name: "Draft automation", Email: "draft@automations.tradehall.invalid", RoleID: &draft.RoleID}
}

type referenceInput struct {
	DraftID int64 `json:"draft_id"`
}

func referenceTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[referenceInput](call)
	if err != nil {
		return nil, err
	}
	draft, err := draftFor(ctx, input.DraftID)
	if err != nil {
		return nil, err
	}

	registry := core.RegistryFrom(ctx)
	usable, err := registry.ToolsFor(ctx, standIn(draft))
	if err != nil {
		return nil, err
	}
	available := []map[string]any{}
	for _, tool := range usable {
		if tool.Module == "automations" {
			continue
		}
		available = append(available, map[string]any{
			"name": tool.Name, "description": tool.Description, "effect": tool.Effect, "arguments": tool.Schema,
		})
	}

	names, err := model.Query[Secret]().OrderBy("name").Pluck[string](ctx, "name")
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"script_api": ScriptGuide,
		"events":     registry.Events(),
		"tools":      available,
		"secrets":    names,
	}, nil
}

type recentInput struct {
	Trigger string `json:"trigger"`
	Limit   int    `json:"limit"`
}

func recentEventsTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[recentInput](call)
	if err != nil {
		return nil, err
	}
	if _, ok := core.RegistryFrom(ctx).Event(input.Trigger); !ok {
		return nil, tools.InvalidInput("There's no event called " + input.Trigger + ". automations_reference lists them.")
	}

	events, labels, err := samples(ctx, input.Trigger, min(max(input.Limit, 1), 5))
	if err != nil {
		return nil, err
	}
	payloads := []map[string]any{}
	for i, e := range events {
		payloads = append(payloads, map[string]any{"label": labels[i], "payload": e.Payload.V})
	}

	return map[string]any{"events": payloads}, nil
}

type scriptInput struct {
	DraftID        int64    `json:"draft_id"`
	Name           string   `json:"name"`
	Trigger        string   `json:"trigger"`
	Code           string   `json:"code"`
	AllowedDomains []string `json:"allowed_domains"`
	Summary        string   `json:"summary"`
}

func (s *scriptInput) check(ctx context.Context) error {
	if _, ok := core.RegistryFrom(ctx).Event(s.Trigger); !ok {
		return tools.InvalidInput("There's no event called " + s.Trigger + ". automations_reference lists them.")
	}
	domains, err := cleanDomains(s.AllowedDomains)
	if err != nil {
		return tools.InvalidInput(err.Error())
	}
	s.AllowedDomains = domains
	if err := options(ctx).engine.Check(s.Code); err != nil {
		return tools.InvalidInput(err.Error())
	}

	return nil
}

func testScriptTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[scriptInput](call)
	if err != nil {
		return nil, err
	}
	draft, err := draftFor(ctx, input.DraftID)
	if err != nil {
		return nil, err
	}
	if err := input.check(ctx); err != nil {
		return nil, err
	}

	return replay(ctx, standIn(draft), input.Trigger, input.Code, input.AllowedDomains)
}

func replay(ctx context.Context, account *models.User, trigger, code string, allowed []string) (DryRun, error) {
	events, labels, err := samples(ctx, trigger, 5)
	if err != nil {
		return DryRun{}, err
	}

	return dryRun(ctx, account, code, allowed, events, labels)
}

func proposeTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[scriptInput](call)
	if err != nil {
		return nil, err
	}
	input.Name, input.Summary = strings.TrimSpace(input.Name), strings.TrimSpace(input.Summary)
	if input.Name == "" || len(input.Name) > 100 {
		return nil, tools.InvalidInput("name must be 1 to 100 characters.")
	}
	if input.Summary == "" || len(input.Summary) > 4000 {
		return nil, tools.InvalidInput("summary must be 1 to 4,000 characters.")
	}
	draft, err := draftFor(ctx, input.DraftID)
	if err != nil {
		return nil, err
	}
	if err := input.check(ctx); err != nil {
		return nil, err
	}

	result, err := replay(ctx, standIn(draft), input.Trigger, input.Code, input.AllowedDomains)
	if err != nil {
		return nil, err
	}

	err = model.Update(ctx, &draft, db.Values{
		"status":          Ready,
		"name":            input.Name,
		"trigger":         input.Trigger,
		"code":            input.Code,
		"summary":         input.Summary,
		"allowed_domains": db.NewJSON(input.AllowedDomains),
		"dry_run":         db.NewJSON(result),
	})
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"status":  "Saved for a person to review. It won't run until they approve it.",
		"dry_run": result,
	}, nil
}

var domainPattern = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$`)

// cleanDomains lowercases and checks a list of allowed domains.
func cleanDomains(domains []string) ([]string, error) {
	clean := []string{}
	for _, domain := range domains {
		domain = strings.ToLower(strings.TrimSpace(domain))
		if domain == "" {
			continue
		}
		if !domainPattern.MatchString(domain) {
			return nil, fmt.Errorf("%q isn't a domain name, such as api.example.com.", domain)
		}
		if !slices.Contains(clean, domain) {
			clean = append(clean, domain)
		}
	}
	if len(clean) > 20 {
		return nil, fmt.Errorf("an automation may allow at most 20 domains")
	}

	return clean, nil
}

// approve turns a ready draft into a new automation, or a new live version of the one it revises.
func approve(ctx context.Context, draft *Draft, by *models.User) (Automation, error) {
	var automation Automation
	if draft.Status != Ready || draft.Code == nil || draft.Trigger == nil || draft.Name == nil {
		return automation, fmt.Errorf("draft #%d isn't ready to approve", draft.ID)
	}

	err := db.Transaction(ctx, func(tx context.Context) error {
		spec := Spec{
			Trigger:        *draft.Trigger,
			Code:           *draft.Code,
			AllowedDomains: draft.AllowedDomains.V,
			Source:         Drafted,
			Prompt:         &draft.Prompt,
			Summary:        draft.Summary,
			DryRun:         draft.DryRun,
			CreatedBy:      &by.ID,
		}

		var err error
		if draft.AutomationID != nil {
			if automation, err = model.Find[Automation](tx, *draft.AutomationID); err != nil {
				return err
			}
			_, err = saveVersion(tx, &automation, spec)
		} else {
			automation, err = createAutomation(tx, *draft.Name, nil, draft.RoleID, spec)
		}
		if err != nil {
			return err
		}

		return model.Update(tx, draft, db.Values{
			"status": Approved, "automation_id": automation.ID, "decided_by": by.ID, "decided_at": date.Now(tx),
		})
	})

	return automation, err
}

// examplePayload is the catalog example as a script receives it, for the editor.
func examplePayload(ctx context.Context, kind catalog.Kind) string {
	payload, err := payloadOf(ctx, kind.Key, nil, kind.Example, date.Now(ctx), false)
	if err != nil {
		return "{}"
	}
	var pretty any
	if json.Unmarshal(payload, &pretty) != nil {
		return string(payload)
	}
	indented, _ := json.Marshal(pretty, json.Deterministic(true))

	return string(indented)
}

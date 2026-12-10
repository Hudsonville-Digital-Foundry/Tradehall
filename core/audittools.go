package core

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/access"
	"tradehall/core/audit"
	"tradehall/core/tools"
)

func auditTools() []tools.Tool {
	kinds := []string{}
	for _, kind := range audit.Kinds {
		kinds = append(kinds, kind.Key)
	}
	vias := []string{}
	for _, via := range audit.Vias {
		vias = append(vias, via.Key)
	}

	return []tools.Tool{
		{
			Name: "audit_list", Module: "core", Title: "Read the audit log",
			Description: "The audit log of sensitive changes, newest first: who made each one (a person, an agent, or " +
				"Tradehall itself), how (web, mcp, agent, automation, or system), when, from which address, and what " +
				"changed. It covers settings, integrations, people and roles, portal views as a contact, client archiving " +
				"and staff assignments, invoices issued, voided, or paid by hand, contracts sent or withdrawn, agent " +
				"approvals, and every AI tool call that changed something or was refused. Use it to answer \"who changed " +
				"that, and when?\". Secrets are never logged. Read-only; the log can't be edited.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind":       map[string]any{"type": "string", "enum": kinds, "description": "Only this group of actions."},
					"action":     map[string]any{"type": "string", "description": "Only this exact action, such as invoice.voided or tool.called."},
					"via":        map[string]any{"type": "string", "enum": vias},
					"user_id":    map[string]any{"type": "integer", "description": "Only changes this person or agent account made."},
					"client_id":  map[string]any{"type": "integer", "description": "Only changes about this client."},
					"tool":       map[string]any{"type": "string", "description": "Only changes made by this tool, such as invoicing_void_invoice."},
					"query":      map[string]any{"type": "string", "description": "Part of the summary or the actor's name."},
					"since_days": map[string]any{"type": "integer", "minimum": 1, "description": "Only the last this many days."},
					"limit":      map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
				},
			},
			Permission: access.AuditLog,
			Effect:     tools.Read,
			Run:        listAudit,
		},
	}
}

type auditSearch struct {
	Kind      string `json:"kind"`
	Action    string `json:"action"`
	Via       string `json:"via"`
	UserID    int64  `json:"user_id"`
	ClientID  int64  `json:"client_id"`
	Tool      string `json:"tool"`
	Query     string `json:"query"`
	SinceDays int    `json:"since_days"`
	Limit     int    `json:"limit"`
}

func listAudit(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[auditSearch](call)
	if err != nil {
		return nil, err
	}
	if input.Limit <= 0 || input.Limit > 100 {
		input.Limit = 25
	}
	if input.Kind != "" && !slices.ContainsFunc(audit.Kinds, func(k audit.Kind) bool { return k.Key == input.Kind }) {
		return nil, tools.InvalidInput("kind must be one of the listed groups.")
	}

	query := model.Query[audit.Entry]()
	if input.Kind != "" {
		query = audit.OfKind(query, input.Kind)
	}
	if input.Action != "" {
		query = query.WhereEq("action", input.Action)
	}
	if input.Via != "" {
		query = query.WhereEq("via", input.Via)
	}
	if input.UserID != 0 {
		query = query.WhereEq("user_id", input.UserID)
	}
	if input.ClientID != 0 {
		query = query.WhereEq("client_id", input.ClientID)
	}
	if input.Tool != "" {
		query = query.WhereEq("tool", input.Tool)
	}
	if input.Query != "" {
		pattern := "%" + input.Query + "%"
		query = query.WhereGroup(func(q *model.Builder[audit.Entry]) *model.Builder[audit.Entry] {
			return q.WhereLike("summary", pattern, false).OrWhereLike("actor", pattern, false)
		})
	}
	if input.SinceDays > 0 {
		query = audit.Since(query, date.Now(ctx).Add(-time.Duration(input.SinceDays)*24*time.Hour))
	}

	entries, err := query.OrderByDesc("id").Limit(input.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}
	days, err := audit.KeepDays(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"entries": entries, "kept_for": audit.DescribeDays(days)}, nil
}

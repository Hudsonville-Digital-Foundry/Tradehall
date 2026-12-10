// Package auditlog is Settings > Audit log: who changed something sensitive, how, and when, and
// how long the log keeps it.
package auditlog

import (
	"errors"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/audit"
	"tradehall/core/lists"
	"tradehall/core/models"
)

// Row is one entry as the page shows it.
type Row struct {
	audit.Entry
	Client *string `json:"client"`
}

type choice struct {
	Days  int    `json:"days"`
	Label string `json:"label"`
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, access.AuditLog); err != nil {
		return web.Fail(err)
	}

	client, err := lists.ClientFilter[audit.Entry](r, nil, "audit_log.client_id")
	if err != nil {
		return web.Fail(err)
	}
	people, err := peopleFilter(r)
	if err != nil {
		return web.Fail(err)
	}
	now := date.Now(r)

	entries, list, err := lists.Get(r, model.Query[audit.Entry](), lists.Spec[audit.Entry]{
		SearchPlaceholder: "Find a change, person, or tool",
		Search: func(q *model.Builder[audit.Entry], pattern string) *model.Builder[audit.Entry] {
			return q.WhereLike("summary", pattern, false).OrWhereLike("actor", pattern, false).OrWhereLike("tool", pattern, false)
		},
		Sorts: map[string]string{"when": "audit_log.created_at", "actor": "lower(audit_log.actor)"},
		Sort:  "when", Direction: "desc", Tiebreak: "audit_log.id",
		PerPage: 50,
		Filters: []lists.Filter[audit.Entry]{
			{
				Key: "kind", Label: "Kind", Options: options(audit.Kinds),
				Apply: audit.OfKind,
			},
			lists.Is[audit.Entry]("via", "Via", "via", options(audit.Vias)...),
			people,
			client,
			{
				Key: "since", Label: "When",
				Options: []lists.Option{{Value: "1", Label: "Last 24 hours"}, {Value: "7", Label: "Last 7 days"}, {Value: "30", Label: "Last 30 days"}, {Value: "90", Label: "Last 90 days"}},
				Apply: func(q *model.Builder[audit.Entry], value string) *model.Builder[audit.Entry] {
					days, _ := strconv.Atoi(value)
					return audit.Since(q, now.Add(-time.Duration(days)*24*time.Hour))
				},
			},
		},
	})
	if err != nil {
		return web.Fail(err)
	}

	rows, err := withClients(r, entries)
	if err != nil {
		return web.Fail(err)
	}
	keep, err := audit.KeepDays(r)
	if err != nil {
		return web.Fail(err)
	}
	choices := []choice{}
	for _, days := range audit.KeepDayChoices {
		choices = append(choices, choice{Days: days, Label: audit.DescribeDays(days)})
	}

	return inertia.Render("Settings/AuditLog", inertia.Props{
		"entries": rows, "list": list, "keep_days": keep, "keep_choices": choices,
	})
}

type Retention struct {
	KeepDays int `json:"keep_days"`
}

func (f *Retention) Rules() validation.Rules {
	return validation.For(f)
}

// Update sets how long the log keeps entries. It isn't offered as an AI tool: the log records what
// agents and MCP clients do, so only a person may shorten it.
func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.AuditLog); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Retention]()
	if err != nil {
		return web.Fail(err)
	}
	if err := audit.SetKeepDays(r, form.KeepDays); err != nil {
		if errors.Is(err, audit.ErrKeepDays) {
			return web.Invalid("keep_days", "Pick one of the periods offered.")
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "The audit log now keeps entries "+keepPhrase(form.KeepDays)+".")

	return web.Back()
}

func keepPhrase(days int) string {
	if days == audit.Forever {
		return "forever"
	}

	return "for " + audit.DescribeDays(days)
}

func options(kinds []audit.Kind) []lists.Option {
	out := make([]lists.Option, 0, len(kinds))
	for _, kind := range kinds {
		out = append(out, lists.Option{Value: kind.Key, Label: kind.Label})
	}

	return out
}

// peopleFilter offers every staff account, agents included, since any of them may be in the log.
func peopleFilter(r *web.Request) (lists.Filter[audit.Entry], error) {
	staff, err := model.Query[models.User]().WhereNull("client_id").OrderBy("name").Get(r)
	if err != nil {
		return lists.Filter[audit.Entry]{}, err
	}
	people := []lists.Option{}
	for _, person := range staff {
		people = append(people, lists.Option{Value: strconv.FormatInt(person.ID, 10), Label: person.Name})
	}

	return lists.Filter[audit.Entry]{
		Key: "person", Label: "Who", Options: people,
		Apply: func(q *model.Builder[audit.Entry], value string) *model.Builder[audit.Entry] {
			return q.WhereEq("user_id", value)
		},
	}, nil
}

func withClients(r *web.Request, entries []audit.Entry) ([]Row, error) {
	ids := []int64{}
	for _, entry := range entries {
		if entry.ClientID != nil {
			ids = append(ids, *entry.ClientID)
		}
	}
	names := map[int64]string{}
	if len(ids) > 0 {
		clients, err := model.Query[models.Client]().WhereIn("id", ids).Get(r)
		if err != nil {
			return nil, err
		}
		for _, client := range clients {
			names[client.ID] = client.Name
		}
	}

	rows := make([]Row, 0, len(entries))
	for _, entry := range entries {
		row := Row{Entry: entry}
		if entry.ClientID != nil {
			if name, ok := names[*entry.ClientID]; ok {
				row.Client = &name
			}
		}
		rows = append(rows, row)
	}

	return rows, nil
}

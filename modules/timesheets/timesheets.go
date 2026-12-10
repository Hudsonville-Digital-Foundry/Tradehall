// Package timesheets is a sample module that logs hours against a client and hands them to
// invoicing.
//
// It touches nothing in core or in the invoicing module. It adds a tab to the client page,
// declares a permission, and records billable items through core/billing, which is everything a
// third-party module needs to plug into Tradehall.
package timesheets

import (
	"context"
	"errors"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/routing"
	"go.laravel.com/schema"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/billing"
	"tradehall/core/catalog"
	"tradehall/core/dashboard"
	"tradehall/core/models"
	"tradehall/core/tools"
)

const logTime = "timesheets.time.log"

type Timesheets struct {
	core.Defaults

	// rate is what an hour of logged time bills at. TIMESHEETS_HOURLY_RATE sets it.
	rate numeric.Decimal
}

func New() *Timesheets {
	return &Timesheets{}
}

func from(ctx context.Context) *Timesheets {
	return laravel.ServicesOf[*Timesheets](ctx)
}

func (t *Timesheets) Register(app *laravel.Registrar) error {
	rate, err := numeric.Parse(app.Env().String("TIMESHEETS_HOURLY_RATE", "125.00"))
	if err != nil {
		return errors.New("TIMESHEETS_HOURLY_RATE must be a decimal number")
	}
	t.rate = rate

	app.Services(t)
	app.Migrations(db.Migration{Name: "2026_12_02_300000_create_time_entries_table", Run: createTimeEntriesTable})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/clients/{client}/time", index)
			route.Post("/clients/{client}/time", store)
		})
	})

	return nil
}

func (*Timesheets) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "timesheets",
		Name:        "Timesheets",
		Version:     "0.1.0",
		Description: "Log hours against a client and bill them through invoicing.",
	}
}

func (*Timesheets) Permissions() []core.Permission {
	return []core.Permission{{Key: logTime, Label: "Log time", Resource: entryResource.Type}}
}

// entryResource is what grant conditions on logging time can test, so a role can be limited to
// the clients someone looks after.
var entryResource = access.Resource{Type: "time_entry", Columns: map[string]string{"client_id": "client_id"}}

func (*Timesheets) Resources() []access.Resource {
	return []access.Resource{entryResource}
}

func (*Timesheets) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Time", Path: "/clients/{client}/time", Group: core.ClientWork, Order: 60, Permission: logTime}}
}

func (*Timesheets) Tools() []tools.Tool {
	return []tools.Tool{{
		Name: "timesheets_log_time", Module: "timesheets", Title: "Log time",
		Description: "Log hours worked for a client. The hours become unbilled work at the hourly rate and go " +
			"on the client's next invoice.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"client_id":   map[string]any{"type": "integer"},
				"hours":       map[string]any{"type": []string{"number", "string"}, "description": "Between 0.25 and 24."},
				"description": map[string]any{"type": "string"},
				"worked_on":   map[string]any{"type": "string", "description": "YYYY-MM-DD. Defaults to today."},
			},
			"required": []string{"client_id", "hours", "description"},
		},
		Permission: logTime,
		Effect:     tools.Write,
		Run:        logTool,
	}, {
		Name: "timesheets_list_time", Module: "timesheets", Title: "List logged time",
		Description: "Time logged, newest first, with who logged it and the total hours. Filter by client, by " +
			"date range, or to your own entries.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"client_id": map[string]any{"type": "integer"},
				"from":      map[string]any{"type": "string", "description": "YYYY-MM-DD, the first day to include."},
				"to":        map[string]any{"type": "string", "description": "YYYY-MM-DD, the last day to include."},
				"mine":      map[string]any{"type": "boolean"},
			},
		},
		Permission: logTime,
		Effect:     tools.Read,
		Run:        listTool,
	}}
}

type timeFilter struct {
	ClientID *int64     `json:"client_id"`
	From     *date.Date `json:"from"`
	To       *date.Date `json:"to"`
	Mine     bool       `json:"mine"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[timeFilter](call)
	if err != nil {
		return nil, err
	}

	visible, err := access.Scope[TimeEntry](ctx, call.User, logTime, entryResource)
	if err != nil {
		return nil, err
	}
	query := model.Query[TimeEntry]().Scope(visible).With("user").OrderByDesc("worked_on").OrderByDesc("id")
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.From != nil {
		query = query.Where("worked_on", ">=", *input.From)
	}
	if input.To != nil {
		query = query.Where("worked_on", "<=", *input.To)
	}
	if input.Mine {
		query = query.WhereEq("user_id", call.User.ID)
	}
	entries, err := query.Limit(200).Get(ctx)
	if err != nil {
		return nil, err
	}

	total := numeric.FromInt(0)
	listed := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		total = total.Add(entry.Hours)
		row := map[string]any{
			"id": entry.ID, "client_id": entry.ClientID, "worked_on": entry.WorkedOn, "hours": entry.Hours,
			"description": entry.Description,
		}
		if entry.User != nil {
			row["user"] = map[string]any{"id": entry.User.ID, "name": entry.User.Name}
		}
		listed = append(listed, row)
	}

	return map[string]any{"entries": listed, "total_hours": total}, nil
}

func (*Timesheets) Events() []catalog.Kind {
	return []catalog.Kind{{
		Key:         "timesheets.time_logged",
		Module:      "timesheets",
		Label:       "Time logged",
		Description: "Someone logged time for a client. The hours also went to billing at the hourly rate.",
		Example: map[string]any{
			"entry": map[string]any{"id": 88, "client_id": 7, "user_id": 3, "worked_on": "2026-12-04", "hours": "1.50", "description": "Replaced the front desk switch"},
			"user":  map[string]any{"id": 3, "name": "Sam Ortiz", "email": "sam@example.test"},
		},
	}}
}

func (*Timesheets) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 40, Permission: logTime, Load: week}}
}

func createTimeEntriesTable(ctx context.Context) error {
	return schema.Create(ctx, "time_entries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Date("worked_on")
		table.Decimal("hours", 6, 2)
		table.String("description")
		table.ForeignID("billable_item_id").Nullable().Constrained().NullOnDelete()
		table.Timestamps()

		table.Index("client_id", "worked_on")
	})
}

type TimeEntry struct {
	ID             int64           `json:"id"`
	ClientID       int64           `json:"client_id"`
	UserID         int64           `json:"user_id"`
	WorkedOn       date.Date       `json:"worked_on"`
	Hours          numeric.Decimal `json:"hours"`
	Description    string          `json:"description"`
	BillableItemID *int64          `json:"billable_item_id"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`

	User *models.User `json:"user,omitzero" model:"belongs_to"`
}

// Log records hours and hands them to billing at the configured hourly rate.
func Log(ctx context.Context, user *models.User, clientID int64, workedOn date.Date, hours numeric.Decimal, description string) (TimeEntry, error) {
	entry := TimeEntry{
		ClientID:    clientID,
		UserID:      user.ID,
		WorkedOn:    workedOn,
		Hours:       hours,
		Description: description,
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &entry); err != nil {
			return err
		}

		item, err := billing.Record(ctx, billing.NewItem{
			ClientID:    clientID,
			Source:      "timesheets",
			Description: description + " (" + workedOn.String() + ")",
			Quantity:    hours,
			UnitPrice:   from(ctx).rate,
		})
		if err != nil {
			return err
		}

		return model.Update(ctx, &entry, db.Values{"billable_item_id": item.ID})
	})
	if err != nil {
		return entry, err
	}

	err = catalog.Publish(ctx, "timesheets.time_logged", &clientID, map[string]any{
		"entry": entry,
		"user":  map[string]any{"id": user.ID, "name": user.Name, "email": user.Email},
	})

	return entry, err
}

// trim shows 4.50 as "4.5" and 3.00 as "3".
func trim(hours numeric.Decimal) string {
	text := hours.Round(2).String()
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}

	return text
}

// week is the hours the signed-in person logged since Monday, next to the whole team's.
func week(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	monday := date.Of(dashboard.StartOfWeek(date.Now(ctx)))
	entries, err := model.Query[TimeEntry]().Where("worked_on", ">=", monday).Get(ctx)
	if err != nil {
		return nil, err
	}

	mine, team := numeric.FromInt(0), numeric.FromInt(0)
	for _, entry := range entries {
		team = team.Add(entry.Hours)
		if entry.UserID == user.ID {
			mine = mine.Add(entry.Hours)
		}
	}

	return []dashboard.Widget{
		dashboard.HoursStat("Your hours this week", mine).WithDetail(trim(team) + " h by the whole team"),
	}, nil
}

type toolEntry struct {
	ClientID    int64           `json:"client_id"`
	Hours       numeric.Decimal `json:"hours"`
	Description string          `json:"description"`
	WorkedOn    *date.Date      `json:"worked_on"`
}

func logTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[toolEntry](call)
	if err != nil {
		return nil, err
	}

	today := date.Of(date.Now(ctx))
	workedOn := today
	if input.WorkedOn != nil {
		workedOn = *input.WorkedOn
	}

	if input.Hours.Cmp(numeric.MustParse("0.25")) < 0 || input.Hours.Cmp(numeric.FromInt(24)) > 0 {
		return nil, tools.InvalidInput("hours must be between 0.25 and 24.")
	}
	if workedOn.After(today) {
		return nil, tools.InvalidInput("worked_on can't be in the future.")
	}
	if strings.TrimSpace(input.Description) == "" {
		return nil, tools.InvalidInput("description is required.")
	}

	if _, err := model.Find[models.Client](ctx, input.ClientID); db.IsNotFound(err) {
		return nil, tools.NotFound("client")
	} else if err != nil {
		return nil, err
	}
	if allowed, err := access.MayUseForClient(ctx, call.User, logTime, input.ClientID); err != nil {
		return nil, err
	} else if !allowed {
		return nil, tools.NotFound("client")
	}

	entry, err := Log(ctx, call.User, input.ClientID, workedOn, input.Hours, input.Description)
	if err != nil {
		return nil, err
	}

	return map[string]any{"entry": entry}, nil
}

// Rate is what an hour of logged time bills at, for other modules that price work in hours.
func Rate(ctx context.Context) numeric.Decimal {
	return from(ctx).rate
}

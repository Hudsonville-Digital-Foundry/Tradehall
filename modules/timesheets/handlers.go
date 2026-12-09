package timesheets

import (
	"net/http"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
)

type NewEntry struct {
	WorkedOn    date.Date       `json:"worked_on"`
	Hours       numeric.Decimal `json:"hours"`
	Description string          `json:"description"`
}

func (f *NewEntry) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.WorkedOn, rule.Required, rule.TodayOrBefore),
		rule.Field(&f.Hours, rule.Required, rule.DecimalBetween(0, 2), rule.Min(0.25), rule.Max(24)),
		rule.Field(&f.Description, rule.Required, rule.Max(255)),
	)
}

// clientFor loads the route's client for someone who may log time for it.
func clientFor(r *web.Request) (models.Client, error) {
	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return client, err
	}
	if allowed, err := access.MayUseForClient(r, models.CurrentUser(r), logTime, client.ID); err != nil {
		return client, err
	} else if !allowed {
		return client, &web.Error{Status: http.StatusNotFound}
	}

	return client, nil
}

func index(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), logTime); err != nil {
		return web.Fail(err)
	}

	client, err := clientFor(r)
	if err != nil {
		return web.Fail(err)
	}

	entries, err := model.Query[TimeEntry]().
		With("user").
		WhereEq("client_id", client.ID).
		OrderByDesc("worked_on").
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Timesheets/ClientTab", inertia.Props{
		"client":      client,
		"entries":     entries,
		"today":       date.Of(date.Now(r)),
		"hourly_rate": from(r).rate.String(),
	})
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, logTime); err != nil {
		return web.Fail(err)
	}

	client, err := clientFor(r)
	if err != nil {
		return web.Fail(err)
	}

	input, err := r.Validate[NewEntry]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := Log(r, user, client.ID, input.WorkedOn, input.Hours, input.Description); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Time logged.")

	return web.Redirect("/clients/" + strconv.FormatInt(client.ID, 10) + "/time")
}

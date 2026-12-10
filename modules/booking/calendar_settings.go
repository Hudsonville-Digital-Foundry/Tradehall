package booking

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/integrations"
	"tradehall/core/models"
)

// ListedCalendar is a calendar with the name of the person it belongs to.
type ListedCalendar struct {
	Calendar
	Owner string `json:"owner"`
}

func listCalendars(ctx context.Context) ([]ListedCalendar, error) {
	calendars, err := model.Query[Calendar]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(calendars))
	for i, calendar := range calendars {
		ids[i] = calendar.UserID
	}
	users, err := model.Query[models.User]().WhereIn("id", ids).Get(ctx)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for _, user := range users {
		names[user.ID] = user.Name
	}
	listed := make([]ListedCalendar, len(calendars))
	for i, calendar := range calendars {
		listed[i] = ListedCalendar{Calendar: calendar, Owner: names[calendar.UserID]}
	}

	return listed, nil
}

func calendarsIndex(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageBooking); err != nil {
		return web.Fail(err)
	}
	calendars, err := listCalendars(r)
	if err != nil {
		return web.Fail(err)
	}
	options, err := CurrentOptions(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Booking/Calendars", inertia.Props{"calendars": calendars, "timezone": options.Timezone})
}

type CalendarForm struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func (f *CalendarForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(120)),
		rule.Field(&f.URL, rule.Required, rule.Max(2_000)),
	)
}

// calendarsStore handles POST /settings/calendars: the calendar is read before it's saved, so a
// bad address says so at once.
func calendarsStore(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageBooking); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[CalendarForm]()
	if err != nil {
		return web.Fail(err)
	}
	calendar, err := AddCalendar(r, user.ID, form.Name, form.URL)
	if bad := (*BadAddress)(nil); errors.As(err, &bad) {
		return web.Back().WithError("url", bad.Message)
	} else if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", fmt.Sprintf("%s connected, with %s in the next six months.", calendar.Name, plural(calendar.BusyCount, "busy time")))

	return web.Redirect("/settings/calendars")
}

type CalendarRename struct {
	Name string `json:"name"`
}

func (f *CalendarRename) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(120)))
}

func calendarsUpdate(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageBooking); err != nil {
		return web.Fail(err)
	}
	calendar, err := model.FromRoute[Calendar](r, "calendar")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[CalendarRename]()
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &calendar, map[string]any{"name": form.Name}); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/settings/calendars")
}

func calendarsDestroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageBooking); err != nil {
		return web.Fail(err)
	}
	calendar, err := model.FromRoute[Calendar](r, "calendar")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &calendar); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", calendar.Name+" disconnected. Its busy times no longer block bookings.")

	return web.Redirect("/settings/calendars")
}

// calendarSyncsStore handles POST /settings/calendars/syncs: read every calendar now.
func calendarSyncsStore(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageBooking); err != nil {
		return web.Fail(err)
	}
	read, failed, err := SyncCalendars(r)
	if err != nil {
		return web.Fail(err)
	}
	message := fmt.Sprintf("Read %s.", plural(read, "calendar"))
	if failed > 0 {
		message = fmt.Sprintf("Read %s; %d couldn't be read.", plural(read, "calendar"), failed)
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect("/settings/calendars")
}

func calendarStatus(ctx context.Context) (integrations.Status, error) {
	calendars, err := listCalendars(ctx)
	if err != nil || len(calendars) == 0 {
		return integrations.Status{}, err
	}
	facts := []integrations.Fact{}
	for _, calendar := range calendars {
		value := fmt.Sprintf("%s's, %s, %s", calendar.Owner, calendar.Host, plural(calendar.BusyCount, "busy time"))
		if calendar.LastError != nil {
			value += ". Last error: " + *calendar.LastError
		}
		facts = append(facts, integrations.Fact{Label: calendar.Name, Value: value})
	}

	return integrations.Status{Connected: true, Account: plural(len(calendars), "calendar"), Facts: facts}, nil
}

func testCalendars(ctx context.Context, _ string) (string, error) {
	read, failed, err := SyncCalendars(ctx)
	switch {
	case err != nil:
		return "", err
	case read == 0:
		return "", errors.New("no calendar is connected")
	case failed > 0:
		return "", fmt.Errorf("%d of %s couldn't be read; see Settings > Booking > Calendars", failed, plural(read, "calendar"))
	}

	return fmt.Sprintf("Read %s.", plural(read, "calendar")), nil
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}

	return fmt.Sprintf("%d %ss", n, word)
}

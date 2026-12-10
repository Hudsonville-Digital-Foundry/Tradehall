package booking

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/lists"
	"tradehall/core/models"
)

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewAppointments); err != nil {
		return web.Fail(err)
	}
	now := date.Now(r)
	services, err := model.Query[Service]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	serviceOptions := make([]lists.Option, len(services))
	for i, service := range services {
		serviceOptions[i] = lists.Option{Value: strconv.FormatInt(service.ID, 10), Label: service.Name}
	}
	// Past bookings read newest first unless someone picks another order.
	direction := "asc"
	if r.URL.Query().Get("when") == "past" {
		direction = "desc"
	}
	appointments, list, err := lists.Get(r, model.Query[Appointment]().With("service"), lists.Spec[Appointment]{
		SearchPlaceholder: "Find a name, business, email, or phone",
		Search: func(q *model.Builder[Appointment], pattern string) *model.Builder[Appointment] {
			return q.WhereLike("appointments.name", pattern, false).OrWhereLike("appointments.company", pattern, false).
				OrWhereLike("appointments.email", pattern, false).OrWhereLike("appointments.phone", pattern, false)
		},
		Sorts: map[string]string{"when": "appointments.starts_at", "who": "lower(coalesce(appointments.company, appointments.name))"},
		Sort:  "when", Direction: direction, Tiebreak: "appointments.id",
		Filters: []lists.Filter[Appointment]{
			{
				Key: "when", Label: "When", Default: "upcoming", Tabs: true,
				Options: []lists.Option{{Value: "upcoming", Label: "Upcoming"}, {Value: "past", Label: "Past"}},
				Apply: func(q *model.Builder[Appointment], value string) *model.Builder[Appointment] {
					if value == "past" {
						return q.Where("appointments.starts_at", "<=", now)
					}

					return q.Where("appointments.starts_at", ">", now)
				},
			},
			lists.Is[Appointment]("status", "Status", "appointments.status",
				lists.Option{Value: string(Booked), Label: "Booked"}, lists.Option{Value: string(Cancelled), Label: "Cancelled"}),
			lists.Is[Appointment]("service", "Service", "appointments.service_id", serviceOptions...),
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	options, err := CurrentOptions(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, manageBooking)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Booking/Index", inertia.Props{
		"appointments": appointments, "list": list, "timezone": options.Timezone,
		"enabled": options.Enabled, "public_url": urls.To(r, "/book"), "can_manage": canManage,
	})
}

// destroy handles DELETE /appointments/{appointment}: staff cancel, and the person is emailed.
func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageBooking); err != nil {
		return web.Fail(err)
	}
	appointment, err := model.FromRoute[Appointment](r, "appointment")
	if err != nil {
		return web.Fail(err)
	}
	if err := Cancel(r, &appointment, true); errors.Is(err, ErrClosed) {
		return web.Fail(&web.Error{Status: http.StatusConflict, Message: "Only an upcoming booking can be cancelled."})
	} else if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Cancelled, and "+appointment.Name+" was emailed.")

	return web.Back()
}

func editSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageBooking); err != nil {
		return web.Fail(err)
	}
	options, err := CurrentOptions(r)
	if err != nil {
		return web.Fail(err)
	}
	token, err := feedToken(r)
	if err != nil {
		return web.Fail(err)
	}
	services, err := model.Query[Service]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Booking/Settings", inertia.Props{
		"options": options, "services": services, "public_url": urls.To(r, "/book"),
		"feed_url": urls.To(r, "/book/feed/"+token+".ics"), "timezones": timezones,
	})
}

type OptionsForm struct {
	Enabled       bool      `json:"enabled"`
	Timezone      string    `json:"timezone"`
	Hours         [7]Window `json:"hours"`
	BufferMinutes int       `json:"buffer_minutes"`
	NoticeHours   int       `json:"notice_hours"`
	WindowDays    int       `json:"window_days"`
	NotifyEmail   string    `json:"notify_email"`
	NewFeedToken  bool      `json:"new_feed_token"`
	// BlockedDates is left out by older clients, which keeps the saved ones.
	BlockedDates *[]BlockedDate `json:"blocked_dates"`
}

func (f *OptionsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Timezone, rule.Required, rule.Max(64)),
		rule.Field(&f.BufferMinutes, rule.Min(0), rule.Max(240)),
		rule.Field(&f.NoticeHours, rule.Min(0), rule.Max(720)),
		rule.Field(&f.WindowDays, rule.Min(1), rule.Max(180)),
		rule.Field(&f.NotifyEmail, rule.Email, rule.Max(255)),
	)
}

func updateSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageBooking); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[OptionsForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !slices.Contains(timezones, form.Timezone) {
		return web.Back().WithError("timezone", "Choose a time zone from the list.")
	}
	for _, window := range form.Hours {
		if !validWindow(window) {
			return web.Back().WithError("hours", "Each open day needs a start before its end.")
		}
	}
	options, err := CurrentOptions(r)
	if err != nil {
		return web.Fail(err)
	}
	if form.BlockedDates != nil {
		blocked, err := cleanBlockedDates(*form.BlockedDates)
		if err != nil {
			return web.Back().WithError("blocked_dates", err.Error())
		}
		options.BlockedDates = blocked
	}
	options.Enabled, options.Timezone, options.Hours = form.Enabled, form.Timezone, form.Hours
	options.BufferMinutes, options.NoticeHours, options.WindowDays = form.BufferMinutes, form.NoticeHours, form.WindowDays
	options.NotifyEmail = strings.TrimSpace(form.NotifyEmail)
	if form.NewFeedToken {
		options.FeedToken = randomToken()
	}
	if err := SaveOptions(r, options); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Booking settings saved.")

	return web.Redirect("/settings/booking")
}

type ServiceForm struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Minutes     int     `json:"minutes"`
	Active      bool    `json:"active"`
}

func (f *ServiceForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Description, rule.Max(2_000)),
		rule.Field(&f.Minutes, rule.Required, rule.Min(15), rule.Max(600)),
	)
}

func storeService(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageBooking); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ServiceForm]()
	if err != nil {
		return web.Fail(err)
	}
	slug, err := uniqueSlug(r, form.Name, 0)
	if err != nil {
		return web.Fail(err)
	}
	service := Service{Name: form.Name, Slug: slug, Description: form.Description, Minutes: form.Minutes, Active: form.Active}
	if err := model.Create(r, &service); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", service.Name+" added.")

	return web.Redirect("/settings/booking")
}

func updateService(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageBooking); err != nil {
		return web.Fail(err)
	}
	service, err := model.FromRoute[Service](r, "service")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ServiceForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &service, map[string]any{
		"name": form.Name, "description": form.Description, "minutes": form.Minutes, "active": form.Active,
	}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", service.Name+" saved.")

	return web.Redirect("/settings/booking")
}

func uniqueSlug(r *web.Request, name string, except int64) (string, error) {
	base := slugify(name)
	slug := base
	for n := 2; ; n++ {
		taken, err := model.Query[Service]().WhereEq("slug", slug).WhereNe("id", except).Exists(r)
		if err != nil || !taken {
			return slug, err
		}
		slug = base + "-" + strconv.Itoa(n)
	}
}

func slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, c := range strings.ToLower(name) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteRune(c)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "service"
	}

	return slug
}

// validWindow accepts a closed day (both empty) or an open one with a start before its end.
func validWindow(window Window) bool {
	if window.Start == "" && window.End == "" {
		return true
	}
	start, err := time.Parse("15:04", window.Start)
	if err != nil {
		return false
	}
	end, err := time.Parse("15:04", window.End)

	return err == nil && start.Before(end)
}

// cleanBlockedDates checks each date, trims labels, drops repeats, and sorts them.
func cleanBlockedDates(dates []BlockedDate) ([]BlockedDate, error) {
	if len(dates) > 366 {
		return nil, errors.New("Block at most 366 dates.")
	}
	cleaned := []BlockedDate{}
	for _, blocked := range dates {
		day, err := time.Parse(time.DateOnly, strings.TrimSpace(blocked.Date))
		if err != nil {
			return nil, errors.New("Each blocked date needs a day, such as 2026-12-25.")
		}
		label := strings.TrimSpace(blocked.Label)
		if len(label) > 80 {
			return nil, errors.New("Keep each note to 80 characters.")
		}
		key := day.Format(time.DateOnly)
		if !slices.ContainsFunc(cleaned, func(b BlockedDate) bool { return b.Date == key }) {
			cleaned = append(cleaned, BlockedDate{Date: key, Label: label})
		}
	}
	slices.SortFunc(cleaned, func(a, b BlockedDate) int { return strings.Compare(a.Date, b.Date) })

	return cleaned, nil
}

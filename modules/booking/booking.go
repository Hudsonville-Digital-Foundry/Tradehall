// Package booking lets people book time, such as a Tech Checkup, from a public page. Each booking
// files under a lead, gets a confirmation with a calendar invite and a reminder the day before,
// and shows on a calendar feed staff subscribe to.
package booking

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"

	"tradehall/core"
	"tradehall/core/catalog"
	"tradehall/core/dashboard"
	"tradehall/core/signals"
	"tradehall/core/tools"
)

const (
	viewAppointments = "booking.appointments.view"
	manageBooking    = "booking.appointments.manage"
)

//go:embed resources/views
var views embed.FS

type Booking struct {
	core.Defaults
}

func New() *Booking {
	return &Booking{}
}

func (*Booking) Register(app *laravel.Registrar) error {
	files, err := fs.Sub(views, "resources/views")
	if err != nil {
		return err
	}
	app.Views("booking", files)

	app.Migrations(
		db.Migration{Name: "2026_12_08_200000_create_booking_tables", Run: createBookingTables},
		db.Migration{Name: "2026_12_08_200100_add_the_tech_checkup_service", Run: seedTechCheckup},
	)
	app.Listeners(
		laravel.Listen(emailBooked),
		laravel.Listen(emailCancelled),
		laravel.Listen(publishBooked),
		laravel.Listen(publishCancelled),
		laravel.Listen(signalBooked),
	)
	app.Commands(&remindCommand{})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Command("booking:remind").Cron("10 * * * *").WithoutOverlapping()
	})

	app.Bare(func(route *routing.Router, _ *config.Config) {
		route.Get("/book/feed/{token}", feed).Middleware(middleware.ThrottlePerMinute(30))
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Get("/book", publicIndex)
		route.Get("/book/{service}", publicShow)
		route.Post("/book/{service}", publicStore).Middleware(middleware.ThrottlePerMinute(10))
		route.Get("/book/manage/{token}", manageShow)
		route.Put("/book/manage/{token}", manageUpdate).Middleware(middleware.ThrottlePerMinute(10))
		route.Delete("/book/manage/{token}", manageDestroy).Middleware(middleware.ThrottlePerMinute(10))

		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/appointments", index)
			route.Delete("/appointments/{appointment}", destroy)

			route.Get("/settings/booking", editSettings)
			route.Put("/settings/booking", updateSettings)
			route.Post("/settings/booking/services", storeService)
			route.Put("/settings/booking/services/{service}", updateService)
		})
	})

	return nil
}

func (*Booking) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "booking",
		Name:        "Booking",
		Version:     "0.1.0",
		Description: "A public page to book time, with invites, reminders, and a calendar feed. Bookings become leads.",
	}
}

func (*Booking) Permissions() []core.Permission {
	return []core.Permission{
		{Key: viewAppointments, Label: "View bookings"},
		{Key: manageBooking, Label: "Cancel bookings and set up booking"},
	}
}

func (*Booking) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Bookings", Href: "/appointments", Group: core.NavSales, Icon: "calendar", Order: 7, Permission: viewAppointments}}
}

func (*Booking) Settings() []core.SettingsSection {
	return []core.SettingsSection{{
		Label:       "Booking",
		Href:        "/settings/booking",
		Description: "The public booking page: what can be booked, your hours, and the calendar feed.",
		Group:       core.Services,
		Permission:  manageBooking,
		Keywords:    []string{"appointments", "hours", "calendar", "ics"},
	}}
}

func (*Booking) Signals() []signals.Kind {
	return []signals.Kind{{Key: "booking.appointment_booked", Label: "Someone books time on the booking page"}}
}

func (*Booking) Events() []catalog.Kind {
	return catalogKinds()
}

func (*Booking) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 14, Permission: viewAppointments, Load: loadDashboard}}
}

func (*Booking) Tools() []tools.Tool {
	return allTools()
}

func (*Booking) Tour() []core.TourStep {
	return []core.TourStep{{
		Key:   "booking.appointments",
		Title: "Bookings",
		Body:  "Times people booked on your public booking page, such as Tech Checkups. Each booking becomes a lead, and the person gets an invite and a reminder the day before.",
		Try:   "Open Settings > Booking to set your hours and copy the calendar feed into Google Calendar.",
		Href:  "/appointments",
	}}
}

type remindCommand struct{}

func (*remindCommand) Name() string { return "booking:remind" }
func (*remindCommand) Description() string {
	return "Email a reminder to everyone whose booking starts within a day"
}

func (*remindCommand) Run(ctx context.Context, out *console.Console) error {
	sent, err := Remind(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Sent %d booking reminders.", sent))

	return nil
}

// Package notifications sends staff notifications to their phones and browsers with Web Push.
//
// A person turns notifications on for each device under Settings > Notifications: on an iPhone,
// from Tradehall added to the Home Screen. Tradehall signs pushes with its own VAPID key, so no
// outside account is involved. Every signal a module sends notifies (a client opens a ticket, an
// invoice is paid), and modules send other moments with notify.Send. Each person picks which
// kinds they get.
package notifications

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"

	"tradehall/core"
	"tradehall/core/tools"
)

type Notifications struct {
	core.Defaults
}

func New() *Notifications {
	return &Notifications{}
}

func (m *Notifications) Register(app *laravel.Registrar) error {
	app.Services(m)
	app.Migrations(db.Migration{Name: "2026_12_11_500000_create_push_devices_table", Run: createDevicesTable})
	app.Listeners(laravel.Listen(fromSignal), laravel.Listen(fromNote))
	app.Jobs(Push{})

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/settings/notifications", edit)
			route.Put("/settings/notifications", update)
			route.Post("/settings/notifications/devices", storeDevice)
			route.Delete("/settings/notifications/devices/{device}", destroyDevice)
			route.Post("/settings/notifications/tests", storeTest)
		})
	})

	return nil
}

func (*Notifications) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "notifications",
		Name:        "Notifications",
		Version:     "0.1.0",
		Description: "Phone and browser notifications for staff, sent with Web Push from Tradehall itself.",
	}
}

func (*Notifications) Settings() []core.SettingsSection {
	return []core.SettingsSection{{
		Label:       "Notifications",
		Href:        "/settings/notifications",
		Description: "Get notified on your phone or computer when a client needs you.",
		Group:       core.Account,
		StaffOnly:   true,
		Keywords:    []string{"push", "phone", "iphone", "alerts", "home screen", "app"},
	}}
}

func (*Notifications) Tools() []tools.Tool {
	return allTools()
}

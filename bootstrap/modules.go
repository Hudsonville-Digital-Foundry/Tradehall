package bootstrap

import (
	laravel "go.laravel.com"

	"tradehall/core"
	"tradehall/modules/invoicing"
	"tradehall/modules/projects"
	"tradehall/modules/support"
	"tradehall/modules/timesheets"
)

// modules are the modules this build of Tradehall ships with. To add one, import its package
// and list it here. Each brings its own routes, migrations, permissions, and pages.
func modules() []laravel.Package {
	return core.Install(
		invoicing.New(),
		projects.New(),
		support.New(),
		timesheets.New(),
	)
}

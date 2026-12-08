// Package integrationtests checks a connected integration still works, from its card's Test
// button on Settings > Integrations.
package integrationtests

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	coreintegrations "tradehall/core/integrations"
	"tradehall/handlers/integrations"
)

type Form struct {
	Input string `json:"input"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Input, rule.Max(255)))
}

func Store(r *web.Request) *web.Response {
	integration, res := integrations.Find(r)
	if res != nil {
		return res
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}

	message, err := integration.Test(r, form.Input)
	if res := integrations.Logged(r, integration, coreintegrations.Tested, message, err); res != nil {
		return res
	}
	inertia.Flash(r, "toast", message)

	return web.Back()
}

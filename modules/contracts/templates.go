package contracts

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/lists"
	"tradehall/core/models"
)

type TemplateForm struct {
	Name string `json:"name"`
	Body string `json:"body"`
}

func (f *TemplateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Body, rule.Required, rule.Max(200_000)),
	)
}

func templateIndex(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageContracts); err != nil {
		return web.Fail(err)
	}
	templates, list, err := lists.Get(r, model.Query[Template](), lists.Spec[Template]{
		SearchPlaceholder: "Find a template",
		Search: func(q *model.Builder[Template], pattern string) *model.Builder[Template] {
			return q.WhereLike("contract_templates.name", pattern, false)
		},
		Sorts: map[string]string{"name": "lower(contract_templates.name)", "updated": "contract_templates.updated_at"},
		Sort:  "name", Tiebreak: "contract_templates.id", PerPage: -1,
	})
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Contracts/Templates/Index", inertia.Props{"templates": templates, "list": list})
}

func templateCreate(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageContracts); err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Contracts/Templates/Form", inertia.Props{"template": nil})
}

func templateStore(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageContracts); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[TemplateForm]()
	if err != nil {
		return web.Fail(err)
	}

	template := Template{Name: input.Name, Body: input.Body}
	if err := model.Create(r, &template); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Template saved.")

	return web.Redirect("/contract-templates")
}

func templateEdit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageContracts); err != nil {
		return web.Fail(err)
	}
	template, err := model.FromRoute[Template](r, "template")
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Contracts/Templates/Form", inertia.Props{"template": template})
}

func templateUpdate(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageContracts); err != nil {
		return web.Fail(err)
	}
	template, err := model.FromRoute[Template](r, "template")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[TemplateForm]()
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &template, db.Values{"name": input.Name, "body": input.Body}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Template saved.")

	return web.Redirect("/contract-templates")
}

// templateDestroy deletes a template. Contracts started from it keep their own copy of the text.
func templateDestroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageContracts); err != nil {
		return web.Fail(err)
	}
	template, err := model.FromRoute[Template](r, "template")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &template); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Template deleted.")

	return web.Redirect("/contract-templates")
}

package assessments

import (
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
)

func templatePath(template Template) string {
	return fmt.Sprintf("/settings/checkups/%d/edit", template.ID)
}

func templatesIndex(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTemplates); err != nil {
		return web.Fail(err)
	}
	templates, err := model.Query[Template]().OrderByDesc("active").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]map[string]any, len(templates))
	for i, template := range templates {
		rows[i] = map[string]any{
			"id": template.ID, "name": template.Name, "description": template.Description, "active": template.Active,
			"sections": len(template.Sections.V), "items": template.ItemCount(),
		}
	}

	return inertia.Render("Assessments/Templates", inertia.Props{"templates": rows})
}

type CopyForm struct {
	CopyFrom *int64 `json:"copy_from"`
}

func (f *CopyForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.CopyFrom, model.Exists[Template]()))
}

// storeTemplate handles POST /settings/checkups: a new checklist, copied from another or empty.
func storeTemplate(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTemplates); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[CopyForm]()
	if err != nil {
		return web.Fail(err)
	}
	template := Template{Name: "New checklist", Active: true, Sections: db.JSON[[]Section]{V: []Section{{Title: "General", Items: []Item{}}}}}
	if input.CopyFrom != nil {
		source, err := model.Find[Template](r, *input.CopyFrom)
		if err != nil {
			return web.Fail(err)
		}
		template.Name, template.Description, template.Sections = "Copy of "+source.Name, source.Description, source.Sections
	}
	if err := model.Create(r, &template); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(templatePath(template))
}

func editTemplate(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTemplates); err != nil {
		return web.Fail(err)
	}
	template, err := model.FromRoute[Template](r, "template")
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Assessments/TemplateForm", inertia.Props{"template": template, "risks": risks, "kinds": kinds})
}

type TemplateForm struct {
	Name        string        `json:"name"`
	Description *string       `json:"description"`
	Active      bool          `json:"active"`
	Sections    []SectionForm `json:"sections"`
}

func (f *TemplateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Description, rule.Max(2_000)),
		rule.Field(&f.Sections, rule.Required, rule.Max(40)),
	)
}

type SectionForm struct {
	Title string     `json:"title"`
	Items []ItemForm `json:"items"`
}

func (f *SectionForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.Items, rule.Max(100)),
	)
}

type ItemForm struct {
	Key            string `json:"key"`
	Prompt         string `json:"prompt"`
	Help           string `json:"help"`
	Kind           Kind   `json:"kind"`
	Risk           Risk   `json:"risk"`
	Insurance      bool   `json:"insurance"`
	Finding        string `json:"finding"`
	Recommendation string `json:"recommendation"`
}

func (f *ItemForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Max(100)),
		rule.Field(&f.Prompt, rule.Required, rule.Max(500)),
		rule.Field(&f.Help, rule.Max(2_000)),
		rule.Field(&f.Kind, rule.Required, rule.In(kinds...)),
		rule.Field(&f.Risk, rule.In(risks...)),
		rule.Field(&f.Finding, rule.Max(2_000)),
		rule.Field(&f.Recommendation, rule.Max(2_000)),
	)
}

// sections turns the form into a checklist. Items keep their keys, so answers to a checkup copied
// from an older version still line up; new items get one from their prompt.
func (f TemplateForm) sections() []Section {
	used := map[string]bool{}
	for _, section := range f.Sections {
		for _, item := range section.Items {
			if item.Key != "" {
				used[item.Key] = true
			}
		}
	}
	sections := make([]Section, len(f.Sections))
	for i, form := range f.Sections {
		section := Section{Title: strings.TrimSpace(form.Title), Items: []Item{}}
		seen := map[string]bool{}
		for _, input := range form.Items {
			key := input.Key
			if key == "" || seen[key] {
				key = uniqueKey(input.Prompt, used)
			}
			seen[key], used[key] = true, true
			item := Item{
				Key: key, Prompt: strings.TrimSpace(input.Prompt), Help: strings.TrimSpace(input.Help), Kind: input.Kind,
			}
			if input.Kind == KindCheck {
				item.Risk = input.Risk
				if item.Risk == "" {
					item.Risk = Medium
				}
				item.Insurance = input.Insurance
				item.Finding = strings.TrimSpace(input.Finding)
				item.Recommendation = strings.TrimSpace(input.Recommendation)
			}
			section.Items = append(section.Items, item)
		}
		sections[i] = section
	}

	return sections
}

func uniqueKey(prompt string, used map[string]bool) string {
	base := str.SlugWith(prompt, "_")
	if len(base) > 60 {
		base = strings.Trim(base[:60], "_")
	}
	if base == "" {
		base = "item"
	}
	key := base
	for n := 2; used[key]; n++ {
		key = fmt.Sprintf("%s_%d", base, n)
	}

	return key
}

func updateTemplate(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTemplates); err != nil {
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
	err = model.Update(r, &template, db.Values{
		"name": strings.TrimSpace(input.Name), "description": blankToNil(input.Description), "active": input.Active,
		"sections": db.JSON[[]Section]{V: input.sections()},
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Checklist saved. Checkups already started keep the questions they began with.")

	return web.Redirect(templatePath(template))
}

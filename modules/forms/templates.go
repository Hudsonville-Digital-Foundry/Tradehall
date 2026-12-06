package forms

import (
	"embed"
	"encoding/json/v2"
	"path"
	"slices"
	"strings"

	"go.laravel.com/db"
)

//go:embed templates/*.json
var templateFiles embed.FS

// Template is a ready-made form staff can start from.
type Template struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	form        Form
}

type templateFile struct {
	Name string `json:"name"`
	// Summary tells staff what the template is for. Description is the form's introduction,
	// which clients read.
	Summary         string     `json:"summary"`
	Description     string     `json:"description"`
	ClientsCanStart bool       `json:"clients_can_start"`
	Creates         string     `json:"creates"`
	Questions       []Question `json:"questions"`
}

// Templates are the forms that ship with Tradehall, by name.
func Templates() []Template {
	entries, err := templateFiles.ReadDir("templates")
	if err != nil {
		panic(err)
	}

	var templates []Template
	for _, entry := range entries {
		data, err := templateFiles.ReadFile("templates/" + entry.Name())
		if err != nil {
			panic(err)
		}
		var file templateFile
		if err := json.Unmarshal(data, &file); err != nil {
			panic("forms template " + entry.Name() + ": " + err.Error())
		}
		description := file.Description
		templates = append(templates, Template{
			Slug:        strings.TrimSuffix(entry.Name(), path.Ext(entry.Name())),
			Name:        file.Name,
			Description: file.Summary,
			form: Form{
				Name:            file.Name,
				Description:     &description,
				Questions:       db.JSON[[]Question]{V: file.Questions},
				ClientsCanStart: file.ClientsCanStart,
				Creates:         file.Creates,
			},
		})
	}
	slices.SortFunc(templates, func(a, b Template) int { return strings.Compare(a.Name, b.Name) })

	return templates
}

func templateNamed(slug string) (Form, bool) {
	for _, template := range Templates() {
		if template.Slug == slug {
			return template.form, true
		}
	}

	return Form{}, false
}

// Form is the template as a form, ready to save.
func (t Template) Form() Form {
	return t.form
}

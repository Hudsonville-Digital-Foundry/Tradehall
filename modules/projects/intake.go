package projects

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/modules/forms"
)

// FormTargets lets intake forms attach to projects, fill a project's name, description, and due
// date, and create a project from a submission, such as a client's new project request.
func (*Projects) FormTargets() []forms.Target {
	return []forms.Target{{
		Kind:  "project",
		Label: "Project",
		Fields: []forms.TargetField{
			{Key: "name", Label: "Name", Types: []forms.Type{forms.Text, forms.Select}},
			{Key: "description", Label: "Description", Types: []forms.Type{forms.LongText, forms.Text}},
			{Key: "due_on", Label: "Due date", Types: []forms.Type{forms.Date}},
		},
		Choices: projectChoices,
		Find:    findTarget,
		Apply:   applyAnswers,
		Create:  createFromRequest,
	}}
}

func projectChoices(ctx context.Context, clientID int64) ([]forms.Choice, error) {
	projects, err := model.Query[Project]().WhereEq("client_id", clientID).OrderBy("status").OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	choices := make([]forms.Choice, 0, len(projects))
	for _, project := range projects {
		choices = append(choices, forms.Choice{ID: project.ID, Label: project.Name})
	}

	return choices, nil
}

func findTarget(ctx context.Context, id int64) (forms.Record, error) {
	project, err := model.Find[Project](ctx, id)
	if err != nil {
		return forms.Record{}, err
	}

	record := forms.Record{Title: project.Name, ClientID: project.ClientID, Href: projectPath(project)}
	if project.PortalVisible {
		record.PortalHref = portalPath(project)
	}

	return record, nil
}

// applyAnswers writes answers to the project's own fields. An empty or unusable answer leaves
// the field as it was.
func applyAnswers(ctx context.Context, id int64, values map[string]any) error {
	changes := projectValues(values)
	if len(changes) == 0 {
		return nil
	}

	_, err := model.Query[Project]().WhereEq("id", id).Update(ctx, changes)

	return err
}

func createFromRequest(ctx context.Context, request forms.Request, values map[string]any) (int64, error) {
	changes := projectValues(values)
	project := Project{ClientID: request.ClientID, Name: request.Title}
	if name, ok := changes["name"].(string); ok {
		project.Name = name
	}
	if description, ok := changes["description"].(string); ok {
		project.Description = &description
	}
	if due, ok := changes["due_on"].(date.Date); ok {
		project.DueOn = &due
	}
	if err := CreateProject(ctx, &project); err != nil {
		return 0, fmt.Errorf("creating a project from form request %d: %w", request.ID, err)
	}

	return project.ID, nil
}

func projectValues(values map[string]any) db.Values {
	changes := db.Values{}
	if name, ok := values["name"].(string); ok && strings.TrimSpace(name) != "" {
		changes["name"] = truncate(strings.TrimSpace(name), 255)
	}
	if description, ok := values["description"].(string); ok && strings.TrimSpace(description) != "" {
		changes["description"] = truncate(strings.TrimSpace(description), 5000)
	}
	if day, ok := values["due_on"].(string); ok {
		if due, err := date.Parse(day); err == nil {
			changes["due_on"] = due
		}
	}

	return changes
}

func truncate(text string, most int) string {
	runes := []rune(text)
	if len(runes) <= most {
		return text
	}

	return string(runes[:most])
}

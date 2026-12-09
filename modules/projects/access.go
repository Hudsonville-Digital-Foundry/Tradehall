package projects

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// projectResource is what grant conditions on project permissions can test. Tasks and milestones
// follow their project.
var projectResource = access.Resource{Type: "project", Columns: map[string]string{"client_id": "client_id", "status": "status"}}

func (*Projects) Resources() []access.Resource {
	return []access.Resource{projectResource}
}

func projectRecord(project Project) access.Record {
	return access.Record{"client_id": project.ClientID, "status": string(project.Status)}
}

func visibleProjects(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Project]) *model.Builder[Project], error) {
	return access.Scope[Project](ctx, user, permission, projectResource)
}

// staffProject loads the route's project for staff whose grants for the permission reach it.
func staffProject(r *web.Request, permission string) (Project, error) {
	project, err := model.FromRoute[Project](r, "project")
	if err != nil {
		return project, err
	}

	return project, access.AuthorizeRecord(r, models.CurrentUser(r), permission, projectRecord(project))
}

// authorizeProjectID fails with a 404 unless the user's grants for the permission reach the
// project, for routes that name one of its tasks or milestones.
func authorizeProjectID(r *web.Request, permission string, projectID int64) error {
	project, err := model.Find[Project](r, projectID)
	if err != nil {
		return err
	}

	return access.AuthorizeRecord(r, models.CurrentUser(r), permission, projectRecord(project))
}

// findProject loads a project for a tool, as not found when the caller's grants don't reach it.
func findProject(ctx context.Context, user *models.User, id int64, permission string) (Project, error) {
	project, err := model.Find[Project](ctx, id)
	if db.IsNotFound(err) {
		return project, tools.NotFound("project")
	}
	if err != nil || user == nil {
		return project, err
	}
	if allowed, err := access.Allows(ctx, user, permission, projectRecord(project)); err != nil {
		return project, err
	} else if !allowed {
		return project, tools.NotFound("project")
	}

	return project, nil
}

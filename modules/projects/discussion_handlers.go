package projects

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/files"
	"tradehall/core/models"
)

type NewComment struct {
	Body     string        `json:"body"`
	Internal bool          `json:"internal"`
	Files    []*web.Upload `json:"files"`
}

func (f *NewComment) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body, rule.Max(20000)),
		rule.Field(&f.Files, rule.Max(maxFiles), rule.Each(rule.Max(maxFileKB))),
	)
}

type PortalChanges struct {
	Visible    bool `json:"portal_visible"`
	Tasks      bool `json:"portal_tasks"`
	Milestones bool `json:"portal_milestones"`
}

// storeComment posts to a project's discussion as staff.
func storeComment(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageProjects); err != nil {
		return web.Fail(err)
	}

	project, err := staffProject(r, manageProjects)
	if err != nil {
		return web.Fail(err)
	}

	return comment(r, project, user, projectPath(project))
}

// portalComment posts to a project's discussion as the client.
func portalComment(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	project, failed := portalProject(r, user)
	if failed != nil {
		return failed
	}

	return comment(r, project, user, portalPath(project))
}

func comment(r *web.Request, project Project, user *models.User, back string) *web.Response {
	input, err := r.Validate[NewComment]()
	if err != nil {
		return web.Fail(err)
	}
	uploads, err := readUploads(input.Files)
	if err != nil {
		return web.Fail(err)
	}
	if input.Body == "" && len(uploads) == 0 {
		var invalid validation.Errors
		invalid.Add("body", "Write a message or attach a file.")
		return web.Fail(&web.InputError{Fields: invalid})
	}

	if _, err := PostComment(r, project, *user, input.Body, input.Internal, uploads); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(back)
}

// updatePortal changes what the client sees of a project.
func updatePortal(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageProjects); err != nil {
		return web.Fail(err)
	}

	project, err := staffProject(r, manageProjects)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[PortalChanges]()
	if err != nil {
		return web.Fail(err)
	}
	portal := Portal{Visible: input.Visible, Tasks: input.Tasks, Milestones: input.Milestones}
	if err := SetPortal(r, &project, portal); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Portal settings saved.")

	return web.Redirect(projectPath(project))
}

// showFile downloads a project file for staff.
func showFile(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), viewProjects); err != nil {
		return web.Fail(err)
	}

	project, err := staffProject(r, viewProjects)
	if err != nil {
		return web.Fail(err)
	}

	return download(r, project, true)
}

// portalFile downloads a project file for the client, except files on internal notes.
func portalFile(r *web.Request) *web.Response {
	project, failed := portalProject(r, models.CurrentUser(r))
	if failed != nil {
		return failed
	}

	return download(r, project, false)
}

func download(r *web.Request, project Project, staff bool) *web.Response {
	query := model.Query[File]().WhereEq("project_id", project.ID).WhereEq("id", r.PathValue("file"))
	if !staff {
		query = query.WhereEq("internal", false)
	}
	file, err := query.First(r)
	if err != nil {
		return web.Fail(err)
	}

	disk, err := files.Uploads(r)
	if err != nil {
		return web.Fail(err)
	}

	// Always a download, which Laravel sends with nosniff and a sandbox policy, so an HTML file
	// can't run as this site.
	return disk.Download(r, file.Path, file.Name)
}

// portalProject is the route's project when the user's client can see it in the portal.
func portalProject(r *web.Request, user *models.User) (Project, *web.Response) {
	project, err := model.FromRoute[Project](r, "project")
	if err != nil {
		return Project{}, web.Fail(err)
	}
	if user.IsStaff() || !project.PortalVisible {
		return Project{}, web.Abort(http.StatusNotFound)
	}
	if err := access.AuthorizeRecord(r, user, portalProjects, projectRecord(project)); err != nil {
		return Project{}, web.Fail(err)
	}

	return project, nil
}

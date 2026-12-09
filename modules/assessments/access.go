package assessments

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// assessmentResource is what grant conditions on checkup permissions can test. A checkup for a
// lead that isn't a client yet has no client_id, so a grant limited to assigned clients doesn't
// reach it.
var assessmentResource = access.Resource{Type: "assessment", Columns: map[string]string{"client_id": "client_id", "status": "status"}}

func (*Assessments) Resources() []access.Resource {
	return []access.Resource{assessmentResource}
}

func subjectRecord(clientID *int64) access.Record {
	if clientID == nil {
		return access.Record{"client_id": nil}
	}

	return access.Record{"client_id": *clientID}
}

func assessmentRecord(assessment Assessment) access.Record {
	record := subjectRecord(assessment.ClientID)
	record["status"] = string(assessment.Status)

	return record
}

func visibleAssessments(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Assessment]) *model.Builder[Assessment], error) {
	return access.Scope[Assessment](ctx, user, permission, assessmentResource)
}

// staffAssessment loads the route's checkup for staff whose grants for the permission reach it.
func staffAssessment(r *web.Request, permission string) (Assessment, error) {
	assessment, err := model.Query[Assessment]().With("user").Find(r, r.PathValue("assessment"))
	if err != nil {
		return assessment, err
	}

	return assessment, access.AuthorizeRecord(r, models.CurrentUser(r), permission, assessmentRecord(assessment))
}

// toolAssessment loads a checkup for a tool, as not found when the caller's grants don't reach it.
func toolAssessment(ctx context.Context, user *models.User, id int64, permission string) (Assessment, error) {
	assessment, err := model.Query[Assessment]().With("user").Find(ctx, id)
	if db.IsNotFound(err) {
		return assessment, tools.NotFound("assessment")
	}
	if err != nil || user == nil {
		return assessment, err
	}
	if allowed, err := access.Allows(ctx, user, permission, assessmentRecord(assessment)); err != nil {
		return assessment, err
	} else if !allowed {
		return assessment, tools.NotFound("assessment")
	}

	return assessment, nil
}

// mayStartFor says whether the user may start a checkup for the client, or for a lead with none.
func mayStartFor(ctx context.Context, user *models.User, clientID *int64) (bool, error) {
	if user == nil {
		return true, nil
	}

	return access.Allows(ctx, user, manageAssessments, subjectRecord(clientID))
}

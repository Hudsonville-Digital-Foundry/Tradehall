package reports

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// reportResource is what grant conditions on report permissions can test.
var reportResource = access.Resource{Type: "client_report", Columns: map[string]string{"client_id": "client_id"}}

func (*Reports) Resources() []access.Resource {
	return []access.Resource{reportResource}
}

func clientRecord(clientID int64) access.Record {
	return access.Record{"client_id": clientID}
}

func visibleReports(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Report]) *model.Builder[Report], error) {
	return access.Scope[Report](ctx, user, permission, reportResource)
}

func staffReport(r *web.Request, permission string) (Report, error) {
	report, err := find(r, r.PathValue("report"))
	if err != nil {
		return report, err
	}

	return report, access.AuthorizeRecord(r, models.CurrentUser(r), permission, clientRecord(report.ClientID))
}

func toolReport(ctx context.Context, user *models.User, id int64, permission string) (Report, error) {
	report, err := find(ctx, id)
	if db.IsNotFound(err) {
		return report, tools.NotFound("report")
	}
	if err != nil || user == nil {
		return report, err
	}
	if allowed, err := access.Allows(ctx, user, permission, clientRecord(report.ClientID)); err != nil {
		return report, err
	} else if !allowed {
		return report, tools.NotFound("report")
	}

	return report, nil
}

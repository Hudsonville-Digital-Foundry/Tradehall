// Package activity is the client timeline: every module records what happened to a client here,
// so staff see one history instead of a page per module.
package activity

import (
	"context"

	"go.laravel.com/model"

	"tradehall/core/models"
)

type Entry struct {
	ClientID    int64
	UserID      *int64
	Module      string
	Description string
	URL         string
	// VisibleToClient shows the entry on the client's portal home as well as to staff.
	VisibleToClient bool
}

func Record(ctx context.Context, entry Entry) (models.Activity, error) {
	activity := models.Activity{
		ClientID:        entry.ClientID,
		UserID:          entry.UserID,
		Module:          entry.Module,
		Description:     entry.Description,
		VisibleToClient: entry.VisibleToClient,
	}
	if entry.URL != "" {
		activity.URL = &entry.URL
	}

	err := model.Create(ctx, &activity)

	return activity, err
}

func Recent(ctx context.Context, clientID int64, limit int) ([]models.Activity, error) {
	return model.Query[models.Activity]().
		With("user").
		WhereEq("client_id", clientID).
		OrderByDesc("id").
		Limit(limit).
		Get(ctx)
}

// RecentForClientView is the client's latest entries shown on their portal home, leaving out the
// modules named in hidden.
func RecentForClientView(ctx context.Context, clientID int64, hidden []string, limit int) ([]models.Activity, error) {
	query := model.Query[models.Activity]()
	if len(hidden) > 0 {
		modules := make([]any, len(hidden))
		for i, module := range hidden {
			modules[i] = module
		}
		query = query.WhereNotIn("module", modules)
	}

	return query.
		WhereEq("client_id", clientID).
		WhereEq("visible_to_client", true).
		OrderByDesc("id").
		Limit(limit).
		Get(ctx)
}

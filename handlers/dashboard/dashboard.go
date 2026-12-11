package dashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/backups"
	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/updates"
)

type recentActivity struct {
	models.Activity
	Client *clientName `json:"client"`
}

type clientName struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if !user.IsStaff() {
		return web.Redirect("/portal")
	}

	registry := core.RegistryFrom(r)
	widgets, err := registry.DashboardFor(r, user)
	if err != nil {
		return web.Fail(err)
	}

	var update *updates.Release
	var updateProblem string
	canInstall := false
	if canSeeUpdates, err := user.Can(r, access.Updates); err != nil {
		return web.Fail(err)
	} else if canSeeUpdates {
		if update, err = updates.Available(r); err != nil {
			return web.Fail(err)
		}
		if updateProblem, err = updates.Problem(r); err != nil {
			return web.Fail(err)
		}
		canInstall = updates.Method(r) != ""
	}

	var backupProblem *string
	if canSeeBackups, err := user.Can(r, access.Storage); err != nil {
		return web.Fail(err)
	} else if canSeeBackups {
		health, err := backups.CurrentHealth(r)
		if err != nil {
			return web.Fail(err)
		}
		if health.Problem != "" {
			backupProblem = &health.Problem
		}
	}

	clients := 0
	activity := []recentActivity{}
	if canViewClients, err := user.Can(r, "clients.view"); err != nil {
		return web.Fail(err)
	} else if canViewClients {
		visible, err := access.ScopeClients(r, user, "clients.view")
		if err != nil {
			return web.Fail(err)
		}
		if clients, err = model.Query[models.Client]().Scope(visible).Scope(models.Unarchived).Count(r); err != nil {
			return web.Fail(err)
		}
		if activity, err = latestActivity(r, user); err != nil {
			return web.Fail(err)
		}
	}

	layout, err := layoutFor(r, user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Dashboard", inertia.Props{
		"widgets":        widgets,
		"layout":         layout,
		"clients":        clients,
		"activity":       activity,
		"update":         update,
		"backup_problem": backupProblem,
		"update_problem": updateProblem,
		"can_install":    canInstall,
	})
}

// latestActivity is the latest work across every client, newest first.
func latestActivity(r *web.Request, user *models.User) ([]recentActivity, error) {
	visible, err := access.Scope[models.Activity](r, user, "clients.view", access.ClientOwned)
	if err != nil {
		return nil, err
	}
	activities, err := model.Query[models.Activity]().Scope(visible).With("user").OrderByDesc("id").Limit(12).Get(r)
	if err != nil {
		return nil, err
	}

	ids := make([]int64, 0, len(activities))
	for _, activity := range activities {
		ids = append(ids, activity.ClientID)
	}
	clients, err := model.Query[models.Client]().WhereIn("id", ids).Get(r)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for _, client := range clients {
		names[client.ID] = client.Name
	}

	recent := []recentActivity{}
	for _, activity := range activities {
		entry := recentActivity{Activity: activity}
		if name, ok := names[activity.ClientID]; ok {
			entry.Client = &clientName{ID: activity.ClientID, Name: name}
		}
		recent = append(recent, entry)
	}

	return recent, nil
}

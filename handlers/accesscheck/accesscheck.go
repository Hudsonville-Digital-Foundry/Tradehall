// Package accesscheck is Settings > Check access: whether someone may use a permission, and the
// grants behind the answer.
package accesscheck

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"
)

// Question is who, which permission, and optionally which client's records.
type Question struct {
	UserID     int64  `json:"user_id"`
	Permission string `json:"permission"`
	ClientID   int64  `json:"client_id"`
}

type person struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Kind   string  `json:"kind"`
	Client *string `json:"client"`
}

type choice struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ParentID *int64 `json:"parent_id"`
}

func Index(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Roles); err != nil {
		return web.Fail(err)
	}
	question, err := r.Query[Question]()
	if err != nil {
		return web.Fail(err)
	}

	users, err := model.Query[models.User]().With("client").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	people := []person{}
	for _, user := range users {
		entry := person{ID: user.ID, Name: user.Name, Kind: "staff"}
		switch {
		case user.IsServiceAccount():
			entry.Kind = "agent"
		case !user.IsStaff():
			entry.Kind = "contact"
			if user.Client != nil {
				entry.Client = &user.Client.Name
			}
		}
		people = append(people, entry)
	}

	all, err := model.Query[models.Client]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	clients := []choice{}
	for _, client := range all {
		clients = append(clients, choice{ID: client.ID, Name: client.Name, ParentID: client.ParentID})
	}

	registry := core.RegistryFrom(r)
	groups := registry.PermissionGroups()
	if portal := registry.PortalPermissions(); len(portal) > 0 {
		groups = append(groups, core.PermissionGroup{Name: "Client portal", Permissions: portal})
	}

	var answer *access.Explanation
	if question.UserID != 0 && question.Permission != "" {
		user, err := model.Find[models.User](r, question.UserID)
		if db.IsNotFound(err) {
			return web.Invalid("user_id", "Pick someone to check.")
		}
		if err != nil {
			return web.Fail(err)
		}
		var record access.Record
		if question.ClientID != 0 {
			client, err := model.Find[models.Client](r, question.ClientID)
			if db.IsNotFound(err) {
				return web.Invalid("client_id", "That client doesn't exist.")
			}
			if err != nil {
				return web.Fail(err)
			}
			record = access.ClientRecord(client)
		}
		explained, err := access.Explain(r, &user, question.Permission, record)
		if err != nil {
			return web.Fail(err)
		}
		answer = &explained
	}

	return inertia.Render("Settings/CheckAccess", inertia.Props{
		"people":   people,
		"clients":  clients,
		"groups":   groups,
		"question": question,
		"answer":   answer,
	})
}

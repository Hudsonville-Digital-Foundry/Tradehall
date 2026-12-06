package search

import (
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/models"
)

type Query struct {
	Q string `json:"q"`
}

// Index answers the command palette with the records matching q that the user may open.
func Index(r *web.Request) *web.Response {
	query, err := r.Query[Query]()
	if err != nil {
		return web.Fail(err)
	}

	results, err := core.RegistryFrom(r).Search(r, models.CurrentUser(r), query.Q)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"results": results})
}

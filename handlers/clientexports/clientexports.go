package clientexports

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/fields"
	"tradehall/core/lists"
	"tradehall/core/models"
	clientlist "tradehall/handlers/clients"
)

// Show downloads the clients list as CSV, with a column for each custom field. It takes the
// list page's filters and sort, so it exports what the page shows.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, "clients.view"); err != nil {
		return web.Fail(err)
	}
	visible, err := access.ScopeClients(r, user, "clients.view")
	if err != nil {
		return web.Fail(err)
	}

	list := fields.ListFrom(r.URL.Query())
	query, err := fields.Apply(r, model.Query[models.Client]().Scope(visible), "client", list)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := lists.Apply(r.URL.Query(), query, clientlist.ListSpec(user)).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	ids := []int64{}
	for _, client := range clients {
		ids = append(ids, client.ID)
	}
	page, err := fields.ListPageFor(r, "client", list, ids)
	if err != nil {
		return web.Fail(err)
	}

	primaries, err := models.PrimaryContacts(r, ids...)
	if err != nil {
		return web.Fail(err)
	}

	name := fmt.Sprintf("clients-%s.csv", time.Now().Format(time.DateOnly))

	return web.StreamDownload(name, func(w io.Writer) error {
		out := csv.NewWriter(w)
		header := []string{"ID", "Name", "Primary contact", "Email", "Phone", "Notes", "Added"}
		for _, field := range page.Fields {
			header = append(header, field.Label)
		}
		if err := out.Write(header); err != nil {
			return err
		}

		for _, client := range clients {
			contact := primaries[client.ID]
			row := []string{
				fmt.Sprint(client.ID), client.Name, contact.Name, text(contact.Email), text(contact.Phone), text(client.Notes),
				client.CreatedAt.Format(time.DateOnly),
			}
			for _, field := range page.Fields {
				row = append(row, cell(field, page.Values[client.ID][field.Key]))
			}
			if err := out.Write(row); err != nil {
				return err
			}
		}
		out.Flush()

		return out.Error()
	})
}

func text(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

func cell(field fields.Definition, value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case bool:
		if v {
			return "Yes"
		}
		return "No"
	case []any:
		parts := []string{}
		for _, part := range v {
			parts = append(parts, fmt.Sprint(part))
		}
		return strings.Join(parts, "; ")
	case float64:
		if field.Type == fields.User {
			for _, choice := range field.Choices {
				if choice.Value == strconv.FormatInt(int64(v), 10) {
					return choice.Label
				}
			}
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	}

	return fmt.Sprint(value)
}

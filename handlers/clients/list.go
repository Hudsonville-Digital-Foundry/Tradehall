package clients

import (
	"context"
	"time"

	"go.laravel.com/model"

	"tradehall/core/lists"
	"tradehall/core/models"
)

type clients = model.Builder[models.Client]

// ListSpec is what the clients list, and its CSV export, filter and sort by.
func ListSpec(user *models.User) lists.Spec[models.Client] {
	return lists.Spec[models.Client]{
		SearchPlaceholder: "Find a client or contact",
		Search: func(q *clients, pattern string) *clients {
			return q.WhereLike("clients.name", pattern, false).
				OrWhereLike("clients.email", pattern, false).
				OrWhereLike("clients.phone", pattern, false).
				OrWhereRaw("exists (select 1 from client_contacts cc where cc.client_id = clients.id and "+
					"(lower(cc.name) like lower(?) or lower(cc.email) like lower(?)))", pattern, pattern)
		},
		Sorts: map[string]string{
			"name":    "lower(clients.name)",
			"email":   "lower(clients.email)",
			"created": "clients.created_at",
		},
		Sort:     "name",
		Tiebreak: "clients.id",
		Filters: []lists.Filter[models.Client]{
			{
				Key: "status", Label: "Status", Default: "active", Tabs: true,
				Options: []lists.Option{{Value: "active", Label: "Active"}, {Value: "archived", Label: "Archived"}, {Value: "", Label: "All"}},
				Apply: func(q *clients, value string) *clients {
					if value == "archived" {
						return q.WhereNotNull("clients.archived_at")
					}

					return q.WhereNull("clients.archived_at")
				},
			},
			{
				Key: "kind", Label: "Type",
				Options: []lists.Option{{Value: "main", Label: "Main clients"}, {Value: "sub_brand", Label: "Sub-brands"}},
				Apply: func(q *clients, value string) *clients {
					if value == "sub_brand" {
						return q.WhereNotNull("clients.parent_id")
					}

					return q.WhereNull("clients.parent_id")
				},
			},
			{
				Key: "staff", Label: "Assigned",
				Options: []lists.Option{{Value: "me", Label: "Assigned to me"}, {Value: "nobody", Label: "Nobody assigned"}},
				Apply: func(q *clients, value string) *clients {
					assigned := "exists (select 1 from client_staff cs where cs.client_id = clients.id"
					if value == "nobody" {
						return q.WhereRaw("not " + assigned + ")")
					}

					return q.WhereRaw(assigned+" and cs.user_id = ?)", user.ID)
				},
			},
			{
				Key: "portal", Label: "Portal",
				Options: []lists.Option{{Value: "on", Label: "Has portal sign-ins"}, {Value: "off", Label: "No portal sign-ins"}},
				Apply: func(q *clients, value string) *clients {
					signIns := "exists (select 1 from users u where u.client_id = clients.id and u.deactivated_at is null)"
					if value == "off" {
						return q.WhereRaw("not " + signIns)
					}

					return q.WhereRaw(signIns)
				},
			},
		},
	}
}

// Row is a client as the clients list shows it.
type Row struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Email      *string    `json:"email"`
	Phone      *string    `json:"phone"`
	ParentID   *int64     `json:"parent_id"`
	ParentName string     `json:"parent_name"`
	ArchivedAt *time.Time `json:"archived_at"`
	CreatedAt  time.Time  `json:"created_at"`
	// Contact is the primary contact, or the first one added.
	Contact      *RowContact `json:"contact"`
	ContactCount int         `json:"contact_count"`
	Staff        []string    `json:"staff"`
	SubBrands    int         `json:"sub_brands"`
}

type RowContact struct {
	Name  string  `json:"name"`
	Title *string `json:"title"`
}

func rows(ctx context.Context, page []models.Client) ([]Row, error) {
	out := []Row{}
	if len(page) == 0 {
		return out, nil
	}
	ids, parentIDs := []int64{}, []int64{}
	for _, client := range page {
		ids = append(ids, client.ID)
		if client.ParentID != nil {
			parentIDs = append(parentIDs, *client.ParentID)
		}
	}

	parents := map[int64]string{}
	if len(parentIDs) > 0 {
		found, err := model.Query[models.Client]().WhereIn("id", parentIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, parent := range found {
			parents[parent.ID] = parent.Name
		}
	}

	contacts, err := model.Query[models.ClientContact]().WhereIn("client_id", ids).
		OrderByDesc("is_primary").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	first, counts := map[int64]*RowContact{}, map[int64]int{}
	for _, contact := range contacts {
		counts[contact.ClientID]++
		if first[contact.ClientID] == nil {
			first[contact.ClientID] = &RowContact{Name: contact.Name, Title: contact.Title}
		}
	}

	assignments, err := model.Query[models.ClientStaff]().WhereIn("client_id", ids).Get(ctx)
	if err != nil {
		return nil, err
	}
	staffIDs := []int64{}
	for _, assignment := range assignments {
		staffIDs = append(staffIDs, assignment.UserID)
	}
	names := map[int64]string{}
	if len(staffIDs) > 0 {
		users, err := model.Query[models.User]().WhereIn("id", staffIDs).OrderBy("name").Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, user := range users {
			names[user.ID] = user.Name
		}
	}
	staff := map[int64][]string{}
	for _, assignment := range assignments {
		if name, ok := names[assignment.UserID]; ok {
			staff[assignment.ClientID] = append(staff[assignment.ClientID], name)
		}
	}

	subBrands := map[int64]int{}
	children, err := model.Query[models.Client]().WhereIn("parent_id", ids).WhereNull("archived_at").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, child := range children {
		subBrands[*child.ParentID]++
	}

	for _, client := range page {
		row := Row{
			ID: client.ID, Name: client.Name, Email: client.Email, Phone: client.Phone, ParentID: client.ParentID,
			ArchivedAt: client.ArchivedAt, CreatedAt: client.CreatedAt,
			Contact: first[client.ID], ContactCount: counts[client.ID], Staff: staff[client.ID], SubBrands: subBrands[client.ID],
		}
		if row.Staff == nil {
			row.Staff = []string{}
		}
		if client.ParentID != nil {
			row.ParentName = parents[*client.ParentID]
		}
		out = append(out, row)
	}

	return out, nil
}

// Package lists reads a list page's search, filters, sort, and page from its query string and
// applies them to a model query, so every table in the app filters and sorts on the server the
// same way. The page draws it with the DataTable component, which writes the same query string:
//
//	?q=acme&status=open&sort=name&direction=desc&page=2
//
// Custom field filters and sorts (field[key]=value, sort=field.key) stay with core/fields; a
// list that has custom fields applies those first, and its own sort then breaks ties.
package lists

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/core/search"
)

// PerPage is how many rows a list shows on each page unless its Spec says otherwise.
const PerPage = 25

// Spec is what one list can search, filter, and sort by.
type Spec[T any] struct {
	// Search narrows the query to rows matching pattern, a case-insensitive LIKE pattern. Leave
	// it nil for a list without a search box.
	Search func(query *model.Builder[T], pattern string) *model.Builder[T]
	// SearchPlaceholder is the search box's hint, such as "Find a client".
	SearchPlaceholder string
	// Sorts maps each sortable column's key to the column or SQL expression it orders by. The
	// keys are what the page's columns name as their sort.
	Sorts map[string]string
	// Sort and Direction are the order when the query string names none.
	Sort      string
	Direction string
	// Tiebreak orders rows the sort leaves equal, so each row stays on the same page. Defaults
	// to "id".
	Tiebreak string
	Filters  []Filter[T]
	// PerPage defaults to PerPage. A negative value shows every row on one page.
	PerPage int
}

// Filter is one dropdown (or row of tabs) above a list.
type Filter[T any] struct {
	Key     string
	Label   string
	Options []Option
	// Default is the value used when the query string names none. An empty Default means the
	// filter starts at "Any", which the page adds itself.
	Default string
	// Tabs draws the filter as a row of tabs with counts, for a list's main views.
	Tabs bool
	// Apply narrows the query to rows matching value, one of the options. It's only called for
	// a value that's one of Options, so it never sees input the page didn't offer.
	Apply func(query *model.Builder[T], value string) *model.Builder[T]
}

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Count *int   `json:"count,omitempty"`
}

// State is what the page needs to draw the list's toolbar, headers, and pager.
type State struct {
	Search            string            `json:"q"`
	Searchable        bool              `json:"searchable"`
	SearchPlaceholder string            `json:"search_placeholder"`
	Sort              string            `json:"sort"`
	Direction         string            `json:"direction"`
	Sorts             []string          `json:"sorts"`
	Filters           map[string]string `json:"filters"`
	FilterOptions     []FilterView      `json:"filter_options"`
	Page              int               `json:"page"`
	PerPage           int               `json:"per_page"`
	Total             int               `json:"total"`
	LastPage          int               `json:"last_page"`
}

type FilterView struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Options []Option `json:"options"`
	Default string   `json:"default"`
	Tabs    bool     `json:"tabs"`
}

// Get applies the request's search, filters, and sort to query and reads one page of it.
func Get[T any](r *web.Request, query *model.Builder[T], spec Spec[T]) ([]T, State, error) {
	values := r.URL.Query()
	state := spec.state(values)

	query = spec.search(query, state.Search)
	for _, filter := range spec.Filters {
		if filter.Tabs {
			counted, err := counts(r, spec.filtered(query, state, filter.Key), filter)
			if err != nil {
				return nil, state, err
			}
			state.optionsOf(filter.Key, counted)
		}
	}
	query = spec.filtered(query, state, "")
	query = spec.ordered(query, state, values)

	if state.PerPage < 0 {
		rows, err := query.Get(r)
		if err != nil {
			return nil, state, err
		}
		state.Page, state.PerPage, state.Total, state.LastPage = 1, len(rows), len(rows), 1

		return rows, state, nil
	}

	page, err := query.Paginate(r, r.Page(state.PerPage))
	if err != nil {
		return nil, state, err
	}
	state.Page, state.Total, state.LastPage = page.CurrentPage(), page.Total(), page.LastPage()

	return page.Items(), state, nil
}

// Apply narrows and orders query as Get does, without paging: for an export of the same rows
// the page shows.
func Apply[T any](values url.Values, query *model.Builder[T], spec Spec[T]) *model.Builder[T] {
	state := spec.state(values)

	return spec.ordered(spec.filtered(spec.search(query, state.Search), state, ""), state, values)
}

func (s Spec[T]) state(values url.Values) State {
	state := State{
		Searchable:        s.Search != nil,
		SearchPlaceholder: s.SearchPlaceholder,
		Sorts:             []string{},
		Filters:           map[string]string{},
		FilterOptions:     []FilterView{},
		PerPage:           s.PerPage,
	}
	if state.PerPage == 0 {
		state.PerPage = PerPage
	}
	if s.Search != nil {
		state.Search = strings.TrimSpace(values.Get("q"))
	}

	for key := range s.Sorts {
		state.Sorts = append(state.Sorts, key)
	}
	slices.Sort(state.Sorts)
	state.Sort, state.Direction = s.Sort, s.Direction
	if sort := values.Get("sort"); sort != "" {
		if _, ok := s.Sorts[sort]; ok || strings.HasPrefix(sort, "field.") {
			state.Sort, state.Direction = sort, "asc"
		}
	}
	if direction := values.Get("direction"); direction == "asc" || direction == "desc" {
		state.Direction = direction
	}
	if state.Direction != "desc" {
		state.Direction = "asc"
	}

	for _, filter := range s.Filters {
		value := filter.Default
		if values.Has(filter.Key) {
			value = values.Get(filter.Key)
		}
		if value != "" && !slices.ContainsFunc(filter.Options, func(o Option) bool { return o.Value == value }) {
			value = filter.Default
		}
		state.Filters[filter.Key] = value
		state.FilterOptions = append(state.FilterOptions, FilterView{
			Key: filter.Key, Label: filter.Label, Options: filter.Options, Default: filter.Default, Tabs: filter.Tabs,
		})
	}

	return state
}

func (s Spec[T]) search(query *model.Builder[T], term string) *model.Builder[T] {
	if s.Search == nil || term == "" {
		return query
	}

	return query.WhereGroup(func(q *model.Builder[T]) *model.Builder[T] { return s.Search(q, search.Pattern(term)) })
}

// filtered applies every filter but skip, so a row of tabs can count each of its own options.
func (s Spec[T]) filtered(query *model.Builder[T], state State, skip string) *model.Builder[T] {
	for _, filter := range s.Filters {
		if value := state.Filters[filter.Key]; value != "" && filter.Key != skip {
			query = filter.Apply(query, value)
		}
	}

	return query
}

func (s Spec[T]) ordered(query *model.Builder[T], state State, values url.Values) *model.Builder[T] {
	tiebreak := s.Tiebreak
	if tiebreak == "" {
		tiebreak = "id"
	}
	// A custom field sort is already on the query (fields.Apply); this list's default then
	// breaks its ties.
	sort := state.Sort
	direction := state.Direction
	if strings.HasPrefix(sort, "field.") {
		sort, direction = s.Sort, s.Direction
	}
	if column, ok := s.Sorts[sort]; ok {
		if direction != "desc" {
			direction = "asc"
		}
		query = query.OrderByRaw(column + " " + direction + " nulls last")
	}

	return query.OrderByRaw(tiebreak + " " + direction)
}

func counts[T any](r *web.Request, query *model.Builder[T], filter Filter[T]) ([]Option, error) {
	options := slices.Clone(filter.Options)
	for i, option := range options {
		narrowed := query
		if option.Value != "" {
			narrowed = filter.Apply(query, option.Value)
		}
		count, err := narrowed.Count(r)
		if err != nil {
			return nil, err
		}
		options[i].Count = &count
	}

	return options, nil
}

func (s *State) optionsOf(key string, options []Option) {
	for i := range s.FilterOptions {
		if s.FilterOptions[i].Key == key {
			s.FilterOptions[i].Options = options
		}
	}
}

// Is is a filter on a column that holds one of the options' values, such as a status.
func Is[T any](key, label, column string, options ...Option) Filter[T] {
	return Filter[T]{Key: key, Label: label, Options: options, Apply: func(q *model.Builder[T], value string) *model.Builder[T] {
		return q.WhereEq(column, value)
	}}
}

// Options are options whose labels are their values with the first letter capitalized and
// underscores as spaces, such as "past_due" as "Past due".
func Options(values ...string) []Option {
	options := make([]Option, 0, len(values))
	for _, value := range values {
		label := strings.ReplaceAll(value, "_", " ")
		if label != "" {
			label = strings.ToUpper(label[:1]) + label[1:]
		}
		options = append(options, Option{Value: value, Label: label})
	}

	return options
}

// ClientFilter filters on a list's client column, offering the clients the user can see. Pass
// the same client scope the list's own query uses.
func ClientFilter[T any](ctx context.Context, visible func(*model.Builder[models.Client]) *model.Builder[models.Client], column string) (Filter[T], error) {
	query := model.Query[models.Client]()
	if visible != nil {
		query = query.Scope(visible)
	}
	clients, err := query.OrderBy("name").Get(ctx)
	if err != nil {
		return Filter[T]{}, err
	}
	options := []Option{}
	for _, client := range clients {
		label := client.Name
		if client.ArchivedAt != nil {
			label += " (archived)"
		}
		options = append(options, Option{Value: strconv.FormatInt(client.ID, 10), Label: label})
	}

	return Filter[T]{Key: "client", Label: "Client", Options: options, Apply: func(q *model.Builder[T], value string) *model.Builder[T] {
		return q.WhereEq(column, value)
	}}, nil
}

// ClientName is an SQL expression for the name of the client in column, for sorting by client.
func ClientName(column string) string {
	return "(select lower(sort_clients.name) from clients sort_clients where sort_clients.id = " + column + ")"
}

// OrClientNamed widens a search to rows whose client's name matches pattern.
func OrClientNamed[T any](q *model.Builder[T], column, pattern string) *model.Builder[T] {
	return q.OrWhereRaw("exists (select 1 from clients search_clients where search_clients.id = "+column+
		" and lower(search_clients.name) like lower(?))", pattern)
}

// Assignee filters on a column holding a staff member's ID: the current user's rows, or rows
// nobody has.
func Assignee[T any](user *models.User, column, label string) Filter[T] {
	return Filter[T]{
		Key: "assignee", Label: label,
		Options: []Option{{Value: "me", Label: "Me"}, {Value: "nobody", Label: "Nobody"}},
		Apply: func(q *model.Builder[T], value string) *model.Builder[T] {
			if value == "nobody" {
				return q.WhereNull(column)
			}

			return q.WhereEq(column, user.ID)
		},
	}
}

// Tabs draws a filter as a row of tabs with counts.
func Tabs[T any](filter Filter[T]) Filter[T] {
	filter.Tabs = true

	return filter
}

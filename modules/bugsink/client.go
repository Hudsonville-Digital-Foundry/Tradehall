package bugsink

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/httpclient"

	stored "tradehall/core/settings"
)

const (
	connectionKey = "bugsink.connection"
	apiPath       = "/api/canonical/0"
	// maxPages bounds how many pages a list follows, so a huge install can't stall a page load.
	maxPages = 10
)

// connection is where Tradehall reaches Bugsink's API, where staff open Bugsink, and where sites
// send their errors, which can all differ: a public API path, a private dashboard, and a public
// ingest host that Bugsink's own DSNs don't show.
type connection struct {
	URL          string
	Token        string
	DashboardURL string
	IngestURL    string
}

type storedConnection struct {
	URL          string `json:"url"`
	Token        string `json:"token"`
	DashboardURL string `json:"dashboard_url"`
	IngestURL    string `json:"ingest_url"`
}

func (c connection) ready() bool { return c.URL != "" && c.Token != "" }

func (c connection) dashboard() string { return cmp.Or(c.DashboardURL, c.URL) }

func (c connection) projectURL(id int64) string {
	return fmt.Sprintf("%s/issues/%d/", c.dashboard(), id)
}

func (c connection) issueURL(id string) string {
	return c.dashboard() + "/issues/issue/" + url.PathEscape(id) + "/"
}

// dsn is the project's DSN with the ingest address in place of Bugsink's own, when one is set.
func (c connection) dsn(raw string) string {
	if c.IngestURL == "" || raw == "" {
		return raw
	}
	parsed, err := url.Parse(raw)
	ingest, ingestErr := url.Parse(c.IngestURL)
	if err != nil || ingestErr != nil {
		return raw
	}
	parsed.Scheme, parsed.Host = ingest.Scheme, ingest.Host

	return parsed.String()
}

// current is the connection in use: BUGSINK_* when they set a token, otherwise what Settings >
// Integrations saved. A saved token that no longer decrypts counts as none.
func current(ctx context.Context) connection {
	if env := servicesOf(ctx).env; env.Token != "" {
		return env
	}
	saved, err := savedConnection(ctx)
	if err != nil {
		slog.WarnContext(ctx, "bugsink: ignoring the saved connection", "error", err)
		return connection{}
	}

	return saved
}

func savedConnection(ctx context.Context) (connection, error) {
	saved, ok, err := stored.Get[storedConnection](ctx, connectionKey)
	if err != nil || !ok {
		return connection{}, err
	}
	c := connection{URL: saved.URL, DashboardURL: saved.DashboardURL, IngestURL: saved.IngestURL}
	if saved.Token != "" {
		if c.Token, err = crypt.DecryptString(ctx, saved.Token); err != nil {
			return connection{}, fmt.Errorf("the saved Bugsink token no longer decrypts (was APP_KEY changed?): %w", err)
		}
	}

	return c, nil
}

func saveConnection(ctx context.Context, c connection) error {
	token, err := crypt.EncryptString(ctx, c.Token)
	if err != nil {
		return err
	}

	return stored.Put(ctx, connectionKey, storedConnection{URL: c.URL, Token: token, DashboardURL: c.DashboardURL, IngestURL: c.IngestURL})
}

func trimURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

var (
	errNotConnected = errors.New("Bugsink isn't connected. Connect it under Settings > Integrations")
	errUnauthorized = errors.New("Bugsink didn't accept the token, or the token lacks a capability it needs")
	errNotFound     = errors.New("Bugsink has no such project")
)

// remoteProject is a project as Bugsink's API returns it.
type remoteProject struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	DSN  string `json:"dsn"`
}

type team struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// issue is a Bugsink issue: one kind of error, grouped.
type issue struct {
	ID          string    `json:"id"`
	FriendlyID  string    `json:"friendly_id"`
	Type        string    `json:"calculated_type"`
	Value       string    `json:"calculated_value"`
	Transaction string    `json:"transaction"`
	FirstSeen   time.Time `json:"first_seen"`
	LastSeen    time.Time `json:"last_seen"`
	Events      int64     `json:"digested_event_count"`
	IsResolved  bool      `json:"is_resolved"`
	IsMuted     bool      `json:"is_muted"`
}

func (i issue) title() string {
	switch {
	case i.Type != "" && i.Value != "":
		return i.Type + ": " + i.Value
	case i.Type != "":
		return i.Type
	case i.Value != "":
		return i.Value
	}

	return i.FriendlyID
}

type page[T any] struct {
	Next    *string `json:"next"`
	Results []T     `json:"results"`
}

func send(ctx context.Context, c connection, method, target string, body any) (*httpclient.Response, error) {
	if !c.ready() {
		return nil, errNotConnected
	}
	client := httpclient.Token(c.Token).AcceptJSON().Timeout(15 * time.Second)
	if body != nil {
		client = client.JSON(body)
	}
	response, err := client.Send(ctx, method, target)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach Bugsink: %w", err)
	}
	switch {
	case response.Status == http.StatusUnauthorized || response.Status == http.StatusForbidden:
		return nil, errUnauthorized
	case response.Status == http.StatusNotFound:
		return nil, errNotFound
	case !response.Successful():
		return nil, fmt.Errorf("Bugsink answered %d", response.Status)
	}

	return response, nil
}

func call[T any](ctx context.Context, c connection, method, path string, query url.Values, body any) (T, error) {
	var zero T
	target := c.URL + apiPath + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	response, err := send(ctx, c, method, target, body)
	if err != nil {
		return zero, err
	}

	return response.JSON[T]()
}

// all follows a list's next links, up to maxPages. more says whether pages were left unread.
func all[T any](ctx context.Context, c connection, path string, query url.Values, limit int) (items []T, more bool, err error) {
	first, err := call[page[T]](ctx, c, http.MethodGet, path, query, nil)
	if err != nil {
		return nil, false, err
	}
	items, next := first.Results, first.Next
	for pages := 1; next != nil && *next != "" && pages < maxPages && (limit == 0 || len(items) < limit); pages++ {
		// Bugsink builds next from the host it was asked on; keep our own address, which may differ.
		parsed, err := url.Parse(*next)
		if err != nil {
			return items, true, nil
		}
		response, err := send(ctx, c, http.MethodGet, c.URL+parsed.RequestURI(), nil)
		if err != nil {
			return items, true, err
		}
		following, err := response.JSON[page[T]]()
		if err != nil {
			return items, true, err
		}
		items, next = append(items, following.Results...), following.Next
	}
	if limit > 0 && len(items) > limit {
		return items[:limit], true, nil
	}

	return items, next != nil && *next != "", nil
}

func listProjects(ctx context.Context, c connection) ([]remoteProject, error) {
	projects, _, err := all[remoteProject](ctx, c, "/projects/", nil, 0)

	return projects, err
}

func getProject(ctx context.Context, c connection, id int64) (remoteProject, error) {
	return call[remoteProject](ctx, c, http.MethodGet, "/projects/"+strconv.FormatInt(id, 10)+"/", nil, nil)
}

func listTeams(ctx context.Context, c connection) ([]team, error) {
	teams, _, err := all[team](ctx, c, "/teams/", nil, 0)

	return teams, err
}

// createProject adds a project to the team and finds it again by name, since the create answer
// doesn't carry the project's number.
func createProject(ctx context.Context, c connection, teamID, name string) (remoteProject, error) {
	if _, err := call[map[string]any](ctx, c, http.MethodPost, "/projects/", nil, map[string]any{"team": teamID, "name": name}); err != nil {
		return remoteProject{}, err
	}
	projects, err := listProjects(ctx, c)
	if err != nil {
		return remoteProject{}, err
	}
	var found *remoteProject
	for i, project := range projects {
		if project.Name == name && (found == nil || project.ID > found.ID) {
			found = &projects[i]
		}
	}
	if found == nil {
		return remoteProject{}, errors.New("Bugsink created the project but doesn't list it")
	}

	return *found, nil
}

// issues lists a project's issues in a state, most recently seen first.
func issues(ctx context.Context, c connection, projectID int64, state string, limit int) ([]issue, bool, error) {
	query := url.Values{"project": {strconv.FormatInt(projectID, 10)}, "state": {state}, "sort": {"last_seen"}, "order": {"desc"}}

	return all[issue](ctx, c, "/issues/", query, limit)
}

// eventsLastDay counts the project's events over the last 24 hours, Bugsink's default range.
func eventsLastDay(ctx context.Context, c connection, projectID int64) (int64, error) {
	counts, err := call[struct {
		Buckets []struct {
			Count int64 `json:"count"`
		} `json:"buckets"`
	}](ctx, c, http.MethodGet, fmt.Sprintf("/projects/%d/event-counts/", projectID), nil, nil)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, bucket := range counts.Buckets {
		total += bucket.Count
	}

	return total, nil
}

package umami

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

const connectionKey = "umami.connection"

// connection is where Tradehall reaches Umami's API and where staff and sites reach Umami, which
// can differ: the API on a public host, the dashboard behind a login proxy.
type connection struct {
	URL          string
	APIKey       string
	DashboardURL string
	ScriptURL    string
}

type storedConnection struct {
	URL          string `json:"url"`
	APIKey       string `json:"api_key"`
	DashboardURL string `json:"dashboard_url"`
	ScriptURL    string `json:"script_url"`
}

func (c connection) ready() bool { return c.URL != "" && c.APIKey != "" }

func (c connection) dashboard() string { return cmp.Or(c.DashboardURL, c.URL) }

func (c connection) script() string { return cmp.Or(c.ScriptURL, c.URL+"/script.js") }

// siteURL is the site's page in the Umami dashboard.
func (c connection) siteURL(umamiID string) string {
	return c.dashboard() + "/websites/" + url.PathEscape(umamiID)
}

// snippet is the tag that goes in the site's <head>.
func (c connection) snippet(umamiID string) string {
	return fmt.Sprintf(`<script defer src="%s" data-website-id="%s"></script>`, c.script(), umamiID)
}

// current is the connection in use: UMAMI_* when they set an API key, otherwise what Settings >
// Integrations saved. A saved key that no longer decrypts counts as none.
func current(ctx context.Context) connection {
	if env := servicesOf(ctx).env; env.APIKey != "" {
		return env
	}
	saved, err := savedConnection(ctx)
	if err != nil {
		slog.WarnContext(ctx, "umami: ignoring the saved connection", "error", err)
		return connection{}
	}

	return saved
}

func savedConnection(ctx context.Context) (connection, error) {
	saved, ok, err := stored.Get[storedConnection](ctx, connectionKey)
	if err != nil || !ok {
		return connection{}, err
	}
	c := connection{URL: saved.URL, DashboardURL: saved.DashboardURL, ScriptURL: saved.ScriptURL}
	if saved.APIKey != "" {
		if c.APIKey, err = crypt.DecryptString(ctx, saved.APIKey); err != nil {
			return connection{}, fmt.Errorf("the saved Umami API key no longer decrypts (was APP_KEY changed?): %w", err)
		}
	}

	return c, nil
}

func saveConnection(ctx context.Context, c connection) error {
	key, err := crypt.EncryptString(ctx, c.APIKey)
	if err != nil {
		return err
	}

	return stored.Put(ctx, connectionKey, storedConnection{URL: c.URL, APIKey: key, DashboardURL: c.DashboardURL, ScriptURL: c.ScriptURL})
}

func trimURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

// errNotConnected is returned when Umami isn't set up under Settings > Integrations.
var errNotConnected = errors.New("Umami isn't connected. Connect it under Settings > Integrations")

// errUnauthorized is Umami refusing the API key.
var errUnauthorized = errors.New("Umami didn't accept the API key")

// remoteSite is a website as Umami's API returns it.
type remoteSite struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Domain *string `json:"domain"`
}

func (s remoteSite) label() string {
	if s.Domain != nil && *s.Domain != "" && *s.Domain != s.Name {
		return s.Name + " (" + *s.Domain + ")"
	}

	return s.Name
}

// stats are Umami's totals for a date range, with the same totals for the range before it.
type stats struct {
	Pageviews  number `json:"pageviews"`
	Visitors   number `json:"visitors"`
	Visits     number `json:"visits"`
	Bounces    number `json:"bounces"`
	Totaltime  number `json:"totaltime"`
	Comparison *stats `json:"comparison"`
}

// metric is one ranked value, such as a page path (x) and its visitors (y).
type metric struct {
	X string `json:"x"`
	Y number `json:"y"`
}

// number reads a count Umami sends as a JSON number or, from some databases, as a string.
type number float64

func (n *number) UnmarshalJSON(data []byte) error {
	text := strings.Trim(string(data), `"`)
	if text == "" || text == "null" {
		*n = 0
		return nil
	}
	value, err := strconv.ParseFloat(text, 64)
	*n = number(value)

	return err
}

func (c connection) request(path string) (*httpclient.Client, string) {
	return httpclient.Token(c.APIKey).AcceptJSON().Timeout(15 * time.Second), c.URL + "/api" + path
}

// call sends a request and decodes a successful JSON answer into T.
func call[T any](ctx context.Context, c connection, method, path string, query url.Values, body any) (T, error) {
	var zero T
	if !c.ready() {
		return zero, errNotConnected
	}
	client, target := c.request(path)
	if query != nil {
		client = client.Query(query)
	}
	if body != nil {
		client = client.JSON(body)
	}
	response, err := client.Send(ctx, method, target)
	if err != nil {
		return zero, fmt.Errorf("couldn't reach Umami: %w", err)
	}
	switch {
	case response.Status == http.StatusUnauthorized || response.Status == http.StatusForbidden:
		return zero, errUnauthorized
	case response.Status == http.StatusNotFound:
		return zero, errNotFound
	case !response.Successful():
		return zero, fmt.Errorf("Umami answered %d", response.Status)
	}

	return response.JSON[T]()
}

var errNotFound = errors.New("Umami has no such site")

func listSites(ctx context.Context, c connection) ([]remoteSite, error) {
	page, err := call[struct {
		Data  []remoteSite `json:"data"`
		Count int          `json:"count"`
	}](ctx, c, http.MethodGet, "/websites", url.Values{"includeTeams": {"true"}, "pageSize": {"200"}, "orderBy": {"name"}}, nil)

	return page.Data, err
}

func getSite(ctx context.Context, c connection, id string) (remoteSite, error) {
	return call[remoteSite](ctx, c, http.MethodGet, "/websites/"+url.PathEscape(id), nil, nil)
}

func createSite(ctx context.Context, c connection, name, domain string) (remoteSite, error) {
	return call[remoteSite](ctx, c, http.MethodPost, "/websites", nil, map[string]string{"name": name, "domain": domain})
}

func rangeQuery(from, to time.Time) url.Values {
	return url.Values{"startAt": {strconv.FormatInt(from.UnixMilli(), 10)}, "endAt": {strconv.FormatInt(to.UnixMilli(), 10)}}
}

func siteStats(ctx context.Context, c connection, id string, from, to time.Time) (stats, error) {
	return call[stats](ctx, c, http.MethodGet, "/websites/"+url.PathEscape(id)+"/stats", rangeQuery(from, to), nil)
}

func topPages(ctx context.Context, c connection, id string, from, to time.Time, limit int) ([]metric, error) {
	query := rangeQuery(from, to)
	query.Set("type", "path")
	query.Set("limit", strconv.Itoa(limit))

	return call[[]metric](ctx, c, http.MethodGet, "/websites/"+url.PathEscape(id)+"/metrics", query, nil)
}

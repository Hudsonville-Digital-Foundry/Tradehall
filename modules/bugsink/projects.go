package bugsink

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/modules/websites"
)

const summaryTTL = 2 * time.Minute

// linkedProject is the website's link to Bugsink, or nil.
func linkedProject(ctx context.Context, websiteID int64) (*Project, error) {
	project, err := model.Query[Project]().WhereEq("website_id", websiteID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &project, nil
}

// match is the Bugsink project named for the website, by its domain or its name, if exactly one is.
func match(projects []remoteProject, website websites.Website) (remoteProject, bool) {
	host := hostname(website)
	var found []remoteProject
	for _, project := range projects {
		name := strings.ToLower(strings.TrimSpace(project.Name))
		if name == host || name == strings.ToLower(strings.TrimSpace(website.Name)) || (host != "" && project.Slug == slug(host)) {
			found = append(found, project)
		}
	}
	if len(found) != 1 {
		return remoteProject{}, false
	}

	return found[0], true
}

// Link points the website at a Bugsink project, replacing any earlier link. A zero projectID picks
// the project named for the website's domain or name.
func Link(ctx context.Context, website websites.Website, projectID int64) (Project, error) {
	c := current(ctx)
	var remote remoteProject
	if projectID == 0 {
		projects, err := listProjects(ctx, c)
		if err != nil {
			return Project{}, err
		}
		var ok bool
		if remote, ok = match(projects, website); !ok {
			return Project{}, fmt.Errorf("no single Bugsink project is named %s or %s; pick one, or create one", hostname(website), website.Name)
		}
	} else {
		var err error
		if remote, err = getProject(ctx, c, projectID); err != nil {
			return Project{}, err
		}
	}

	return save(ctx, website, remote)
}

// Create adds a project to Bugsink for the website, named for its domain, in the given team or,
// with none given, the only team or else the first by name, and links it.
func Create(ctx context.Context, website websites.Website, teamID string) (Project, error) {
	c := current(ctx)
	if teamID == "" {
		teams, err := listTeams(ctx, c)
		if err != nil {
			return Project{}, err
		}
		if len(teams) == 0 {
			return Project{}, errors.New("Bugsink has no team to put the project in; create one in Bugsink first")
		}
		first := teams[0]
		for _, t := range teams[1:] {
			if strings.ToLower(t.Name) < strings.ToLower(first.Name) {
				first = t
			}
		}
		teamID = first.ID
	}
	name := hostname(website)
	if name == "" {
		name = website.Name
	}
	remote, err := createProject(ctx, c, teamID, name)
	if err != nil {
		return Project{}, err
	}

	return save(ctx, website, remote)
}

func save(ctx context.Context, website websites.Website, remote remoteProject) (Project, error) {
	now := date.Now(ctx)
	values := db.Values{"project_id": remote.ID, "name": remote.Name, "updated_at": now}
	updated, err := db.Table("bugsink_projects").WhereEq("website_id", website.ID).Update(ctx, values)
	if err != nil {
		return Project{}, err
	}
	if updated == 0 {
		values["website_id"], values["created_at"] = website.ID, now
		if err := db.Table("bugsink_projects").Insert(ctx, values); err != nil {
			return Project{}, err
		}
	}
	_ = cache.Forget(ctx, summaryKey(website.ID))
	project, err := linkedProject(ctx, website.ID)
	if err != nil || project == nil {
		return Project{}, errors.Join(err, errors.New("the link wasn't saved"))
	}

	return *project, nil
}

// Unlink forgets the website's Bugsink project. The project and its errors stay in Bugsink.
func Unlink(ctx context.Context, website websites.Website) error {
	_, err := db.Table("bugsink_projects").WhereEq("website_id", website.ID).Delete(ctx)
	_ = cache.Forget(ctx, summaryKey(website.ID))

	return err
}

// Summary is a project's open issues and error volume.
type Summary struct {
	Open        int     `json:"open_issues"`
	MoreOpen    bool    `json:"more_open_issues"`
	EventsToday int64   `json:"events_last_24h"`
	Issues      []Issue `json:"issues"`
}

// Issue is an open issue as the panel and tools show it.
type Issue struct {
	ID        string    `json:"id"`
	ShortID   string    `json:"short_id"`
	Title     string    `json:"title"`
	Where     string    `json:"where,omitempty"`
	Events    int64     `json:"events"`
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
	URL       string    `json:"url"`
}

func summaryKey(websiteID int64) string {
	return fmt.Sprintf("bugsink:summary:%d", websiteID)
}

func issueOf(c connection, i issue) Issue {
	return Issue{
		ID: i.ID, ShortID: i.FriendlyID, Title: i.title(), Where: i.Transaction, Events: i.Events,
		FirstSeen: i.FirstSeen, LastSeen: i.LastSeen, URL: c.issueURL(i.ID),
	}
}

// summary reads the project's open issues, counting up to 100, and its events over the last day,
// kept for two minutes.
func summary(ctx context.Context, website websites.Website, project Project) (Summary, error) {
	return cache.Remember(ctx, summaryKey(website.ID), summaryTTL, func(ctx context.Context) (Summary, error) {
		c := current(ctx)
		open, more, err := issues(ctx, c, project.ProjectID, "open", 100)
		if err != nil {
			return Summary{}, err
		}
		events, err := eventsLastDay(ctx, c, project.ProjectID)
		if err != nil {
			return Summary{}, err
		}
		s := Summary{Open: len(open), MoreOpen: more, EventsToday: events, Issues: []Issue{}}
		for _, i := range open[:min(5, len(open))] {
			s.Issues = append(s.Issues, issueOf(c, i))
		}

		return s, nil
	})
}

// hostname is the website address's host without www., such as "example.com".
func hostname(website websites.Website) string {
	parsed, err := url.Parse(websites.NormalizeURL(website.URL))
	if err != nil {
		return ""
	}

	return strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
}

// slug is Bugsink's slug for a name: lowercase letters and digits, joined by hyphens.
func slug(name string) string {
	var out strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && out.Len() > 0 {
				out.WriteByte('-')
			}
			out.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}

	return out.String()
}

package bugsink

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"go.laravel.com/date"

	"tradehall/core/models"
	"tradehall/modules/websites"
)

// loadPanel shows the website's open Bugsink issues to staff. Errors can hold personal data from
// the site's visitors, so the panel never shows in the portal.
func loadPanel(ctx context.Context, user *models.User, website websites.Website) (*websites.PanelData, error) {
	c := current(ctx)
	if !c.ready() || (user != nil && user.ClientID != nil) {
		return nil, nil
	}
	project, err := linkedProject(ctx, website.ID)
	if err != nil {
		return nil, err
	}
	manage := bugsinkPath(website)
	if project == nil {
		return &websites.PanelData{Note: "Not linked to a Bugsink project yet.", Href: manage, LinkLabel: "Link to Bugsink"}, nil
	}
	s, err := summary(ctx, website, *project)
	if err != nil {
		slog.WarnContext(ctx, "bugsink: couldn't read a project's issues", "website", website.ID, "error", err)
		return &websites.PanelData{Note: "Bugsink couldn't be reached just now: " + err.Error(), Href: manage, LinkLabel: "Bugsink details"}, nil
	}
	open := strconv.Itoa(s.Open)
	if s.MoreOpen {
		open += "+"
	}
	tone := websites.Good
	if s.Open > 0 {
		tone = websites.Bad
	}
	data := &websites.PanelData{
		Stats: []websites.Stat{
			{Label: "Open issues", Value: open, Tone: tone},
			{Label: "Events, last 24 hours", Value: strconv.FormatInt(s.EventsToday, 10)},
		},
		Rows: []websites.Row{},
		Note: "From " + project.Name + " in Bugsink. Newest first.",
		Href: manage, LinkLabel: "Bugsink details",
	}
	now := date.Now(ctx)
	for _, issue := range s.Issues {
		row := websites.Row{
			Title:  issue.Title,
			Detail: fmt.Sprintf("%s · %s · last seen %s", issue.ShortID, plural(int(issue.Events), "event"), ago(now, issue.LastSeen)),
			Href:   issue.URL,
		}
		if now.Sub(issue.FirstSeen) < 24*time.Hour {
			row.Badge, row.Tone = "New", websites.Warn
		}
		data.Rows = append(data.Rows, row)
	}

	return data, nil
}

// ago is "just now", "5 min ago", "3 h ago", or "4 days ago".
func ago(now, then time.Time) string {
	since := now.Sub(then)
	switch {
	case since < time.Minute:
		return "just now"
	case since < time.Hour:
		return fmt.Sprintf("%d min ago", int(since.Minutes()))
	case since < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(since.Hours()))
	}

	return fmt.Sprintf("%d days ago", int(since.Hours()/24))
}

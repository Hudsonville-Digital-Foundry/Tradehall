package umami

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"tradehall/core/models"
	"tradehall/modules/websites"
)

const panelDays = 30

// loadPanel shows the website's last 30 days from Umami. Staff also get the top pages and a way to
// link the site; contacts in the portal see only the totals.
func loadPanel(ctx context.Context, user *models.User, website websites.Website) (*websites.PanelData, error) {
	c := current(ctx)
	if !c.ready() {
		return nil, nil
	}
	portal := user != nil && user.ClientID != nil
	site, err := linkedSite(ctx, website.ID)
	if err != nil {
		return nil, err
	}
	manage := umamiPath(website)
	if site == nil {
		if portal {
			return nil, nil
		}
		return &websites.PanelData{Note: "Not linked to an Umami site yet.", Href: manage, LinkLabel: "Link to Umami"}, nil
	}
	r, err := report(ctx, *site, panelDays)
	if err != nil {
		if portal {
			return nil, nil
		}
		slog.WarnContext(ctx, "umami: couldn't read a site's traffic", "website", website.ID, "error", err)
		return &websites.PanelData{
			Note: "Umami couldn't be reached just now: " + err.Error(), Href: manage, LinkLabel: "Umami",
			Stats: []websites.Stat{}, Rows: []websites.Row{},
		}, nil
	}
	data := &websites.PanelData{
		Stats: []websites.Stat{
			{Label: "Visitors", Value: count(r.Visitors), Detail: change(r.Visitors, r.PrevVisitors, r.Days)},
			{Label: "Page views", Value: count(r.Pageviews), Detail: change(r.Pageviews, r.PrevPageviews, r.Days)},
			{Label: "Bounce rate", Value: fmt.Sprintf("%.0f%%", r.BounceRate)},
			{Label: "Average visit", Value: duration(r.VisitSeconds)},
		},
		Rows: []websites.Row{},
		Note: fmt.Sprintf("Last %d days.", r.Days),
	}
	if portal {
		return data, nil
	}
	base := strings.TrimRight(website.URL, "/")
	for _, page := range r.TopPages {
		data.Rows = append(data.Rows, websites.Row{Title: page.Path, Href: base + page.Path, Badge: count(page.Visitors) + " visitors"})
	}
	data.Note = fmt.Sprintf("Last %d days, from %s in Umami. Top pages by visitors.", r.Days, site.Name)
	data.Href, data.LinkLabel = manage, "Umami details"

	return data, nil
}

package umami

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/modules/websites"
)

const (
	sitesCacheKey = "umami:sites"
	reportTTL     = 10 * time.Minute
)

// linkedSite is the website's link to Umami, or nil.
func linkedSite(ctx context.Context, websiteID int64) (*Site, error) {
	site, err := model.Query[Site]().WhereEq("website_id", websiteID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &site, nil
}

// cachedSites lists Umami's sites, kept for a minute so the website page doesn't ask every time.
func cachedSites(ctx context.Context, c connection) ([]remoteSite, error) {
	return cache.Remember(ctx, sitesCacheKey, time.Minute, func(ctx context.Context) ([]remoteSite, error) {
		return listSites(ctx, c)
	})
}

// match is the Umami site whose domain is the website's, if exactly one is.
func match(sites []remoteSite, website websites.Website) (remoteSite, bool) {
	host := hostname(website)
	var found []remoteSite
	for _, site := range sites {
		if site.Domain != nil && strings.TrimPrefix(strings.ToLower(strings.TrimSpace(*site.Domain)), "www.") == host {
			found = append(found, site)
		}
	}
	if len(found) != 1 {
		return remoteSite{}, false
	}

	return found[0], true
}

// Link points the website at an Umami site, replacing any earlier link. An empty umamiID picks the
// Umami site with the website's domain.
func Link(ctx context.Context, website websites.Website, umamiID string) (Site, error) {
	c := current(ctx)
	var remote remoteSite
	var err error
	if umamiID == "" {
		sites, listErr := listSites(ctx, c)
		if listErr != nil {
			return Site{}, listErr
		}
		var ok bool
		if remote, ok = match(sites, website); !ok {
			return Site{}, fmt.Errorf("no single Umami site has the domain %s; pick one, or create one", hostname(website))
		}
	} else if remote, err = getSite(ctx, c, umamiID); err != nil {
		return Site{}, err
	}

	return save(ctx, website, remote)
}

// Create adds a site to Umami for the website, named after the client and website, and links it.
func Create(ctx context.Context, website websites.Website) (Site, error) {
	name := website.Name
	if website.Client != nil {
		name = website.Client.Name + ": " + website.Name
	}
	remote, err := createSite(ctx, current(ctx), name, hostname(website))
	if err != nil {
		return Site{}, err
	}
	_ = cache.Forget(ctx, sitesCacheKey)

	return save(ctx, website, remote)
}

func save(ctx context.Context, website websites.Website, remote remoteSite) (Site, error) {
	now := date.Now(ctx)
	values := db.Values{"umami_id": remote.ID, "name": remote.Name, "domain": remote.Domain, "updated_at": now}
	updated, err := db.Table("umami_sites").WhereEq("website_id", website.ID).Update(ctx, values)
	if err != nil {
		return Site{}, err
	}
	if updated == 0 {
		values["website_id"], values["created_at"] = website.ID, now
		if err := db.Table("umami_sites").Insert(ctx, values); err != nil {
			return Site{}, err
		}
	}
	site, err := linkedSite(ctx, website.ID)
	if err != nil || site == nil {
		return Site{}, errors.Join(err, errors.New("the link wasn't saved"))
	}

	return *site, nil
}

// Unlink forgets the website's Umami site. The site and its data stay in Umami.
func Unlink(ctx context.Context, website websites.Website) error {
	_, err := db.Table("umami_sites").WhereEq("website_id", website.ID).Delete(ctx)

	return err
}

// Report is a site's traffic over a number of days, with the same figures for the days before.
type Report struct {
	Days          int     `json:"days"`
	Visitors      float64 `json:"visitors"`
	Visits        float64 `json:"visits"`
	Pageviews     float64 `json:"pageviews"`
	BounceRate    float64 `json:"bounce_rate"`
	VisitSeconds  float64 `json:"average_visit_seconds"`
	PrevVisitors  float64 `json:"previous_visitors"`
	PrevPageviews float64 `json:"previous_pageviews"`
	TopPages      []Page  `json:"top_pages"`
}

// Page is a path and how many visitors saw it.
type Page struct {
	Path     string  `json:"path"`
	Visitors float64 `json:"visitors"`
}

// report reads the site's traffic, kept for ten minutes.
func report(ctx context.Context, site Site, days int) (Report, error) {
	key := fmt.Sprintf("umami:report:%s:%d", site.UmamiID, days)

	return cache.Remember(ctx, key, reportTTL, func(ctx context.Context) (Report, error) {
		c := current(ctx)
		to := date.Now(ctx)
		from := to.AddDate(0, 0, -days)
		totals, err := siteStats(ctx, c, site.UmamiID, from, to)
		if err != nil {
			return Report{}, err
		}
		pages, err := topPages(ctx, c, site.UmamiID, from, to, 5)
		if err != nil {
			return Report{}, err
		}
		r := Report{
			Days: days, Visitors: float64(totals.Visitors), Visits: float64(totals.Visits), Pageviews: float64(totals.Pageviews),
			TopPages: []Page{},
		}
		if totals.Visits > 0 {
			r.BounceRate = 100 * float64(totals.Bounces) / float64(totals.Visits)
			r.VisitSeconds = float64(totals.Totaltime) / float64(totals.Visits)
		}
		if totals.Comparison != nil {
			r.PrevVisitors, r.PrevPageviews = float64(totals.Comparison.Visitors), float64(totals.Comparison.Pageviews)
		}
		for _, page := range pages {
			r.TopPages = append(r.TopPages, Page{Path: page.X, Visitors: float64(page.Y)})
		}

		return r, nil
	})
}

// change is "+12% on the 30 days before", or "" when there's nothing to compare.
func change(now, before float64, days int) string {
	if before == 0 {
		return ""
	}
	pct := math.Round(100 * (now - before) / before)
	sign := "+"
	if pct < 0 {
		sign = ""
	}

	return fmt.Sprintf("%s%.0f%% on the %d days before", sign, pct, days)
}

// count is a whole number with thousands separators, such as 12,480.
func count(n float64) string {
	digits := fmt.Sprintf("%.0f", n)
	var out strings.Builder
	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 && digits[i-1] != '-' {
			out.WriteByte(',')
		}
		out.WriteRune(digit)
	}

	return out.String()
}

// duration is "2m 05s" or "45s".
func duration(seconds float64) string {
	d := time.Duration(math.Round(seconds)) * time.Second
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}

	return fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
}

// hostname is the website address's host without www., such as "example.com".
func hostname(website websites.Website) string {
	parsed, err := url.Parse(websites.NormalizeURL(website.URL))
	if err != nil {
		return ""
	}

	return strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
}

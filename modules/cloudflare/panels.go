package cloudflare

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/modules/websites"
)

func (*Cloudflare) WebsitePanels() []websites.Panel {
	return []websites.Panel{{
		Key: "cloudflare.traffic", Title: "Traffic", Order: 10, Portal: true, Load: trafficPanel,
	}}
}

// Totals add up a stretch of days.
type Totals struct {
	From      string   `json:"from"`
	To        string   `json:"to"`
	Days      int      `json:"days"`
	Requests  int64    `json:"requests"`
	Visits    int64    `json:"visits"`
	Bytes     int64    `json:"bytes"`
	Cached    int64    `json:"cached_requests"`
	Errors4xx int64    `json:"errors_4xx"`
	Errors5xx int64    `json:"errors_5xx"`
	PageViews *int64   `json:"page_views"`
	RUMVisits *int64   `json:"rum_visits"`
	LCPMs     *int64   `json:"lcp_p75_ms"`
	INPMs     *int64   `json:"inp_p75_ms"`
	CLS       *float64 `json:"cls_p75"`
}

// Visitors is the best count of people: Web Analytics' visits when the site has it, since the
// zone's visits include bots.
func (t Totals) Visitors() int64 {
	if t.RUMVisits != nil {
		return *t.RUMVisits
	}

	return t.Visits
}

// Window adds up the website's days from `days` days before yesterday through yesterday. The
// vitals are the worst day's 75th percentile, which errs toward flagging a slow week.
func Window(ctx context.Context, websiteID int64, days, endingDaysAgo int) (Totals, error) {
	today := date.Now(ctx).UTC().Truncate(24 * time.Hour)
	to := today.AddDate(0, 0, -endingDaysAgo)
	from := to.AddDate(0, 0, -days+1)
	totals := Totals{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly)}
	rows, err := model.Query[Day]().WhereEq("website_id", websiteID).
		Where("day", ">=", totals.From).Where("day", "<=", totals.To).OrderBy("day").Get(ctx)
	if err != nil {
		return totals, err
	}
	totals.Days = len(rows)
	for _, day := range rows {
		totals.Requests += day.Requests
		totals.Visits += day.Visits
		totals.Bytes += day.Bytes
		totals.Cached += day.Cached
		totals.Errors4xx += day.Errors4xx
		totals.Errors5xx += day.Errors5xx
		totals.PageViews = addTo(totals.PageViews, day.PageViews)
		totals.RUMVisits = addTo(totals.RUMVisits, day.RUMVisits)
		totals.LCPMs = worst(totals.LCPMs, day.LCPMs)
		totals.INPMs = worst(totals.INPMs, day.INPMs)
		totals.CLS = worst(totals.CLS, day.CLS)
	}

	return totals, nil
}

func addTo(total, n *int64) *int64 {
	if n == nil {
		return total
	}
	sum := *n
	if total != nil {
		sum += *total
	}

	return &sum
}

func worst[T int64 | float64](a, b *T) *T {
	if a == nil || (b != nil && *b > *a) {
		return b
	}

	return a
}

func trafficPanel(ctx context.Context, user *models.User, website websites.Website) (*websites.PanelData, error) {
	site, err := model.Query[Site]().With("connection").WhereEq("website_id", website.ID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	week, err := Window(ctx, website.ID, 7, 1)
	if err != nil {
		return nil, err
	}
	client := user != nil && user.ClientID != nil
	if week.Days == 0 {
		if client {
			return nil, nil
		}
		return &websites.PanelData{Note: siteNote(site), Href: "/settings/cloudflare", LinkLabel: "Cloudflare tokens"}, nil
	}
	before, err := Window(ctx, website.ID, 7, 8)
	if err != nil {
		return nil, err
	}

	stats := []websites.Stat{{Label: "Visitors", Value: count(week.Visitors()), Detail: change(week.Visitors(), before.Visitors(), before.Days)}}
	if week.PageViews != nil {
		stats = append(stats, websites.Stat{Label: "Page views", Value: count(*week.PageViews)})
	}
	if week.LCPMs != nil {
		label, tone := speed(*week.LCPMs)
		stats = append(stats, websites.Stat{Label: "Speed", Value: label, Detail: fmt.Sprintf("Largest paint %.1fs", float64(*week.LCPMs)/1000), Tone: tone})
	}
	if client {
		return &websites.PanelData{Stats: stats, Note: "Last 7 days, from Cloudflare."}, nil
	}

	stats = append(stats,
		websites.Stat{Label: "Requests", Value: count(week.Requests), Detail: change(week.Requests, before.Requests, before.Days)},
		websites.Stat{Label: "Bandwidth", Value: bytes(week.Bytes)},
		websites.Stat{Label: "Served from cache", Value: percent(week.Cached, week.Requests)},
		websites.Stat{Label: "Server errors", Value: percent(week.Errors5xx, week.Requests), Detail: count(week.Errors5xx) + " 5xx", Tone: errorTone(week.Errors5xx, week.Requests)},
	)
	if week.INPMs != nil {
		stats = append(stats, websites.Stat{Label: "Interaction (INP)", Value: fmt.Sprintf("%d ms", *week.INPMs), Tone: band(float64(*week.INPMs), 200, 500)})
	}
	if week.CLS != nil {
		stats = append(stats, websites.Stat{Label: "Layout shift (CLS)", Value: fmt.Sprintf("%.2f", *week.CLS), Tone: band(*week.CLS, 0.1, 0.25)})
	}

	return &websites.PanelData{Stats: stats, Note: siteNote(site), Href: "/settings/cloudflare", LinkLabel: "Cloudflare tokens"}, nil
}

func siteNote(site Site) string {
	switch {
	case site.LastError != nil:
		return "Cloudflare: " + *site.LastError
	case site.ZoneName == nil:
		return fmt.Sprintf("No connected Cloudflare token reaches a zone for %s.", site.Hostname)
	case site.SyncedAt == nil:
		return fmt.Sprintf("Served from the %s zone. Traffic appears after the nightly read.", *site.ZoneName)
	}
	via := ""
	if site.Connection != nil {
		via = " through " + site.Connection.Name
	}

	return fmt.Sprintf("Last 7 days through yesterday, from the %s zone%s. Visitors come from Web Analytics when the site has it.", *site.ZoneName, via)
}

// speed rates Largest Contentful Paint by Google's thresholds.
func speed(lcpMs int64) (string, websites.Tone) {
	switch {
	case lcpMs <= 2500:
		return "Fast", websites.Good
	case lcpMs <= 4000:
		return "Moderate", websites.Warn
	}

	return "Slow", websites.Bad
}

func band(value, good, poor float64) websites.Tone {
	switch {
	case value <= good:
		return websites.Good
	case value <= poor:
		return websites.Warn
	}

	return websites.Bad
}

func errorTone(errors, requests int64) websites.Tone {
	if requests == 0 || errors == 0 {
		return websites.Neutral
	}
	if float64(errors)/float64(requests) >= 0.01 {
		return websites.Bad
	}

	return websites.Warn
}

func change(now, before int64, beforeDays int) string {
	if beforeDays == 0 || before == 0 {
		return ""
	}
	delta := float64(now-before) / float64(before) * 100

	return fmt.Sprintf("%+.0f%% on the week before", delta)
}

func count(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 10_000:
		return fmt.Sprintf("%.0fK", float64(n)/1000)
	case n >= 1000:
		return fmt.Sprintf("%.1fK", float64(n)/1000)
	}

	return fmt.Sprint(n)
}

func bytes(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value := float64(n)
	unit := 0
	for value >= 1000 && unit < len(units)-1 {
		value /= 1000
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", n)
	}

	return fmt.Sprintf("%.1f %s", value, units[unit])
}

func percent(part, whole int64) string {
	if whole == 0 {
		return "0%"
	}

	return fmt.Sprintf("%.1f%%", float64(part)/float64(whole)*100)
}

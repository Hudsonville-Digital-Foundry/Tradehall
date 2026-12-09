package cloudflare

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/schema"

	"tradehall/modules/websites"
)

// Site is where a website is served from in Cloudflare: the zone and the token that reaches it.
type Site struct {
	ID           int64      `json:"id"`
	WebsiteID    int64      `json:"website_id"`
	Hostname     string     `json:"hostname"`
	ConnectionID *int64     `json:"connection_id"`
	ZoneID       *string    `json:"zone_id"`
	ZoneName     *string    `json:"zone_name"`
	AccountID    *string    `json:"account_id"`
	SyncedAt     *time.Time `json:"synced_at"`
	LastError    *string    `json:"last_error"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`

	Connection *Connection `json:"connection,omitzero" model:"belongs_to"`
}

func (Site) TableName() string { return "cloudflare_websites" }

// Day is one UTC day of a website's traffic. Requests and the counts after it come from the zone's
// HTTP analytics; PageViews and the Core Web Vitals come from Web Analytics, when the site has it.
type Day struct {
	ID        int64  `json:"-"`
	WebsiteID int64  `json:"-"`
	Day       string `json:"day"`
	Requests  int64  `json:"requests" db:",default"`
	Visits    int64  `json:"visits" db:",default"`
	Bytes     int64  `json:"bytes" db:",default"`
	Cached    int64  `json:"cached_requests" db:",default"`
	Errors4xx int64  `json:"errors_4xx" db:"errors_4xx,default"`
	Errors5xx int64  `json:"errors_5xx" db:"errors_5xx,default"`
	PageViews *int64 `json:"page_views"`
	// RUMVisits are visits Web Analytics counted, which skip bots the zone counts.
	RUMVisits *int64 `json:"rum_visits" db:"rum_visits"`
	// LCPMs, INPMs, and CLS are the day's 75th percentile Core Web Vitals.
	LCPMs     *int64    `json:"lcp_p75_ms" db:"lcp_ms"`
	INPMs     *int64    `json:"inp_p75_ms" db:"inp_ms"`
	CLS       *float64  `json:"cls_p75" db:"cls"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

func (Day) TableName() string { return "cloudflare_traffic_days" }

// ReadTraffic reads a website's last days of traffic from Cloudflare.
type ReadTraffic struct {
	WebsiteID int64
	Days      int
}

func (ReadTraffic) JobName() string { return "cloudflare.traffic" }

func (ReadTraffic) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 5 * time.Minute}
}

func (j ReadTraffic) Handle(ctx context.Context) error {
	website, err := websites.Find(ctx, j.WebsiteID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = SyncTraffic(ctx, website, j.Days)

	return err
}

// QueueTraffic queues a read of every website's traffic over the last days.
func QueueTraffic(ctx context.Context, days int) (int, error) {
	ids, err := db.Table("websites").OrderBy("id").Pluck[int64](ctx, "id")
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if _, err := queue.Dispatch(ctx, ReadTraffic{WebsiteID: id, Days: days}); err != nil {
			return 0, err
		}
	}

	return len(ids), nil
}

// SyncTraffic finds the zone that serves the website and saves its last days of traffic, ending
// yesterday. A failure Cloudflare reports is kept on the site rather than returned, so a token
// that can't read analytics doesn't fail the queue.
func SyncTraffic(ctx context.Context, website websites.Website, days int) (Site, error) {
	days = max(1, min(days, 30))
	hostname := hostOf(website.URL)
	site, err := siteFor(ctx, website.ID, hostname)
	if err != nil || hostname == "" {
		return site, err
	}
	match, found, err := FindZone(ctx, hostname)
	if err != nil {
		return site, keep(ctx, site, err)
	}
	if !found {
		site.ConnectionID, site.ZoneID, site.ZoneName, site.AccountID = nil, nil, nil, nil
		return site, keep(ctx, site, nil)
	}
	site.ConnectionID, site.ZoneID, site.ZoneName = &match.Connection.ID, &match.Zone.ID, &match.Zone.Name
	site.AccountID = nil
	if match.Zone.Account.ID != "" {
		site.AccountID = &match.Zone.Account.ID
	}
	if !match.Connection.Can(ReadZoneAnalytics) && match.Connection.CheckedAt != nil {
		return site, keep(ctx, site, errors.New("the token can't read this zone's analytics: add Zone › Analytics › Read"))
	}

	client := match.Connection.Client()
	today := date.Now(ctx).UTC().Truncate(24 * time.Hour)
	read := []Day{}
	for i := days; i >= 1; i-- {
		start := today.AddDate(0, 0, -i)
		day, err := readDay(ctx, client, match, website.ID, hostname, start)
		if err != nil {
			return site, keep(ctx, site, err)
		}
		read = append(read, day)
	}
	if _, err := model.Upsert(ctx, read, []string{"website_id", "day"}); err != nil {
		return site, err
	}
	now := date.Now(ctx)
	site.SyncedAt = &now

	return site, keep(ctx, site, nil)
}

func siteFor(ctx context.Context, websiteID int64, hostname string) (Site, error) {
	site, err := model.Query[Site]().WhereEq("website_id", websiteID).First(ctx)
	if db.IsNotFound(err) {
		site = Site{WebsiteID: websiteID, Hostname: hostname}
		return site, model.Create(ctx, &site)
	}
	site.Hostname = hostname

	return site, err
}

// keep saves the site with what the read found, or the error it failed with.
func keep(ctx context.Context, site Site, failure error) error {
	site.LastError = nil
	if failure != nil {
		message := failure.Error()
		site.LastError = &message
	}
	_, err := db.Table("cloudflare_websites").WhereEq("id", site.ID).Update(ctx, db.Values{
		"hostname": site.Hostname, "connection_id": site.ConnectionID, "zone_id": site.ZoneID, "zone_name": site.ZoneName,
		"account_id": site.AccountID, "synced_at": site.SyncedAt, "last_error": site.LastError, "updated_at": date.Now(ctx),
	})
	if err != nil {
		return err
	}
	if failure != nil && site.ConnectionID != nil && IsRefused(failure) {
		return Report(ctx, *site.ConnectionID, failure)
	}

	return nil
}

func hostOf(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}

	return strings.ToLower(parsed.Hostname())
}

type zoneTraffic struct {
	Viewer struct {
		Zones []struct {
			Groups []struct {
				Count int64 `json:"count"`
				Sum   struct {
					Visits int64 `json:"visits"`
					Bytes  int64 `json:"edgeResponseBytes"`
				} `json:"sum"`
				Dimensions struct {
					Status      int    `json:"edgeResponseStatus"`
					CacheStatus string `json:"cacheStatus"`
				} `json:"dimensions"`
			} `json:"httpRequestsAdaptiveGroups"`
		} `json:"zones"`
	} `json:"viewer"`
}

type webAnalytics struct {
	Viewer struct {
		Accounts []struct {
			Pages []struct {
				Count int64 `json:"count"`
				Sum   struct {
					Visits int64 `json:"visits"`
				} `json:"sum"`
				Dimensions struct {
					Host string `json:"requestHost"`
				} `json:"dimensions"`
			} `json:"pages"`
			Vitals []struct {
				Quantiles struct {
					LCP *float64 `json:"largestContentfulPaintP75"`
					INP *float64 `json:"interactionToNextPaintP75"`
					CLS *float64 `json:"cumulativeLayoutShiftP75"`
				} `json:"quantiles"`
				Dimensions struct {
					Host string `json:"requestHost"`
				} `json:"dimensions"`
			} `json:"vitals"`
		} `json:"accounts"`
	} `json:"viewer"`
}

const zoneQuery = `query ($zone: String!, $host: String!, $since: String!, $until: String!) {
  viewer { zones(filter: {zoneTag: $zone}) {
    httpRequestsAdaptiveGroups(limit: 2000, filter: {datetime_geq: $since, datetime_lt: $until, clientRequestHTTPHost: $host, requestSource: "eyeball"}) {
      count
      sum { visits edgeResponseBytes }
      dimensions { edgeResponseStatus cacheStatus }
    }
  } }
}`

const webAnalyticsQuery = `query ($account: String!, $since: String!, $until: String!) {
  viewer { accounts(filter: {accountTag: $account}) {
    pages: rumPageloadEventsAdaptiveGroups(limit: 1000, filter: {datetime_geq: $since, datetime_lt: $until}) {
      count
      sum { visits }
      dimensions { requestHost }
    }
    vitals: rumWebVitalsEventsAdaptiveGroups(limit: 1000, filter: {datetime_geq: $since, datetime_lt: $until}) {
      quantiles { largestContentfulPaintP75 interactionToNextPaintP75 cumulativeLayoutShiftP75 }
      dimensions { requestHost }
    }
  } }
}`

// cachedStatuses are the cache statuses of requests Cloudflare answered without the origin.
var cachedStatuses = map[string]bool{"hit": true, "stale": true, "updating": true, "revalidated": true}

func readDay(ctx context.Context, client Client, match ZoneMatch, websiteID int64, hostname string, start time.Time) (Day, error) {
	since, until := start.Format(time.RFC3339), start.AddDate(0, 0, 1).Format(time.RFC3339)
	day := Day{WebsiteID: websiteID, Day: start.Format(time.DateOnly)}
	traffic, err := GraphQL[zoneTraffic](ctx, client, zoneQuery, map[string]any{
		"zone": match.Zone.ID, "host": hostname, "since": since, "until": until,
	})
	if err != nil {
		return day, fmt.Errorf("reading traffic for %s: %w", day.Day, err)
	}
	for _, zone := range traffic.Viewer.Zones {
		for _, group := range zone.Groups {
			day.Requests += group.Count
			day.Visits += group.Sum.Visits
			day.Bytes += group.Sum.Bytes
			if cachedStatuses[group.Dimensions.CacheStatus] {
				day.Cached += group.Count
			}
			switch status := group.Dimensions.Status; {
			case status >= 500:
				day.Errors5xx += group.Count
			case status >= 400:
				day.Errors4xx += group.Count
			}
		}
	}

	account := match.Zone.Account.ID
	if account == "" || !match.Connection.Can(ReadAccountAnalytics) {
		return day, nil
	}
	analytics, err := GraphQL[webAnalytics](ctx, client, webAnalyticsQuery, map[string]any{"account": account, "since": since, "until": until})
	if IsRefused(err) {
		return day, nil
	}
	if err != nil {
		return day, fmt.Errorf("reading Web Analytics for %s: %w", day.Day, err)
	}
	for _, account := range analytics.Viewer.Accounts {
		for _, pages := range account.Pages {
			if strings.EqualFold(pages.Dimensions.Host, hostname) {
				views, visits := pages.Count, pages.Sum.Visits
				day.PageViews, day.RUMVisits = &views, &visits
			}
		}
		for _, vitals := range account.Vitals {
			if !strings.EqualFold(vitals.Dimensions.Host, hostname) {
				continue
			}
			// Cloudflare reports LCP and INP in microseconds.
			day.LCPMs, day.INPMs = millis(vitals.Quantiles.LCP), millis(vitals.Quantiles.INP)
			day.CLS = vitals.Quantiles.CLS
		}
	}

	return day, nil
}

func millis(microseconds *float64) *int64 {
	if microseconds == nil {
		return nil
	}
	ms := int64(*microseconds / 1000)

	return &ms
}

func createTrafficTables(ctx context.Context) error {
	err := schema.Create(ctx, "cloudflare_websites", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("website_id").Unique().Constrained().CascadeOnDelete()
		table.String("hostname")
		table.ForeignID("connection_id").Nullable().References("cloudflare_connections").NullOnDelete()
		table.String("zone_id").Length(64).Nullable()
		table.String("zone_name").Nullable()
		table.String("account_id").Length(64).Nullable()
		table.Timestamp("synced_at").Nullable()
		table.Text("last_error").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "cloudflare_traffic_days", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("website_id").Constrained().CascadeOnDelete()
		table.String("day").Length(10)
		table.BigInteger("requests").Default(0)
		table.BigInteger("visits").Default(0)
		table.BigInteger("bytes").Default(0)
		table.BigInteger("cached").Default(0)
		table.BigInteger("errors_4xx").Default(0)
		table.BigInteger("errors_5xx").Default(0)
		table.BigInteger("page_views").Nullable()
		table.BigInteger("rum_visits").Nullable()
		table.BigInteger("lcp_ms").Nullable()
		table.BigInteger("inp_ms").Nullable()
		table.Float("cls").Nullable()
		table.Timestamps()

		table.Unique("website_id", "day")
	})
}

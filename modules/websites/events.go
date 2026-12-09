package websites

import (
	"context"
	"fmt"
	"time"

	lmail "go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"tradehall/core/access"
	"tradehall/core/activity"
	"tradehall/core/catalog"
	"tradehall/core/models"
	"tradehall/core/signals"
)

// WebsiteAdded is dispatched when staff, an agent, or an automation adds a website.
type WebsiteAdded struct {
	Website Website
	By      *int64
}

// WebsiteDown is dispatched once when a website fails enough checks in a row to count as down.
type WebsiteDown struct {
	Website Website
	Reason  string
}

// WebsiteUp is dispatched once when a website that was down answers again.
type WebsiteUp struct {
	Website  Website
	Downtime time.Duration
}

// CertificateExpiring is dispatched once for each reminder threshold a website's certificate
// crosses, and once more after it expires (Threshold 0). A renewed certificate starts them over.
type CertificateExpiring struct {
	Website   Website
	DaysLeft  int
	Threshold int
}

// payload is a website as automations and agents see it, without staff notes.
func payload(w Website) map[string]any {
	return map[string]any{
		"id": w.ID, "client_id": w.ClientID, "name": w.Name, "url": w.URL, "host": w.Host, "stack": w.Stack,
		"monitored": w.Monitored, "portal_visible": w.PortalVisible, "status": w.Status,
		"last_checked_at": w.LastCheckedAt, "last_status_code": w.LastStatusCode, "last_error": w.LastError,
		"down_since": w.DownSince, "cert_expires_at": w.CertExpiresAt, "cert_issuer": w.CertIssuer,
		"cert_error": w.CertError, "path": websitePath(w),
	}
}

func publishAdded(ctx context.Context, e WebsiteAdded) error {
	return catalog.Publish(ctx, "websites.website_added", &e.Website.ClientID, map[string]any{"website": payload(e.Website)})
}

func publishDown(ctx context.Context, e WebsiteDown) error {
	return catalog.Publish(ctx, "websites.website_down", &e.Website.ClientID, map[string]any{"website": payload(e.Website), "reason": e.Reason})
}

func publishUp(ctx context.Context, e WebsiteUp) error {
	return catalog.Publish(ctx, "websites.website_up", &e.Website.ClientID, map[string]any{
		"website": payload(e.Website), "downtime_minutes": int(e.Downtime.Minutes()),
	})
}

func publishCertificateExpiring(ctx context.Context, e CertificateExpiring) error {
	return catalog.Publish(ctx, "websites.certificate_expiring", &e.Website.ClientID, map[string]any{
		"website": payload(e.Website), "days_left": e.DaysLeft, "threshold": e.Threshold,
	})
}

func signalDown(ctx context.Context, e WebsiteDown) error {
	summary := fmt.Sprintf("The website %s (%s) is down. %s", e.Website.Name, e.Website.URL, e.Reason)

	return signals.Send(ctx, "websites.website_down", &e.Website.ClientID, summary, map[string]any{"website_id": e.Website.ID})
}

func signalCertificateExpiring(ctx context.Context, e CertificateExpiring) error {
	return signals.Send(ctx, "websites.certificate_expiring", &e.Website.ClientID, certificateHeadline(e),
		map[string]any{"website_id": e.Website.ID, "days_left": e.DaysLeft})
}

func certificateHeadline(e CertificateExpiring) string {
	if e.Threshold == 0 {
		return fmt.Sprintf("The TLS certificate for %s expired, so browsers warn visitors away.", e.Website.URL)
	}

	return fmt.Sprintf("The TLS certificate for %s expires in %s, on %s.", e.Website.URL, days(e.DaysLeft), e.Website.CertExpiresAt.Format("January 2, 2006"))
}

func recordDown(ctx context.Context, e WebsiteDown) error {
	_, err := activity.Record(ctx, activity.Entry{
		ClientID: e.Website.ClientID, Module: "websites",
		Description: "Website " + e.Website.Name + " went down: " + e.Reason, URL: websitePath(e.Website),
	})

	return err
}

func recordUp(ctx context.Context, e WebsiteUp) error {
	_, err := activity.Record(ctx, activity.Entry{
		ClientID: e.Website.ClientID, Module: "websites",
		Description: fmt.Sprintf("Website %s is back up after %s", e.Website.Name, duration(e.Downtime)), URL: websitePath(e.Website),
	})

	return err
}

// AlertMail tells staff about a website that went down, came back, or has a certificate expiring.
type AlertMail struct {
	Subject  string
	Headline string
	Detail   string
	Website  Website
	URL      string
}

func (m AlertMail) Build() lmail.Message {
	return lmail.Message{Subject: m.Subject, View: "websites::mail.alert", Data: m}
}

func alertDown(ctx context.Context, e WebsiteDown) error {
	return alert(ctx, e.Website, AlertMail{
		Subject:  e.Website.Name + " is down",
		Headline: e.Website.Name + " is down",
		Detail:   e.Reason,
	})
}

func alertUp(ctx context.Context, e WebsiteUp) error {
	return alert(ctx, e.Website, AlertMail{
		Subject:  e.Website.Name + " is back up",
		Headline: e.Website.Name + " is back up",
		Detail:   "It was down for " + duration(e.Downtime) + ".",
	})
}

func alertCertificateExpiring(ctx context.Context, e CertificateExpiring) error {
	subject := "Certificate for " + e.Website.Name + " expires in " + days(e.DaysLeft)
	if e.Threshold == 0 {
		subject = "Certificate for " + e.Website.Name + " has expired"
	}

	return alert(ctx, e.Website, AlertMail{
		Subject: subject, Headline: subject,
		Detail: certificateHeadline(e) + " Most hosts renew certificates by themselves, so a reminder usually means renewal is failing.",
	})
}

// alert emails the staff whose grants let them manage the website.
func alert(ctx context.Context, website Website, mail AlertMail) error {
	recipients, err := managers(ctx, website)
	if err != nil || len(recipients) == 0 {
		return err
	}
	mail.Website, mail.URL = website, urls.To(ctx, websitePath(website))

	return lmail.To(recipients...).Queue(ctx, mail)
}

func managers(ctx context.Context, website Website) ([]lmail.Recipient, error) {
	staff, err := model.Query[models.User]().WhereNull("client_id").WhereNull("deactivated_at").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	recipients := []lmail.Recipient{}
	for _, person := range staff {
		if person.IsServiceAccount() {
			continue
		}
		allowed, err := access.Allows(ctx, &person, ManagePermission, websiteRecord(website))
		if err != nil {
			return nil, err
		}
		if allowed {
			recipients = append(recipients, person.MailAddress())
		}
	}

	return recipients, nil
}

func days(n int) string {
	if n == 1 {
		return "1 day"
	}

	return fmt.Sprintf("%d days", n)
}

func duration(d time.Duration) string {
	minutes := int(d.Round(time.Minute).Minutes())
	switch {
	case minutes < 1:
		return "less than a minute"
	case minutes == 1:
		return "1 minute"
	case minutes < 120:
		return fmt.Sprintf("%d minutes", minutes)
	default:
		return fmt.Sprintf("%.1f hours", d.Hours())
	}
}

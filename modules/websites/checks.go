package websites

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/task"

	"tradehall/core/netguard"
)

const (
	checkTimeout = 15 * time.Second
	// downAfter is how many failed checks in a row mark a website down, so one dropped request
	// doesn't wake anyone.
	downAfter = 2
	// concurrentChecks is how many websites are checked at once.
	concurrentChecks = 8
)

// certReminderDays are the days before a certificate expires that staff hear about it. 0 is
// after it has expired.
var certReminderDays = []int{0, 1, 7, 14}

// Result is what one check found.
type Result struct {
	StatusCode int
	ResponseMs int
	// Problem says why the website counts as failing, or is empty when it answered well.
	Problem string
	Cert    *Certificate
}

// Certificate is the TLS certificate a website served.
type Certificate struct {
	ExpiresAt time.Time
	Issuer    string
	// Error says why a browser would refuse it, such as a name mismatch, or is empty.
	Error string
}

// Probe requests the website and reads its certificate without saving anything. The page counts
// as failing when it can't be reached, answers 4xx or 5xx, or lacks the expected text.
func Probe(ctx context.Context, website Website) Result {
	started := time.Now()
	response, err := httpclient.Timeout(checkTimeout).
		Transport(netguard.Shared()).
		Header("User-Agent", "Tradehall uptime check").
		Get(ctx, website.URL)
	result := Result{ResponseMs: int(time.Since(started).Milliseconds())}
	switch {
	case err != nil:
		result.Problem = connectionProblem(err)
	case response.Failed():
		result.StatusCode = response.Status
		result.Problem = fmt.Sprintf("Answered HTTP %d.", response.Status)
	default:
		result.StatusCode = response.Status
		if website.ExpectedText != nil && !strings.Contains(response.Text(), *website.ExpectedText) {
			result.Problem = fmt.Sprintf("The page answered but didn't contain %q.", *website.ExpectedText)
		}
	}
	if strings.HasPrefix(website.URL, "https://") && !errors.Is(err, netguard.ErrNotPublic) {
		result.Cert = readCertificate(ctx, website.URL)
	}

	return result
}

func connectionProblem(err error) string {
	if errors.Is(err, netguard.ErrNotPublic) {
		return "Tradehall only checks websites on the public internet."
	}
	var failed *httpclient.ConnectionError
	if errors.As(err, &failed) && failed.Timeout() {
		return fmt.Sprintf("Didn't answer within %d seconds.", int(checkTimeout.Seconds()))
	}

	return "Couldn't connect: " + err.Error()
}

// readCertificate connects to the website's host and reads the certificate it serves. It checks
// the certificate the way a browser would, and when that fails reads it again without checking,
// so an expired or mismatched certificate still shows its dates.
func readCertificate(ctx context.Context, raw string) *Certificate {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" {
		return nil
	}
	port := parsed.Port()
	if port == "" {
		port = "443"
	}
	address := net.JoinHostPort(parsed.Hostname(), port)

	cert, verifyErr := dialCertificate(ctx, address, &tls.Config{ServerName: parsed.Hostname()})
	if verifyErr == nil {
		return cert
	}
	cert, err = dialCertificate(ctx, address, &tls.Config{ServerName: parsed.Hostname(), InsecureSkipVerify: true}) //nolint:gosec // reading the dates of a certificate that failed verification
	if err != nil {
		return nil
	}
	cert.Error = certificateProblem(verifyErr)

	return cert
}

func dialCertificate(ctx context.Context, address string, config *tls.Config) (*Certificate, error) {
	dialer := &tls.Dialer{NetDialer: &net.Dialer{Timeout: checkTimeout}, Config: config}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	peers := conn.(*tls.Conn).ConnectionState().PeerCertificates
	if len(peers) == 0 {
		return nil, errors.New("no certificate")
	}
	leaf := peers[0]
	issuer := leaf.Issuer.CommonName
	if len(leaf.Issuer.Organization) > 0 {
		issuer = leaf.Issuer.Organization[0]
	}

	return &Certificate{ExpiresAt: leaf.NotAfter.UTC(), Issuer: issuer}, nil
}

func certificateProblem(err error) string {
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	var unknown x509.UnknownAuthorityError
	switch {
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return "The certificate has expired."
	case errors.As(err, &hostname):
		return "The certificate isn't for this address."
	case errors.As(err, &unknown):
		return "The certificate isn't from a trusted authority."
	default:
		return "The certificate didn't verify: " + err.Error()
	}
}

// Check probes a monitored website, saves what it found, and fires WebsiteDown, WebsiteUp, and
// CertificateExpiring as they happen. A website is down after downAfter failed checks in a row.
func Check(ctx context.Context, website Website) (Website, error) {
	if !website.Monitored {
		return website, nil
	}

	return Record(ctx, website, Probe(ctx, website))
}

// Record saves a check's result for the website.
func Record(ctx context.Context, website Website, result Result) (Website, error) {
	now := date.Now(ctx)
	values := db.Values{"last_checked_at": now, "last_response_ms": result.ResponseMs, "updated_at": now}
	values["last_status_code"] = nil
	if result.StatusCode > 0 {
		values["last_status_code"] = result.StatusCode
	}
	values["last_error"] = nil
	if result.Problem != "" {
		values["last_error"] = result.Problem
	}

	var changed any
	failures := 0
	if result.Problem != "" {
		failures = website.Failures + 1
	}
	values["failures"] = failures
	switch {
	case failures >= downAfter && website.Status != Down:
		values["status"], values["down_since"] = string(Down), now
		changed = WebsiteDown{Reason: result.Problem}
	case failures == 0 && website.Status == Down:
		values["status"], values["down_since"] = string(Up), nil
		changed = WebsiteUp{Downtime: downtime(website, now)}
	case failures == 0:
		values["status"] = string(Up)
	}

	var reminder *CertificateExpiring
	if result.Cert != nil {
		values["cert_expires_at"], values["cert_issuer"] = result.Cert.ExpiresAt, result.Cert.Issuer
		values["cert_error"] = nil
		if result.Cert.Error != "" {
			values["cert_error"] = result.Cert.Error
		}
		sent := website.CertReminder
		if website.CertExpiresAt == nil || website.CertExpiresAt.Unix() != result.Cert.ExpiresAt.Unix() {
			sent = nil
		}
		values["cert_reminder"] = sent
		left := int(result.Cert.ExpiresAt.Sub(now).Hours() / 24)
		if result.Cert.ExpiresAt.Before(now) {
			left = -1
		}
		if threshold, due := certThreshold(left, sent); due {
			values["cert_reminder"] = threshold
			reminder = &CertificateExpiring{DaysLeft: left, Threshold: threshold}
		}
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("websites").WhereEq("id", website.ID).Update(ctx, values); err != nil {
			return err
		}
		switch e := changed.(type) {
		case WebsiteDown:
			if err := model.Create(ctx, &Outage{WebsiteID: website.ID, StartedAt: now, Reason: e.Reason}); err != nil {
				return err
			}
		case WebsiteUp:
			if err := closeOutage(ctx, website.ID, now); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return website, err
	}

	updated, err := model.Query[Website]().With("client").Find(ctx, website.ID)
	if err != nil {
		return updated, err
	}
	switch e := changed.(type) {
	case WebsiteDown:
		e.Website = updated
		err = event.Dispatch(ctx, e)
	case WebsiteUp:
		e.Website = updated
		err = event.Dispatch(ctx, e)
	}
	if err != nil {
		return updated, err
	}
	if reminder != nil {
		reminder.Website = updated
		err = event.Dispatch(ctx, *reminder)
	}

	return updated, err
}

// certThreshold is the reminder a certificate with left days is due, if it hasn't been sent:
// the smallest threshold at or above left, smaller than the one already sent.
func certThreshold(left int, sent *int) (int, bool) {
	threshold := -1
	if left < 0 {
		threshold = 0
	} else {
		for _, days := range slices.Sorted(slices.Values(certReminderDays)) {
			if days >= left && days > 0 {
				threshold = days
				break
			}
		}
	}
	if threshold < 0 || (sent != nil && *sent <= threshold) {
		return 0, false
	}

	return threshold, true
}

func downtime(website Website, now time.Time) time.Duration {
	if website.DownSince == nil {
		return 0
	}

	return now.Sub(*website.DownSince)
}

func closeOutage(ctx context.Context, websiteID int64, now time.Time) error {
	_, err := db.Table("website_outages").WhereEq("website_id", websiteID).WhereNull("ended_at").
		Update(ctx, db.Values{"ended_at": now, "updated_at": now})

	return err
}

// CheckAll checks every monitored website, a few at a time, and returns how many it checked and
// how many are down. One website's failure to save doesn't stop the others.
func CheckAll(ctx context.Context) (int, int, error) {
	monitored, err := model.Query[Website]().WhereEq("monitored", true).OrderBy("id").Get(ctx)
	if err != nil {
		return 0, 0, err
	}
	results, err := task.Map(ctx, monitored, concurrentChecks, func(ctx context.Context, website Website) (Website, error) {
		checked, err := Check(ctx, website)
		if err != nil {
			slog.ErrorContext(ctx, "website check failed", "website", website.ID, "error", err)
		}

		return checked, nil
	})
	if err != nil {
		return 0, 0, err
	}
	down := 0
	for _, website := range results {
		if website.Status == Down {
			down++
		}
	}

	return len(results), down, nil
}

type checkCommand struct{}

func (*checkCommand) Name() string { return "websites:check" }
func (*checkCommand) Description() string {
	return "Check every monitored website answers and read its TLS certificate"
}

func (*checkCommand) Run(ctx context.Context, out *console.Console) error {
	checked, down, err := CheckAll(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Checked %d websites, %d down.", checked, down))

	return nil
}

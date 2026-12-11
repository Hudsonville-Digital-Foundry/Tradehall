package monitoring

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/httpclient"

	"tradehall/core/integrations"
	stored "tradehall/core/settings"
)

const (
	pushoverKey = "monitoring.pushover"
	// pushoverAPI is Pushover's message endpoint; validateAPI checks a user key without sending.
	pushoverAPI  = "https://api.pushover.net/1/messages.json"
	validateAPI  = "https://api.pushover.net/1/users/validate.json"
	checkedInKey = "monitoring.checked_in_at"

	// An emergency page repeats every retry until someone acknowledges it, for at most expire.
	pageRetry  = time.Minute
	pageExpire = time.Hour
	testExpire = 2 * time.Minute
)

// pager is where urgent alerts go: a Pushover application token and the user or group key that
// receives them. Pushover's emergency priority rings through silent mode and Do Not Disturb (on
// iPhone once Critical Alerts are allowed for the app) and repeats until acknowledged.
type pager struct {
	AppToken string
	UserKey  string
}

type storedPager struct {
	AppToken string `json:"app_token"`
	UserKey  string `json:"user_key"`
}

func (p pager) ready() bool { return p.AppToken != "" && p.UserKey != "" }

// errNoPager is returned when Pushover isn't connected under Settings > Integrations.
var errNoPager = errors.New("Pushover isn't connected. Connect it under Settings > Integrations to page a phone")

func currentPager(ctx context.Context) pager {
	if env := module(ctx).pager; env.ready() {
		return env
	}
	saved, err := savedPager(ctx)
	if err != nil {
		slog.WarnContext(ctx, "monitoring: ignoring the saved Pushover keys", "error", err)
		return pager{}
	}

	return saved
}

func savedPager(ctx context.Context) (pager, error) {
	saved, ok, err := stored.Get[storedPager](ctx, pushoverKey)
	if err != nil || !ok {
		return pager{}, err
	}
	p := pager{}
	if p.AppToken, err = crypt.DecryptString(ctx, saved.AppToken); err != nil {
		return pager{}, fmt.Errorf("the saved Pushover token no longer decrypts (was APP_KEY changed?): %w", err)
	}
	if p.UserKey, err = crypt.DecryptString(ctx, saved.UserKey); err != nil {
		return pager{}, fmt.Errorf("the saved Pushover user key no longer decrypts (was APP_KEY changed?): %w", err)
	}

	return p, nil
}

func savePager(ctx context.Context, p pager) error {
	token, err := crypt.EncryptString(ctx, p.AppToken)
	if err != nil {
		return err
	}
	user, err := crypt.EncryptString(ctx, p.UserKey)
	if err != nil {
		return err
	}

	return stored.Put(ctx, pushoverKey, storedPager{AppToken: token, UserKey: user})
}

// pushoverAnswer is Pushover's reply: status 1 means it took the request.
type pushoverAnswer struct {
	Status  int      `json:"status"`
	Errors  []string `json:"errors"`
	Receipt string   `json:"receipt"`
}

func (a pushoverAnswer) err() error {
	if a.Status == 1 {
		return nil
	}
	if len(a.Errors) > 0 {
		return errors.New("Pushover refused it: " + a.Errors[0])
	}

	return errors.New("Pushover refused it")
}

func postPushover(ctx context.Context, endpoint string, form url.Values) error {
	response, err := httpclient.Timeout(15*time.Second).Form(form).Post(ctx, endpoint)
	if err != nil {
		return fmt.Errorf("couldn't reach Pushover: %w", err)
	}
	answer, err := response.JSON[pushoverAnswer]()
	if err != nil {
		return fmt.Errorf("Pushover answered HTTP %d", response.Status)
	}

	return answer.err()
}

// sendPage sends an emergency-priority push that repeats every minute until someone acknowledges it,
// for at most expire.
func sendPage(ctx context.Context, p pager, title, message, link string, expire time.Duration) error {
	if !p.ready() {
		return errNoPager
	}
	form := url.Values{
		"token":    {p.AppToken},
		"user":     {p.UserKey},
		"title":    {title},
		"message":  {message},
		"priority": {"2"},
		"retry":    {strconv.Itoa(int(pageRetry.Seconds()))},
		"expire":   {strconv.Itoa(int(expire.Seconds()))},
	}
	if link != "" {
		form.Set("url", link)
		form.Set("url_title", "Open monitoring")
	}

	return postPushover(ctx, pushoverAPI, form)
}

// pageUrgent pages about the urgent problems in a check, if any and if Pushover is connected.
func pageUrgent(ctx context.Context, problems []Problem, link string) error {
	urgent := []Problem{}
	for _, problem := range problems {
		if problem.Urgent {
			urgent = append(urgent, problem)
		}
	}
	p := currentPager(ctx)
	if len(urgent) == 0 || !p.ready() {
		return nil
	}

	title := "Tradehall: " + urgent[0].Title
	message := urgent[0].Detail
	if len(urgent) > 1 {
		title = fmt.Sprintf("Tradehall: %d urgent problems", len(urgent))
		message = ""
		for _, problem := range urgent {
			message += "• " + problem.Title + "\n"
		}
	}
	if message == "" {
		message = "Open monitoring for details."
	}

	return sendPage(ctx, p, title, message, link, pageExpire)
}

// checkIn tells an outside watchdog, such as Healthchecks.io, that monitoring:check ran. When the
// check-ins stop, because the server, database or scheduler is down, the watchdog alerts on its own.
func checkIn(ctx context.Context, address string) error {
	if address == "" {
		return nil
	}
	response, err := httpclient.Timeout(10*time.Second).Header("User-Agent", "Tradehall monitoring").Get(ctx, address)
	if err != nil {
		return fmt.Errorf("couldn't reach the check-in address: %w", err)
	}
	if response.Failed() {
		return fmt.Errorf("the check-in address answered HTTP %d", response.Status)
	}

	return stored.Put(ctx, checkedInKey, date.Now(ctx))
}

func pushoverIntegration() integrations.Integration {
	return integrations.Integration{
		Key:        "pushover",
		Name:       "Pushover",
		Summary:    "Urgent alerts to your phone: a failed backup or a stopped queue worker pages you with an alarm that rings through Do Not Disturb until you acknowledge it.",
		Icon:       "activity",
		Permission: ManagePermission,
		EnvVar:     "PUSHOVER_APP_TOKEN",
		Guide: []string{
			"Install Pushover on your phone and sign in. On an iPhone, allow Critical Alerts for it when asked, so emergency alerts ring on silent and in Do Not Disturb.",
			"At pushover.net, create an application named Tradehall and copy its API token. Copy your user key from the main page, or a group key to page several people.",
			"Paste both here, then press Test. Acknowledge the test on your phone to stop it repeating.",
		},
		DocsURL: "https://github.com/Hudsonville-Digital-Foundry/tradehall/blob/main/docs/monitoring.md#urgent-alerts",
		Fields: []integrations.Field{
			{Key: "app_token", Label: "Application API token", Kind: integrations.Secret, Hint: "From the Tradehall application you created at pushover.net."},
			{Key: "user_key", Label: "User or group key", Kind: integrations.Secret, Hint: "Who gets paged."},
		},
		Status:     pushoverStatus,
		Connect:    connectPushover,
		Test:       testPushover,
		Disconnect: disconnectPushover,
	}
}

func pushoverStatus(ctx context.Context) (integrations.Status, error) {
	if env := module(ctx).pager; env.ready() {
		return integrations.Status{Connected: true, FromEnv: true, Account: "PUSHOVER_APP_TOKEN (user " + integrations.Hint(env.UserKey) + ")"}, nil
	}
	saved, err := savedPager(ctx)
	if err != nil {
		return integrations.Status{}, err
	}
	result := integrations.Status{
		Connected: saved.ready(),
		Saved:     map[string]bool{"app_token": saved.AppToken != "", "user_key": saved.UserKey != ""},
	}
	if result.Connected {
		result.Account = "User " + integrations.Hint(saved.UserKey)
	}

	return result, nil
}

func connectPushover(ctx context.Context, values integrations.Values) (string, error) {
	if module(ctx).pager.ready() {
		return "", integrations.ErrFromEnv
	}
	saved, err := savedPager(ctx)
	if err != nil {
		return "", err
	}
	p := pager{AppToken: values.Get("app_token"), UserKey: values.Get("user_key")}
	if p.AppToken == "" {
		p.AppToken = saved.AppToken
	}
	if p.UserKey == "" {
		p.UserKey = saved.UserKey
	}
	if p.AppToken == "" {
		return "", integrations.Refuse("app_token", "Paste the application's API token.")
	}
	if p.UserKey == "" {
		return "", integrations.Refuse("user_key", "Paste your user key or a group key.")
	}
	err = postPushover(ctx, validateAPI, url.Values{"token": {p.AppToken}, "user": {p.UserKey}})
	if err != nil {
		return "", integrations.Refuse("user_key", "Pushover didn't accept the token and key, so nothing was saved: "+err.Error())
	}
	if err := savePager(ctx, p); err != nil {
		return "", err
	}

	return "Pushover is connected. Press Test to page your phone once.", nil
}

func testPushover(ctx context.Context, _ string) (string, error) {
	if err := sendTestPage(ctx); err != nil {
		return "", err
	}

	return "Sent a test page. It repeats every minute for two minutes unless you acknowledge it.", nil
}

func sendTestPage(ctx context.Context) error {
	return sendPage(ctx, currentPager(ctx), "Tradehall test page",
		"This is how an urgent alert arrives. Acknowledge it to stop the repeats.", "", testExpire)
}

func disconnectPushover(ctx context.Context) (string, error) {
	if module(ctx).pager.ready() {
		return "", integrations.ErrFromEnv
	}
	if err := stored.Forget(ctx, pushoverKey); err != nil {
		return "", err
	}

	return "Pushover is disconnected. Urgent problems now only go out by email.", nil
}

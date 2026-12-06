package feature_test

import (
	"encoding/json/v2"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"tradehall/core/settings"
	"tradehall/tests"
	"tradehall/updates"
)

// withUpdater builds a Tradehall whose host has deploy/update.sh installed, as install.sh leaves it.
func withUpdater(t *testing.T) (*laraveltest.Client, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "updater.json"), []byte(`{"version":"1","systemd":true,"installed_at":"2026-12-06T10:00:00Z"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	c := tests.New(t, laraveltest.Env(map[string]string{"TRADEHALL_UPDATE_CHECK": "true", "TRADEHALL_UPDATER_DIR": dir}))

	return c, dir
}

func releaseOut(t *testing.T, c *laraveltest.Client, version string) {
	t.Helper()
	// Checked "later" than any test travels to, so updates:check doesn't ask GitHub again.
	checked := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	err := settings.Put(c.Context(), "updates.status", updates.Status{CheckedAt: &checked, Latest: &updates.Release{Version: version, Name: "v" + version}})
	if err != nil {
		t.Fatal(err)
	}
}

func next(part string) string {
	v := strings.Split(updates.Version, ".")
	switch part {
	case "patch":
		return v[0] + "." + v[1] + ".99"
	case "minor":
		return v[0] + ".99.0"
	}

	return "99.0.0"
}

func TestOwnersAskTheHostsUpdaterToInstallTheNewestRelease(t *testing.T) {
	c, dir := withUpdater(t)
	owner := tests.Owner(c)
	releaseOut(t, c, next("minor"))

	c.ActingAs(owner).Get("/settings/updates").AssertOK().AssertProp("method", "updater").AssertProp("updater.version", "1")
	c.ActingAs(owner).Post("/settings/updates/run", url.Values{}).AssertRedirect("/settings/updates")

	var request updates.UpdateRequest
	data, err := os.ReadFile(filepath.Join(dir, "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &request); err != nil || request.Version != next("minor") || request.RequestedBy != owner.Name || request.Auto {
		t.Fatalf("asked the updater for %+v (%v)", request, err)
	}

	progress := c.ActingAs(owner).Get("/settings/updates/progress").AssertOK().JSON[map[string]any]()["progress"].(map[string]any)
	if progress["state"] != "waiting" || progress["to"] != next("minor") || progress["stuck"] != false {
		t.Errorf("progress while waiting is %v", progress)
	}

	c.ActingAs(owner).Post("/settings/updates/run", url.Values{}).AssertConflict()

	// A request the host never picks up doesn't block the next one.
	c.Travel(5 * time.Minute)
	c.ActingAs(owner).Get("/settings/updates/progress").AssertOK()
	c.ActingAs(owner).Post("/settings/updates/run", url.Values{}).AssertRedirect("/settings/updates")
}

func TestTheSettingsPageShowsWhatTheUpdaterReported(t *testing.T) {
	c, dir := withUpdater(t)
	owner := tests.Owner(c)
	status := `{"id":"a1","state":"rolled_back","from":"0.1.0","to":"0.2.0","requested_by":"Olivia","started_at":"` +
		time.Now().UTC().Add(-3*time.Minute).Format(time.RFC3339) + `","finished_at":"` + time.Now().UTC().Format(time.RFC3339) +
		`","message":"Tradehall 0.2.0 didn't start, so Tradehall 0.1.0 is running again.","backup":"tradehall-2026-12-06-090000.dump"}`
	if err := os.WriteFile(filepath.Join(dir, "status.json"), []byte(status), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "update.log"), []byte("09:00:01 Updating\n09:00:02 Downloading\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	c.ActingAs(owner).Get("/settings/updates").AssertOK().
		AssertProp("progress.state", "rolled_back").
		AssertProp("progress.backup", "tradehall-2026-12-06-090000.dump").
		AssertProp("progress.log", []any{"09:00:01 Updating", "09:00:02 Downloading"})
	c.ActingAs(owner).Get("/").AssertOK().
		AssertProp("update_problem", "The update to Tradehall 0.2.0 didn't start cleanly, so Tradehall went back to 0.1.0").
		AssertProp("can_install", true)

	c.Travel(4 * 24 * time.Hour)
	c.ActingAs(owner).Get("/").AssertProp("update_problem", "")
}

func TestInstallsWithoutAnUpdaterCantUpdateThemselves(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"TRADEHALL_UPDATE_CHECK": "true", "TRADEHALL_UPDATER_DIR": t.TempDir()}))
	owner := tests.Owner(c)
	releaseOut(t, c, next("minor"))

	c.ActingAs(owner).Get("/settings/updates").AssertProp("method", "")
	c.ActingAs(owner).Post("/settings/updates/run", url.Values{}).AssertConflict()
	c.ActingAs(owner).PutJSON("/settings/updates/auto", map[string]any{"mode": "patch", "hour": 9}).AssertConflict()
	c.ActingAs(owner).PutJSON("/settings/updates/auto", map[string]any{"mode": "off", "hour": 9}).AssertRedirect("/settings/updates")
}

func TestOnlyStaffWhoManageUpdatesCanInstallThem(t *testing.T) {
	c, _ := withUpdater(t)
	releaseOut(t, c, next("minor"))
	technician := tests.StaffWith(c, "support.tickets.view")

	c.ActingAs(technician).Post("/settings/updates/run", url.Values{}).AssertForbidden()
	c.ActingAs(technician).Get("/settings/updates/progress").AssertForbidden()
	c.ActingAs(technician).PutJSON("/settings/updates/auto", map[string]any{"mode": "minor", "hour": 9}).AssertForbidden()
}

func TestTheUpdaterIsNeverAskedForAnOlderRelease(t *testing.T) {
	c, _ := withUpdater(t)

	if _, err := updates.RequestUpdate(c.Context(), "0.0.1", "Olivia", false); err != updates.ErrNotNewer {
		t.Errorf("asking for an older release returned %v", err)
	}
}

func TestHostingPlatformsGetTheReleaseThroughTheirDeployHook(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{
		"TRADEHALL_UPDATE_CHECK": "true",
		"TRADEHALL_DEPLOY_HOOK":  "https://api.render.com/deploy/srv-abc?key=secret",
	}))
	owner := tests.Owner(c)
	releaseOut(t, c, next("minor"))
	render := httpclienttest.New(c).Respond("api.render.com/*", httpclienttest.JSON(map[string]any{"deploy": map[string]string{"id": "dep-1"}}))

	c.ActingAs(owner).Get("/settings/updates").AssertProp("method", "hook")
	c.ActingAs(owner).Post("/settings/updates/run", url.Values{}).AssertRedirect("/settings/updates")

	render.AssertSent(func(req *httpclienttest.Request) bool {
		target, err := url.Parse(req.URL)
		return err == nil && req.Method == "POST" && target.Query().Get("key") == "secret" &&
			target.Query().Get("imgURL") == "ghcr.io/hudsonville-digital-foundry/tradehall:"+next("minor")
	})
	c.ActingAs(owner).Get("/settings/updates").AssertProp("hook_run.version", next("minor")).AssertProp("hook_run.error", nil)
}

func TestAFailedDeployHookIsShownOnTheSettingsPage(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{
		"TRADEHALL_UPDATE_CHECK":      "true",
		"TRADEHALL_DEPLOY_HOOK":       "https://coolify.example.test/api/v1/deploy?uuid=abc",
		"TRADEHALL_DEPLOY_HOOK_TOKEN": "deploy-token",
	}))
	owner := tests.Owner(c)
	releaseOut(t, c, next("minor"))
	coolify := httpclienttest.New(c).Respond("coolify.example.test/*", httpclienttest.Status(401))

	c.ActingAs(owner).Post("/settings/updates/run", url.Values{}).AssertRedirect("/settings/updates")

	coolify.AssertSent(func(req *httpclienttest.Request) bool {
		return req.HasHeader("Authorization", "Bearer deploy-token") && !strings.Contains(req.URL, "imgURL")
	})
	c.ActingAs(owner).Get("/settings/updates").AssertProp("hook_run.error", "The deploy hook answered with status 401.")
}

func TestAutomaticUpdatesInstallAllowedReleasesOnceAtTheChosenHour(t *testing.T) {
	c, dir := withUpdater(t)
	owner := tests.Owner(c)
	c.TravelTo(time.Date(2026, 12, 7, 8, 30, 0, 0, time.UTC))

	c.ActingAs(owner).PutJSON("/settings/updates/auto", map[string]any{"mode": "sometimes", "hour": 9}).AssertUnprocessable()
	c.ActingAs(owner).PutJSON("/settings/updates/auto", map[string]any{"mode": "patch", "hour": 9}).AssertRedirect("/settings/updates")
	c.ActingAs(owner).Get("/settings/updates").AssertProp("auto.mode", "patch")

	requested := func() bool {
		_, err := os.Stat(filepath.Join(dir, "request.json"))
		return err == nil
	}

	// A new minor release isn't a bug fix.
	releaseOut(t, c, next("minor"))
	c.Travel(time.Hour)
	c.Command("updates:check").AssertSuccessful()
	if requested() {
		t.Fatal("patch-only automatic updates installed a minor release")
	}

	// A bug fix waits for 09:00 UTC.
	releaseOut(t, c, next("patch"))
	c.TravelTo(time.Date(2026, 12, 7, 10, 30, 0, 0, time.UTC))
	c.Command("updates:check").AssertSuccessful()
	if requested() {
		t.Fatal("automatic updates ran outside the chosen hour")
	}

	c.TravelTo(time.Date(2026, 12, 8, 9, 5, 0, 0, time.UTC))
	c.Command("updates:check").AssertSuccessful().AssertErrorOutputContains("Started the automatic update to Tradehall " + next("patch"))
	if !requested() {
		t.Fatal("automatic updates didn't ask the updater for the bug fix")
	}

	// The host takes the request and it rolls back. The next day doesn't try that release again.
	if err := os.Rename(filepath.Join(dir, "request.json"), filepath.Join(dir, "request.taken")); err != nil {
		t.Fatal(err)
	}
	c.TravelTo(time.Date(2026, 12, 9, 9, 5, 0, 0, time.UTC))
	c.Command("updates:check").AssertSuccessful()
	if requested() {
		t.Fatal("automatic updates tried the same release twice")
	}
}

func TestAutomaticUpdatesNeverCrossAMajorVersion(t *testing.T) {
	minor := updates.AutoUpdate{Mode: "minor"}
	patch := updates.AutoUpdate{Mode: "patch"}
	off := updates.AutoUpdate{Mode: "off"}

	cases := []struct {
		auto     updates.AutoUpdate
		from, to string
		want     bool
	}{
		{minor, "1.2.3", "1.3.0", true},
		{minor, "1.2.3", "2.0.0", false},
		{minor, "1.2.3", "1.3.0-rc.1", false},
		{patch, "1.2.3", "1.2.4", true},
		{patch, "1.2.3", "1.3.0", false},
		{patch, "1.2.3", "1.2.2", false},
		{off, "1.2.3", "1.2.4", false},
	}
	for _, tc := range cases {
		if got := tc.auto.Allows(tc.from, tc.to); got != tc.want {
			t.Errorf("%s from %s to %s: got %v", tc.auto.Mode, tc.from, tc.to, got)
		}
	}
}

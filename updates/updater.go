package updates

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"

	"golang.org/x/mod/semver"

	"tradehall/core/settings"
)

// How Tradehall can install an update by itself.
//
// A server set up by deploy/install.sh runs deploy/update.sh on the host. Tradehall can't touch
// Docker from inside its container, and doesn't need to: it writes the version it wants to
// request.json in a folder shared with the host (TRADEHALL_UPDATER_DIR), a systemd path unit
// starts update.sh, and update.sh writes how it's going to status.json and update.log in the same
// folder. On a hosting platform, Tradehall calls the platform's deploy hook (TRADEHALL_DEPLOY_HOOK).
const (
	MethodUpdater = "updater"
	MethodHook    = "hook"

	autoKey      = "updates.auto"
	attemptedKey = "updates.auto_attempted"
	hookKey      = "updates.hook"

	requestFile = "request.json"
	statusFile  = "status.json"
	infoFile    = "updater.json"
	logFile     = "update.log"

	// A request the host hasn't picked up in this long means its updater isn't running.
	pickUpWithin = 2 * time.Minute
	logLines     = 120
)

var (
	ErrNoUpdater     = errors.New("This installation can't update itself. Follow the steps under How to update.")
	ErrUpdateRunning = errors.New("An update is already in progress.")
	ErrNotNewer      = errors.New("Tradehall only updates to a newer release from here. Roll back from the server instead.")
)

// Method says how this installation installs updates by itself: updater, hook, or empty when it
// can't, and owners follow the steps on the settings page.
func Method(ctx context.Context) string {
	config := Settings(ctx)
	if config.UpdaterDir != "" {
		if _, err := os.Stat(filepath.Join(config.UpdaterDir, infoFile)); err == nil {
			return MethodUpdater
		}
	}
	if config.DeployHook != "" {
		return MethodHook
	}

	return ""
}

// UpdaterInfo is what deploy/install.sh writes about the host's updater.
type UpdaterInfo struct {
	Version     string `json:"version"`
	Systemd     bool   `json:"systemd"`
	InstalledAt string `json:"installed_at"`
}

// Updater returns the host's updater, or nil when there isn't one.
func Updater(ctx context.Context) *UpdaterInfo {
	dir := Settings(ctx).UpdaterDir
	if dir == "" {
		return nil
	}

	var info UpdaterInfo
	if err := readJSON(filepath.Join(dir, infoFile), &info); err != nil {
		return nil
	}

	return &info
}

// UpdateRequest is what Tradehall asks the host's updater to do.
type UpdateRequest struct {
	ID          string    `json:"id"`
	Version     string    `json:"version"`
	RequestedAt time.Time `json:"requested_at"`
	RequestedBy string    `json:"requested_by"`
	Auto        bool      `json:"auto"`
}

// Progress is how the latest update is going, or how it went.
type Progress struct {
	ID    string `json:"id"`
	State string `json:"state"`
	From  string `json:"from"`
	To    string `json:"to"`
	// RequestedBy is the person who asked, or "automatic updates".
	RequestedBy string     `json:"requested_by"`
	StartedAt   *time.Time `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at"`
	Message     string     `json:"message"`
	// Backup is the backup update.sh made before it changed anything.
	Backup string   `json:"backup"`
	Log    []string `json:"log"`
	// Stuck is true when a request has waited too long for the host to pick it up.
	Stuck bool `json:"stuck"`
}

// The states update.sh moves through. Waiting is Tradehall's own, until the host picks it up.
const (
	StateWaiting    = "waiting"
	StateDone       = "done"
	StateFailed     = "failed"
	StateRolledBack = "rolled_back"
)

// Finished reports whether the update has stopped, for better or worse.
func (p Progress) Finished() bool {
	return slices.Contains([]string{StateDone, StateFailed, StateRolledBack}, p.State)
}

// CurrentProgress returns the latest update the host's updater ran or was asked to run, or nil.
func CurrentProgress(ctx context.Context) (*Progress, error) {
	dir := Settings(ctx).UpdaterDir
	if dir == "" {
		return nil, nil
	}

	var request UpdateRequest
	if err := readJSON(filepath.Join(dir, requestFile), &request); err == nil {
		return &Progress{
			ID:          request.ID,
			State:       StateWaiting,
			To:          request.Version,
			From:        Version,
			RequestedBy: request.RequestedBy,
			Stuck:       date.Now(ctx).Sub(request.RequestedAt) > pickUpWithin,
			Log:         []string{},
		}, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	var progress Progress
	if err := readJSON(filepath.Join(dir, statusFile), &progress); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	progress.Log = tail(filepath.Join(dir, logFile), logLines)

	return &progress, nil
}

// RequestUpdate asks the host's updater to update to version, which must be newer than the
// running one. The updater pulls it, backs up the database, restarts Tradehall on it, and rolls
// back if it doesn't come up healthy.
func RequestUpdate(ctx context.Context, version, by string, auto bool) (UpdateRequest, error) {
	if Method(ctx) != MethodUpdater {
		return UpdateRequest{}, ErrNoUpdater
	}
	if !Newer(version, Version) {
		return UpdateRequest{}, ErrNotNewer
	}

	progress, err := CurrentProgress(ctx)
	if err != nil {
		return UpdateRequest{}, err
	}
	if progress != nil && !progress.Finished() && !progress.Stuck {
		return UpdateRequest{}, ErrUpdateRunning
	}

	request := UpdateRequest{ID: newID(), Version: version, RequestedAt: date.Now(ctx), RequestedBy: by, Auto: auto}
	encoded, err := json.Marshal(request)
	if err != nil {
		return request, err
	}

	// The host's path unit fires once request.json exists, so it must appear whole.
	dir := Settings(ctx).UpdaterDir
	temp := filepath.Join(dir, ".request.json.tmp")
	if err := os.WriteFile(temp, encoded, 0o644); err != nil {
		return request, err
	}

	return request, os.Rename(temp, filepath.Join(dir, requestFile))
}

// HookRun is the last time Tradehall called the platform's deploy hook.
type HookRun struct {
	Version     string    `json:"version"`
	At          time.Time `json:"at"`
	RequestedBy string    `json:"requested_by"`
	Status      int       `json:"status"`
	Error       *string   `json:"error"`
}

func LastHookRun(ctx context.Context) (*HookRun, error) {
	run, ok, err := settings.Get[HookRun](ctx, hookKey)
	if !ok || err != nil {
		return nil, err
	}

	return &run, nil
}

// TriggerHook asks the hosting platform to deploy version. A Render deploy hook gets the exact
// image to deploy; any other hook redeploys the service's own image setting, such as :latest.
func TriggerHook(ctx context.Context, version, by string) (HookRun, error) {
	config := Settings(ctx)
	run := HookRun{Version: version, At: date.Now(ctx), RequestedBy: by}
	if config.DeployHook == "" {
		return run, ErrNoUpdater
	}
	if !Newer(version, Version) {
		return run, ErrNotNewer
	}

	target, err := hookURL(config, version)
	if err != nil {
		return run, err
	}

	client := httpclient.Timeout(30*time.Second).UserAgent("tradehall/"+Version).
		Body(fmt.Appendf(nil, `{"version":%q,"image":%q}`, version, "ghcr.io/"+config.Repository+":"+version), "application/json")
	if config.DeployHookToken != "" {
		client = client.Token(config.DeployHookToken)
	}

	response, err := client.Send(ctx, config.DeployHookMethod, target)
	switch {
	case err != nil:
		message := "The deploy hook didn't answer: " + err.Error()
		run.Error = &message
	case response.Status >= 300:
		run.Status = response.Status
		message := fmt.Sprintf("The deploy hook answered with status %d.", response.Status)
		run.Error = &message
	default:
		run.Status = response.Status
	}

	if err := settings.Put(ctx, hookKey, run); err != nil {
		return run, err
	}
	if run.Error != nil {
		return run, errors.New(*run.Error)
	}

	return run, nil
}

func hookURL(config Config, version string) (string, error) {
	target, err := url.Parse(config.DeployHook)
	if err != nil || target.Scheme != "https" {
		return "", errors.New("TRADEHALL_DEPLOY_HOOK must be an https URL.")
	}

	if target.Hostname() == "api.render.com" {
		query := target.Query()
		query.Set("imgURL", "ghcr.io/"+config.Repository+":"+version)
		target.RawQuery = query.Encode()
	}

	return target.String(), nil
}

// AutoUpdate is when Tradehall installs new releases without anyone asking.
type AutoUpdate struct {
	// Mode is off, patch (only x.y.Z releases), or minor (every release short of a new major
	// version, which may need steps from its release notes).
	Mode string `json:"mode"`
	// Hour is the hour of the day, in UTC, to update in.
	Hour int `json:"hour"`
}

var AutoModes = []string{"off", "patch", "minor"}

// DefaultAutoUpdate is off. When turned on, it updates at 09:00 UTC, an hour after the default
// nightly backup.
func DefaultAutoUpdate() AutoUpdate {
	return AutoUpdate{Mode: "off", Hour: 9}
}

func CurrentAutoUpdate(ctx context.Context) (AutoUpdate, error) {
	auto, ok, err := settings.Get[AutoUpdate](ctx, autoKey)
	if !ok || err != nil {
		return DefaultAutoUpdate(), err
	}

	return auto, nil
}

func SaveAutoUpdate(ctx context.Context, auto AutoUpdate) error {
	return settings.Put(ctx, autoKey, auto)
}

// Allows reports whether the mode installs an update from one version to another by itself.
func (a AutoUpdate) Allows(from, to string) bool {
	from, to = "v"+from, "v"+to
	if !semver.IsValid(from) || !semver.IsValid(to) || semver.Compare(to, from) <= 0 || semver.Prerelease(to) != "" {
		return false
	}

	switch a.Mode {
	case "patch":
		return semver.MajorMinor(from) == semver.MajorMinor(to)
	case "minor":
		return semver.Major(from) == semver.Major(to)
	}

	return false
}

// AutoUpdateIfDue starts an automatic update when one is turned on, it's the chosen hour, and a
// release the mode allows is out. Each release is tried once: if it fails or rolls back, an owner
// updates by hand after reading why.
func AutoUpdateIfDue(ctx context.Context) (string, error) {
	method := Method(ctx)
	if method == "" {
		return "", nil
	}

	auto, err := CurrentAutoUpdate(ctx)
	if err != nil || auto.Mode == "off" || date.Now(ctx).UTC().Hour() != auto.Hour {
		return "", err
	}

	release, err := Available(ctx)
	if err != nil || release == nil || !auto.Allows(Version, release.Version) {
		return "", err
	}

	attempted, _, err := settings.Get[string](ctx, attemptedKey)
	if err != nil || attempted == release.Version {
		return "", err
	}
	if err := settings.Put(ctx, attemptedKey, release.Version); err != nil {
		return "", err
	}

	if method == MethodHook {
		_, err = TriggerHook(ctx, release.Version, "automatic updates")
	} else {
		_, err = RequestUpdate(ctx, release.Version, "automatic updates", true)
	}

	return release.Version, err
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	return json.Unmarshal(bytes.TrimSpace(data), into)
}

func tail(path string, lines int) []string {
	file, err := os.Open(path)
	if err != nil {
		return []string{}
	}
	defer file.Close()

	out := []string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		out = append(out, strings.TrimRight(scanner.Text(), "\r"))
		if len(out) > lines {
			out = out[1:]
		}
	}

	return out
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)

	return hex.EncodeToString(b)
}

// Problem describes an update that failed or rolled back in the last three days, for the
// dashboard, or returns "".
func Problem(ctx context.Context) (string, error) {
	progress, err := CurrentProgress(ctx)
	if err != nil || progress == nil || progress.FinishedAt == nil || date.Now(ctx).Sub(*progress.FinishedAt) > 72*time.Hour {
		return "", err
	}

	switch progress.State {
	case StateRolledBack:
		return fmt.Sprintf("The update to Tradehall %s didn't start cleanly, so Tradehall went back to %s", progress.To, progress.From), nil
	case StateFailed:
		return fmt.Sprintf("The update to Tradehall %s failed", progress.To), nil
	}

	return "", nil
}

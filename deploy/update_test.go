// Tests for update.sh, run against a fake docker so they need no Docker or root.
package deploy_test

import (
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeDocker answers the docker commands update.sh runs. The app "runs" the version in .env after
// `compose up`, unless that version is listed in FAKE_BROKEN.
const fakeDocker = `#!/bin/sh
echo "$*" >> "$FAKE_STATE/calls"
running=$(cat "$FAKE_STATE/running" 2>/dev/null || true)
version() { sed -n 's/^TRADEHALL_VERSION=//p' .env | tail -1; }
case "$*" in
    "compose ps -q app") echo app-container ;;
    "compose ps -q --status running "*) echo container ;;
    inspect*Labels*) echo "$running" ;;
    inspect*Image*) echo "sha256:image-of-$running" ;;
    pull*)
        for missing in $FAKE_MISSING; do case "$*" in *":$missing") echo "manifest unknown"; exit 1 ;; esac; done
        echo "pulled" ;;
    "compose exec -T app tradehall backup:run")
        [ -z "${FAKE_BACKUP_FAILS:-}" ] || { echo "pg_dump: connection refused"; exit 1; }
        echo "Backed up the database to tradehall-2026-12-06-090000.dump (12 KB) in the storage volume." ;;
    "compose up"*)
        v=$(version)
        [ "$v" = rollback ] && v=$(cat "$FAKE_STATE/tagged")
        for broken in $FAKE_BROKEN; do [ "$v" = "$broken" ] && { echo "container tradehall-app-1 is unhealthy"; exit 1; }; done
        echo "$v" > "$FAKE_STATE/running" ;;
    tag*) echo "$running" > "$FAKE_STATE/tagged" ;;
    *) ;;
esac
`

type install struct {
	t     *testing.T
	dir   string
	state string
	env   []string
}

func newInstall(t *testing.T, envVersion, running string) *install {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("update.sh runs on Linux servers")
	}
	for _, tool := range []string{"sh", "flock", "sed", "sort"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s isn't installed", tool)
		}
	}

	i := &install{t: t, dir: t.TempDir(), state: t.TempDir()}
	bin := t.TempDir()
	write(t, filepath.Join(bin, "docker"), fakeDocker, 0o755)
	write(t, filepath.Join(bin, "id"), "#!/bin/sh\necho 0\n", 0o755)
	write(t, filepath.Join(bin, "sleep"), "#!/bin/sh\n", 0o755)
	write(t, filepath.Join(bin, "timeout"), "#!/bin/sh\nshift\nexec \"$@\"\n", 0o755)

	script, err := os.ReadFile("update.sh")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(i.dir, "update.sh"), string(script), 0o755)
	write(t, filepath.Join(i.dir, "compose.yml"), "services: {}\n", 0o644)
	write(t, filepath.Join(i.dir, ".env"), "APP_ENV=production\nTRADEHALL_VERSION="+envVersion+"\nAPP_KEY=secret\n", 0o600)
	write(t, filepath.Join(i.state, "running"), running+"\n", 0o644)

	i.env = append(os.Environ(),
		"PATH="+bin+":"+os.Getenv("PATH"),
		"FAKE_STATE="+i.state,
		"TRADEHALL_RAW_URL=file:///nonexistent",
	)

	return i
}

func (i *install) run(env []string, args ...string) (string, error) {
	cmd := exec.Command(filepath.Join(i.dir, "update.sh"), args...)
	cmd.Dir = i.dir
	cmd.Env = append(append([]string{}, i.env...), env...)
	out, err := cmd.CombinedOutput()

	return string(out), err
}

func (i *install) request(version string) {
	if err := os.MkdirAll(filepath.Join(i.dir, "updater"), 0o755); err != nil {
		i.t.Fatal(err)
	}
	write(i.t, filepath.Join(i.dir, "updater", "request.json"),
		`{"id":"r1","version":"`+version+`","requested_at":"2026-12-06T09:00:00Z","requested_by":"Olivia","auto":false}`, 0o644)
}

func (i *install) status() map[string]any {
	data, err := os.ReadFile(filepath.Join(i.dir, "updater", "status.json"))
	if err != nil {
		i.t.Fatal(err)
	}
	var status map[string]any
	if err := json.Unmarshal(data, &status); err != nil {
		i.t.Fatalf("status.json doesn't parse: %v\n%s", err, data)
	}

	return status
}

func (i *install) envVersion() string {
	data, _ := os.ReadFile(filepath.Join(i.dir, ".env"))
	for line := range strings.Lines(string(data)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "TRADEHALL_VERSION="); ok {
			return v
		}
	}

	return ""
}

func (i *install) calls() string {
	data, _ := os.ReadFile(filepath.Join(i.state, "calls"))
	return string(data)
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateInstallsTheRequestedReleaseAfterABackup(t *testing.T) {
	i := newInstall(t, "0.1.0", "0.1.0")
	i.request("0.2.0")

	if out, err := i.run(nil, "--pending"); err != nil {
		t.Fatalf("update.sh failed: %v\n%s", err, out)
	}

	status := i.status()
	if status["state"] != "done" || status["from"] != "0.1.0" || status["to"] != "0.2.0" || status["id"] != "r1" ||
		status["requested_by"] != "Olivia" || status["backup"] != "tradehall-2026-12-06-090000.dump" || status["finished_at"] == nil {
		t.Errorf("status.json is %v", status)
	}
	if i.envVersion() != "0.2.0" {
		t.Errorf(".env has TRADEHALL_VERSION=%s", i.envVersion())
	}
	calls := i.calls()
	if strings.Index(calls, "backup:run") > strings.Index(calls, "compose up") {
		t.Errorf("restarted before backing up:\n%s", calls)
	}
	if _, err := os.Stat(filepath.Join(i.dir, "updater", "request.json")); !os.IsNotExist(err) {
		t.Error("the request is still waiting, so systemd would run it again")
	}

	// A later update that rolls back doesn't change where --rollback goes.
	i.request("0.3.0")
	if _, err := i.run([]string{"FAKE_BROKEN=0.3.0"}, "--pending"); err == nil || i.envVersion() != "0.2.0" {
		t.Fatalf("the broken 0.3.0 left .env at %s", i.envVersion())
	}

	// Going back by hand puts the version before the last update that worked in place.
	if out, err := i.run(nil, "--rollback"); err != nil {
		t.Fatalf("rollback failed: %v\n%s", err, out)
	}
	if i.envVersion() != "0.1.0" || i.status()["state"] != "rolled_back" {
		t.Errorf("after --rollback .env has %s and status is %v", i.envVersion(), i.status())
	}
}

func TestUpdateGoesBackWhenTheNewVersionDoesntStart(t *testing.T) {
	i := newInstall(t, "0.1.0", "0.1.0")
	i.request("0.2.0")

	out, err := i.run([]string{"FAKE_BROKEN=0.2.0"}, "--pending")
	if err == nil {
		t.Fatalf("update.sh succeeded on a broken release:\n%s", out)
	}

	status := i.status()
	if status["state"] != "rolled_back" || !strings.Contains(status["message"].(string), "Tradehall 0.2.0 didn't start") {
		t.Errorf("status.json is %v", status)
	}
	if i.envVersion() != "0.1.0" {
		t.Errorf(".env has TRADEHALL_VERSION=%s after rolling back", i.envVersion())
	}
	log, _ := os.ReadFile(filepath.Join(i.dir, "updater", "update.log"))
	if !strings.Contains(string(log), "is unhealthy") {
		t.Errorf("the log doesn't say why:\n%s", log)
	}
}

func TestUpdateFromLatestGoesBackToTheImageThatRan(t *testing.T) {
	i := newInstall(t, "latest", "0.1.0")

	if _, err := i.run([]string{"FAKE_BROKEN=0.2.0"}, "0.2.0"); err == nil {
		t.Fatal("update.sh succeeded on a broken release")
	}
	// :latest would pull the broken release again, so the old image is kept under :rollback.
	if status := i.status(); i.envVersion() != "rollback" || status["from"] != "0.1.0" || status["to"] != "0.2.0" ||
		!strings.Contains(status["message"].(string), "Tradehall 0.1.0 is running again") {
		t.Errorf(".env has %s and status is %v", i.envVersion(), i.status())
	}
}

func TestUpdateChangesNothingWhenTheBackupOrDownloadFails(t *testing.T) {
	for name, env := range map[string][]string{
		"backup":   {"FAKE_BACKUP_FAILS=1"},
		"download": {"FAKE_MISSING=0.2.0"},
	} {
		t.Run(name, func(t *testing.T) {
			i := newInstall(t, "0.1.0", "0.1.0")
			if _, err := i.run(env, "0.2.0"); err == nil {
				t.Fatal("update.sh succeeded")
			}
			if i.status()["state"] != "failed" || i.envVersion() != "0.1.0" || strings.Contains(i.calls(), "compose up") {
				t.Errorf("status %v, .env %s, calls:\n%s", i.status(), i.envVersion(), i.calls())
			}
		})
	}
}

func TestUpdateRefusesOlderReleasesTradehallAsksFor(t *testing.T) {
	i := newInstall(t, "0.3.0", "0.3.0")
	i.request("0.2.0")

	if _, err := i.run(nil, "--pending"); err == nil {
		t.Fatal("update.sh installed an older release")
	}
	if i.status()["state"] != "failed" || i.envVersion() != "0.3.0" {
		t.Errorf("status %v, .env %s", i.status(), i.envVersion())
	}

	// On the server, an owner can still choose to.
	if out, err := i.run(nil, "--allow-downgrade", "0.2.0"); err != nil || i.envVersion() != "0.2.0" {
		t.Errorf("--allow-downgrade: %v, .env %s\n%s", err, i.envVersion(), out)
	}
}

func TestUpdateWithNothingPendingDoesNothing(t *testing.T) {
	i := newInstall(t, "0.1.0", "0.1.0")

	if out, err := i.run(nil, "--pending"); err != nil || i.calls() != "" {
		t.Errorf("err %v, calls %q\n%s", err, i.calls(), out)
	}
}

func TestUpdateOfASQLiteInstallUsesTheSQLiteComposeFile(t *testing.T) {
	i := newInstall(t, "0.1.0", "0.1.0")
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl isn't installed")
	}
	env, _ := os.ReadFile(filepath.Join(i.dir, ".env"))
	write(t, filepath.Join(i.dir, ".env"), string(env)+"TRADEHALL_DATABASE=sqlite\n", 0o600)

	raw := t.TempDir()
	if err := os.MkdirAll(filepath.Join(raw, "v0.2.0", "deploy"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(raw, "v0.2.0", "deploy", "compose.yml"), "# postgres\n", 0o644)
	write(t, filepath.Join(raw, "v0.2.0", "deploy", "compose.sqlite.yml"), "# sqlite\n", 0o644)

	i.request("0.2.0")
	if out, err := i.run([]string{"TRADEHALL_RAW_URL=file://" + raw}, "--pending"); err != nil {
		t.Fatalf("update.sh failed: %v\n%s", err, out)
	}

	compose, _ := os.ReadFile(filepath.Join(i.dir, "compose.yml"))
	if string(compose) != "# sqlite\n" {
		t.Errorf("compose.yml is %q, want the release's compose.sqlite.yml", compose)
	}
}

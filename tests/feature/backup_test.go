package feature_test

import (
	"os/exec"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"tradehall/backups"
	"tradehall/core/files"
	"tradehall/tests"
)

// TestBackupRunDumpsTheDatabase runs the real pg_dump, so it needs PostgreSQL's client tools at
// the server's version or newer. CI installs them.
func TestBackupRunDumpsTheDatabase(t *testing.T) {
	c := tests.New(t, laraveltest.FakeDisk(files.BackupsDisk))
	tests.SkipOnSQLite(c, "a backup copies the database file")
	if _, err := exec.LookPath("pg_dump"); err != nil {
		t.Skip("pg_dump isn't installed")
	}

	c.Command("backup:run").AssertSuccessful().AssertErrorOutputContains("Backed up the database to tradehall-")

	list, err := backups.List(c.Context(), files.Local)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Size == 0 {
		t.Fatalf("backups %+v, want one", list)
	}
	contents, err := c.Disk(files.BackupsDisk).Get(c.Context(), list[0].Name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(contents), "PGDMP") {
		t.Errorf("the backup isn't a pg_dump archive: %q", contents[:min(len(contents), 16)])
	}
	c.AssertDatabaseHas("backup_runs", db.Values{"trigger": "command", "status": "succeeded", "name": list[0].Name})
}

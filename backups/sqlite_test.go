package backups

import (
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLiteBackupsRestoreTheDatabaseAsItWas(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	live := filepath.Join(dir, "live.sqlite")

	conn, err := openSQLite(live, false)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, statement := range []string{
		"pragma journal_mode = wal",
		"create table migrations (id integer primary key, migration text)",
		"create table users (id integer primary key, name text)",
		"insert into users (name) values ('Dana')",
	} {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	var backup bytes.Buffer
	if err := backupSQLiteFile(ctx, live, &backup); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(backup.Bytes(), []byte{0x1f, 0x8b}) {
		t.Fatalf("the backup isn't gzipped: %q", backup.Bytes()[:min(backup.Len(), 8)])
	}
	file := filepath.Join(dir, "tradehall-2026-12-06-120000-v0.1.0"+sqliteExtension)
	if err := os.WriteFile(file, backup.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	// Changes after the backup, including a table a newer migration added, are undone by the restore.
	for _, statement := range []string{
		"update users set name = 'Changed'",
		"insert into users (name) values ('Later')",
		"create table newer (id integer primary key)",
	} {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	if err := restoreSQLiteFile(ctx, live, file); err != nil {
		t.Fatal(err)
	}

	var names string
	if err := conn.QueryRowContext(ctx, "select group_concat(name) from users").Scan(&names); err != nil {
		t.Fatal(err)
	}
	if names != "Dana" {
		t.Errorf("users after restoring are %q, want Dana", names)
	}
	var newer int
	if err := conn.QueryRowContext(ctx, "select count(*) from sqlite_master where name = 'newer'").Scan(&newer); err != nil {
		t.Fatal(err)
	}
	if newer != 0 {
		t.Error("the restore kept a table the backup didn't have")
	}
}

func TestSQLiteRestoreRefusesFilesThatArentBackups(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	live := filepath.Join(dir, "live.sqlite")
	conn, err := openSQLite(live, false)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "create table users (id integer primary key)"); err != nil {
		t.Fatal(err)
	}

	other := filepath.Join(dir, "other.sqlite")
	otherConn, err := openSQLite(other, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := otherConn.ExecContext(ctx, "create table notes (id integer primary key)"); err != nil {
		t.Fatal(err)
	}
	otherConn.Close()

	var zipped bytes.Buffer
	writer := gzip.NewWriter(&zipped)
	writer.Write([]byte("not a database"))
	writer.Close()

	cases := map[string][]byte{
		"isn't a Tradehall SQLite backup":  []byte("hello"),
		"PostgreSQL backup":                []byte("PGDMP\x01\x0e"),
		"isn't a Tradehall SQLite backup ": zipped.Bytes(),
	}
	for want, contents := range cases {
		file := filepath.Join(dir, "bad")
		if err := os.WriteFile(file, contents, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := restoreSQLiteFile(ctx, live, file); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("restoring %q: %v, want an error containing %q", contents, err, want)
		}
	}

	if err := restoreSQLiteFile(ctx, live, other); err == nil || !strings.Contains(err.Error(), "isn't a Tradehall backup") {
		t.Errorf("restoring another app's database: %v, want it refused", err)
	}
	var users int
	if err := conn.QueryRowContext(ctx, "select count(*) from sqlite_master where name = 'users'").Scan(&users); err != nil || users != 1 {
		t.Errorf("the database changed after a refused restore (%v)", err)
	}
}

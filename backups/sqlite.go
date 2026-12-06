package backups

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/config"
	"modernc.org/sqlite"
)

// A SQLite backup is a gzipped copy of the database file. VACUUM INTO writes the copy from one
// read transaction, so it is consistent while the app keeps writing, and restoring uses SQLite's
// backup API, which swaps every page in one write transaction that the app's own connections see
// once it commits.

const sqliteExtension = ".sqlite.gz"

var sqliteHeader = []byte("SQLite format 3\x00")

// sqlitePath is the database file DATABASE_URL names, resolved the way the driver resolves it.
func sqlitePath(ctx context.Context) (string, error) {
	cfg := config.From(ctx)
	raw := cfg.Database.URL
	rest, ok := strings.CutPrefix(raw, "sqlite:")
	if !ok {
		return "", fmt.Errorf("backups: DATABASE_URL %q isn't a SQLite database", raw)
	}
	path, _, _ := strings.Cut(strings.TrimPrefix(rest, "//"), "?")
	if path == "" || path == ":memory:" {
		return "", errors.New("backups: an in-memory SQLite database can't be backed up")
	}
	if !filepath.IsAbs(path) && cfg.App.BasePath != "" {
		path = filepath.Join(cfg.App.BasePath, path)
	}

	return path, nil
}

// openSQLite opens a connection of its own to file, outside any transaction the context is in,
// as pg_dump would. It waits for locks as long as a backup reasonably takes.
func openSQLite(file string, readOnly bool) (*sql.DB, error) {
	params := url.Values{}
	params.Add("_pragma", "busy_timeout(60000)")
	params.Add("_pragma", "foreign_keys(1)")
	if readOnly {
		params.Set("mode", "ro")
	}

	conn, err := sql.Open("sqlite", "file:"+file+"?"+params.Encode())
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)

	return conn, nil
}

func dumpSQLite(ctx context.Context, w io.Writer) error {
	live, err := sqlitePath(ctx)
	if err != nil {
		return err
	}

	return backupSQLiteFile(ctx, live, w)
}

// backupSQLiteFile writes a gzipped, consistent copy of the database at live to w.
func backupSQLiteFile(ctx context.Context, live string, w io.Writer) error {
	dir, err := os.MkdirTemp("", "tradehall-backup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	copyPath := filepath.Join(dir, "backup.sqlite")

	conn, err := openSQLite(live, false)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "vacuum into ?", copyPath); err != nil {
		return fmt.Errorf("VACUUM INTO failed: %w", err)
	}

	file, err := os.Open(copyPath)
	if err != nil {
		return err
	}
	defer file.Close()

	zipped := gzip.NewWriter(w)
	if _, err := io.Copy(zipped, file); err != nil {
		return err
	}

	return zipped.Close()
}

// restoreSQLite replaces the database with the backup at file, gzipped as backups are or a plain
// database file. It checks the backup before touching the database, and the backup API's single
// write transaction leaves the database as it was if the copy fails.
func restoreSQLite(ctx context.Context, file string) error {
	live, err := sqlitePath(ctx)
	if err != nil {
		return err
	}

	return restoreSQLiteFile(ctx, live, file)
}

// restoreSQLiteFile replaces the database at live with the backup at file.
func restoreSQLiteFile(ctx context.Context, live, file string) error {
	dir, err := os.MkdirTemp("", "tradehall-restore-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	source := filepath.Join(dir, "restore.sqlite")
	if err := unpackSQLite(file, source); err != nil {
		return err
	}
	if err := checkSQLite(ctx, source); err != nil {
		return err
	}

	conn, err := openSQLite(live, false)
	if err != nil {
		return err
	}
	defer conn.Close()
	raw, err := conn.Conn(ctx)
	if err != nil {
		return err
	}
	defer raw.Close()

	return raw.Raw(func(driverConn any) error {
		restorer, ok := driverConn.(interface {
			NewRestore(string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("backups: the SQLite driver can't restore")
		}
		backup, err := restorer.NewRestore("file:" + source + "?mode=ro")
		if err != nil {
			return fmt.Errorf("the restore couldn't start: %w", err)
		}
		if _, err := backup.Step(-1); err != nil {
			_ = backup.Finish()
			return err
		}

		return backup.Finish()
	})
}

// unpackSQLite writes the database in file to dest, gunzipping it when it is gzipped.
func unpackSQLite(file, dest string) error {
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	defer in.Close()

	head := make([]byte, len(sqliteHeader))
	n, _ := io.ReadFull(in, head)
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		return err
	}

	var reader io.Reader = in
	switch {
	case n >= 2 && head[0] == 0x1f && head[1] == 0x8b:
		zipped, err := gzip.NewReader(in)
		if err != nil {
			return err
		}
		defer zipped.Close()
		reader = zipped
	case bytes.HasPrefix(head, []byte("PGDMP")):
		return errors.New("that's a PostgreSQL backup, and this Tradehall uses SQLite")
	case !bytes.Equal(head[:n], sqliteHeader):
		return errors.New("that file isn't a Tradehall SQLite backup")
	}

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, reader); err != nil {
		out.Close()
		return fmt.Errorf("the backup is damaged: %w", err)
	}

	return out.Close()
}

// checkSQLite fails unless file is a healthy SQLite database that Tradehall's migrations made.
func checkSQLite(ctx context.Context, file string) error {
	head := make([]byte, len(sqliteHeader))
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	_, _ = io.ReadFull(in, head)
	in.Close()
	if !bytes.Equal(head, sqliteHeader) {
		return errors.New("that file isn't a Tradehall SQLite backup")
	}

	conn, err := openSQLite(file, true)
	if err != nil {
		return err
	}
	defer conn.Close()

	var result string
	if err := conn.QueryRowContext(ctx, "pragma integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("the backup can't be read: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("the backup is damaged: %s", result)
	}

	var tables int
	if err := conn.QueryRowContext(ctx, "select count(*) from sqlite_master where type = 'table' and name in ('migrations', 'users')").Scan(&tables); err != nil {
		return err
	}
	if tables != 2 {
		return errors.New("that database isn't a Tradehall backup")
	}

	return nil
}

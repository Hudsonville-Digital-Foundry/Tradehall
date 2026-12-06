package backups

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
)

// connection is how pg_dump, pg_restore, and psql reach the database: the URL without its
// password, which goes in PGPASSWORD so it doesn't show in the process list.
type connection struct {
	url      string
	password string
}

func databaseConnection(ctx context.Context) (connection, error) {
	raw := config.From(ctx).Database.URL
	if raw == "" {
		return connection{}, errors.New("backups: DATABASE_URL isn't set")
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return connection{}, fmt.Errorf("backups: DATABASE_URL doesn't parse: %w", err)
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return connection{}, fmt.Errorf("backups: only PostgreSQL databases can be backed up, not %s", parsed.Scheme)
	}

	password, _ := parsed.User.Password()
	if parsed.User != nil {
		parsed.User = url.User(parsed.User.Username())
	}

	return connection{url: parsed.String(), password: password}, nil
}

func (c connection) command(ctx context.Context, tool string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, toolPath(ctx, tool), args...)
	cmd.Env = append(os.Environ(), "PGPASSWORD="+c.password, "PGAPPNAME=tradehall-backups")

	return cmd
}

func toolPath(ctx context.Context, tool string) string {
	if dir := Settings(ctx).binDir; dir != "" {
		return filepath.Join(dir, tool)
	}

	return tool
}

var versionPattern = regexp.MustCompile(`\(PostgreSQL\) (\d+)`)

// checkVersions fails when pg_dump is older than the server, which pg_dump refuses to dump.
func checkVersions(ctx context.Context) (client, server int, err error) {
	out, err := exec.CommandContext(ctx, toolPath(ctx, "pg_dump"), "--version").Output()
	if err != nil {
		return 0, 0, fmt.Errorf("pg_dump isn't installed or won't run (%w); the Tradehall image includes it, or set TRADEHALL_PG_BIN to the folder that holds it", err)
	}
	match := versionPattern.FindSubmatch(out)
	if match == nil {
		return 0, 0, fmt.Errorf("couldn't read pg_dump's version from %q", strings.TrimSpace(string(out)))
	}
	client, _ = strconv.Atoi(string(match[1]))

	number, err := db.SelectOne[string](ctx, "show server_version_num")
	if err != nil {
		return client, 0, err
	}
	serverNum, _ := strconv.Atoi(number)
	server = serverNum / 10000

	if server > client {
		return client, server, fmt.Errorf("the database runs PostgreSQL %d, but pg_dump is version %d and can't back up a newer server; update Tradehall, or set TRADEHALL_PG_BIN to PostgreSQL %d's tools", server, client, server)
	}

	return client, server, nil
}

// dumpPostgres writes a custom-format pg_dump of the whole database to w.
func dumpPostgres(ctx context.Context, w io.Writer) error {
	conn, err := databaseConnection(ctx)
	if err != nil {
		return err
	}
	if _, _, err := checkVersions(ctx); err != nil {
		return err
	}

	var stderr bytes.Buffer
	cmd := conn.command(ctx, "pg_dump", "--format=custom", "--no-owner", "--no-privileges", "--dbname="+conn.url)
	cmd.Stdout = w
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return toolError("pg_dump", err, stderr.String())
	}

	return nil
}

// prelude empties the database before the backup's tables are created, so tables that newer
// migrations added don't survive to confuse the next migrate.
const prelude = "DROP SCHEMA IF EXISTS public CASCADE;\nCREATE SCHEMA public;\n"

// restorePostgres replaces the whole database with the custom-format dump at file, in one transaction:
// if any statement fails, the database is left as it was.
func restorePostgres(ctx context.Context, file string) error {
	conn, err := databaseConnection(ctx)
	if err != nil {
		return err
	}

	// Read the archive's table of contents first, so a file that isn't a backup fails before the
	// database is touched.
	var listErr bytes.Buffer
	list := conn.command(ctx, "pg_restore", "--list", file)
	list.Stdout, list.Stderr = io.Discard, &listErr
	if err := list.Run(); err != nil {
		return toolError("pg_restore", err, listErr.String())
	}

	// Killing psql before its input ends drops the connection, which rolls the transaction back.
	psqlCtx, killPsql := context.WithCancel(ctx)
	defer killPsql()

	var restoreErr, psqlErr bytes.Buffer
	pgRestore := conn.command(ctx, "pg_restore", "--no-owner", "--no-privileges", "--file=-", file)
	script, err := pgRestore.StdoutPipe()
	if err != nil {
		return err
	}
	pgRestore.Stderr = &restoreErr

	psql := conn.command(psqlCtx, "psql", "--quiet", "--no-psqlrc", "--single-transaction",
		"--set=ON_ERROR_STOP=1", "--dbname="+conn.url)
	psql.Stderr = &psqlErr
	psql.Stdout = io.Discard
	stdin, err := psql.StdinPipe()
	if err != nil {
		return err
	}

	if err := psql.Start(); err != nil {
		return toolError("psql", err, "")
	}
	if err := pgRestore.Start(); err != nil {
		killPsql()
		_ = psql.Wait()
		return toolError("pg_restore", err, "")
	}

	copyErr := writeScript(stdin, script)
	restoreWait := pgRestore.Wait()
	if copyErr != nil || restoreWait != nil {
		killPsql()
		stdin.Close()
		_ = psql.Wait()
		if restoreWait != nil {
			return toolError("pg_restore", restoreWait, restoreErr.String())
		}
		return copyErr
	}

	stdin.Close()
	if err := psql.Wait(); err != nil {
		return toolError("psql", err, psqlErr.String())
	}

	return nil
}

// writeScript sends the prelude and then pg_restore's script, minus settings an older server
// doesn't know: a newer pg_restore writes SET transaction_timeout, which PostgreSQL 16 and older
// reject, and the setting only turns off a timeout that is off by default.
func writeScript(w io.Writer, script io.Reader) error {
	if _, err := io.WriteString(w, prelude); err != nil {
		return err
	}

	reader := bufio.NewReaderSize(script, 1<<20)
	writer := bufio.NewWriterSize(w, 1<<20)
	for {
		line, err := reader.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			// A long COPY row: pass it through untouched.
			if _, werr := writer.Write(line); werr != nil {
				return werr
			}
			continue
		}
		if len(line) > 0 && !bytes.HasPrefix(line, []byte("SET transaction_timeout")) {
			if _, werr := writer.Write(line); werr != nil {
				return werr
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}

	return writer.Flush()
}

func toolError(tool string, err error, stderr string) error {
	stderr = strings.TrimSpace(stderr)
	if len(stderr) > 2000 {
		stderr = stderr[len(stderr)-2000:]
	}
	if stderr == "" {
		return fmt.Errorf("%s failed: %w", tool, err)
	}

	return fmt.Errorf("%s failed: %w: %s", tool, err, stderr)
}

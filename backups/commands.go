package backups

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/queue"

	"tradehall/core/files"
)

// runCommand backs up the database now, or with --scheduled, when the schedule says one is due.
type runCommand struct {
	scheduled bool
	location  string
}

func (*runCommand) Name() string        { return "backup:run" }
func (*runCommand) Description() string { return "Back up the database" }

func (c *runCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.scheduled, "scheduled", false, "Back up only if the schedule on Settings > Backups says one is due")
	flags.StringVar(&c.location, "to", "", "Where to put the backup: local or bucket (default: the schedule's choice)")
}

func (c *runCommand) Run(ctx context.Context, out *console.Console) error {
	s, err := CurrentSchedule(ctx)
	if err != nil {
		return err
	}

	trigger := Command
	if c.scheduled {
		due, err := Due(ctx, s, date.Now(ctx))
		if err != nil || !due {
			return err
		}
		trigger = Scheduled
	}

	location := s.Location
	if c.location != "" {
		location = files.Location(c.location)
		if !location.Valid() {
			return console.Usagef("--to is %q; use local or bucket", c.location)
		}
	}

	if c.scheduled {
		// The worker makes scheduled backups, so a slow dump doesn't hold up the scheduler.
		_, err := Start(ctx, trigger, location, nil)
		if errors.Is(err, ErrRunning) {
			out.Warn("A backup is already running.")
			return nil
		}
		if err == nil {
			out.Info("Queued the scheduled backup.")
		}
		return err
	}

	run := Run{Trigger: trigger, Location: location, Status: Running, StartedAt: date.Now(ctx)}
	if err := createRun(ctx, &run); err != nil {
		return err
	}
	if err := Perform(ctx, &run); err != nil {
		return err
	}
	out.Successf("Backed up the database to %s (%s) in %s.", *run.Name, formatSize(*run.Size), where(location))

	return nil
}

// listCommand lists the backups in the storage volume and the bucket.
type listCommand struct{}

func (*listCommand) Name() string        { return "backup:list" }
func (*listCommand) Description() string { return "List database backups" }

func (*listCommand) Run(ctx context.Context, out *console.Console) error {
	var rows [][]string
	for _, location := range []files.Location{files.Local, files.Bucket} {
		list, err := List(ctx, location)
		if location == files.Bucket && err != nil && !bucketConfigured(ctx) {
			continue
		}
		if err != nil {
			return err
		}
		for _, b := range list {
			rows = append(rows, []string{b.Name, string(location), formatSize(b.Size), b.CreatedAt.Format(time.DateTime) + " UTC"})
		}
	}

	if len(rows) == 0 {
		out.Info("There are no backups yet. Run backup:run to make one.")
		return nil
	}
	out.Table([]string{"Name", "Location", "Size", "Made"}, rows)

	return nil
}

// restoreCommand replaces the database with a backup.
type restoreCommand struct {
	from       string
	file       string
	force      bool
	skipBackup bool
}

func (*restoreCommand) Name() string { return "backup:restore" }
func (*restoreCommand) Description() string {
	return "Replace the database with a backup (stop the worker and scheduler first)"
}

func (*restoreCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "The backup to restore, as backup:list names it"}}
}

func (c *restoreCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.from, "from", "", "Where the backup is: local or bucket (default: look in both)")
	flags.StringVar(&c.file, "file", "", "Restore a backup file at this path instead, such as one downloaded from the settings page")
	flags.BoolVar(&c.force, "force", false, "Don't ask before replacing the database")
	flags.BoolVar(&c.skipBackup, "no-backup", false, "Don't back up the current database first")
}

func (c *restoreCommand) Run(ctx context.Context, out *console.Console) error {
	name := ""
	if len(out.Args) > 0 {
		name = out.Args[0]
	}
	if (name == "") == (c.file == "") {
		return console.Usagef("name a backup from backup:list, or pass --file")
	}

	source := c.file
	if name != "" {
		path, cleanup, err := c.download(ctx, out, name)
		if err != nil {
			return err
		}
		defer cleanup()
		source = path
	} else if _, err := os.Stat(source); err != nil {
		return err
	}

	if !c.force {
		confirmed, err := out.Confirm(ctx, "This replaces every record in the database with the backup. Continue?", false)
		if err != nil {
			return err
		}
		if !confirmed {
			out.Info("Nothing was changed. Pass --force to restore without being asked.")
			return nil
		}
	}

	if !c.skipBackup {
		out.Step("Backing up the current database first...")
		run := Run{Trigger: BeforeRestore, Location: files.Local, Status: Running, StartedAt: date.Now(ctx)}
		saved, size, err := write(ctx, &run)
		if err != nil {
			return fmt.Errorf("couldn't back up the current database, so nothing was restored (pass --no-backup to skip this): %w", err)
		}
		out.Successf("Saved the current database as %s (%s) in the storage volume.", saved, formatSize(size))
	}

	out.Step("Restoring...")
	if err := restore(ctx, source); err != nil {
		return fmt.Errorf("the restore failed and the database was left as it was: %w", err)
	}

	if err := afterRestore(ctx); err != nil {
		out.Warn("Restored, but couldn't clear the backup that was running when this backup was taken: " + err.Error())
	}

	out.Success("Restored the database. Restart Tradehall: it runs any newer migrations as it starts.")

	return nil
}

func (c *restoreCommand) download(ctx context.Context, out *console.Console, name string) (string, func(), error) {
	if !ValidName(name) {
		return "", nil, fmt.Errorf("%q isn't a backup's name; backup:list shows them", name)
	}

	locations := []files.Location{files.Local, files.Bucket}
	if c.from != "" {
		locations = []files.Location{files.Location(c.from)}
	}

	for _, location := range locations {
		if location == files.Bucket && c.from == "" && !bucketConfigured(ctx) {
			continue
		}
		disk, err := files.Backups(ctx, location)
		if err != nil {
			return "", nil, err
		}
		file, err := disk.ReadStream(ctx, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", nil, err
		}
		defer file.Close()

		temp, err := os.CreateTemp("", "tradehall-restore-*.dump")
		if err != nil {
			return "", nil, err
		}
		cleanup := func() { _ = os.Remove(temp.Name()) }
		if _, err := io.Copy(temp, file); err != nil {
			temp.Close()
			cleanup()
			return "", nil, err
		}
		if err := temp.Close(); err != nil {
			cleanup()
			return "", nil, err
		}
		out.Stepf("Found %s in %s.", name, where(location))

		return temp.Name(), cleanup, nil
	}

	return "", nil, fmt.Errorf("there's no backup named %s; backup:list shows them", name)
}

// CopyUploads copies the uploads in the storage volume to the bucket, after the owner switches.
type CopyUploads struct{}

func (CopyUploads) JobName() string { return "files.copy_uploads" }

func (CopyUploads) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 2 * time.Hour}
}

func (CopyUploads) Handle(ctx context.Context) error {
	_, err := files.CopyLocalUploads(ctx)

	return err
}

type copyUploadsCommand struct{}

func (*copyUploadsCommand) Name() string { return "files:copy-to-bucket" }
func (*copyUploadsCommand) Description() string {
	return "Copy uploads from the storage volume to the bucket"
}

func (*copyUploadsCommand) Run(ctx context.Context, out *console.Console) error {
	copied, err := files.CopyLocalUploads(ctx)
	if err != nil {
		return err
	}
	out.Successf("Copied %d files to the bucket.", copied)

	return nil
}

func bucketConfigured(ctx context.Context) bool {
	current, err := files.Current(ctx)

	return err == nil && current.Bucket.Configured()
}

func where(location files.Location) string {
	if location == files.Bucket {
		return "the bucket"
	}

	return "the storage volume"
}

func formatSize(n int64) string {
	units := []string{"bytes", "KB", "MB", "GB", "TB"}
	size, unit := float64(n), 0
	for size >= 1024 && unit < len(units)-1 {
		size /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d bytes", n)
	}

	return strings.TrimSuffix(fmt.Sprintf("%.1f", size), ".0") + " " + units[unit]
}

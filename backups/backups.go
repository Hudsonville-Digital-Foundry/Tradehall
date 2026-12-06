// Package backups makes and restores copies of the database.
//
// A backup is a pg_dump of the whole database in PostgreSQL's custom format (or, on SQLite, a
// gzipped copy of the database file; see sqlite.go), written to the
// storage volume or the bucket (see core/files). The scheduler runs backup:run every hour, and it
// backs up when the schedule on Settings > Backups says one is due, then deletes the oldest
// backups beyond the number to keep. Restoring is a console command, backup:restore, because it
// replaces every record and is best done with the app stopped.
package backups

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path"
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/schedule"
	"go.laravel.com/schema"

	"tradehall/core"
	"tradehall/core/files"
	"tradehall/core/settings"
	"tradehall/updates"
)

const (
	scheduleKey = "backups.schedule"
	lockName    = "backups.running"
	lockFor     = 3 * time.Hour
	extension   = ".dump" // PostgreSQL's; SQLite backups end in sqliteExtension
	filePrefix  = "tradehall-"
	timeLayout  = "2006-01-02-150405"
)

// Frequency is how often scheduled backups run.
type Frequency string

const (
	Every6Hours  Frequency = "6h"
	Every12Hours Frequency = "12h"
	Daily        Frequency = "daily"
	Weekly       Frequency = "weekly"
)

var Frequencies = []Frequency{Every6Hours, Every12Hours, Daily, Weekly}

func (f Frequency) interval() time.Duration {
	switch f {
	case Every6Hours:
		return 6 * time.Hour
	case Every12Hours:
		return 12 * time.Hour
	case Weekly:
		return 7 * 24 * time.Hour
	default:
		return 24 * time.Hour
	}
}

// Schedule is when backups run, where they go, and how many to keep.
type Schedule struct {
	Enabled   bool      `json:"enabled"`
	Frequency Frequency `json:"frequency"`
	// Hour is the hour of the day, in UTC, that daily and weekly backups run. Backups every 6 or
	// 12 hours run on the hours that line up with it.
	Hour int `json:"hour"`
	// Keep is how many backups to keep at the location. Older ones are deleted after each backup.
	Keep     int            `json:"keep"`
	Location files.Location `json:"location"`
}

// DefaultSchedule backs up to the storage volume every night at 08:00 UTC (early morning across
// the US) and keeps a week of backups.
func DefaultSchedule() Schedule {
	return Schedule{Enabled: true, Frequency: Daily, Hour: 8, Keep: 7, Location: files.Local}
}

// Backups is the package that schedules backups and adds the backup commands.
type Backups struct {
	core.Defaults
	binDir string
}

func New() *Backups { return &Backups{} }

func (b *Backups) Register(app *laravel.Registrar) error {
	b.binDir = app.Env().String("TRADEHALL_PG_BIN", "")

	app.Services(b)
	app.Migrations(db.Migration{Name: "2026_12_06_200000_create_backup_runs_table", Run: createBackupRunsTable})
	app.Jobs(RunBackup{}, CopyUploads{})
	app.Commands(&runCommand{}, &listCommand{}, &restoreCommand{}, &copyUploadsCommand{})
	app.Schedule(func(ctx context.Context, s *schedule.Schedule) {
		s.Command("backup:run", "--scheduled").Hourly().WithoutOverlapping()
	})

	return nil
}

// Settings returns the package's environment settings.
func Settings(ctx context.Context) *Backups {
	return laravel.ServicesOf[*Backups](ctx)
}

func createBackupRunsTable(ctx context.Context) error {
	return schema.Create(ctx, "backup_runs", func(table *schema.Blueprint) {
		table.ID()
		table.String("trigger")
		table.String("location")
		table.String("status")
		table.String("name").Nullable()
		table.BigInteger("size").Nullable()
		table.Text("error").Nullable()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Timestamp("started_at")
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()

		table.Index("trigger", "started_at")
	})
}

// Trigger is what started a backup.
type Trigger string

const (
	Scheduled Trigger = "scheduled"
	Manual    Trigger = "manual"
	Command   Trigger = "command"
	// BeforeRestore is the copy backup:restore takes of the database it is about to replace.
	BeforeRestore Trigger = "before_restore"
)

type Status string

const (
	Running   Status = "running"
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
)

// Run records one backup attempt, so the settings page and dashboard can tell when backups fail.
// The backup files themselves are the record of what can be restored.
type Run struct {
	ID         int64          `json:"id"`
	Trigger    Trigger        `json:"trigger"`
	Location   files.Location `json:"location"`
	Status     Status         `json:"status"`
	Name       *string        `json:"name"`
	Size       *int64         `json:"size"`
	Error      *string        `json:"error"`
	UserID     *int64         `json:"user_id"`
	StartedAt  time.Time      `json:"started_at"`
	FinishedAt *time.Time     `json:"finished_at"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

func (Run) TableName() string { return "backup_runs" }

// CurrentSchedule returns the saved schedule, or the default.
func CurrentSchedule(ctx context.Context) (Schedule, error) {
	saved, found, err := settings.Get[Schedule](ctx, scheduleKey)
	if err != nil || !found {
		return DefaultSchedule(), err
	}
	if !slices.Contains(Frequencies, saved.Frequency) {
		saved.Frequency = Daily
	}
	if !saved.Location.Valid() {
		saved.Location = files.Local
	}
	saved.Keep = max(saved.Keep, 1)

	return saved, nil
}

func SaveSchedule(ctx context.Context, s Schedule) error {
	return settings.Put(ctx, scheduleKey, s)
}

// Due reports whether a scheduled backup should run now: on a matching hour, when the last
// scheduled backup started at least most of an interval ago.
func Due(ctx context.Context, s Schedule, now time.Time) (bool, error) {
	if !s.Enabled {
		return false, nil
	}

	now = now.UTC()
	interval := s.Frequency.interval()
	switch s.Frequency {
	case Every6Hours, Every12Hours:
		step := int(interval.Hours())
		if now.Hour()%step != s.Hour%step {
			return false, nil
		}
	case Weekly:
		if now.Weekday() != time.Sunday || now.Hour() != s.Hour {
			return false, nil
		}
	default:
		if now.Hour() != s.Hour {
			return false, nil
		}
	}

	last, err := model.Query[Run]().WhereEq("trigger", Scheduled).OrderByDesc("started_at").First(ctx)
	if db.IsNotFound(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}

	return now.Sub(last.StartedAt) >= interval-time.Hour, nil
}

// Start records a backup and queues it, unless one is already running.
func Start(ctx context.Context, trigger Trigger, location files.Location, userID *int64) (*Run, error) {
	running, err := model.Query[Run]().WhereEq("status", Running).
		Where("started_at", ">", date.Now(ctx).Add(-lockFor)).Exists(ctx)
	if err != nil {
		return nil, err
	}
	if running {
		return nil, ErrRunning
	}

	run := Run{Trigger: trigger, Location: location, Status: Running, UserID: userID, StartedAt: date.Now(ctx)}
	if err := createRun(ctx, &run); err != nil {
		return nil, err
	}
	if _, err := queue.Dispatch(ctx, RunBackup{RunID: run.ID}); err != nil {
		return nil, err
	}

	return &run, nil
}

var ErrRunning = errors.New("a backup is already running")

// RunBackup makes the backup a Run describes. It runs once: a failed backup is reported, and the
// next scheduled one tries again.
type RunBackup struct {
	RunID int64
}

func (RunBackup) JobName() string { return "backups.run" }

func (RunBackup) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: lockFor}
}

func (j RunBackup) Handle(ctx context.Context) error {
	run, err := model.Find[Run](ctx, j.RunID)
	if err != nil {
		return err
	}

	return Perform(ctx, &run)
}

// Perform makes the backup and records how it went. The error it returns is also on the run.
func Perform(ctx context.Context, run *Run) error {
	lock := cache.Lock(lockName, lockFor)
	acquired, err := lock.Acquire(ctx)
	if err != nil {
		return finish(ctx, run, "", 0, err)
	}
	if !acquired {
		return finish(ctx, run, "", 0, ErrRunning)
	}
	defer func() { _, _ = lock.Release(context.WithoutCancel(ctx)) }()

	name, size, err := write(ctx, run)
	if err = finish(ctx, run, name, size, err); err != nil {
		return err
	}

	if run.Trigger != BeforeRestore {
		s, err := CurrentSchedule(ctx)
		if err != nil {
			return err
		}
		if _, err := Prune(ctx, run.Location, s.Keep); err != nil {
			slog.WarnContext(ctx, "couldn't delete old backups", "error", err)
		}
	}

	return nil
}

func write(ctx context.Context, run *Run) (string, int64, error) {
	disk, err := files.Backups(ctx, run.Location)
	if err != nil {
		return "", 0, err
	}

	ext := extension
	if sqliteDatabase(ctx) {
		ext = sqliteExtension
	}
	name := filePrefix + run.StartedAt.UTC().Format(timeLayout) + "-v" + updates.Version + ext
	if run.Trigger == BeforeRestore {
		name = filePrefix + run.StartedAt.UTC().Format(timeLayout) + "-before-restore" + ext
	}

	counter := &countingWriter{}
	reader, writer := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := dump(ctx, io.MultiWriter(writer, counter))
		writer.CloseWithError(err)
		done <- err
	}()

	writeErr := disk.WriteStream(ctx, name, reader)
	reader.CloseWithError(writeErr)
	dumpErr := <-done

	if dumpErr != nil || writeErr != nil {
		_ = disk.Delete(context.WithoutCancel(ctx), name)
		return "", 0, cmp.Or(dumpErr, writeErr)
	}

	return name, counter.n, nil
}

func finish(ctx context.Context, run *Run, name string, size int64, failure error) error {
	now := date.Now(ctx)
	run.FinishedAt = &now
	values := db.Values{"finished_at": now}
	if failure != nil {
		message := failure.Error()
		run.Status, run.Error = Failed, &message
		values["status"], values["error"] = Failed, message
		slog.ErrorContext(ctx, "backup failed", "run", run.ID, "error", failure)
	} else {
		run.Status, run.Name, run.Size = Succeeded, &name, &size
		values["status"], values["name"], values["size"] = Succeeded, name, size
	}

	if _, err := model.Query[Run]().WhereEq("id", run.ID).Update(context.WithoutCancel(ctx), values); err != nil {
		return errors.Join(failure, err)
	}

	return failure
}

// sqliteDatabase reports whether the app's database is SQLite, which backs up with its own tools.
func sqliteDatabase(ctx context.Context) bool {
	return db.From(ctx).Dialect() == db.SQLite
}

// dump writes a backup of the whole database to w.
func dump(ctx context.Context, w io.Writer) error {
	if sqliteDatabase(ctx) {
		return dumpSQLite(ctx, w)
	}

	return dumpPostgres(ctx, w)
}

// restore replaces the whole database with the backup at file, leaving it as it was on failure.
func restore(ctx context.Context, file string) error {
	if sqliteDatabase(ctx) {
		return restoreSQLite(ctx, file)
	}

	return restorePostgres(ctx, file)
}

// Backup is one backup file.
type Backup struct {
	Name       string         `json:"name"`
	Location   files.Location `json:"location"`
	Size       int64          `json:"size"`
	CreatedAt  time.Time      `json:"created_at"`
	Version    string         `json:"version"`
	PreRestore bool           `json:"pre_restore"`
}

// List returns the backups at a location, newest first.
func List(ctx context.Context, location files.Location) ([]Backup, error) {
	disk, err := files.Backups(ctx, location)
	if err != nil {
		return nil, err
	}

	var list []Backup
	for name, err := range disk.Files(ctx, "") {
		if err != nil {
			return nil, err
		}
		backup, ok := parseName(path.Base(name))
		if !ok {
			continue
		}
		meta, err := disk.Stat(ctx, backup.Name)
		if err != nil {
			return nil, err
		}
		backup.Location, backup.Size = location, meta.Size
		list = append(list, backup)
	}

	slices.SortFunc(list, func(a, b Backup) int { return b.CreatedAt.Compare(a.CreatedAt) })

	return list, nil
}

// ValidName reports whether name is a backup's file name, so a request can't name another file.
func ValidName(name string) bool {
	_, ok := parseName(name)

	return ok && name == path.Base(name)
}

func parseName(name string) (Backup, bool) {
	rest, ok := strings.CutPrefix(name, filePrefix)
	if !ok {
		return Backup{}, false
	}
	rest, ok = strings.CutSuffix(rest, extension)
	if !ok {
		rest, ok = strings.CutSuffix(rest, sqliteExtension)
	}
	if !ok || len(rest) < len(timeLayout) {
		return Backup{}, false
	}

	created, err := time.Parse(timeLayout, rest[:len(timeLayout)])
	if err != nil {
		return Backup{}, false
	}

	backup := Backup{Name: name, CreatedAt: created}
	switch suffix := rest[len(timeLayout):]; {
	case suffix == "-before-restore":
		backup.PreRestore = true
	case strings.HasPrefix(suffix, "-v"):
		backup.Version = suffix[2:]
	case suffix != "":
		return Backup{}, false
	}

	return backup, true
}

// Prune deletes the oldest backups at a location beyond keep. Copies taken before a restore are
// kept apart: only the newest three of those are kept.
func Prune(ctx context.Context, location files.Location, keep int) (int, error) {
	list, err := List(ctx, location)
	if err != nil {
		return 0, err
	}
	disk, err := files.Backups(ctx, location)
	if err != nil {
		return 0, err
	}

	deleted, regular, preRestore := 0, 0, 0
	for _, backup := range list {
		limit, seen := keep, &regular
		if backup.PreRestore {
			limit, seen = 3, &preRestore
		}
		*seen++
		if *seen <= limit {
			continue
		}
		if err := disk.Delete(ctx, backup.Name); err != nil {
			return deleted, err
		}
		deleted++
	}

	return deleted, nil
}

// Health is what the dashboard says about backups.
type Health struct {
	// Problem is a short reason backups need attention, or empty when they're fine.
	Problem    string     `json:"problem"`
	LastGoodAt *time.Time `json:"last_good_at"`
}

// CurrentHealth reports a problem when the newest backup failed, or when scheduled backups are on
// and none has succeeded for two intervals.
func CurrentHealth(ctx context.Context) (Health, error) {
	var health Health

	s, err := CurrentSchedule(ctx)
	if err != nil {
		return health, err
	}

	lastGood, err := model.Query[Run]().WhereEq("status", Succeeded).OrderByDesc("started_at").First(ctx)
	if err == nil {
		health.LastGoodAt = &lastGood.StartedAt
	} else if !db.IsNotFound(err) {
		return health, err
	}

	latest, err := model.Query[Run]().Where("status", "!=", Running).OrderByDesc("started_at").First(ctx)
	if db.IsNotFound(err) {
		return health, nil
	}
	if err != nil {
		return health, err
	}

	switch {
	case latest.Status == Failed:
		health.Problem = "The last backup failed"
	case s.Enabled && health.LastGoodAt != nil && date.Now(ctx).Sub(*health.LastGoodAt) > 2*s.Frequency.interval()+time.Hour:
		health.Problem = fmt.Sprintf("No backup has succeeded since %s", health.LastGoodAt.UTC().Format("Jan 2"))
	}

	return health, nil
}

type countingWriter struct{ n int64 }

func (c *countingWriter) Write(p []byte) (int, error) {
	c.n += int64(len(p))

	return len(p), nil
}

func createRun(ctx context.Context, run *Run) error {
	return model.Create(ctx, run)
}

// afterRestore clears what the restored database says is still running: a backup always records
// its own run, and holds its lock, while pg_dump copies the database.
func afterRestore(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "backup_runs"); err != nil || !exists {
		return err
	}

	_, err := model.Query[Run]().WhereEq("status", Running).Update(ctx, db.Values{
		"status":      Failed,
		"error":       "Copied mid-run into a backup that was later restored.",
		"finished_at": date.Now(ctx),
	})
	if err != nil {
		return err
	}

	return cache.ForceReleaseLock(ctx, lockName)
}

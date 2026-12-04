package updates

import (
	"context"
	"flag"
	"fmt"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"tradehall/core/settings"
)

// The container entrypoint runs migrate:safely before serving and migrate:wait before the queue
// worker and scheduler, so several replicas can start together and none of them runs new code
// against an old schema.

const versionKey = "system.version"

// MinUpgradeFrom is the oldest version this build can migrate from. A release that drops a step
// older installs rely on raises it, and its notes name the release to update through first.
const MinUpgradeFrom = "0.1.0"

type migrateSafely struct {
	updates *Updates
}

func (*migrateSafely) Name() string { return "migrate:safely" }
func (*migrateSafely) Description() string {
	return "Run pending migrations, refusing databases too old for this build"
}

func (m *migrateSafely) Run(ctx context.Context, out *console.Console) error {
	current := Version

	previous, found, err := settings.Get[string](ctx, versionKey)
	if err == nil && found {
		if Newer(MinUpgradeFrom, previous) {
			return fmt.Errorf("this database was last migrated by Tradehall %s. Tradehall %s can only update from %s or later, so update to %s first",
				previous, current, MinUpgradeFrom, MinUpgradeFrom)
		}
		if Newer(previous, current) {
			out.Warn(fmt.Sprintf("This database was last migrated by Tradehall %s, which is newer than this build (%s). Starting anyway; roll forward again if anything misbehaves.", previous, current))
		}
	}

	migrations, err := m.updates.migrations()
	if err != nil {
		return err
	}

	// Migrate holds a PostgreSQL advisory lock for its whole run, so replicas take turns.
	ran, err := db.Migrator{
		DB:         db.From(ctx),
		Migrations: migrations,
		Starting:   func(name string) { out.Step("Migrating `" + name + "`...") },
	}.Migrate(ctx)
	if err != nil {
		return err
	}
	if ran > 0 {
		out.Successf("%d migration(s) ran.", ran)
	}

	return settings.Put(ctx, versionKey, current)
}

type migrateWait struct {
	updates *Updates
	timeout int
}

func (*migrateWait) Name() string { return "migrate:wait" }
func (*migrateWait) Description() string {
	return "Wait until every migration this build knows about has run"
}

func (m *migrateWait) Flags(flags *flag.FlagSet) {
	flags.IntVar(&m.timeout, "timeout", 600, "Give up after this many seconds")
}

func (m *migrateWait) Run(ctx context.Context, out *console.Console) error {
	deadline := date.Now(ctx).Add(time.Duration(m.timeout) * time.Second)
	saidWaiting := false

	for {
		pending, err := m.pending(ctx)
		switch {
		case err == nil && pending == 0:
			return nil
		case saidWaiting:
		case err != nil:
			out.Info("Waiting for the database: " + err.Error())
			saidWaiting = true
		default:
			out.Info(fmt.Sprintf("Waiting for %d migration(s) to run first...", pending))
			saidWaiting = true
		}

		if date.Now(ctx).After(deadline) {
			return fmt.Errorf("migrations still pending after %d seconds; is the app container running?", m.timeout)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func (m *migrateWait) pending(ctx context.Context) (int, error) {
	migrations, err := m.updates.migrations()
	if err != nil {
		return 0, err
	}

	statuses, err := db.Migrator{DB: db.From(ctx), Migrations: migrations}.Status(ctx)
	if err != nil {
		return 0, err
	}

	pending := 0
	for _, status := range statuses {
		if status.Registered && status.Batch == 0 {
			pending++
		}
	}

	return pending, nil
}

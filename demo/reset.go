package demo

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"go.laravel.com/console"
	"go.laravel.com/db"

	"tradehall/core/files"
	"tradehall/database/seeders"
)

type resetCommand struct{ demo *Demo }

func (*resetCommand) Name() string { return "demo:reset" }
func (*resetCommand) Description() string {
	return "Start the demo over: fresh database, demo data, no uploads"
}

func (c *resetCommand) Run(ctx context.Context, out *console.Console) error {
	out.Step("Resetting the demo...")
	if err := c.demo.Reset(ctx); err != nil {
		return err
	}
	out.Success("The demo has started over.")

	return nil
}

// Reset drops every table, runs every migration, seeds the demo data, and deletes every upload.
// Pages answer "resetting" while it runs.
func (d *Demo) Reset(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Dir(resettingMarker), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(resettingMarker, nil, 0o644); err != nil {
		return err
	}
	defer os.Remove(resettingMarker)

	migrations, err := d.migrations()
	if err != nil {
		return err
	}
	if _, err := (db.Migrator{DB: db.From(ctx), Migrations: migrations}).Fresh(ctx); err != nil {
		return err
	}
	for _, seeder := range seeders.All {
		if err := seeder.Run(ctx); err != nil {
			return err
		}
	}

	return deleteUploads(ctx)
}

func deleteUploads(ctx context.Context) error {
	disk, err := files.Uploads(ctx)
	if err != nil {
		return err
	}

	var paths []string
	for p, err := range disk.AllFiles(ctx, "") {
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			return err
		}
		paths = append(paths, p)
	}
	for _, p := range paths {
		if err := disk.Delete(ctx, p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	return nil
}

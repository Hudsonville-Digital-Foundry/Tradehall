package commands

import (
	"context"

	"go.laravel.com/schedule"
)

// Schedule holds the shell's own scheduled tasks. Modules and the updates package schedule theirs.
func Schedule(ctx context.Context, s *schedule.Schedule) {}

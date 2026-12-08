package bootstrap

import (
	"context"
	"log/slog"
	"time"

	"github.com/getsentry/sentry-go"

	"go.laravel.com/config"
	"go.laravel.com/log"
	"go.laravel.com/web"

	"tradehall/updates"
)

// browserErrorTracking is what app.html hands the frontend so it reports its own errors to the
// same project. Empty unless SENTRY_DSN is set.
type browserErrorTracking struct {
	DSN         string
	Environment string
	Release     string
}

var browserErrors browserErrorTracking

// startErrorTracking sends server errors to a Sentry-compatible tracker (Sentry, Bugsink,
// GlitchTip) when SENTRY_DSN is set. With it unset, Tradehall sends nothing anywhere.
// It runs from LogHandler because Laravel builds the logger first, before anything can fail.
func startErrorTracking(next slog.Handler, env *config.Env) (slog.Handler, error) {
	dsn := env.String("SENTRY_DSN", "")
	if dsn == "" {
		return next, nil
	}

	// Sync, so an error is sent before a deploy stops the process that hit it.
	transport := sentry.NewHTTPSyncTransport()
	transport.Timeout = 3 * time.Second

	environment := env.String("SENTRY_ENVIRONMENT", env.String("APP_ENV", "production"))
	release := "tradehall@" + updates.Version
	err := sentry.Init(sentry.ClientOptions{
		Dsn:         dsn,
		Environment: environment,
		Release:     release,
		Transport:   transport,
	})
	if err != nil {
		return nil, err
	}

	if env.Bool("SENTRY_BROWSER", true) {
		browserErrors = browserErrorTracking{DSN: dsn, Environment: environment, Release: release}
	}

	return next, nil
}

// reportError opens an issue for each server error a request, job, scheduled task, or command
// fails with. Laravel has already logged it. Without SENTRY_DSN, Sentry's client drops it.
func reportError(ctx context.Context, err error) {
	sentry.WithScope(func(scope *sentry.Scope) {
		if r, ok := ctx.(*web.Request); ok {
			scope.SetTag("method", r.Method)
			if route := r.Route(); route.URI != "" {
				scope.SetTag("route", route.URI)
			}
		}
		if id := web.RequestID(ctx); id != "" {
			scope.SetTag("request_id", id)
		}
		for _, attr := range log.Attrs(ctx) {
			scope.SetTag(attr.Key, attr.Value.String())
		}

		sentry.CaptureException(err)
	})
}

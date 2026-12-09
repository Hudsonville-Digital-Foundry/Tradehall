package bootstrap

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/getsentry/sentry-go"

	"go.laravel.com/config"
)

func TestErrorTrackingIsOffWithoutADSN(t *testing.T) {
	browserErrors = browserErrorTracking{}
	next := slog.DiscardHandler

	handler, err := startErrorTracking(next, config.NewEnv(map[string]string{}))
	if err != nil {
		t.Fatal(err)
	}
	if handler != next {
		t.Error("the log handler changed with no SENTRY_DSN")
	}
	if client := sentry.CurrentHub().Client(); client != nil && client.Options().Dsn != "" {
		t.Error("a Sentry client started with no SENTRY_DSN")
	}
	if browserErrors.DSN != "" {
		t.Error("the browser got a DSN with no SENTRY_DSN")
	}

	reportError(t.Context(), errors.New("nowhere to send"))
}

func TestErrorTrackingStartsWithADSN(t *testing.T) {
	t.Cleanup(func() {
		sentry.CurrentHub().BindClient(nil)
		browserErrors = browserErrorTracking{}
	})

	env := config.NewEnv(map[string]string{
		"SENTRY_DSN": "https://key@errors.example.test/1",
		"APP_ENV":    "staging",
	})
	if _, err := startErrorTracking(slog.DiscardHandler, env); err != nil {
		t.Fatal(err)
	}

	if client := sentry.CurrentHub().Client(); client == nil || client.Options().Dsn == "" {
		t.Fatal("no Sentry client started")
	}
	want := browserErrorTracking{DSN: "https://key@errors.example.test/1", Environment: "staging", Release: browserErrors.Release}
	if browserErrors != want || browserErrors.Release == "" {
		t.Errorf("browser settings = %+v", browserErrors)
	}
}

func TestErrorTrackingCanLeaveTheBrowserOut(t *testing.T) {
	t.Cleanup(func() {
		sentry.CurrentHub().BindClient(nil)
		browserErrors = browserErrorTracking{}
	})

	env := config.NewEnv(map[string]string{"SENTRY_DSN": "https://key@errors.example.test/1", "SENTRY_BROWSER": "false"})
	if _, err := startErrorTracking(slog.DiscardHandler, env); err != nil {
		t.Fatal(err)
	}
	if browserErrors.DSN != "" {
		t.Error("the browser got a DSN with SENTRY_BROWSER=false")
	}
}

func TestAnInvalidDSNStopsStartup(t *testing.T) {
	t.Cleanup(func() { sentry.CurrentHub().BindClient(nil) })

	env := config.NewEnv(map[string]string{"SENTRY_DSN": "not a dsn"})
	if _, err := startErrorTracking(slog.DiscardHandler, env); err == nil {
		t.Error("an invalid SENTRY_DSN was accepted")
	}
}

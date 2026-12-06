package bootstrap_test

import (
	"os"
	"strings"
	"testing"

	"go.laravel.com/crypt"

	"tradehall/bootstrap"
)

func TestHostedAppKeyAcceptsAGeneratedSecret(t *testing.T) {
	t.Setenv("APP_KEY", "N2d8sKq0vX3pY7rT1wZ5mB9cF4hJ6lA2eG8iU0oR3tY=")
	bootstrap.HostedAppKey()

	if _, err := crypt.New(appKey(t), crypt.AES256CBC); err != nil {
		t.Fatalf("the derived key doesn't work: %v", err)
	}
}

func TestHostedAppKeyLeavesFrameworkKeysAlone(t *testing.T) {
	for _, key := range []string{crypt.GenerateKey(crypt.AES256CBC), "abcdefghijklmnopqrstuvwxyz012345", ""} {
		t.Setenv("APP_KEY", key)
		bootstrap.HostedAppKey()

		if got := appKey(t); got != key {
			t.Errorf("APP_KEY %q became %q", key, got)
		}
	}
}

func TestHostedAppKeyIsStable(t *testing.T) {
	secret := strings.Repeat("s3cret", 10)
	t.Setenv("APP_KEY", secret)
	bootstrap.HostedAppKey()
	first := appKey(t)

	t.Setenv("APP_KEY", secret)
	bootstrap.HostedAppKey()
	if second := appKey(t); first != second {
		t.Errorf("the same secret gave %q and then %q", first, second)
	}
}

func appKey(t *testing.T) string {
	t.Helper()
	return os.Getenv("APP_KEY")
}

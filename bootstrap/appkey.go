package bootstrap

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
	"strings"
)

// HostedAppKey turns a long random APP_KEY that isn't in the framework's format into a valid
// AES-256 key, so hosting templates can fill APP_KEY with their own secret generators (Render's
// generateValue, Railway's secret(), Coolify's and Dokploy's magic variables), none of which
// produce a "base64:" key of exactly 32 bytes. Keys in the framework's format pass through.
func HostedAppKey() {
	key := os.Getenv("APP_KEY")
	if key == "" || strings.HasPrefix(key, "base64:") || len(key) <= 32 {
		return
	}
	if cipher := os.Getenv("APP_CIPHER"); cipher != "" && !strings.HasPrefix(cipher, "AES-256") {
		return
	}

	sum := sha256.Sum256([]byte(key))
	os.Setenv("APP_KEY", "base64:"+base64.StdEncoding.EncodeToString(sum[:]))
}

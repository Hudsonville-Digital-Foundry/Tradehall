// Package twofactor adds time-based one-time passwords (RFC 6238) with recovery codes to sign-in,
// and lets a role require them.
package twofactor

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	period = 30
	digits = 6
	// drift is how many periods either side of now a code is still accepted, for phone clocks
	// that run a little fast or slow.
	drift = 1
)

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret is a random 160-bit key, base32 encoded as authenticator apps expect.
func NewSecret() string {
	key := make([]byte, 20)
	rand.Read(key)

	return encoding.EncodeToString(key)
}

// step is the period a moment falls in.
func step(at time.Time) int64 {
	return at.Unix() / period
}

// code is the HOTP value of the secret at a step.
func code(secret string, counter int64) (string, error) {
	key, err := encoding.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", err
	}

	var message [8]byte
	binary.BigEndian.PutUint64(message[:], uint64(counter))
	mac := hmac.New(sha1.New, key)
	mac.Write(message[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff

	return fmt.Sprintf("%0*d", digits, value%1_000_000), nil
}

// match finds the step whose code is the one given, within the allowed drift, skipping any step
// at or before after so a code can't be used twice.
func match(secret, given string, at time.Time, after int64) (int64, bool) {
	given = strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, given)
	if len(given) != digits {
		return 0, false
	}

	now := step(at)
	for counter := now - drift; counter <= now+drift; counter++ {
		if counter <= after {
			continue
		}
		want, err := code(secret, counter)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(given)) == 1 {
			return counter, true
		}
	}

	return 0, false
}

// URI is the otpauth:// link an authenticator app reads from the QR code.
func URI(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	query := url.Values{
		"secret":    {secret},
		"issuer":    {issuer},
		"algorithm": {"SHA1"},
		"digits":    {fmt.Sprint(digits)},
		"period":    {fmt.Sprint(period)},
	}

	return "otpauth://totp/" + label + "?" + query.Encode()
}

// Code is the code an authenticator app shows for the secret at a moment.
func Code(secret string, at time.Time) (string, error) {
	return code(secret, step(at))
}

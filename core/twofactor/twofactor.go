package twofactor

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
)

const recoveryCodeCount = 8

// Required reports whether the user's role makes two-factor mandatory.
func Required(ctx context.Context, user *models.User) (bool, error) {
	if user.RoleID == nil {
		return false, nil
	}

	return model.Query[models.Role]().WhereEq("id", *user.RoleID).WhereEq("requires_two_factor", true).Exists(ctx)
}

// Begin gives the user a new authenticator key to scan. Two-factor isn't on until Confirm sees a
// code from it, so an abandoned setup changes nothing about how they sign in.
func Begin(ctx context.Context, user *models.User) (string, error) {
	secret := NewSecret()

	return secret, model.Update(ctx, user, db.Values{
		"two_factor_secret":         secret,
		"two_factor_recovery_codes": nil,
		"two_factor_confirmed_at":   nil,
		"two_factor_last_step":      nil,
	})
}

// Confirm turns two-factor on once the user proves their app shows the right code, and returns
// their recovery codes. It returns false for a wrong code.
func Confirm(ctx context.Context, user *models.User, given string) ([]string, bool, error) {
	if user.TwoFactorSecret == nil || user.TwoFactorConfirmedAt != nil {
		return nil, false, nil
	}

	counter, ok := match(user.TwoFactorSecret.Value, given, date.Now(ctx), -1)
	if !ok {
		return nil, false, nil
	}

	codes := newRecoveryCodes()

	return codes, true, model.Update(ctx, user, db.Values{
		"two_factor_recovery_codes": codes,
		"two_factor_confirmed_at":   date.Now(ctx),
		"two_factor_last_step":      counter,
	})
}

// Method says how a sign-in passed the second step.
type Method int

const (
	Failed Method = iota
	AuthenticatorCode
	RecoveryCode
)

// Verify checks a code from the authenticator app, or else a recovery code, which then can't be
// used again.
func Verify(ctx context.Context, user *models.User, given string) (Method, error) {
	if !user.HasTwoFactor() {
		return Failed, nil
	}

	last := int64(-1)
	if user.TwoFactorLastStep != nil {
		last = *user.TwoFactorLastStep
	}
	if counter, ok := match(user.TwoFactorSecret.Value, given, date.Now(ctx), last); ok {
		// Only one request can move the step past this code, so a code stolen in flight can't be
		// replayed alongside the real sign-in.
		claimed, err := model.Query[models.User]().
			WhereEq("id", user.ID).
			WhereGroup(func(q *model.Builder[models.User]) *model.Builder[models.User] {
				return q.WhereNull("two_factor_last_step").OrWhere("two_factor_last_step", "<", counter)
			}).
			Update(ctx, db.Values{"two_factor_last_step": counter})
		if err != nil || claimed == 0 {
			return Failed, err
		}

		return AuthenticatorCode, nil
	}

	if user.TwoFactorRecoveryCodes == nil {
		return Failed, nil
	}
	codes := user.TwoFactorRecoveryCodes.Value
	given = normalize(given)
	index := slices.IndexFunc(codes, func(code string) bool {
		return subtle.ConstantTimeCompare([]byte(normalize(code)), []byte(given)) == 1
	})
	if index < 0 {
		return Failed, nil
	}

	remaining := slices.Delete(slices.Clone(codes), index, index+1)

	return RecoveryCode, model.Update(ctx, user, db.Values{"two_factor_recovery_codes": remaining})
}

// RemainingRecoveryCodes counts the recovery codes the user hasn't used.
func RemainingRecoveryCodes(user *models.User) int {
	if user.TwoFactorRecoveryCodes == nil {
		return 0
	}

	return len(user.TwoFactorRecoveryCodes.Value)
}

// RegenerateRecoveryCodes replaces every recovery code, used or not.
func RegenerateRecoveryCodes(ctx context.Context, user *models.User) ([]string, error) {
	codes := newRecoveryCodes()

	return codes, model.Update(ctx, user, db.Values{"two_factor_recovery_codes": codes})
}

// Disable turns two-factor off and forgets the key and codes.
func Disable(ctx context.Context, user *models.User) error {
	return model.Update(ctx, user, db.Values{
		"two_factor_secret":         nil,
		"two_factor_recovery_codes": nil,
		"two_factor_confirmed_at":   nil,
		"two_factor_last_step":      nil,
	})
}

// recoveryAlphabet leaves out letters and digits people confuse when they type a code from paper.
const recoveryAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

func newRecoveryCodes() []string {
	codes := make([]string, recoveryCodeCount)
	for i := range codes {
		codes[i] = randomText(5) + "-" + randomText(5)
	}

	return codes
}

func randomText(length int) string {
	out := make([]byte, 0, length)
	buf := make([]byte, 1)
	limit := byte(256 - 256%len(recoveryAlphabet))
	for len(out) < length {
		rand.Read(buf)
		if buf[0] < limit {
			out = append(out, recoveryAlphabet[int(buf[0])%len(recoveryAlphabet)])
		}
	}

	return string(out)
}

func normalize(code string) string {
	return strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(code)))
}

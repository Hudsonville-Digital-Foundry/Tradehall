package twofactor

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"tradehall/core/models"
)

const (
	challengeKey = "two_factor.challenge"
	// challengeLifetime is how long someone has to enter a code after their password.
	challengeLifetime = 5 * time.Minute
)

// Challenge is a sign-in that passed the password and waits for a code.
type Challenge struct {
	UserID    int64 `json:"user_id"`
	Remember  bool  `json:"remember"`
	ExpiresAt int64 `json:"expires_at"`
}

// StartChallenge holds a sign-in at the second step. The user isn't signed in until
// CompleteChallenge.
func StartChallenge(r *web.Request, user *models.User, remember bool) {
	r.Session().Put(challengeKey, Challenge{
		UserID:    user.ID,
		Remember:  remember,
		ExpiresAt: date.Now(r).Add(challengeLifetime).Unix(),
	})
}

// PendingChallenge returns the sign-in waiting for a code, if one is and it hasn't expired.
func PendingChallenge(r *web.Request) (Challenge, bool) {
	challenge, ok := r.Session().Value[Challenge](challengeKey)
	if !ok || date.Now(r).Unix() > challenge.ExpiresAt {
		return Challenge{}, false
	}

	return challenge, true
}

// ForgetChallenge ends the waiting sign-in, after it succeeds or is abandoned.
func ForgetChallenge(r *web.Request) {
	r.Session().Forget(challengeKey)
}

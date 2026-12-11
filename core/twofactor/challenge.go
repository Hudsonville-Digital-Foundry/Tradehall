package twofactor

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"tradehall/core/models"
)

const (
	challengeKey = "two_factor.challenge"
	deliveryKey  = "two_factor.delivery"
	providerKey  = "two_factor.by_provider"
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
	r.Session().Forget(deliveryKey)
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
	r.Session().Forget(deliveryKey)
}

// RememberDelivery notes where the waiting sign-in's code went, so showing the page again doesn't
// send another.
func RememberDelivery(r *web.Request, delivery Delivery) {
	r.Session().Put(deliveryKey, delivery)
}

// ChallengeDelivery is where the waiting sign-in's code went, if one was sent.
func ChallengeDelivery(r *web.Request) (Delivery, bool) {
	return r.Session().Value[Delivery](deliveryKey)
}

// MarkProviderVerified notes that this session signed in through a single sign-on provider trusted
// to ask for a second factor itself, so Enforce doesn't send the user to set up Tradehall's.
func MarkProviderVerified(r *web.Request) {
	r.Session().Put(providerKey, true)
}

// ProviderVerified says the session's sign-in passed a trusted provider's second factor.
func ProviderVerified(r *web.Request) bool {
	verified, _ := r.Session().Value[bool](providerKey)

	return verified
}

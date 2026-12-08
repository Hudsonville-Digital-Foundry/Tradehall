package twofactor

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/rate"

	"tradehall/core"
	"tradehall/core/branding"
	"tradehall/core/models"
)

const (
	codeLifetime = 10 * time.Minute
	// codeTries is how many wrong guesses a code survives. With six digits that leaves a guesser
	// one chance in 200,000.
	codeTries = 5
)

// Every code send counts against both limits, so a sign-in page left open can't run up a texting
// bill or flood someone's phone.
var (
	sendSpacing = rate.Per(1, 30*time.Second)
	sendHourly  = rate.PerHour(6)
)

// Delivery says where a sign-in code went, for the page that asks for it.
type Delivery struct {
	ByEmail bool   `json:"by_email"`
	To      string `json:"to"`
	// Reason says why a code meant for a phone went by email.
	Reason string `json:"reason,omitempty"`
}

// CanText says whether the user may choose texted codes: client contacts only, and only while a
// module can send texts. Staff keep the authenticator app.
func CanText(ctx context.Context, user *models.User) (bool, error) {
	if user.IsStaff() {
		return false, nil
	}
	texter := core.RegistryFrom(ctx).Texter()
	if texter == nil {
		return false, nil
	}

	return texter.CanText(ctx)
}

// BeginText starts setup with codes texted to phone, and sends the first one. Two-factor isn't
// on until ConfirmText sees it.
func BeginText(ctx context.Context, user *models.User, phone string) (Delivery, error) {
	values := db.Values{
		"two_factor_method":         models.TwoFactorByText,
		"two_factor_phone":          phone,
		"two_factor_secret":         nil,
		"two_factor_recovery_codes": nil,
		"two_factor_confirmed_at":   nil,
		"two_factor_last_step":      nil,
	}
	// A code sent to another number mustn't confirm this one. One sent to this number stays good,
	// so asking again too soon still leaves a code to enter.
	if user.TwoFactorPhone == nil || *user.TwoFactorPhone != phone {
		values["two_factor_code"] = nil
		values["two_factor_code_expires_at"] = nil
		values["two_factor_code_attempts"] = 0
	}
	if err := model.Update(ctx, user, values); err != nil {
		return Delivery{}, err
	}

	return SendCode(ctx, user)
}

// SendCode texts the user a new sign-in code, or emails it when their phone can't be texted. It
// returns a *rate.TooManyAttemptsError when codes went out too recently.
func SendCode(ctx context.Context, user *models.User) (Delivery, error) {
	if !user.TwoFactorByText() || user.TwoFactorPhone == nil {
		return Delivery{}, errors.New("twofactor: user doesn't get codes by text")
	}
	if _, err := rate.Attempt(ctx, "two-factor-send:"+strconv.FormatInt(user.ID, 10), sendSpacing, sendHourly); err != nil {
		return Delivery{}, err
	}

	code := newCode()
	err := model.Update(ctx, user, db.Values{
		"two_factor_code":            code,
		"two_factor_code_expires_at": date.Now(ctx).Add(codeLifetime),
		"two_factor_code_attempts":   0,
	})
	if err != nil {
		return Delivery{}, err
	}
	brand, err := branding.Current(ctx)
	if err != nil {
		return Delivery{}, err
	}

	phone := *user.TwoFactorPhone
	reason := "We couldn't text " + MaskPhone(phone) + ", so we emailed the code."
	if texter := core.RegistryFrom(ctx).Texter(); texter != nil {
		err := texter.TextNow(ctx, phone, fmt.Sprintf("Your %s code is %s. Do not share this code.", brand.Name, code))
		switch {
		case err == nil:
			return Delivery{To: MaskPhone(phone)}, nil
		case errors.Is(err, core.ErrOptedOut):
			reason = MaskPhone(phone) + " replied STOP to our texts, so we emailed the code. Text START to us to get codes by text again."
		case !errors.Is(err, core.ErrCantText):
			slog.WarnContext(ctx, "texting a sign-in code failed, emailing it", "user", user.ID, "error", err)
		}
	}

	err = mail.To(mail.Address{Name: user.Name, Email: user.Email}).Send(ctx, mail.Message{
		Subject: "Your " + brand.Name + " sign-in code",
		Text: fmt.Sprintf("Your %s sign-in code is %s. It works for %d minutes. Do not share this code.\n\n"+
			"If you didn't just try to sign in, change your password.", brand.Name, code, int(codeLifetime.Minutes())),
	})
	if err != nil {
		return Delivery{}, err
	}

	return Delivery{ByEmail: true, To: maskEmail(user.Email), Reason: reason}, nil
}

// checkCode spends the user's current code if given matches it. A wrong guess uses up one of the
// code's tries.
func checkCode(ctx context.Context, user *models.User, given string) (bool, error) {
	if user.TwoFactorCode == nil || user.TwoFactorCodeExpiresAt == nil ||
		date.Now(ctx).After(*user.TwoFactorCodeExpiresAt) || user.TwoFactorCodeAttempts >= codeTries {
		return false, nil
	}

	given = strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(given))
	if subtle.ConstantTimeCompare([]byte(given), []byte(user.TwoFactorCode.Value)) != 1 {
		_, err := model.Query[models.User]().WhereEq("id", user.ID).Increment(ctx, "two_factor_code_attempts", 1)
		return false, err
	}

	// Only one request can clear the code, so it signs in once however many times it's sent.
	claimed, err := model.Query[models.User]().
		WhereEq("id", user.ID).
		WhereNotNull("two_factor_code").
		Update(ctx, db.Values{"two_factor_code": nil, "two_factor_code_expires_at": nil, "two_factor_code_attempts": 0})

	return claimed == 1, err
}

// Wait says when another code can go out, such as "in 25 seconds" or "in about 40 minutes".
func Wait(tooMany *rate.TooManyAttemptsError) string {
	seconds := int((tooMany.RetryAfter + time.Second - 1) / time.Second)
	if seconds <= 90 {
		return fmt.Sprintf("in %d seconds", max(seconds, 1))
	}

	return fmt.Sprintf("in about %d minutes", (seconds+59)/60)
}

func newCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}

	return fmt.Sprintf("%06d", n.Int64())
}

// MaskPhone shows only a number's last four digits, such as (•••) •••-0123.
func MaskPhone(phone string) string {
	if len(phone) < 4 {
		return phone
	}

	return "(•••) •••-" + phone[len(phone)-4:]
}

func maskEmail(email string) string {
	local, domain, ok := strings.Cut(email, "@")
	if !ok || local == "" {
		return email
	}

	return local[:1] + "•••@" + domain
}

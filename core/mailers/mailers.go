// Package mailers adds the mailers Laravel for Go doesn't ship: SMTP, for any mail server or
// provider (SendGrid, Postmark, Mailgun, Amazon SES, Microsoft 365, Google Workspace, your own),
// and SendGrid's HTTP API, for hosts that block outgoing SMTP ports.
//
// The environment picks a mailer with MAIL_MAILER, as for the framework's own mailers. When
// MAIL_MAILER is empty or log, Settings > Email picks it instead, through the settings mailer
// this package registers, which reads the saved settings on every send.
//
// Every email these mailers send is kept for Settings > Sent email. In a demo
// (TRADEHALL_DEMO=true) they hold every email: it's logged and kept, and never delivered.
package mailers

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/mail"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"

	"tradehall/core/settings"
)

// Mailer names.
const (
	Log      = "log"
	SMTP     = "smtp"
	SendGrid = "sendgrid"
	// FromSettings is the default mailer when MAIL_MAILER is empty or log: it sends through
	// whatever Settings > Email saved, and logs emails until something is saved.
	FromSettings = "settings"
)

const settingsKey = "mail.delivery"

// Settings is how Tradehall sends email.
type Settings struct {
	// Mailer is log, smtp, or sendgrid when the settings page chooses, or MAIL_MAILER when the
	// environment does.
	Mailer      string       `json:"mailer"`
	SMTP        SMTPSettings `json:"smtp"`
	SendGridKey string       `json:"-"`
	FromAddress string       `json:"from_address"`
	FromName    string       `json:"from_name"`

	// HasPassword and HasSendGridKey are true when a secret is saved, without revealing it.
	HasPassword    bool `json:"has_password"`
	HasSendGridKey bool `json:"has_sendgrid_key"`
	// FromEnv is true when MAIL_MAILER chooses the mailer, so the settings page can't change it.
	FromEnv bool `json:"from_env"`
}

// Transport returns the transport these settings send through.
func (s Settings) Transport() mail.Transport {
	switch s.Mailer {
	case SMTP:
		return &SMTPTransport{Settings: s.SMTP}
	case SendGrid:
		return &SendGridTransport{Key: s.SendGridKey}
	default:
		return mail.LogTransport{}
	}
}

// Send sends email through these settings' transport, keeping it for Sent email, and holds it
// in a demo.
func (s Settings) Send(ctx context.Context, email *mail.Email) error {
	return deliver(ctx, s.Mailer, s.Transport(), email)
}

// Check connects and signs in without sending anything, so a typo is caught before it's saved.
func (s Settings) Check(ctx context.Context) error {
	switch s.Mailer {
	case SMTP:
		return (&SMTPTransport{Settings: s.SMTP}).Check(ctx)
	case SendGrid:
		return (&SendGridTransport{Key: s.SendGridKey}).Check(ctx)
	default:
		return nil
	}
}

// stored is what the settings page saves. Secrets are encrypted with APP_KEY.
type stored struct {
	Mailer      string       `json:"mailer"`
	SMTP        SMTPSettings `json:"smtp"`
	Password    string       `json:"password"`
	SendGridKey string       `json:"sendgrid_key"`
	FromAddress string       `json:"from_address"`
	FromName    string       `json:"from_name"`
}

// Mailers is the package that registers the smtp, sendgrid, and settings mailers.
type Mailers struct {
	mailer string
	smtp   SMTPSettings
	hold   bool
	// eventsKey verifies SendGrid's event webhook (SENDGRID_WEBHOOK_PUBLIC_KEY).
	eventsKey string
}

func New() *Mailers { return &Mailers{} }

func (m *Mailers) Register(app *laravel.Registrar) error {
	env := app.Env()
	m.mailer = strings.ToLower(env.String("MAIL_MAILER", ""))
	// Read here rather than set by the demo package, so a demo holds email even if that package
	// is ever left out of the build.
	m.hold = env.Bool("TRADEHALL_DEMO", false)

	smtp := SMTPFromEnv(env)
	m.smtp = smtp
	if err := smtp.Encryption.check("MAIL_SMTP_ENCRYPTION"); err != nil {
		return err
	}
	key := env.String("SENDGRID_API_KEY", "")
	m.eventsKey = env.String("SENDGRID_WEBHOOK_PUBLIC_KEY", "")
	if m.eventsKey != "" {
		if _, err := ParsePublicKey(m.eventsKey); err != nil {
			return errors.New("mailers: SENDGRID_WEBHOOK_PUBLIC_KEY: " + err.Error())
		}
	}
	switch {
	case m.mailer == SMTP && smtp.Host == "":
		return errors.New("mailers: MAIL_MAILER is smtp, but MAIL_SMTP_HOST isn't set")
	case m.mailer == SendGrid && key == "":
		return errors.New("mailers: MAIL_MAILER is sendgrid, but SENDGRID_API_KEY isn't set")
	}

	app.Mailer(SMTP, recorded{SMTP, &SMTPTransport{Settings: smtp}})
	app.Mailer(SendGrid, recorded{SendGrid, &SendGridTransport{Key: key}})
	app.Mailer(FromSettings, settingsTransport{})
	app.Services(m)
	app.Bare(func(route *routing.Router, _ *config.Config) {
		route.Post(EventsPath, storeEvents)
	})
	app.Commands(&pruneCommand{})
	app.Schedule(func(ctx context.Context, s *schedule.Schedule) {
		s.Command("mail:prune-sent").DailyAt("04:30").WithoutOverlapping()
	})

	return nil
}

// SMTPFromEnv reads the MAIL_SMTP_* variables.
func SMTPFromEnv(env *config.Env) SMTPSettings {
	return SMTPSettings{
		Host:       env.String("MAIL_SMTP_HOST", ""),
		Port:       env.Int("MAIL_SMTP_PORT", 0),
		Username:   env.String("MAIL_SMTP_USERNAME", ""),
		Password:   env.String("MAIL_SMTP_PASSWORD", ""),
		Encryption: Encryption(strings.ToLower(env.String("MAIL_SMTP_ENCRYPTION", ""))),
	}
}

// Configure makes the settings mailer the default when the environment doesn't choose one.
func Configure(cfg *config.Config, env *config.Env) {
	if mailer := strings.ToLower(env.String("MAIL_MAILER", "")); mailer == "" || mailer == Log {
		cfg.Mail.Mailer = FromSettings
	}
}

func services(ctx context.Context) *Mailers {
	return laravel.ServicesOf[*Mailers](ctx)
}

// Current returns the settings in effect: the environment's when MAIL_MAILER names a mailer,
// otherwise the settings page's.
func Current(ctx context.Context) (Settings, error) {
	cfg := config.From(ctx).Mail
	env := services(ctx)

	if env.mailer != "" && env.mailer != Log {
		smtp := env.smtp
		current := Settings{
			Mailer:      env.mailer,
			SMTP:        smtp,
			FromAddress: cfg.FromAddress,
			FromName:    cfg.FromName,
			HasPassword: smtp.Password != "",
			FromEnv:     true,
		}
		current.SMTP.Password = ""

		return current, nil
	}

	saved, _, err := settings.Get[stored](ctx, settingsKey)
	if err != nil {
		return Settings{}, err
	}

	current := Settings{
		Mailer:      cmp.Or(saved.Mailer, Log),
		SMTP:        saved.SMTP,
		FromAddress: cmp.Or(saved.FromAddress, cfg.FromAddress),
		FromName:    cmp.Or(saved.FromName, cfg.FromName),
	}
	if current.SMTP.Password, err = decrypt(ctx, saved.Password); err != nil {
		return Settings{}, fmt.Errorf("mailers: the saved SMTP password no longer decrypts (was APP_KEY changed?): %w", err)
	}
	if current.SendGridKey, err = decrypt(ctx, saved.SendGridKey); err != nil {
		return Settings{}, fmt.Errorf("mailers: the saved SendGrid key no longer decrypts (was APP_KEY changed?): %w", err)
	}
	current.HasPassword = current.SMTP.Password != ""
	current.HasSendGridKey = current.SendGridKey != ""

	return current, nil
}

// Save stores the settings page's settings, encrypting the password and API key.
func Save(ctx context.Context, s Settings) error {
	password, err := encrypt(ctx, s.SMTP.Password)
	if err != nil {
		return err
	}
	key, err := encrypt(ctx, s.SendGridKey)
	if err != nil {
		return err
	}
	s.SMTP.Password = ""

	return settings.Put(ctx, settingsKey, stored{
		Mailer:      s.Mailer,
		SMTP:        s.SMTP,
		Password:    password,
		SendGridKey: key,
		FromAddress: s.FromAddress,
		FromName:    s.FromName,
	})
}

func encrypt(ctx context.Context, secret string) (string, error) {
	if secret == "" {
		return "", nil
	}
	encrypter, err := crypt.From(ctx)
	if err != nil {
		return "", err
	}

	return encrypter.EncryptString(secret), nil
}

func decrypt(ctx context.Context, sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	encrypter, err := crypt.From(ctx)
	if err != nil {
		return "", err
	}

	return encrypter.DecryptString(sealed)
}

// TestEmail is a plain email to check delivery works, sent straight through the settings'
// transport so the settings page can try settings before saving them.
func TestEmail(s Settings, to mail.Address, business string) (*mail.Email, error) {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}

	return &mail.Email{
		ID:      hex.EncodeToString(id),
		From:    mail.Address{Name: s.FromName, Email: s.FromAddress},
		To:      []mail.Address{to},
		Subject: "Test email from " + business,
		Text: "This is a test email from " + business + "'s Tradehall.\n\n" +
			"If you're reading it, email works.\n",
	}, nil
}

// settingsTransport sends through the mailer Settings > Email saved.
type settingsTransport struct{}

func (settingsTransport) Send(ctx context.Context, email *mail.Email) error {
	current, err := Current(ctx)
	if err != nil {
		return err
	}

	// The framework fills in MAIL_FROM_ADDRESS when an email doesn't name a sender; the settings
	// page's sender replaces it.
	defaults := config.From(ctx).Mail
	if strings.EqualFold(email.From.Email, defaults.FromAddress) {
		email.From.Email = current.FromAddress
		if email.From.Name == defaults.FromName {
			email.From.Name = current.FromName
		}
	}

	return current.Send(ctx, email)
}

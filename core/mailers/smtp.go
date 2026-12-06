package mailers

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/mail"
)

// Encryption is how the SMTP connection is secured.
type Encryption string

const (
	// Auto uses TLS from the start on port 465, and STARTTLS elsewhere when the server offers it.
	Auto Encryption = ""
	// TLS connects over TLS from the start, usually on port 465.
	TLS Encryption = "tls"
	// StartTLS connects in plain text and upgrades with STARTTLS, failing when the server can't.
	// It's the usual choice on port 587.
	StartTLS Encryption = "starttls"
	// None never encrypts. Only for a relay on the same machine or private network.
	None Encryption = "none"
)

func (e Encryption) Valid() bool { return e == Auto || e == TLS || e == StartTLS || e == None }

func (e Encryption) check(variable string) error {
	if !e.Valid() {
		return fmt.Errorf("mailers: %s is %q; use tls, starttls, or none, or leave it empty", variable, string(e))
	}

	return nil
}

// SMTPSettings is how to reach an SMTP server. For SendGrid: host smtp.sendgrid.net, port 587,
// username apikey, and an API key as the password.
type SMTPSettings struct {
	Host string `json:"host"`
	// Port defaults to 465 with TLS and 587 otherwise.
	Port       int        `json:"port"`
	Username   string     `json:"username"`
	Password   string     `json:"-"`
	Encryption Encryption `json:"encryption"`
}

// PortOrDefault returns the port to connect to.
func (s SMTPSettings) PortOrDefault() int {
	switch {
	case s.Port != 0:
		return s.Port
	case s.Encryption == TLS:
		return 465
	default:
		return 587
	}
}

func (s SMTPSettings) implicitTLS() bool {
	return s.Encryption == TLS || (s.Encryption == Auto && s.PortOrDefault() == 465)
}

// SMTPTransport sends email to an SMTP server.
type SMTPTransport struct {
	Settings SMTPSettings
	// TLSConfig overrides how the server's certificate is checked, such as for tests. Nil
	// checks it against the system's roots.
	TLSConfig *tls.Config
}

const smtpTimeout = 2 * time.Minute

// Send delivers email over one connection. A refusal with a 5xx code is permanent, so a queued
// email isn't retried; anything else, such as a dropped connection or a 4xx, is retried.
func (t *SMTPTransport) Send(ctx context.Context, email *mail.Email) error {
	message, err := email.MIME(ctx)
	if err != nil {
		return err
	}

	client, stop, err := t.connect(ctx)
	if err != nil {
		return err
	}
	defer stop()
	defer client.Close()

	if err := client.Mail(email.From.Email); err != nil {
		return &smtpError{"the server refused the sender " + email.From.Email, err}
	}
	for _, list := range [][]mail.Address{email.To, email.CC, email.BCC} {
		for _, recipient := range list {
			if err := client.Rcpt(recipient.Email); err != nil {
				return &smtpError{"the server refused the recipient " + recipient.Email, err}
			}
		}
	}

	w, err := client.Data()
	if err != nil {
		return &smtpError{"the server refused the message", err}
	}
	if _, err := w.Write(message); err != nil {
		return &smtpError{"couldn't send the message", err}
	}
	if err := w.Close(); err != nil {
		return &smtpError{"the server refused the message", err}
	}

	// The server has taken the email, so a failed goodbye doesn't matter.
	_ = client.Quit()

	return nil
}

// Check connects, secures the connection, and signs in, without sending anything.
func (t *SMTPTransport) Check(ctx context.Context) error {
	client, stop, err := t.connect(ctx)
	if err != nil {
		return err
	}
	defer stop()
	defer client.Close()

	return client.Quit()
}

func (t *SMTPTransport) connect(ctx context.Context) (*smtp.Client, func() bool, error) {
	s := t.Settings
	if s.Host == "" {
		return nil, nil, errors.New("smtp: there's no server to send through: set MAIL_SMTP_HOST, or the host in Settings > Email")
	}
	if err := s.Encryption.check("the SMTP encryption"); err != nil {
		return nil, nil, err
	}

	address := net.JoinHostPort(s.Host, strconv.Itoa(s.PortOrDefault()))
	tlsConfig := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	if t.TLSConfig != nil {
		tlsConfig = t.TLSConfig.Clone()
		if tlsConfig.ServerName == "" {
			tlsConfig.ServerName = s.Host
		}
	}

	dialer := &net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	var err error
	if s.implicitTLS() {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsConfig}).DialContext(ctx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("smtp: couldn't connect to %s: %w", address, err)
	}
	_ = conn.SetDeadline(time.Now().Add(smtpTimeout))
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })

	client, err := t.greet(ctx, conn, tlsConfig)
	if err != nil {
		stop()
		_ = conn.Close()
		return nil, nil, err
	}

	return client, stop, nil
}

func (t *SMTPTransport) greet(ctx context.Context, conn net.Conn, tlsConfig *tls.Config) (*smtp.Client, error) {
	s := t.Settings

	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return nil, &smtpError{"the server didn't greet Tradehall", err}
	}
	if err := client.Hello(helloName(ctx)); err != nil {
		return nil, &smtpError{"the server refused Tradehall's hello", err}
	}

	if !s.implicitTLS() && s.Encryption != None {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsConfig); err != nil {
				return nil, &smtpError{"couldn't secure the connection with STARTTLS", err}
			}
		} else if s.Encryption == StartTLS {
			return nil, errors.New("smtp: the server doesn't offer STARTTLS, so the connection can't be secured")
		}
	}

	if s.Username != "" {
		auth, err := pickAuth(client, s)
		if err != nil {
			return nil, err
		}
		if err := client.Auth(auth); err != nil {
			return nil, &smtpError{"the server didn't accept the username and password", err}
		}
	}

	return client, nil
}

// pickAuth chooses PLAIN, then LOGIN (which Microsoft 365 needs), then CRAM-MD5. Each refuses to
// send a password over a connection that isn't encrypted, except to this machine.
func pickAuth(client *smtp.Client, s SMTPSettings) (smtp.Auth, error) {
	ok, offered := client.Extension("AUTH")
	if !ok {
		return nil, errors.New("smtp: the server doesn't ask for a login, so leave the username empty (or secure the connection, as many servers only offer login over TLS)")
	}
	mechanisms := strings.Fields(strings.ToUpper(offered))
	switch {
	case slices.Contains(mechanisms, "PLAIN"):
		return smtp.PlainAuth("", s.Username, s.Password, s.Host), nil
	case slices.Contains(mechanisms, "LOGIN"):
		return &loginAuth{username: s.Username, password: s.Password, host: s.Host}, nil
	case slices.Contains(mechanisms, "CRAM-MD5"):
		return smtp.CRAMMD5Auth(s.Username, s.Password), nil
	default:
		return nil, fmt.Errorf("smtp: the server only offers %s, which Tradehall doesn't support", offered)
	}
}

// loginAuth is the LOGIN mechanism, which net/smtp doesn't have.
type loginAuth struct {
	username, password, host string
}

func (a *loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS && !isLocal(server.Name) {
		return "", nil, errors.New("unencrypted connection")
	}
	if server.Name != a.host {
		return "", nil, errors.New("wrong host name")
	}

	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(challenge []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSpace(string(challenge))) {
	case "username:":
		return []byte(a.username), nil
	case "password:":
		return []byte(a.password), nil
	default:
		return nil, fmt.Errorf("unexpected LOGIN challenge %q", challenge)
	}
}

func isLocal(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// helloName is the name Tradehall gives in EHLO: APP_URL's host, which some servers check.
func helloName(ctx context.Context) string {
	if u, err := url.Parse(config.From(ctx).App.URL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}

	return "localhost"
}

// smtpError is a step the server refused or that failed.
type smtpError struct {
	step string
	err  error
}

func (e *smtpError) Error() string { return "smtp: " + e.step + ": " + e.err.Error() }

func (e *smtpError) Unwrap() error { return e.err }

// Permanent reports a 5xx reply, which retrying won't change, so the queue doesn't retry it.
func (e *smtpError) Permanent() bool {
	var reply *textproto.Error
	return errors.As(e.err, &reply) && reply.Code >= 500
}

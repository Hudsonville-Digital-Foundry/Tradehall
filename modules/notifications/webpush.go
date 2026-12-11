package notifications

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/httpclient"

	"tradehall/core/netguard"
	stored "tradehall/core/settings"
)

// vapidKey is where Tradehall keeps the key pair it signs pushes with (RFC 8292). Browsers tie a
// subscription to the public half, so it's made once and kept: a new key would end every
// subscription.
const vapidKey = "notifications.vapid"

type storedVAPID struct {
	// Private is the P-256 private key, raw and base64url encoded, then encrypted with APP_KEY.
	Private string `json:"private"`
}

var b64 = base64.RawURLEncoding

// pushHosts are the push services browsers hand out subscriptions on. A subscription is only a URL
// the browser gives us, so Tradehall refuses to post anywhere else.
var pushHosts = []string{
	"web.push.apple.com", ".push.apple.com",
	"fcm.googleapis.com", "android.googleapis.com",
	"updates.push.services.mozilla.com", ".push.services.mozilla.com",
	".notify.windows.com",
}

func allowedEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, allowed := range pushHosts {
		if host == allowed || (strings.HasPrefix(allowed, ".") && strings.HasSuffix(host, allowed)) {
			return true
		}
	}

	return false
}

// signingKey returns Tradehall's VAPID key, making and saving one the first time.
func signingKey(ctx context.Context) (*ecdsa.PrivateKey, error) {
	saved, ok, err := stored.Get[storedVAPID](ctx, vapidKey)
	if err != nil {
		return nil, err
	}
	if ok && saved.Private != "" {
		encoded, err := crypt.DecryptString(ctx, saved.Private)
		if err != nil {
			return nil, fmt.Errorf("the push key no longer decrypts (was APP_KEY changed?): %w", err)
		}
		raw, err := b64.DecodeString(encoded)
		if err != nil {
			return nil, err
		}

		return ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	raw, err := key.Bytes()
	if err != nil {
		return nil, err
	}
	encrypted, err := crypt.EncryptString(ctx, b64.EncodeToString(raw))
	if err != nil {
		return nil, err
	}
	if err := stored.Put(ctx, vapidKey, storedVAPID{Private: encrypted}); err != nil {
		return nil, err
	}

	return key, nil
}

// PublicKey is the VAPID public key browsers subscribe with, base64url encoded.
func PublicKey(ctx context.Context) (string, error) {
	key, err := signingKey(ctx)
	if err != nil {
		return "", err
	}
	public, err := key.PublicKey.Bytes()
	if err != nil {
		return "", err
	}

	return b64.EncodeToString(public), nil
}

// vapidHeader is the Authorization header for one push service: a short-lived ES256 token naming
// the service and who to contact.
func vapidHeader(now time.Time, key *ecdsa.PrivateKey, endpoint, subject string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	header, err := json.Marshal(map[string]string{"typ": "JWT", "alg": "ES256"})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{
		"aud": u.Scheme + "://" + u.Host,
		"exp": now.Add(12 * time.Hour).Unix(),
		"sub": subject,
	})
	if err != nil {
		return "", err
	}
	unsigned := b64.EncodeToString(header) + "." + b64.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	public, err := key.PublicKey.Bytes()
	if err != nil {
		return "", err
	}

	return "vapid t=" + unsigned + "." + b64.EncodeToString(signature) + ", k=" + b64.EncodeToString(public), nil
}

// encrypt seals a payload for one subscription with aes128gcm (RFC 8291 and RFC 8188).
func encrypt(payload []byte, p256dh, authSecret string) ([]byte, error) {
	browserKey, err := decodeKey(p256dh)
	if err != nil {
		return nil, fmt.Errorf("the device's key is broken: %w", err)
	}
	browserPublic, err := ecdh.P256().NewPublicKey(browserKey)
	if err != nil {
		return nil, fmt.Errorf("the device's key is broken: %w", err)
	}
	secret, err := decodeKey(authSecret)
	if err != nil || len(secret) != 16 {
		return nil, errors.New("the device's auth secret is broken")
	}

	local, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	shared, err := local.ECDH(browserPublic)
	if err != nil {
		return nil, err
	}
	localPublic := local.PublicKey().Bytes()

	info := append([]byte("WebPush: info\x00"), browserKey...)
	info = append(info, localPublic...)
	ikm, err := hkdf.Key(sha256.New, shared, secret, string(info), 32)
	if err != nil {
		return nil, err
	}

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	// One record: the payload, then the 0x02 delimiter that marks the last record.
	sealed := gcm.Seal(nil, nonce, append(payload, 0x02), nil)

	body := make([]byte, 0, 16+4+1+len(localPublic)+len(sealed))
	body = append(body, salt...)
	body = binary.BigEndian.AppendUint32(body, 4096)
	body = append(body, byte(len(localPublic)))
	body = append(body, localPublic...)

	return append(body, sealed...), nil
}

// decodeKey reads a browser key, which arrives base64url encoded, sometimes padded or in the
// standard alphabet.
func decodeKey(value string) ([]byte, error) {
	value = strings.TrimRight(strings.NewReplacer("+", "-", "/", "_").Replace(strings.TrimSpace(value)), "=")

	return b64.DecodeString(value)
}

// errGone is a push service saying the subscription no longer exists, so the device should go.
var errGone = errors.New("the device unsubscribed")

type pushMessage struct {
	Endpoint string
	P256dh   string
	Auth     string
	Payload  []byte
	Urgent   bool
	// Topic replaces an earlier push with the same topic that hasn't arrived yet.
	Topic string
}

// sendPush delivers one encrypted message to a push service.
func sendPush(ctx context.Context, key *ecdsa.PrivateKey, subject string, message pushMessage) error {
	if !allowedEndpoint(message.Endpoint) {
		return fmt.Errorf("%w: it isn't on a known push service", errGone)
	}
	body, err := encrypt(message.Payload, message.P256dh, message.Auth)
	if err != nil {
		return fmt.Errorf("%w: %w", errGone, err)
	}
	authorization, err := vapidHeader(date.Now(ctx), key, message.Endpoint, subject)
	if err != nil {
		return err
	}

	urgency := "normal"
	if message.Urgent {
		urgency = "high"
	}
	headers := map[string]string{
		"Authorization":    authorization,
		"Content-Encoding": "aes128gcm",
		"TTL":              strconv.Itoa(int((24 * time.Hour).Seconds())),
		"Urgency":          urgency,
	}
	if message.Topic != "" {
		headers["Topic"] = message.Topic
	}

	response, err := httpclient.Headers(headers).
		Body(body, "application/octet-stream").
		Timeout(15*time.Second).
		Transport(netguard.Shared()).
		Post(ctx, message.Endpoint)
	if err != nil {
		return fmt.Errorf("couldn't reach the push service: %w", err)
	}

	switch {
	case response.Status == http.StatusNotFound || response.Status == http.StatusGone:
		return errGone
	case response.Status >= 200 && response.Status < 300:
		return nil
	default:
		return fmt.Errorf("the push service answered HTTP %d: %s", response.Status, strings.TrimSpace(firstLine(response.Body)))
	}
}

func firstLine(body []byte) string {
	text, _, _ := strings.Cut(string(body), "\n")
	if len(text) > 200 {
		text = text[:200]
	}

	return text
}

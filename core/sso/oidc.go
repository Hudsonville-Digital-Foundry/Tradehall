package sso

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"
)

// discovery is the part of a provider's /.well-known/openid-configuration Tradehall uses.
type discovery struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	UserinfoEndpoint      string   `json:"userinfo_endpoint"`
	JWKSURI               string   `json:"jwks_uri"`
	TokenAuthMethods      []string `json:"token_endpoint_auth_methods_supported"`
}

func discover(ctx context.Context, issuer string) (discovery, error) {
	response, err := httpclient.Timeout(15*time.Second).AcceptJSON().Get(ctx, issuer+"/.well-known/openid-configuration")
	if err != nil {
		return discovery{}, fmt.Errorf("couldn't reach %s: %w", issuer, err)
	}
	if !response.Successful() {
		return discovery{}, fmt.Errorf("%s has no OpenID Connect discovery document (it answered %d)", issuer, response.Status)
	}
	found, err := response.JSON[discovery]()
	if err != nil {
		return discovery{}, fmt.Errorf("%s's discovery document didn't parse: %w", issuer, err)
	}
	// The issuer in the document is the one ID tokens carry, so it must be the address entered.
	if strings.TrimRight(found.Issuer, "/") != issuer {
		return discovery{}, fmt.Errorf("the provider calls itself %q, not %q; use its issuer address exactly", found.Issuer, issuer)
	}
	if found.AuthorizationEndpoint == "" || found.TokenEndpoint == "" || found.JWKSURI == "" {
		return discovery{}, errors.New("the provider's discovery document is missing its authorization, token, or keys address")
	}

	return found, nil
}

// jwk is one public key from a provider's key set.
type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type verifier struct {
	kid string
	kty string
	key crypto.PublicKey
}

func fetchKeys(ctx context.Context, address string) ([]verifier, error) {
	response, err := httpclient.Timeout(15*time.Second).AcceptJSON().Get(ctx, address)
	if err != nil {
		return nil, fmt.Errorf("couldn't fetch the provider's signing keys: %w", err)
	}
	if !response.Successful() {
		return nil, fmt.Errorf("the provider's signing keys answered %d", response.Status)
	}
	set, err := response.JSON[struct {
		Keys []jwk `json:"keys"`
	}]()
	if err != nil {
		return nil, fmt.Errorf("the provider's signing keys didn't parse: %w", err)
	}

	keys := []verifier{}
	for _, k := range set.Keys {
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		key, err := k.publicKey()
		if err != nil {
			continue
		}
		keys = append(keys, verifier{kid: k.Kid, kty: k.Kty, key: key})
	}
	if len(keys) == 0 {
		return nil, errors.New("the provider publishes no signing key Tradehall can use (RSA, P-256, P-384, or Ed25519)")
	}

	return keys, nil
}

func (k jwk) publicKey() (crypto.PublicKey, error) {
	switch k.Kty {
	case "RSA":
		n, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			return nil, err
		}
		e, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil || len(e) == 0 || len(e) > 4 {
			return nil, errors.New("bad RSA exponent")
		}
		modulus := new(big.Int).SetBytes(n)
		if modulus.BitLen() < 2048 {
			return nil, errors.New("RSA key under 2048 bits")
		}
		return &rsa.PublicKey{N: modulus, E: int(new(big.Int).SetBytes(e).Int64())}, nil
	case "EC":
		curve := map[string]elliptic.Curve{"P-256": elliptic.P256(), "P-384": elliptic.P384()}[k.Crv]
		if curve == nil {
			return nil, errors.New("unsupported curve")
		}
		x, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return nil, err
		}
		y, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return nil, err
		}
		size := (curve.Params().BitSize + 7) / 8
		if len(x) != size || len(y) != size {
			return nil, errors.New("bad EC point")
		}
		return ecdsa.ParseUncompressedPublicKey(curve, slices.Concat([]byte{4}, x, y))
	case "OKP":
		if k.Crv != "Ed25519" {
			return nil, errors.New("unsupported curve")
		}
		x, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil || len(x) != ed25519.PublicKeySize {
			return nil, errors.New("bad Ed25519 key")
		}
		return ed25519.PublicKey(x), nil
	}

	return nil, errors.New("unsupported key type")
}

// claims are the ID token's claims Tradehall reads.
type claims struct {
	Issuer        string         `json:"iss"`
	Subject       string         `json:"sub"`
	Audience      audience       `json:"aud"`
	AuthorizedBy  string         `json:"azp"`
	Expires       float64        `json:"exp"`
	IssuedAt      float64        `json:"iat"`
	Nonce         string         `json:"nonce"`
	Email         string         `json:"email"`
	EmailVerified jsontext.Value `json:"email_verified"`
	Name          string         `json:"name"`
}

// audience is "aud", which may be one string or a list.
type audience []string

func (a *audience) UnmarshalJSON(data []byte) error {
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		*a = audience{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return err
	}
	*a = many

	return nil
}

// emailVerified is false only when the provider says so; a provider that leaves the claim out
// vouches for the address by sending it.
func (c claims) emailVerified() bool {
	switch strings.Trim(string(c.EmailVerified), `"`) {
	case "false", "0":
		return false
	}

	return true
}

// errToken is an ID token that doesn't check out.
var errToken = errors.New("the provider's sign-in answer didn't check out")

// verifyIDToken checks the token's signature against the provider's keys, then that it was issued
// by the provider, for this client and this sign-in, and hasn't expired.
func verifyIDToken(ctx context.Context, token string, keys []verifier, issuer, clientID, nonce string) (claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return claims{}, errToken
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return claims{}, errToken
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		return claims{}, errToken
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return claims{}, errToken
	}
	signed := []byte(parts[0] + "." + parts[1])

	verified := false
	for _, key := range keys {
		if header.Kid != "" && key.kid != "" && key.kid != header.Kid {
			continue
		}
		if verifySignature(header.Alg, key.key, signed, signature) {
			verified = true
			break
		}
	}
	if !verified {
		return claims{}, fmt.Errorf("%w: its signature doesn't match the provider's keys", errToken)
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return claims{}, errToken
	}
	var c claims
	if err := json.Unmarshal(payload, &c); err != nil {
		return claims{}, errToken
	}

	now := date.Now(ctx)
	const leeway = time.Minute
	switch {
	case strings.TrimRight(c.Issuer, "/") != issuer:
		return claims{}, fmt.Errorf("%w: it came from another issuer", errToken)
	case !slices.Contains(c.Audience, clientID):
		return claims{}, fmt.Errorf("%w: it was meant for another app", errToken)
	case len(c.Audience) > 1 && c.AuthorizedBy != "" && c.AuthorizedBy != clientID:
		return claims{}, fmt.Errorf("%w: it was meant for another app", errToken)
	case c.Expires == 0 || now.After(time.Unix(int64(c.Expires), 0).Add(leeway)):
		return claims{}, fmt.Errorf("%w: it has expired", errToken)
	case c.IssuedAt != 0 && time.Unix(int64(c.IssuedAt), 0).After(now.Add(leeway)):
		return claims{}, fmt.Errorf("%w: it was issued in the future", errToken)
	case subtle.ConstantTimeCompare([]byte(c.Nonce), []byte(nonce)) != 1:
		return claims{}, fmt.Errorf("%w: it belongs to another sign-in", errToken)
	case c.Subject == "":
		return claims{}, fmt.Errorf("%w: it names nobody", errToken)
	}

	return c, nil
}

func verifySignature(alg string, key crypto.PublicKey, signed, signature []byte) bool {
	digest := func(h crypto.Hash) []byte {
		switch h {
		case crypto.SHA384:
			sum := sha512.Sum384(signed)
			return sum[:]
		case crypto.SHA512:
			sum := sha512.Sum512(signed)
			return sum[:]
		}
		sum := sha256.Sum256(signed)
		return sum[:]
	}

	switch alg {
	case "RS256", "RS384", "RS512", "PS256", "PS384", "PS512":
		public, ok := key.(*rsa.PublicKey)
		if !ok {
			return false
		}
		hash := map[string]crypto.Hash{"256": crypto.SHA256, "384": crypto.SHA384, "512": crypto.SHA512}[alg[2:]]
		if alg[0] == 'P' {
			return rsa.VerifyPSS(public, hash, digest(hash), signature, nil) == nil
		}
		return rsa.VerifyPKCS1v15(public, hash, digest(hash), signature) == nil
	case "ES256", "ES384":
		public, ok := key.(*ecdsa.PublicKey)
		if !ok {
			return false
		}
		hash, size := crypto.SHA256, 32
		if alg == "ES384" {
			hash, size = crypto.SHA384, 48
		}
		if public.Curve.Params().BitSize != size*8 || len(signature) != 2*size {
			return false
		}
		r, s := new(big.Int).SetBytes(signature[:size]), new(big.Int).SetBytes(signature[size:])
		return ecdsa.Verify(public, digest(hash), r, s)
	case "EdDSA", "Ed25519":
		public, ok := key.(ed25519.PublicKey)
		if !ok {
			return false
		}
		return ed25519.Verify(public, signed, signature)
	}

	// "none" and the HMAC algorithms never verify: a token must be signed by the provider's key.
	return false
}

// tokenAnswer is the token endpoint's answer to the authorization code.
type tokenAnswer struct {
	IDToken          string `json:"id_token"`
	AccessToken      string `json:"access_token"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

func exchange(ctx context.Context, provider discovery, cfg Config, code, verifier, redirect string) (tokenAnswer, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirect},
		"code_verifier": {verifier},
	}
	client := httpclient.Timeout(15 * time.Second).AcceptJSON()
	switch {
	case cfg.ClientSecret == "":
		form.Set("client_id", cfg.ClientID)
	case len(provider.TokenAuthMethods) > 0 && !slices.Contains(provider.TokenAuthMethods, "client_secret_basic") &&
		slices.Contains(provider.TokenAuthMethods, "client_secret_post"):
		form.Set("client_id", cfg.ClientID)
		form.Set("client_secret", cfg.ClientSecret)
	default:
		client = client.BasicAuth(url.QueryEscape(cfg.ClientID), url.QueryEscape(cfg.ClientSecret))
	}

	response, err := client.Form(form).Post(ctx, provider.TokenEndpoint)
	if err != nil {
		return tokenAnswer{}, fmt.Errorf("couldn't reach the provider: %w", err)
	}
	answer, err := response.JSON[tokenAnswer]()
	if err != nil {
		return tokenAnswer{}, fmt.Errorf("the provider answered %d with something Tradehall couldn't read", response.Status)
	}
	if !response.Successful() || answer.Error != "" {
		return tokenAnswer{}, fmt.Errorf("the provider refused the sign-in: %s", strings.TrimSpace(answer.Error+" "+answer.ErrorDescription))
	}
	if answer.IDToken == "" {
		return tokenAnswer{}, errors.New("the provider sent no ID token; make sure the client asks for the openid scope")
	}

	return answer, nil
}

// userinfo fills in the email when the ID token leaves it out, as some providers do unless asked.
func userinfo(ctx context.Context, provider discovery, accessToken, subject string) (claims, error) {
	if provider.UserinfoEndpoint == "" || accessToken == "" {
		return claims{}, errors.New("the provider sent no email address")
	}
	response, err := httpclient.Token(accessToken).Timeout(15*time.Second).AcceptJSON().Get(ctx, provider.UserinfoEndpoint)
	if err != nil {
		return claims{}, fmt.Errorf("couldn't reach the provider: %w", err)
	}
	if !response.Successful() {
		return claims{}, fmt.Errorf("the provider's user info answered %d", response.Status)
	}
	info, err := response.JSON[claims]()
	if err != nil {
		return claims{}, err
	}
	// The user info must be about the person the ID token names.
	if info.Subject != subject {
		return claims{}, errToken
	}

	return info, nil
}

package notifications

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json/v2"
	"math/big"
	"strings"
	"testing"
	"time"
)

func TestTheVAPIDTokenVerifies(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	header, err := vapidHeader(time.Now(), key, "https://web.push.apple.com/abc", "mailto:help@example.com")
	if err != nil {
		t.Fatal(err)
	}
	token, public, ok := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
	if !ok {
		t.Fatalf("header is %q", header)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts", len(parts))
	}

	raw, err := b64.DecodeString(public)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw)
	if err != nil {
		t.Fatal(err)
	}
	signature, err := b64.DecodeString(parts[2])
	if err != nil || len(signature) != 64 {
		t.Fatalf("signature is %d bytes (%v)", len(signature), err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r, s := new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])
	if !ecdsa.Verify(verifier, digest[:], r, s) {
		t.Error("the signature doesn't verify with the public key in the header")
	}

	claimsJSON, _ := b64.DecodeString(parts[1])
	var claims map[string]any
	if err := json.Unmarshal(claimsJSON, &claims); err != nil {
		t.Fatal(err)
	}
	if claims["aud"] != "https://web.push.apple.com" || claims["sub"] != "mailto:help@example.com" {
		t.Errorf("claims are %v", claims)
	}
}

func TestOnlyPushServicesAreAllowed(t *testing.T) {
	for endpoint, want := range map[string]bool{
		"https://web.push.apple.com/abc":                        true,
		"https://fcm.googleapis.com/fcm/send/abc":               true,
		"https://updates.push.services.mozilla.com/wpush/v2/ab": true,
		"https://db5p.notify.windows.com/w/?token=abc":          true,
		"http://web.push.apple.com/abc":                         false,
		"https://web.push.apple.com:8443/abc":                   false,
		"https://evilpush.apple.com.example/abc":                false,
		"https://127.0.0.1/abc":                                 false,
		"https://user@fcm.googleapis.com/abc":                   false,
	} {
		if got := allowedEndpoint(endpoint); got != want {
			t.Errorf("allowedEndpoint(%q) = %v, want %v", endpoint, got, want)
		}
	}
}

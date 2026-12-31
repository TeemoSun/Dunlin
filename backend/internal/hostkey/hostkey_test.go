package hostkey

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func testPublicKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	return signer.PublicKey()
}

func TestHostKeyCanonical(t *testing.T) {
	cases := []struct {
		host string
		port int
		want string
	}{
		{"nas.lan", 22, "nas.lan:22"},
		{"127.0.0.1", 2222, "127.0.0.1:2222"},
		{"2001:db8::1", 22, "[2001:db8::1]:22"},
	}
	for _, c := range cases {
		if got := HostKey(c.host, c.port); got != c.want {
			t.Errorf("HostKey(%q, %d) = %q, want %q", c.host, c.port, got, c.want)
		}
	}
}

func TestInfoFor(t *testing.T) {
	pub := testPublicKey(t)
	info := InfoFor("example.com:22", pub)
	if info.HostKey != "example.com:22" {
		t.Errorf("HostKey = %q", info.HostKey)
	}
	if info.Algorithm != pub.Type() {
		t.Errorf("Algorithm = %q, want %q", info.Algorithm, pub.Type())
	}
	if info.Fingerprint != ssh.FingerprintSHA256(pub) {
		t.Errorf("Fingerprint = %q", info.Fingerprint)
	}
	if !strings.HasPrefix(info.PublicKey, pub.Type()+" ") {
		t.Errorf("PublicKey = %q", info.PublicKey)
	}
	parsed, _, _, _, err := ssh.ParseAuthorizedKey([]byte(info.PublicKey))
	if err != nil {
		t.Fatalf("PublicKey does not parse: %v", err)
	}
	if !bytes.Equal(parsed.Marshal(), pub.Marshal()) {
		t.Error("PublicKey round-trip mismatch")
	}
}

func newTestSigner(t *testing.T, ttl time.Duration) *TokenSigner {
	t.Helper()
	signer, err := NewTokenSigner(bytes.Repeat([]byte{0x42}, 32), ttl)
	if err != nil {
		t.Fatalf("NewTokenSigner: %v", err)
	}
	return signer
}

func TestTokenRoundTrip(t *testing.T) {
	signer := newTestSigner(t, 10*time.Minute)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	pub := testPublicKey(t)
	info := InfoFor("nas.lan:22", pub)
	token, err := signer.Issue(info, now)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if token == "" || strings.Count(token, ".") != 1 {
		t.Fatalf("unexpected token shape: %q", token)
	}
	got, err := signer.Verify(token, now.Add(9*time.Minute))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got != info {
		t.Errorf("verified info = %+v, want %+v", got, info)
	}
}

func TestTokenExpires(t *testing.T) {
	signer := newTestSigner(t, 10*time.Minute)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	token, err := signer.Issue(InfoFor("nas.lan:22", testPublicKey(t)), now)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if _, err := signer.Verify(token, now.Add(10*time.Minute)); err == nil {
		t.Error("token accepted at its expiry time")
	}
	if _, err := signer.Verify(token, now.Add(11*time.Minute)); err == nil {
		t.Error("expired token accepted")
	}
}

func TestTokenTamperingAndWrongKey(t *testing.T) {
	signer := newTestSigner(t, 10*time.Minute)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	token, err := signer.Issue(InfoFor("nas.lan:22", testPublicKey(t)), now)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	tampered := []byte(token)
	// Mutate the signed payload, not just padding bits in the base64 signature.
	if tampered[0] == 'A' {
		tampered[0] = 'B'
	} else {
		tampered[0] = 'A'
	}
	if _, err := signer.Verify(string(tampered), now); err == nil {
		t.Error("tampered token accepted")
	}

	// A token signed with another master key must not verify.
	otherSigner, err := NewTokenSigner(bytes.Repeat([]byte{0x24}, 32), 10*time.Minute)
	if err != nil {
		t.Fatalf("NewTokenSigner(other): %v", err)
	}
	otherToken, err := otherSigner.Issue(InfoFor("nas.lan:22", testPublicKey(t)), now)
	if err != nil {
		t.Fatalf("Issue(other): %v", err)
	}
	if _, err := signer.Verify(otherToken, now); err == nil {
		t.Error("token from a different master key accepted")
	}

	for _, bad := range []string{"", "garbage", "a.b.c", strings.Repeat("a", 5000)} {
		if _, err := signer.Verify(bad, now); err == nil {
			t.Errorf("malformed token %q accepted", bad)
		}
	}
}

func TestTokenRejectsInconsistentKeyMaterial(t *testing.T) {
	signer := newTestSigner(t, 10*time.Minute)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	pub := testPublicKey(t)
	info := InfoFor("nas.lan:22", pub)
	info.Fingerprint = "SHA256:wrong-fingerprint"
	token, err := signer.Issue(info, now)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if _, err := signer.Verify(token, now); err == nil {
		t.Error("token whose fingerprint does not match its public key was accepted")
	}
}

func TestTokenRejectsInvalidHostKeyID(t *testing.T) {
	signer := newTestSigner(t, 10*time.Minute)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	info := InfoFor("not-a-host-port", testPublicKey(t))
	if _, err := signer.Issue(info, now); err == nil {
		t.Error("expected Issue to reject a malformed host:port identifier")
	}
}

func TestNewTokenSignerValidation(t *testing.T) {
	if _, err := NewTokenSigner(make([]byte, 16), time.Minute); err == nil {
		t.Error("expected error for short master key")
	}
	if _, err := NewTokenSigner(bytes.Repeat([]byte{1}, 32), 0); err == nil {
		t.Error("expected error for non-positive TTL")
	}
}

package totp

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"
)

// RFC 6238 Appendix B test vectors use the ASCII secret
// "12345678901234567890" and SHA-1. The expected values below are the
// 6-digit truncations of the RFC's 8-digit codes.
func TestRFC6238Vectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	cases := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
		{20000000000, "353130"},
	}
	for _, c := range cases {
		got := GenerateCode(secret, time.Unix(c.unix, 0).UTC())
		if got != c.want {
			t.Errorf("code at %d = %s, want %s", c.unix, got, c.want)
		}
	}
}

func TestSecretEncodingRoundTrip(t *testing.T) {
	secret, err := GenerateSecret()
	if err != nil {
		t.Fatalf("GenerateSecret: %v", err)
	}
	if strings.Contains(secret, "=") {
		t.Errorf("secret must be unpadded base32, got %q", secret)
	}
	raw, err := DecodeSecret(secret)
	if err != nil {
		t.Fatalf("DecodeSecret: %v", err)
	}
	if len(raw) != SecretSize {
		t.Errorf("decoded length = %d, want %d", len(raw), SecretSize)
	}
	// Decoding must tolerate separators, spaces and lower case.
	grouped := strings.ToLower(secret[:4] + "-" + secret[4:8] + " " + secret[8:])
	raw2, err := DecodeSecret(grouped)
	if err != nil {
		t.Fatalf("DecodeSecret(grouped): %v", err)
	}
	if string(raw2) != string(raw) {
		t.Error("grouped secret decoded differently")
	}
	if _, err := DecodeSecret("not base32 !!"); err == nil {
		t.Error("expected error for invalid secret")
	}
}

func TestValidateWindowAndReplay(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(1111111111, 0).UTC()
	current := GenerateCode(secret, now)
	prev := GenerateCode(secret, now.Add(-Period))
	next := GenerateCode(secret, now.Add(Period))

	// Current, previous and next steps are accepted when nothing was used.
	for name, code := range map[string]string{"current": current, "prev": prev, "next": next} {
		if _, ok := Validate(secret, code, now, -1); !ok {
			t.Errorf("%s-step code was rejected", name)
		}
	}

	// A code two steps away is outside the accepted window.
	if _, ok := Validate(secret, GenerateCode(secret, now.Add(2*Period)), now, -1); ok {
		t.Error("code two steps away was accepted")
	}

	// Replay protection: a step <= minStep is rejected.
	currentStep := Step(now)
	if _, ok := Validate(secret, current, now, currentStep); ok {
		t.Error("replayed code was accepted")
	}
	if _, ok := Validate(secret, prev, now, currentStep); ok {
		t.Error("older code was accepted after a newer step was used")
	}
	step, ok := Validate(secret, next, now, currentStep)
	if !ok || step != currentStep+1 {
		t.Errorf("next-step code after current step: ok=%v step=%d", ok, step)
	}
}

func TestValidateRejectsMalformedCodes(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(1111111111, 0).UTC()
	for _, code := range []string{"", "12345", "1234567", "abcdef", "12 456"} {
		if _, ok := Validate(secret, code, now, -1); ok {
			t.Errorf("malformed code %q was accepted", code)
		}
	}
}

func TestProvisioningURL(t *testing.T) {
	url := ProvisioningURL("Dunlin", "admin", "JBSWY3DPEHPK3PXP")
	wantPrefix := "otpauth://totp/Dunlin:admin?"
	if !strings.HasPrefix(url, wantPrefix) {
		t.Fatalf("URL = %q, want prefix %q", url, wantPrefix)
	}
	for _, part := range []string{"secret=JBSWY3DPEHPK3PXP", "issuer=Dunlin", "algorithm=SHA1", "digits=6", "period=30"} {
		if !strings.Contains(url, part) {
			t.Errorf("URL %q is missing %q", url, part)
		}
	}
}

func TestStep(t *testing.T) {
	base := time.Unix(0, 0).UTC()
	if got := Step(base); got != 0 {
		t.Errorf("Step(epoch) = %d", got)
	}
	if got := Step(base.Add(29 * time.Second)); got != 0 {
		t.Errorf("Step(29s) = %d", got)
	}
	if got := Step(base.Add(30 * time.Second)); got != 1 {
		t.Errorf("Step(30s) = %d", got)
	}
	// Base32 decoding of the RFC secret should match the ASCII bytes.
	if raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString("GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"); err != nil || string(raw) != "12345678901234567890" {
		t.Errorf("test secret encoding assumption is wrong: %q, %v", raw, err)
	}
}

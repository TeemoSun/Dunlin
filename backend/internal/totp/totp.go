// Package totp implements RFC 6238 TOTP (HMAC-SHA1, 6 digits, 30 second
// period) and RFC 4226 HOTP. The implementation is intentionally small and
// dependency-free so its behaviour can be verified against the RFC test
// vectors in totp_test.go.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
)

const (
	// Digits is the number of decimal digits in a generated code.
	Digits = 6
	// Period is the time step.
	Period = 30 * time.Second
	// SecretSize is the recommended shared secret size in bytes (160 bits).
	SecretSize = 20
	// Skew is the number of adjacent time steps accepted on each side.
	Skew = 1
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateSecret returns a new random shared secret encoded as unpadded
// base32 (the format used in otpauth:// URLs).
func GenerateSecret() (string, error) {
	secret := make([]byte, SecretSize)
	if _, err := io.ReadFull(rand.Reader, secret); err != nil {
		return "", fmt.Errorf("totp: generate secret: %w", err)
	}
	return b32.EncodeToString(secret), nil
}

// DecodeSecret decodes a base32 shared secret, tolerating spaces, dashes and
// lower case as users may paste a secret with separators.
func DecodeSecret(secret string) ([]byte, error) {
	cleaned := strings.ToUpper(strings.TrimSpace(secret))
	cleaned = strings.NewReplacer(" ", "", "-", "").Replace(cleaned)
	if cleaned == "" {
		return nil, errors.New("totp: empty secret")
	}
	raw, err := b32.DecodeString(cleaned)
	if err != nil {
		return nil, errors.New("totp: invalid base32 secret")
	}
	if len(raw) == 0 {
		return nil, errors.New("totp: empty secret")
	}
	return raw, nil
}

// Step returns the time step for t.
func Step(t time.Time) int64 {
	return t.Unix() / int64(Period/time.Second)
}

// GenerateCode returns the 6-digit code for secret at time t. secret is the
// raw (decoded) shared secret.
func GenerateCode(secret []byte, t time.Time) string {
	return hotp(secret, Step(t))
}

// Validate checks code against secret at time now. Only time steps greater
// than minStep are accepted, which provides replay protection when the caller
// persists the returned step. It returns the matched time step and true on
// success.
//
// Pass minStep = -1 when no code has been used yet.
func Validate(secret []byte, code string, now time.Time, minStep int64) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != Digits || !isDigits(code) {
		return 0, false
	}
	current := Step(now)
	for offset := int64(-Skew); offset <= Skew; offset++ {
		step := current + offset
		if step <= minStep {
			continue
		}
		expected := hotp(secret, step)
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// ProvisioningURL builds the otpauth:// URI consumed by authenticator apps.
func ProvisioningURL(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprintf("%d", Digits))
	q.Set("period", fmt.Sprintf("%d", int(Period/time.Second)))
	return "otpauth://totp/" + label + "?" + q.Encode()
}

func hotp(secret []byte, counter int64) string {
	mac := hmac.New(sha1.New, secret)
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(counter))
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])
	mod := uint32(1)
	for i := 0; i < Digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", Digits, value%mod)
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

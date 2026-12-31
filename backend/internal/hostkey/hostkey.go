// Package hostkey holds SSH host-key helpers shared by the connection layer
// and the host service: canonical host:port identifiers, fingerprint
// information and signed short-lived "pending host key" tokens.
//
// A pending token lets the HTTP layer return an observed-but-untrusted host
// key to the authenticated administrator, who then explicitly confirms it. The
// token is an HMAC-SHA256-signed statement containing exactly the key that the
// server observed; trusting is a separate authenticated API call. Tokens are
// stateless and expire after a short TTL.
package hostkey

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	tokenVersion = 1
	maxTokenLen  = 4096
	deriveLabel  = "dunlin:host-key-pending:v1"
)

// ErrInvalidToken is returned for malformed, tampered or expired tokens.
var ErrInvalidToken = errors.New("hostkey: invalid or expired pending token")

// Info describes one observed SSH host key.
type Info struct {
	// HostKey is the canonical destination identifier "host:port" (IPv6 is
	// bracketed), e.g. "nas.lan:22" or "[2001:db8::1]:22".
	HostKey string `json:"host_key"`
	// Algorithm is the public key type, e.g. "ssh-ed25519".
	Algorithm string `json:"algorithm"`
	// PublicKey is the authorized_keys representation (no comment).
	PublicKey string `json:"public_key"`
	// Fingerprint is the OpenSSH SHA256 fingerprint, e.g. "SHA256:...".
	Fingerprint string `json:"fingerprint_sha256"`
}

// HostKey returns the canonical known_hosts identifier for address and port.
func HostKey(address string, port int) string {
	return net.JoinHostPort(address, strconv.Itoa(port))
}

// InfoFor builds Info for an observed public key.
func InfoFor(hostKey string, pub ssh.PublicKey) Info {
	return Info{
		HostKey:     hostKey,
		Algorithm:   pub.Type(),
		PublicKey:   strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))),
		Fingerprint: ssh.FingerprintSHA256(pub),
	}
}

// TokenSigner issues and verifies pending-host-key tokens. The signing key is
// derived from the application master key, so tokens survive restarts and
// become invalid if DUNLIN_ENCRYPTION_KEY changes.
type TokenSigner struct {
	key []byte
	ttl time.Duration
}

// NewTokenSigner creates a signer from the 32-byte application master key.
func NewTokenSigner(masterKey []byte, ttl time.Duration) (*TokenSigner, error) {
	if len(masterKey) != 32 {
		return nil, errors.New("hostkey: master key must be 32 bytes")
	}
	if ttl <= 0 {
		return nil, errors.New("hostkey: token TTL must be positive")
	}
	mac := hmac.New(sha256.New, masterKey)
	mac.Write([]byte(deriveLabel))
	return &TokenSigner{key: mac.Sum(nil), ttl: ttl}, nil
}

type tokenClaims struct {
	Version     int    `json:"v"`
	HostKey     string `json:"host_key"`
	Algorithm   string `json:"algorithm"`
	PublicKey   string `json:"public_key"`
	Fingerprint string `json:"fingerprint_sha256"`
	IssuedAt    int64  `json:"iat"`
	ExpiresAt   int64  `json:"exp"`
}

// Issue returns a signed token for info that is valid for the signer's TTL.
func (s *TokenSigner) Issue(info Info, now time.Time) (string, error) {
	if info.HostKey == "" || info.Algorithm == "" || info.PublicKey == "" || info.Fingerprint == "" {
		return "", errors.New("hostkey: incomplete host key information")
	}
	if _, err := parseHostKey(info.HostKey); err != nil {
		return "", fmt.Errorf("hostkey: %w", err)
	}
	payload, err := json.Marshal(tokenClaims{
		Version:     tokenVersion,
		HostKey:     info.HostKey,
		Algorithm:   info.Algorithm,
		PublicKey:   info.PublicKey,
		Fingerprint: info.Fingerprint,
		IssuedAt:    now.Unix(),
		ExpiresAt:   now.Add(s.ttl).Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("hostkey: encode token: %w", err)
	}
	mac := hmac.New(sha256.New, s.key)
	mac.Write(payload)
	sig := mac.Sum(nil)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// Verify checks the signature, expiry and internal consistency of a token and
// returns the host key it describes.
func (s *TokenSigner) Verify(token string, now time.Time) (Info, error) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > maxTokenLen {
		return Info{}, ErrInvalidToken
	}
	payloadPart, sigPart, ok := strings.Cut(token, ".")
	if !ok || payloadPart == "" || sigPart == "" {
		return Info{}, ErrInvalidToken
	}
	payload, err := base64.RawURLEncoding.DecodeString(payloadPart)
	if err != nil {
		return Info{}, ErrInvalidToken
	}
	sig, err := base64.RawURLEncoding.DecodeString(sigPart)
	if err != nil {
		return Info{}, ErrInvalidToken
	}
	mac := hmac.New(sha256.New, s.key)
	mac.Write(payload)
	if !hmac.Equal(mac.Sum(nil), sig) {
		return Info{}, ErrInvalidToken
	}
	var c tokenClaims
	if err := json.Unmarshal(payload, &c); err != nil {
		return Info{}, ErrInvalidToken
	}
	if c.Version != tokenVersion || c.ExpiresAt <= now.Unix() || c.IssuedAt > now.Unix()+60 {
		return Info{}, ErrInvalidToken
	}
	if c.HostKey == "" || c.Algorithm == "" || c.PublicKey == "" || c.Fingerprint == "" {
		return Info{}, ErrInvalidToken
	}
	if _, err := parseHostKey(c.HostKey); err != nil {
		return Info{}, ErrInvalidToken
	}
	// Recompute the fingerprint from the public key so a token can never
	// describe inconsistent key material.
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(c.PublicKey))
	if err != nil || pub.Type() != c.Algorithm || ssh.FingerprintSHA256(pub) != c.Fingerprint {
		return Info{}, ErrInvalidToken
	}
	return Info{
		HostKey:     c.HostKey,
		Algorithm:   c.Algorithm,
		PublicKey:   c.PublicKey,
		Fingerprint: c.Fingerprint,
	}, nil
}

func parseHostKey(hostKey string) (string, error) {
	host, portText, err := net.SplitHostPort(hostKey)
	if err != nil || host == "" {
		return "", errors.New("invalid host:port identifier")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", errors.New("invalid port in host:port identifier")
	}
	return hostKey, nil
}

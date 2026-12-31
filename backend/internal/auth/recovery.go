package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

const (
	recoveryCodeCount    = 10
	recoveryCodeLength   = 16 // 16 * log2(32) = 80 bits of entropy
	recoveryAlphabetSize = 32
)

// recoveryAlphabet excludes I, O, 0 and 1 to avoid transcription ambiguity.
const recoveryAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// generateRecoveryCodes returns the formatted plaintext codes (shown to the
// user exactly once) and the SHA-256 hashes that are persisted.
func generateRecoveryCodes() ([]string, []string, error) {
	codes := make([]string, 0, recoveryCodeCount)
	hashes := make([]string, 0, recoveryCodeCount)
	seen := make(map[string]struct{}, recoveryCodeCount)
	for len(codes) < recoveryCodeCount {
		raw, err := randomRecoveryCode()
		if err != nil {
			return nil, nil, err
		}
		if _, dup := seen[raw]; dup {
			continue
		}
		seen[raw] = struct{}{}
		codes = append(codes, formatRecoveryCode(raw))
		hashes = append(hashes, hashRecoveryCode(raw))
	}
	return codes, hashes, nil
}

func randomRecoveryCode() (string, error) {
	raw := make([]byte, 0, recoveryCodeLength)
	var buf [recoveryCodeLength]byte
	for len(raw) < recoveryCodeLength {
		if _, err := rand.Read(buf[:]); err != nil {
			return "", err
		}
		for _, b := range buf {
			// Rejection sampling keeps the mapping to the 32-letter alphabet
			// unbiased: 224 = 7 * 32.
			if b >= 224 {
				continue
			}
			raw = append(raw, recoveryAlphabet[int(b)%recoveryAlphabetSize])
			if len(raw) == recoveryCodeLength {
				break
			}
		}
	}
	return string(raw), nil
}

func formatRecoveryCode(raw string) string {
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		b.WriteByte(raw[i])
	}
	return b.String()
}

// normalizeRecoveryCode accepts user input with spaces, dashes or lower case
// and returns the canonical 16-character form. It returns "" when the input
// cannot be a recovery code.
func normalizeRecoveryCode(code string) string {
	var b strings.Builder
	for _, r := range code {
		switch {
		case r == '-' || r == ' ' || r == '\t':
			continue
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - 'a' + 'A')
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			return ""
		}
	}
	normalized := b.String()
	if len(normalized) != recoveryCodeLength {
		return ""
	}
	return normalized
}

// hashRecoveryCode returns the hex SHA-256 of the canonical code. Codes carry
// 80 bits of entropy, so a fast hash is sufficient for lookup and cannot be
// brute-forced offline in practice.
func hashRecoveryCode(normalized string) string {
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

func isTOTPCode(code string) bool {
	if len(code) != 6 {
		return false
	}
	for i := 0; i < len(code); i++ {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}
	return true
}

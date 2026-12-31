package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/config"
)

func testArgon() config.Argon2Params {
	return config.Argon2Params{MemoryKiB: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}
}

func TestHashPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple", testArgon())
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=1024,t=1,p=1$") {
		t.Errorf("hash has unexpected format: %q", hash)
	}
	if strings.Contains(hash, "correct horse") {
		t.Fatal("hash contains the plaintext password")
	}
	ok, err := VerifyPassword("correct horse battery staple", hash)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword(correct) = %v, %v", ok, err)
	}
	ok, err = VerifyPassword("wrong password", hash)
	if err != nil {
		t.Fatalf("VerifyPassword(wrong): %v", err)
	}
	if ok {
		t.Fatal("VerifyPassword accepted the wrong password")
	}
	// Salt must be random: hashing the same password twice differs.
	hash2, err := HashPassword("correct horse battery staple", testArgon())
	if err != nil {
		t.Fatalf("HashPassword again: %v", err)
	}
	if hash == hash2 {
		t.Error("two hashes of the same password are identical")
	}
}

func TestVerifyPasswordRejectsMalformedHashes(t *testing.T) {
	for _, bad := range []string{
		"",
		"plaintext",
		"$argon2i$v=19$m=1024,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=18$m=1024,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=0,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=99999999,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=1024,t=0,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=1024,t=1,p=1$!!!$aGFzaA",
	} {
		if ok, err := VerifyPassword("password", bad); err == nil || ok {
			t.Errorf("VerifyPassword(%q) = %v, %v; want error", bad, ok, err)
		}
	}
}

func TestHashPasswordRejectsInvalidParams(t *testing.T) {
	p := testArgon()
	p.MemoryKiB = 0
	if _, err := HashPassword("x", p); err == nil {
		t.Fatal("expected error for zero memory")
	}
}

func TestGenerateRecoveryCodes(t *testing.T) {
	codes, hashes, err := generateRecoveryCodes()
	if err != nil {
		t.Fatalf("generateRecoveryCodes: %v", err)
	}
	if len(codes) != RecoveryCodeCount || len(hashes) != RecoveryCodeCount {
		t.Fatalf("got %d codes / %d hashes, want %d", len(codes), len(hashes), RecoveryCodeCount)
	}
	seen := map[string]bool{}
	for i, code := range codes {
		if seen[code] {
			t.Fatalf("duplicate recovery code %q", code)
		}
		seen[code] = true
		if len(code) != 19 || strings.Count(code, "-") != 3 {
			t.Errorf("code %q does not have the XXXX-XXXX-XXXX-XXXX shape", code)
		}
		normalized := normalizeRecoveryCode(code)
		if len(normalized) != 16 {
			t.Errorf("normalize(%q) = %q", code, normalized)
		}
		if hashes[i] != hashRecoveryCode(normalized) {
			t.Errorf("hash mismatch for code %q", code)
		}
		if hashes[i] == normalized || strings.Contains(hashes[i], normalized) {
			t.Errorf("stored hash reveals the plaintext code")
		}
		for _, r := range normalized {
			if !strings.ContainsRune(recoveryAlphabet, r) {
				t.Errorf("code %q contains character outside the alphabet", code)
			}
		}
	}
	// Generation is random.
	again, _, err := generateRecoveryCodes()
	if err != nil {
		t.Fatalf("generateRecoveryCodes again: %v", err)
	}
	if again[0] == codes[0] {
		t.Error("two generated code sets share the first code")
	}
}

func TestNormalizeRecoveryCode(t *testing.T) {
	good := "ABCD-EFGH-JKLM-NPQR"
	cases := map[string]string{
		good:                     "ABCDEFGHJKLMNPQR",
		"abcd-efgh-jklm-npqr":    "ABCDEFGHJKLMNPQR",
		"ABCD EFGH JKLM NPQR":    "ABCDEFGHJKLMNPQR",
		"  ABCD-EFGH-JKLM-NPQR ": "ABCDEFGHJKLMNPQR",
		"ABCD-EFGH-JKLM":         "",
		"ABCD-EFGH-JKLM-NPQRX":   "",
		"ABCD-EFGH-JKLM-NPQ!":    "",
		"":                       "",
	}
	for in, want := range cases {
		if got := normalizeRecoveryCode(in); got != want {
			t.Errorf("normalizeRecoveryCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsTOTPCode(t *testing.T) {
	for _, code := range []string{"123456", "000000"} {
		if !isTOTPCode(code) {
			t.Errorf("isTOTPCode(%q) = false", code)
		}
	}
	for _, code := range []string{"", "12345", "1234567", "12345a", "ABCDEF", " 123456"} {
		if isTOTPCode(code) {
			t.Errorf("isTOTPCode(%q) = true", code)
		}
	}
}

func TestFailureLimiterBlocksAndRecovers(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := newFailureLimiter(3, time.Minute, 5*time.Minute)

	l.recordFailure("1.2.3.4", base)
	l.recordFailure("1.2.3.4", base.Add(time.Second))
	if _, blocked := l.blocked("1.2.3.4", base.Add(2*time.Second)); blocked {
		t.Fatal("blocked before reaching the threshold")
	}
	l.recordFailure("1.2.3.4", base.Add(2*time.Second))
	until, blocked := l.blocked("1.2.3.4", base.Add(3*time.Second))
	if !blocked {
		t.Fatal("expected the IP to be blocked after reaching the threshold")
	}
	if want := base.Add(2*time.Second + 5*time.Minute); !until.Equal(want) {
		t.Errorf("blocked until %v, want %v", until, want)
	}
	if _, blocked := l.blocked("5.6.7.8", base.Add(3*time.Second)); blocked {
		t.Fatal("a different IP must not be blocked")
	}
	if _, blocked := l.blocked("1.2.3.4", base.Add(5*time.Minute)); !blocked {
		t.Fatal("block expired early")
	}
	if _, blocked := l.blocked("1.2.3.4", base.Add(2*time.Second+5*time.Minute+time.Millisecond)); blocked {
		t.Fatal("IP still blocked after the block expired")
	}

	// After the block expires a single failure must not re-block immediately.
	l.recordFailure("1.2.3.4", base.Add(6*time.Minute))
	if _, blocked := l.blocked("1.2.3.4", base.Add(6*time.Minute+time.Second)); blocked {
		t.Fatal("IP re-blocked after a single post-block failure")
	}

	// Failures older than the window are discarded.
	l.recordFailure("1.2.3.4", base.Add(8*time.Minute))
	l.recordFailure("1.2.3.4", base.Add(12*time.Minute))
	if _, blocked := l.blocked("1.2.3.4", base.Add(12*time.Minute+time.Second)); blocked {
		t.Fatal("failures accumulated beyond the window")
	}

	l.clear("1.2.3.4")
	if _, blocked := l.blocked("1.2.3.4", base.Add(12*time.Minute+2*time.Second)); blocked {
		t.Fatal("clear did not remove the state")
	}
}

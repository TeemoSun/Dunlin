package secretbox

import (
	"bytes"
	"strings"
	"testing"
)

func testKey(b byte) []byte { return bytes.Repeat([]byte{b}, KeySize) }

func TestSealOpenRoundTrip(t *testing.T) {
	box, err := New(testKey(1))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	aad := []byte("dunlin:totp:v1")
	sealed, err := box.Seal([]byte("super-secret-value"), aad)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if strings.Contains(sealed, "super-secret-value") {
		t.Fatal("ciphertext contains plaintext")
	}
	opened, err := box.Open(sealed, aad)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if string(opened) != "super-secret-value" {
		t.Errorf("plaintext = %q", opened)
	}
	// Sealing twice must use different nonces.
	again, err := box.Seal([]byte("super-secret-value"), aad)
	if err != nil {
		t.Fatalf("Seal again: %v", err)
	}
	if sealed == again {
		t.Error("two Seal calls produced identical ciphertext")
	}
}

func TestOpenRejectsWrongAAD(t *testing.T) {
	box, _ := New(testKey(1))
	sealed, err := box.Seal([]byte("secret"), []byte("aad-a"))
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if _, err := box.Open(sealed, []byte("aad-b")); err == nil {
		t.Fatal("expected decryption failure with different associated data")
	}
}

func TestOpenRejectsWrongKey(t *testing.T) {
	box, _ := New(testKey(1))
	other, _ := New(testKey(2))
	sealed, err := box.Seal([]byte("secret"), nil)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if _, err := other.Open(sealed, nil); err == nil {
		t.Fatal("expected decryption failure with a different key")
	}
}

func TestOpenRejectsTampering(t *testing.T) {
	box, _ := New(testKey(1))
	sealed, err := box.Seal([]byte("secret"), nil)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	tampered := []byte(sealed)
	if tampered[len(tampered)-2] == 'A' {
		tampered[len(tampered)-2] = 'B'
	} else {
		tampered[len(tampered)-2] = 'A'
	}
	if _, err := box.Open(string(tampered), nil); err == nil {
		t.Fatal("expected authentication failure for tampered ciphertext")
	}
	for _, bad := range []string{"", "not base64!!", "AAAA"} {
		if _, err := box.Open(bad, nil); err == nil {
			t.Errorf("expected error for malformed input %q", bad)
		}
	}
}

func TestNewRejectsBadKeyLength(t *testing.T) {
	for _, n := range []int{0, 16, 31, 33} {
		if _, err := New(make([]byte, n)); err == nil {
			t.Errorf("New accepted %d-byte key", n)
		}
	}
}

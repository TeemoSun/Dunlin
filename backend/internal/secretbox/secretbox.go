// Package secretbox seals small secrets (currently the TOTP shared secret)
// with AES-256-GCM before they are stored in SQLite.
//
// The 32-byte key comes from DUNLIN_ENCRYPTION_KEY and is never stored next to
// the database. The same envelope is intended for host credentials in a later
// milestone; callers should pass a distinct associated-data string per secret
// kind and record so ciphertexts cannot be swapped between records.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

// KeySize is the required key length in bytes (AES-256).
const KeySize = 32

// Box seals and opens secrets with AES-256-GCM.
type Box struct {
	aead cipher.AEAD
}

// New creates a Box from a 32-byte key.
func New(key []byte) (*Box, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("secretbox: key must be %d bytes", KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secretbox: create cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secretbox: create GCM: %w", err)
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts plaintext and returns base64(nonce || ciphertext+tag). The
// associated data is authenticated but not encrypted; use it to bind the
// ciphertext to its purpose and owner.
func (b *Box) Seal(plaintext, aad []byte) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("secretbox: generate nonce: %w", err)
	}
	sealed := b.aead.Seal(nonce, nonce, plaintext, aad)
	return base64.RawStdEncoding.EncodeToString(sealed), nil
}

// Open authenticates and decrypts a value produced by Seal. It returns an
// error if the value was tampered with, was sealed with another key, or the
// associated data does not match.
func (b *Box) Open(value string, aad []byte) ([]byte, error) {
	raw, err := base64.RawStdEncoding.DecodeString(value)
	if err != nil {
		return nil, errors.New("secretbox: malformed ciphertext")
	}
	nonceSize := b.aead.NonceSize()
	if len(raw) < nonceSize+b.aead.Overhead() {
		return nil, errors.New("secretbox: ciphertext too short")
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plaintext, err := b.aead.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, errors.New("secretbox: decryption failed")
	}
	return plaintext, nil
}

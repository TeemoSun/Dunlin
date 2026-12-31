package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/teemosun/dunlin/backend/internal/config"
)

var errInvalidPasswordHash = errors.New("auth: invalid password hash")

// Argon2id allocates a large working buffer (64 MiB with the default
// parameters) for every hash or verification. Once the call returns that
// memory is garbage, but the Go runtime keeps the mapped pages in RSS until a
// GC happens to run and scavenge them; an idle server that only hashed at
// startup (the dummy hash for timing equalization) never allocates again, so
// the pages stay resident indefinitely. Releasing them after Argon2 work keeps
// the idle footprint near the live heap instead of near the hash's memory
// cost (J14 memory target).
//
// The release is coalesced and delayed: concurrent logins share one
// debug.FreeOSMemory, and the request that triggered it does not pay for the
// GC. The cost of the forced GC + scavenge was measured at ~4-8 ms on the
// 2-core reference machine, against ~80-180 ms for the Argon2 call itself.
const argonMemoryReleaseDelay = 200 * time.Millisecond

var argonMemoryRelease struct {
	mu      sync.Mutex
	pending bool
}

// scheduleArgonMemoryRelease arranges for the Argon2 working memory to be
// returned to the OS soon after the hashing call finishes.
func scheduleArgonMemoryRelease() {
	argonMemoryRelease.mu.Lock()
	if argonMemoryRelease.pending {
		argonMemoryRelease.mu.Unlock()
		return
	}
	argonMemoryRelease.pending = true
	argonMemoryRelease.mu.Unlock()
	time.AfterFunc(argonMemoryReleaseDelay, func() {
		argonMemoryRelease.mu.Lock()
		argonMemoryRelease.pending = false
		argonMemoryRelease.mu.Unlock()
		debug.FreeOSMemory()
	})
}

// HashPassword derives an Argon2id hash and encodes it in the PHC string
// format: $argon2id$v=19$m=...,t=...,p=...$salt$hash. Salt and hash use
// unpadded standard base64.
func HashPassword(password string, p config.Argon2Params) (string, error) {
	if p.MemoryKiB == 0 || p.Iterations == 0 || p.Parallelism == 0 || p.SaltLength == 0 || p.KeyLength == 0 {
		return "", errors.New("auth: invalid argon2 parameters")
	}
	salt := make([]byte, p.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: generate salt: %w", err)
	}
	defer scheduleArgonMemoryRelease()
	key := argon2.IDKey([]byte(password), salt, p.Iterations, p.MemoryKiB, p.Parallelism, p.KeyLength)
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.MemoryKiB, p.Iterations, p.Parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// VerifyPassword checks password against a PHC-encoded Argon2id hash. The
// parameters are read from the hash so previously hashed passwords keep
// working if defaults change. Malformed hashes return an error (callers treat
// that as an internal fault).
func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errInvalidPasswordHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errInvalidPasswordHash
	}
	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false, errInvalidPasswordHash
	}
	// Bound the work factor read from the database so a corrupt row cannot
	// force an enormous allocation on every login attempt.
	if memory == 0 || memory > 1024*1024 || iterations == 0 || iterations > 100 || parallelism == 0 || parallelism > 64 {
		return false, errInvalidPasswordHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, errInvalidPasswordHash
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 || len(want) > 128 {
		return false, errInvalidPasswordHash
	}
	defer scheduleArgonMemoryRelease()
	got := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

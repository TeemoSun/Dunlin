package sshconn

import (
	"errors"
	"fmt"

	"github.com/teemosun/dunlin/backend/internal/hostkey"
)

// Sentinel errors used for classification by callers.
var (
	// ErrAuthFailed means the SSH server rejected the supplied credentials.
	ErrAuthFailed = errors.New("ssh: authentication failed")
	// ErrPrivateKeyInvalid means the private key could not be parsed, or the
	// supplied passphrase did not decrypt it.
	ErrPrivateKeyInvalid = errors.New("ssh: private key is invalid")
	// ErrPassphraseRequired means the private key is encrypted and no
	// passphrase was supplied.
	ErrPassphraseRequired = errors.New("ssh: private key requires a passphrase")
	// ErrUnsupportedAuth means the authentication type is not supported.
	ErrUnsupportedAuth = errors.New("ssh: unsupported authentication type")
	// ErrTooManyJumps means the jump host chain exceeded the configured limit.
	ErrTooManyJumps = errors.New("ssh: jump host chain is too long")
	// ErrHostKeyLookup means the known_hosts store could not be consulted.
	ErrHostKeyLookup = errors.New("ssh: host key lookup failed")
)

// HostKeyError reports an SSH host key that is not pinned or that differs from
// the pinned key. The connection is always aborted; callers decide how to show
// the fingerprint to the administrator.
type HostKeyError struct {
	// HostKey is the canonical "host:port" identifier of the host whose key
	// failed verification (which may be a jump host).
	HostKey string
	// Observed is the key presented by the server.
	Observed hostkey.Info
	// Expected is the pinned key, set when the server's key changed.
	Expected *hostkey.Info
	// Unknown is true when no key has been pinned for HostKey yet.
	Unknown bool
}

func (e *HostKeyError) Error() string {
	if e.Unknown {
		return fmt.Sprintf("SSH host key for %s is not trusted yet (fingerprint %s)", e.HostKey, e.Observed.Fingerprint)
	}
	expected := ""
	if e.Expected != nil {
		expected = e.Expected.Fingerprint
	}
	return fmt.Sprintf("SSH host key for %s has changed: expected %s, got %s", e.HostKey, expected, e.Observed.Fingerprint)
}

// jumpError adds the jump host context to an error from a nested connection.
type jumpError struct {
	host string
	err  error
}

func (e *jumpError) Error() string { return fmt.Sprintf("jump host %q: %v", e.host, e.err) }
func (e *jumpError) Unwrap() error { return e.err }

// Package sshconn implements Dunlin's unified SSH connection path: TCP
// dialing (directly or through a SOCKS5/HTTP CONNECT proxy), optional jump
// hosts, SSH authentication (password or private key, including encrypted
// keys) and strict host-key pinning against known_hosts.
//
// Terminal, SFTP, monitoring and status probing are all expected to obtain
// their *ssh.Client through Service.Dial (usually via the host service's
// DialHost), so that the same proxy/jump path and host-key verification apply
// everywhere. This package never persists credentials and never logs them.
package sshconn

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/teemosun/dunlin/backend/internal/hostkey"
)

const (
	defaultTimeout      = 10 * time.Second
	defaultMaxJumpDepth = 5
	clientVersion       = "SSH-2.0-Dunlin"
)

// Auth is the credential material for one SSH connection. It is kept in
// memory only for the lifetime of a dial and is never logged.
type Auth struct {
	// Type is "password" or "private_key".
	Type string
	// Password is used when Type is "password".
	Password string
	// PrivateKey is the PEM/OpenSSH private key used when Type is
	// "private_key".
	PrivateKey []byte
	// Passphrase decrypts PrivateKey; empty means the key is not encrypted.
	Passphrase string
}

// Proxy is an outbound SOCKS5 or HTTP CONNECT proxy configuration.
type Proxy struct {
	// Type is "none", "socks5" or "http".
	Type     string
	Host     string
	Port     int
	Username string
	Password string
}

// Target describes one SSH hop. Jump may point to another Target (the jump
// host), which is dialed recursively through its own proxy/jump fields.
type Target struct {
	Name     string
	Address  string
	Port     int
	Username string
	Auth     Auth
	Proxy    Proxy
	Jump     *Target
}

// Options configures a Service.
type Options struct {
	// Lookup returns the pinned host key for a canonical "host:port"
	// identifier, or (nil, nil) when the host is not trusted yet.
	Lookup func(ctx context.Context, hostKey string) (*hostkey.Info, error)
	// Timeout bounds the whole connection attempt, including jump hosts.
	Timeout time.Duration
	// MaxJumpDepth bounds the number of jump hops.
	MaxJumpDepth int
}

// Service establishes SSH connections with host-key pinning.
type Service struct {
	lookup   func(ctx context.Context, hostKey string) (*hostkey.Info, error)
	timeout  time.Duration
	maxDepth int
}

// New creates a connection service. Lookup is required; it is called for every
// hop (including jump hosts) and must return (nil, nil) for unknown hosts.
func New(opts Options) (*Service, error) {
	if opts.Lookup == nil {
		return nil, errors.New("sshconn: Lookup callback is required")
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	maxDepth := opts.MaxJumpDepth
	if maxDepth <= 0 {
		maxDepth = defaultMaxJumpDepth
	}
	return &Service{lookup: opts.Lookup, timeout: timeout, maxDepth: maxDepth}, nil
}

// Conn is an authenticated SSH connection. Callers must Close it when done.
// Closing also tears down any jump-host connections the target rides on.
type Conn struct {
	Client        *ssh.Client
	HostKey       hostkey.Info
	ServerVersion string
	Latency       time.Duration

	jumps     []*ssh.Client
	closeOnce sync.Once
	closeErr  error
}

// Close closes the target connection and then its jump-host chain.
func (c *Conn) Close() error {
	c.closeOnce.Do(func() {
		var errs []error
		if c.Client != nil {
			errs = append(errs, c.Client.Close())
		}
		for i := len(c.jumps) - 1; i >= 0; i-- {
			if c.jumps[i] != nil {
				errs = append(errs, c.jumps[i].Close())
			}
		}
		c.closeErr = errors.Join(errs...)
	})
	return c.closeErr
}

// Dial connects to target, verifying every host key against the lookup
// callback. It never trusts an unknown key and never ignores a changed key.
func (s *Service) Dial(ctx context.Context, target Target) (*Conn, error) {
	if target.Address == "" {
		return nil, errors.New("sshconn: target address is required")
	}
	if target.Username == "" {
		return nil, errors.New("sshconn: target username is required")
	}
	if target.Port == 0 {
		target.Port = 22
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	start := time.Now()
	conn, err := s.dial(ctx, target, 0)
	if err != nil {
		return nil, err
	}
	conn.Latency = time.Since(start)
	return conn, nil
}

func (s *Service) dial(ctx context.Context, target Target, depth int) (*Conn, error) {
	if depth > s.maxDepth {
		return nil, ErrTooManyJumps
	}
	if target.Port == 0 {
		target.Port = 22
	}
	methods, err := authMethods(target.Auth)
	if err != nil {
		return nil, err
	}
	hostKey := hostkey.HostKey(target.Address, target.Port)

	var (
		jumpConn *Conn
		conn     net.Conn
	)
	if target.Jump != nil {
		jumpConn, err = s.dial(ctx, *target.Jump, depth+1)
		if err != nil {
			return nil, wrapJump(target.Jump, err)
		}
		conn, err = jumpConn.Client.DialContext(ctx, "tcp", hostKey)
		if err != nil {
			jumpConn.Close()
			return nil, wrapJump(target.Jump, fmt.Errorf("could not reach %s through the jump host: %w", hostKey, err))
		}
	} else {
		conn, err = dialTransport(ctx, target)
		if err != nil {
			return nil, err
		}
	}

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	var (
		hkErr     *HostKeyError
		lookupErr error
		observed  hostkey.Info
	)
	cfg := &ssh.ClientConfig{
		User:          target.Username,
		Auth:          methods,
		ClientVersion: clientVersion,
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			info := hostkey.InfoFor(hostKey, key)
			pinned, err := s.lookup(ctx, hostKey)
			if err != nil {
				lookupErr = err
				return fmt.Errorf("%w: %v", ErrHostKeyLookup, err)
			}
			if pinned == nil {
				hkErr = &HostKeyError{HostKey: hostKey, Observed: info, Unknown: true}
				return hkErr
			}
			if pinned.Fingerprint != info.Fingerprint {
				expected := *pinned
				hkErr = &HostKeyError{HostKey: hostKey, Observed: info, Expected: &expected}
				return hkErr
			}
			observed = info
			return nil
		},
	}

	sshConn, chans, reqs, err := ssh.NewClientConn(conn, hostKey, cfg)
	if err != nil {
		_ = conn.Close()
		if jumpConn != nil {
			_ = jumpConn.Close()
		}
		// Handshake errors belong to the target itself, not to its jump host;
		// only errors from dialing the jump chain are wrapped with jump context.
		switch {
		case hkErr != nil:
			return nil, hkErr
		case lookupErr != nil:
			return nil, fmt.Errorf("%w: %v", ErrHostKeyLookup, lookupErr)
		case strings.Contains(err.Error(), "unable to authenticate"):
			return nil, fmt.Errorf("%w: %v", ErrAuthFailed, err)
		default:
			return nil, err
		}
	}
	_ = conn.SetDeadline(time.Time{})

	client := ssh.NewClient(sshConn, chans, reqs)
	var jumps []*ssh.Client
	if jumpConn != nil {
		jumps = append(jumps, jumpConn.jumps...)
		jumps = append(jumps, jumpConn.Client)
	}
	return &Conn{
		Client:        client,
		HostKey:       observed,
		ServerVersion: string(sshConn.ServerVersion()),
		jumps:         jumps,
	}, nil
}

func authMethods(a Auth) ([]ssh.AuthMethod, error) {
	switch a.Type {
	case "password":
		if a.Password == "" {
			return nil, errors.New("sshconn: password authentication requires a password")
		}
		return []ssh.AuthMethod{ssh.Password(a.Password)}, nil
	case "private_key":
		if len(a.PrivateKey) == 0 {
			return nil, errors.New("sshconn: private key authentication requires a private key")
		}
		var (
			signer ssh.Signer
			err    error
		)
		if a.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(a.PrivateKey, []byte(a.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(a.PrivateKey)
		}
		if err != nil {
			var missing *ssh.PassphraseMissingError
			if errors.As(err, &missing) {
				return nil, ErrPassphraseRequired
			}
			return nil, fmt.Errorf("%w: %v", ErrPrivateKeyInvalid, err)
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedAuth, a.Type)
	}
}

func wrapJump(jump *Target, err error) error {
	if jump == nil || err == nil {
		return err
	}
	name := jump.Name
	if name == "" {
		name = jump.Address
	}
	return &jumpError{host: name, err: err}
}

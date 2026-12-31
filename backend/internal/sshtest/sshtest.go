// Package sshtest provides small in-process SSH servers, proxy servers and key
// helpers for tests. It is not used by production code.
package sshtest

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	pkgsftp "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// ServerOptions configures an in-process SSH server.
type ServerOptions struct {
	// Username restricts password/public-key authentication to this user when
	// non-empty.
	Username string
	// Password enables password authentication when non-empty.
	Password string
	// PublicKeys enables public-key authentication for these keys.
	PublicKeys []ssh.PublicKey
	// HostSigner is the server host key. An ed25519 key is generated when nil.
	HostSigner ssh.Signer
	// ServerVersion is the SSH identification string; defaults to
	// "SSH-2.0-DunlinTest".
	ServerVersion string
	// ShellHandler, when set, receives each accepted "shell" request. It runs
	// in its own goroutine and owns reading from and writing to the shell
	// channel; the server keeps replying to window-change and other channel
	// requests. When nil, shell input is drained and discarded (the behavior
	// used by connection tests).
	ShellHandler func(*Shell)
	// SFTPRoot, when set, serves the "sftp" subsystem with pkg/sftp's server,
	// using this local directory as the working directory for relative paths.
	// Absolute paths are still resolved against the real filesystem, exactly
	// like a real SFTP server, so tests should keep their paths under a
	// temporary directory.
	SFTPRoot string
	// ExecHandler, when set, receives each accepted "exec" request with the
	// command string. It runs in its own goroutine and owns the session
	// channel: it should write stdout/stderr and call Exit with the status.
	// When nil, exec requests are refused (as before, existing tests are
	// unaffected).
	ExecHandler func(*Exec, string)
}

// Shell is a server-side shell handed to ServerOptions.ShellHandler.
type Shell struct {
	ch ssh.Channel
}

// Read reads client input from the shell.
func (s *Shell) Read(p []byte) (int, error) { return s.ch.Read(p) }

// Write sends output to the client.
func (s *Shell) Write(p []byte) (int, error) { return s.ch.Write(p) }

// WriteString sends a string to the client.
func (s *Shell) WriteString(text string) (int, error) { return s.ch.Write([]byte(text)) }

// Exit sends exit-status and closes the shell channel.
func (s *Shell) Exit(status uint32) error {
	_, err := s.ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
	_ = s.ch.Close()
	return err
}

// Close closes the shell channel without sending an exit status.
func (s *Shell) Close() error { return s.ch.Close() }

// Exec is a server-side session handed to ServerOptions.ExecHandler.
type Exec struct {
	ch ssh.Channel
}

// Read reads anything the client sends on stdin (usually nothing).
func (e *Exec) Read(p []byte) (int, error) { return e.ch.Read(p) }

// Write sends bytes to the client's stdout.
func (e *Exec) Write(p []byte) (int, error) { return e.ch.Write(p) }

// WriteString sends a string to the client's stdout.
func (e *Exec) WriteString(text string) (int, error) { return e.ch.Write([]byte(text)) }

// WriteStderr sends bytes to the client's stderr.
func (e *Exec) WriteStderr(p []byte) (int, error) {
	_, err := e.ch.Stderr().Write(p)
	return len(p), err
}

// WriteStderrString sends a string to the client's stderr.
func (e *Exec) WriteStderrString(text string) (int, error) {
	_, err := e.ch.Stderr().Write([]byte(text))
	return len(text), err
}

// Exit sends exit-status and closes the session channel.
func (e *Exec) Exit(status uint32) error {
	_, err := e.ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
	_ = e.ch.Close()
	return err
}

// Close closes the session channel without sending an exit status.
func (e *Exec) Close() error { return e.ch.Close() }

// Server is an in-process SSH server that authenticates clients, accepts
// "session" channels and forwards "direct-tcpip" channels (used for jump-host
// tests). Subsystem requests for "sftp" are accepted so tests can verify that
// connections obtained through the unified path are usable for SFTP.
type Server struct {
	ln           net.Listener
	config       *ssh.ServerConfig
	shellHandler func(*Shell)
	sftpRoot     string
	execHandler  func(*Exec, string)
	hostKey      ssh.PublicKey
	version      []byte
	mu           sync.Mutex
	conns        map[net.Conn]struct{}
	closed       bool
	direct       atomic.Int64
	keepalives   atomic.Int64
	wg           sync.WaitGroup
}

// NewServer starts an SSH server on 127.0.0.1 with an ephemeral port.
func NewServer(opts ServerOptions) (*Server, error) {
	signer := opts.HostSigner
	if signer == nil {
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, fmt.Errorf("sshtest: generate host key: %w", err)
		}
		signer, err = ssh.NewSignerFromKey(priv)
		if err != nil {
			return nil, fmt.Errorf("sshtest: host signer: %w", err)
		}
	}
	version := opts.ServerVersion
	if version == "" {
		version = "SSH-2.0-DunlinTest"
	}
	cfg := &ssh.ServerConfig{ServerVersion: version}
	if opts.Password != "" {
		cfg.PasswordCallback = func(c ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if opts.Username != "" && c.User() != opts.Username {
				return nil, errors.New("unexpected username")
			}
			if subtle.ConstantTimeCompare(password, []byte(opts.Password)) == 1 {
				return nil, nil
			}
			return nil, errors.New("password rejected")
		}
	}
	if len(opts.PublicKeys) > 0 {
		cfg.PublicKeyCallback = func(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if opts.Username != "" && c.User() != opts.Username {
				return nil, errors.New("unexpected username")
			}
			for _, allowed := range opts.PublicKeys {
				if bytes.Equal(allowed.Marshal(), key.Marshal()) {
					return nil, nil
				}
			}
			return nil, errors.New("public key rejected")
		}
	}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("sshtest: listen: %w", err)
	}
	s := &Server{
		ln:           ln,
		config:       cfg,
		hostKey:      signer.PublicKey(),
		version:      []byte(version),
		conns:        make(map[net.Conn]struct{}),
		shellHandler: opts.ShellHandler,
		sftpRoot:     opts.SFTPRoot,
		execHandler:  opts.ExecHandler,
	}
	go s.acceptLoop()
	return s, nil
}

func (s *Server) acceptLoop() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		if !s.track(conn) {
			_ = conn.Close()
			return
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer s.untrack(conn)
			s.handleConn(conn)
		}()
	}
}

func (s *Server) track(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.conns[conn] = struct{}{}
	return true
}

func (s *Server) untrack(conn net.Conn) {
	s.mu.Lock()
	delete(s.conns, conn)
	s.mu.Unlock()
}

// Close stops the listener and closes all tracked connections.
func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	err := s.ln.Close()
	conns := make([]net.Conn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
	return err
}

// Addr is the server's 127.0.0.1:port listen address.
func (s *Server) Addr() string { return s.ln.Addr().String() }

// Host is the server's 127.0.0.1 host part.
func (s *Server) Host() string {
	host, _, _ := net.SplitHostPort(s.Addr())
	return host
}

// Port is the server's port.
func (s *Server) Port() int {
	_, portText, _ := net.SplitHostPort(s.Addr())
	port, _ := strconv.Atoi(portText)
	return port
}

// HostKey returns the server's public host key.
func (s *Server) HostKey() ssh.PublicKey { return s.hostKey }

// Fingerprint returns the OpenSSH SHA256 fingerprint of the server host key.
func (s *Server) Fingerprint() string { return ssh.FingerprintSHA256(s.hostKey) }

// DirectTCPIPCount returns how many direct-tcpip channels the server accepted.
func (s *Server) DirectTCPIPCount() int64 { return s.direct.Load() }

func (s *Server) handleConn(conn net.Conn) {
	sshConn, chans, reqs, err := ssh.NewServerConn(conn, s.config)
	if err != nil {
		return
	}
	defer sshConn.Close()
	go s.handleGlobalRequests(reqs)
	for newChannel := range chans {
		switch newChannel.ChannelType() {
		case "session":
			ch, chReqs, err := newChannel.Accept()
			if err != nil {
				continue
			}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				s.handleSession(ch, chReqs)
			}()
		case "direct-tcpip":
			s.direct.Add(1)
			var payload directTCPIPPayload
			if err := ssh.Unmarshal(newChannel.ExtraData(), &payload); err != nil {
				_ = newChannel.Reject(ssh.Prohibited, "bad direct-tcpip payload")
				continue
			}
			ch, chReqs, err := newChannel.Accept()
			if err != nil {
				continue
			}
			go ssh.DiscardRequests(chReqs)
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				s.handleDirectTCPIP(ch, payload)
			}()
		default:
			_ = newChannel.Reject(ssh.UnknownChannelType, "unsupported channel type")
		}
	}
}

type directTCPIPPayload struct {
	DestAddr   string
	DestPort   uint32
	OriginAddr string
	OriginPort uint32
}

// handleGlobalRequests answers connection-level requests. OpenSSH-style
// keepalive requests are counted so tests can assert that the client sends
// them; all requests are answered with failure (a reply still proves the
// connection is alive, matching OpenSSH's behavior for unknown requests).
func (s *Server) handleGlobalRequests(reqs <-chan *ssh.Request) {
	for req := range reqs {
		if req.Type == "keepalive@openssh.com" {
			s.keepalives.Add(1)
		}
		if req.WantReply {
			_ = req.Reply(false, nil)
		}
	}
}

// Keepalives returns how many keepalive@openssh.com global requests the
// server has received.
func (s *Server) Keepalives() int64 { return s.keepalives.Load() }

func (s *Server) handleSession(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer ch.Close()
	shellStarted := false
	execStarted := false
	for req := range reqs {
		switch req.Type {
		case "subsystem":
			var payload struct{ Name string }
			ok := ssh.Unmarshal(req.Payload, &payload) == nil && payload.Name == "sftp"
			if ok && s.sftpRoot != "" {
				_ = req.Reply(true, nil)
				server, err := pkgsftp.NewServer(ch, pkgsftp.WithServerWorkingDirectory(s.sftpRoot))
				if err != nil {
					return
				}
				_ = server.Serve()
				return
			}
			_ = req.Reply(ok, nil)
			if ok && s.shellHandler == nil {
				// The subsystem is accepted but not served: drain its data so
				// the channel does not fill up (connection tests only check
				// that the subsystem request succeeds).
				go io.Copy(io.Discard, ch)
			}
		case "env", "pty-req", "window-change":
			_ = req.Reply(true, nil)
		case "shell":
			ok := !shellStarted
			_ = req.Reply(ok, nil)
			if ok && s.shellHandler != nil {
				shellStarted = true
				shell := &Shell{ch: ch}
				s.wg.Add(1)
				go func() {
					defer s.wg.Done()
					s.shellHandler(shell)
				}()
			} else if ok {
				// No shell handler: accept the shell and drain its input so the
				// channel cannot fill up (connection tests).
				go io.Copy(io.Discard, ch)
			}
		case "exec":
			var payload struct{ Command string }
			ok := !execStarted && !shellStarted && s.execHandler != nil &&
				ssh.Unmarshal(req.Payload, &payload) == nil
			_ = req.Reply(ok, nil)
			if ok {
				execStarted = true
				exec := &Exec{ch: ch}
				s.wg.Add(1)
				go func(cmd string) {
					defer s.wg.Done()
					s.execHandler(exec, cmd)
				}(payload.Command)
			}
		default:
			_ = req.Reply(false, nil)
		}
	}
}

func (s *Server) handleDirectTCPIP(ch ssh.Channel, payload directTCPIPPayload) {
	defer ch.Close()
	dest := net.JoinHostPort(payload.DestAddr, strconv.Itoa(int(payload.DestPort)))
	target, err := net.DialTimeout("tcp", dest, 3*time.Second)
	if err != nil {
		return
	}
	if !s.track(target) {
		_ = target.Close()
		return
	}
	defer s.untrack(target)
	defer target.Close()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(target, ch)
		if tcp, ok := target.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(ch, target)
		_ = ch.CloseWrite()
	}()
	wg.Wait()
}

// ClientKey is a generated client key for tests.
type ClientKey struct {
	Signer ssh.Signer
	public ssh.PublicKey
	priv   crypto.PrivateKey
}

// NewClientKey generates an ed25519 client key.
func NewClientKey() (*ClientKey, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("sshtest: generate client key: %w", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil, fmt.Errorf("sshtest: client signer: %w", err)
	}
	return &ClientKey{Signer: signer, public: signer.PublicKey(), priv: priv}, nil
}

// PublicKey returns the client's public key.
func (k *ClientKey) PublicKey() ssh.PublicKey { return k.public }

// PrivateKeyPEM returns the unencrypted OpenSSH private key encoding.
func (k *ClientKey) PrivateKeyPEM() ([]byte, error) {
	block, err := ssh.MarshalPrivateKey(k.priv, "")
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(block), nil
}

// EncryptedPrivateKeyPEM returns the passphrase-protected OpenSSH private key
// encoding.
func (k *ClientKey) EncryptedPrivateKeyPEM(passphrase string) ([]byte, error) {
	block, err := ssh.MarshalPrivateKeyWithPassphrase(k.priv, "", []byte(passphrase))
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(block), nil
}

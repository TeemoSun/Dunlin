package sshconn

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/teemosun/dunlin/backend/internal/hostkey"
	"github.com/teemosun/dunlin/backend/internal/sshtest"
)

func serverInfo(s *sshtest.Server) hostkey.Info {
	return hostkey.InfoFor(hostkey.HostKey(s.Host(), s.Port()), s.HostKey())
}

func pinnedLookup(infos ...hostkey.Info) func(context.Context, string) (*hostkey.Info, error) {
	m := make(map[string]hostkey.Info, len(infos))
	for _, info := range infos {
		m[info.HostKey] = info
	}
	return func(_ context.Context, hostKey string) (*hostkey.Info, error) {
		if info, ok := m[hostKey]; ok {
			cp := info
			return &cp, nil
		}
		return nil, nil
	}
}

func newService(t *testing.T, lookup func(context.Context, string) (*hostkey.Info, error)) *Service {
	t.Helper()
	svc, err := New(Options{Lookup: lookup, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}

func passwordTarget(s *sshtest.Server, username, password string) Target {
	return Target{
		Address:  s.Host(),
		Port:     s.Port(),
		Username: username,
		Auth:     Auth{Type: "password", Password: password},
	}
}

func TestNewRequiresLookup(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("expected error without Lookup")
	}
}

func TestDialPasswordAndSessionReuse(t *testing.T) {
	srv, err := sshtest.NewServer(sshtest.ServerOptions{Username: "alice", Password: "secret"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()
	svc := newService(t, pinnedLookup(serverInfo(srv)))

	conn, err := svc.Dial(context.Background(), passwordTarget(srv, "alice", "secret"))
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()
	if conn.HostKey.Fingerprint != srv.Fingerprint() {
		t.Errorf("host key fingerprint = %q, want %q", conn.HostKey.Fingerprint, srv.Fingerprint())
	}
	if !strings.HasPrefix(conn.ServerVersion, "SSH-2.0-DunlinTest") {
		t.Errorf("ServerVersion = %q", conn.ServerVersion)
	}
	if conn.Latency < 0 {
		t.Errorf("Latency = %v", conn.Latency)
	}

	// The returned client must be usable by terminal/SFTP callers: open a
	// session and request the sftp subsystem through the same connection.
	session, err := conn.Client.NewSession()
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer session.Close()
	if err := session.RequestSubsystem("sftp"); err != nil {
		t.Fatalf("RequestSubsystem(sftp): %v", err)
	}
}

func TestDialPasswordRejected(t *testing.T) {
	srv, err := sshtest.NewServer(sshtest.ServerOptions{Username: "alice", Password: "secret"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()
	svc := newService(t, pinnedLookup(serverInfo(srv)))

	_, err = svc.Dial(context.Background(), passwordTarget(srv, "alice", "wrong"))
	if err == nil {
		t.Fatal("expected authentication failure")
	}
	if !errors.Is(err, ErrAuthFailed) {
		t.Errorf("error = %v, want ErrAuthFailed", err)
	}

	_, err = svc.Dial(context.Background(), passwordTarget(srv, "bob", "secret"))
	if !errors.Is(err, ErrAuthFailed) {
		t.Errorf("wrong username: error = %v, want ErrAuthFailed", err)
	}
}

func TestDialPrivateKeyAndPassphrase(t *testing.T) {
	key, err := sshtest.NewClientKey()
	if err != nil {
		t.Fatalf("NewClientKey: %v", err)
	}
	srv, err := sshtest.NewServer(sshtest.ServerOptions{Username: "alice", PublicKeys: []ssh.PublicKey{key.PublicKey()}})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()
	svc := newService(t, pinnedLookup(serverInfo(srv)))

	plainPEM, err := key.PrivateKeyPEM()
	if err != nil {
		t.Fatalf("PrivateKeyPEM: %v", err)
	}
	encryptedPEM, err := key.EncryptedPrivateKeyPEM("key-passphrase")
	if err != nil {
		t.Fatalf("EncryptedPrivateKeyPEM: %v", err)
	}

	base := func() Target {
		return Target{
			Address:  srv.Host(),
			Port:     srv.Port(),
			Username: "alice",
			Auth:     Auth{Type: "private_key"},
		}
	}

	// Unencrypted key.
	target := base()
	target.Auth.PrivateKey = plainPEM
	conn, err := svc.Dial(context.Background(), target)
	if err != nil {
		t.Fatalf("Dial with plain key: %v", err)
	}
	conn.Close()

	// Encrypted key with the correct passphrase.
	target = base()
	target.Auth.PrivateKey = encryptedPEM
	target.Auth.Passphrase = "key-passphrase"
	conn, err = svc.Dial(context.Background(), target)
	if err != nil {
		t.Fatalf("Dial with encrypted key: %v", err)
	}
	conn.Close()

	// Missing passphrase for an encrypted key.
	target = base()
	target.Auth.PrivateKey = encryptedPEM
	if _, err := svc.Dial(context.Background(), target); !errors.Is(err, ErrPassphraseRequired) {
		t.Errorf("missing passphrase: error = %v, want ErrPassphraseRequired", err)
	}

	// Wrong passphrase.
	target = base()
	target.Auth.PrivateKey = encryptedPEM
	target.Auth.Passphrase = "wrong-passphrase"
	if _, err := svc.Dial(context.Background(), target); !errors.Is(err, ErrPrivateKeyInvalid) {
		t.Errorf("wrong passphrase: error = %v, want ErrPrivateKeyInvalid", err)
	}

	// Key rejected by the server.
	otherKey, err := sshtest.NewClientKey()
	if err != nil {
		t.Fatalf("NewClientKey: %v", err)
	}
	otherPEM, err := otherKey.PrivateKeyPEM()
	if err != nil {
		t.Fatalf("PrivateKeyPEM: %v", err)
	}
	target = base()
	target.Auth.PrivateKey = otherPEM
	if _, err := svc.Dial(context.Background(), target); !errors.Is(err, ErrAuthFailed) {
		t.Errorf("unauthorized key: error = %v, want ErrAuthFailed", err)
	}
}

func TestDialUnknownHostKey(t *testing.T) {
	srv, err := sshtest.NewServer(sshtest.ServerOptions{Username: "alice", Password: "secret"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()
	svc := newService(t, pinnedLookup())

	_, err = svc.Dial(context.Background(), passwordTarget(srv, "alice", "secret"))
	var hk *HostKeyError
	if !errors.As(err, &hk) {
		t.Fatalf("error = %v, want *HostKeyError", err)
	}
	if !hk.Unknown {
		t.Error("Unknown = false, want true for an unpinned host")
	}
	if hk.HostKey != hostkey.HostKey(srv.Host(), srv.Port()) {
		t.Errorf("HostKey = %q", hk.HostKey)
	}
	if hk.Observed.Fingerprint != srv.Fingerprint() {
		t.Errorf("Observed.Fingerprint = %q, want %q", hk.Observed.Fingerprint, srv.Fingerprint())
	}
	if hk.Expected != nil {
		t.Errorf("Expected = %+v, want nil", hk.Expected)
	}
}

func TestDialChangedHostKeyIsRejected(t *testing.T) {
	srv, err := sshtest.NewServer(sshtest.ServerOptions{Username: "alice", Password: "secret"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	// Pin a different key for the same host:port, as if the server's key had
	// changed after the administrator trusted it.
	other, err := sshtest.NewClientKey()
	if err != nil {
		t.Fatalf("NewClientKey: %v", err)
	}
	wrong := hostkey.InfoFor(hostkey.HostKey(srv.Host(), srv.Port()), other.PublicKey())
	svc := newService(t, pinnedLookup(wrong))

	_, err = svc.Dial(context.Background(), passwordTarget(srv, "alice", "secret"))
	var hk *HostKeyError
	if !errors.As(err, &hk) {
		t.Fatalf("error = %v, want *HostKeyError", err)
	}
	if hk.Unknown {
		t.Error("Unknown = true, want false for a changed host key")
	}
	if hk.Expected == nil || hk.Expected.Fingerprint != wrong.Fingerprint {
		t.Errorf("Expected = %+v, want pinned fingerprint %s", hk.Expected, wrong.Fingerprint)
	}
	if hk.Observed.Fingerprint != srv.Fingerprint() {
		t.Errorf("Observed = %q, want %q", hk.Observed.Fingerprint, srv.Fingerprint())
	}
	if !strings.Contains(hk.Error(), "has changed") {
		t.Errorf("error message = %q, want it to mention the change", hk.Error())
	}
}

func TestDialThroughProxies(t *testing.T) {
	srv, err := sshtest.NewServer(sshtest.ServerOptions{Username: "alice", Password: "secret"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()
	svc := newService(t, pinnedLookup(serverInfo(srv)))

	cases := []struct {
		name     string
		kind     string
		user     string
		pass     string
		authUser string
		authPass string
		wantErr  bool
	}{
		{"socks5 no auth", "socks5", "", "", "", "", false},
		{"socks5 auth", "socks5", "proxy-user", "proxy-pass", "proxy-user", "proxy-pass", false},
		{"socks5 wrong password", "socks5", "proxy-user", "proxy-pass", "proxy-user", "wrong", true},
		{"http no auth", "http", "", "", "", "", false},
		{"http auth", "http", "proxy-user", "proxy-pass", "proxy-user", "proxy-pass", false},
		{"http wrong password", "http", "proxy-user", "proxy-pass", "proxy-user", "wrong", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			proxy, err := sshtest.NewProxy(tc.kind, tc.user, tc.pass)
			if err != nil {
				t.Fatalf("NewProxy: %v", err)
			}
			defer proxy.Close()
			target := passwordTarget(srv, "alice", "secret")
			target.Proxy = Proxy{
				Type:     tc.kind,
				Host:     proxy.Host(),
				Port:     proxy.Port(),
				Username: tc.authUser,
				Password: tc.authPass,
			}
			conn, err := svc.Dial(context.Background(), target)
			if tc.wantErr {
				if err == nil {
					conn.Close()
					t.Fatal("expected proxy failure")
				}
				return
			}
			if err != nil {
				t.Fatalf("Dial through %s proxy: %v", tc.kind, err)
			}
			conn.Close()
		})
	}
}

func TestDialThroughJumpHost(t *testing.T) {
	target, err := sshtest.NewServer(sshtest.ServerOptions{Username: "target", Password: "target-pass"})
	if err != nil {
		t.Fatalf("NewServer(target): %v", err)
	}
	defer target.Close()
	jump, err := sshtest.NewServer(sshtest.ServerOptions{Username: "jump", Password: "jump-pass"})
	if err != nil {
		t.Fatalf("NewServer(jump): %v", err)
	}
	defer jump.Close()

	svc := newService(t, pinnedLookup(serverInfo(target), serverInfo(jump)))
	tgt := passwordTarget(target, "target", "target-pass")
	tgt.Jump = &Target{
		Name:     "bastion",
		Address:  jump.Host(),
		Port:     jump.Port(),
		Username: "jump",
		Auth:     Auth{Type: "password", Password: "jump-pass"},
	}
	conn, err := svc.Dial(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Dial through jump: %v", err)
	}
	if jump.DirectTCPIPCount() != 1 {
		t.Errorf("jump direct-tcpip channels = %d, want 1", jump.DirectTCPIPCount())
	}
	if conn.HostKey.Fingerprint != target.Fingerprint() {
		t.Errorf("target host key = %q, want %q", conn.HostKey.Fingerprint, target.Fingerprint())
	}
	if err := conn.Close(); err != nil {
		t.Logf("Close: %v", err)
	}
}

func TestJumpHostKeyUnknownPropagatesJumpIdentity(t *testing.T) {
	target, err := sshtest.NewServer(sshtest.ServerOptions{Username: "target", Password: "target-pass"})
	if err != nil {
		t.Fatalf("NewServer(target): %v", err)
	}
	defer target.Close()
	jump, err := sshtest.NewServer(sshtest.ServerOptions{Username: "jump", Password: "jump-pass"})
	if err != nil {
		t.Fatalf("NewServer(jump): %v", err)
	}
	defer jump.Close()

	// Only the target key is pinned; the jump host's key is unknown.
	svc := newService(t, pinnedLookup(serverInfo(target)))
	tgt := passwordTarget(target, "target", "target-pass")
	tgt.Jump = &Target{
		Name:     "bastion",
		Address:  jump.Host(),
		Port:     jump.Port(),
		Username: "jump",
		Auth:     Auth{Type: "password", Password: "jump-pass"},
	}
	_, err = svc.Dial(context.Background(), tgt)
	var hk *HostKeyError
	if !errors.As(err, &hk) {
		t.Fatalf("error = %v, want *HostKeyError", err)
	}
	if hk.HostKey != hostkey.HostKey(jump.Host(), jump.Port()) {
		t.Errorf("host key error is for %q, want the jump host %q", hk.HostKey, hostkey.HostKey(jump.Host(), jump.Port()))
	}
	if !strings.Contains(err.Error(), "jump host") {
		t.Errorf("error = %q, want jump host context", err)
	}
}

func TestJumpHostAuthFailure(t *testing.T) {
	target, err := sshtest.NewServer(sshtest.ServerOptions{Username: "target", Password: "target-pass"})
	if err != nil {
		t.Fatalf("NewServer(target): %v", err)
	}
	defer target.Close()
	jump, err := sshtest.NewServer(sshtest.ServerOptions{Username: "jump", Password: "jump-pass"})
	if err != nil {
		t.Fatalf("NewServer(jump): %v", err)
	}
	defer jump.Close()
	svc := newService(t, pinnedLookup(serverInfo(target), serverInfo(jump)))

	tgt := passwordTarget(target, "target", "target-pass")
	tgt.Jump = &Target{
		Name:     "bastion",
		Address:  jump.Host(),
		Port:     jump.Port(),
		Username: "jump",
		Auth:     Auth{Type: "password", Password: "wrong"},
	}
	_, err = svc.Dial(context.Background(), tgt)
	if !errors.Is(err, ErrAuthFailed) {
		t.Errorf("error = %v, want ErrAuthFailed", err)
	}
	if !strings.Contains(err.Error(), "jump host") {
		t.Errorf("error = %q, want jump host context", err)
	}
}

func TestJumpHostChain(t *testing.T) {
	target, err := sshtest.NewServer(sshtest.ServerOptions{Username: "target", Password: "target-pass"})
	if err != nil {
		t.Fatalf("NewServer(target): %v", err)
	}
	defer target.Close()
	jumpA, err := sshtest.NewServer(sshtest.ServerOptions{Username: "a", Password: "a-pass"})
	if err != nil {
		t.Fatalf("NewServer(jumpA): %v", err)
	}
	defer jumpA.Close()
	jumpB, err := sshtest.NewServer(sshtest.ServerOptions{Username: "b", Password: "b-pass"})
	if err != nil {
		t.Fatalf("NewServer(jumpB): %v", err)
	}
	defer jumpB.Close()
	svc := newService(t, pinnedLookup(serverInfo(target), serverInfo(jumpA), serverInfo(jumpB)))

	tgt := passwordTarget(target, "target", "target-pass")
	tgt.Jump = &Target{
		Name:     "a",
		Address:  jumpA.Host(),
		Port:     jumpA.Port(),
		Username: "a",
		Auth:     Auth{Type: "password", Password: "a-pass"},
		Jump: &Target{
			Name:     "b",
			Address:  jumpB.Host(),
			Port:     jumpB.Port(),
			Username: "b",
			Auth:     Auth{Type: "password", Password: "b-pass"},
		},
	}
	conn, err := svc.Dial(context.Background(), tgt)
	if err != nil {
		t.Fatalf("Dial through jump chain: %v", err)
	}
	defer conn.Close()
	if jumpA.DirectTCPIPCount() != 1 || jumpB.DirectTCPIPCount() != 1 {
		t.Errorf("direct-tcpip counts: a=%d b=%d, want 1/1", jumpA.DirectTCPIPCount(), jumpB.DirectTCPIPCount())
	}
	if conn.HostKey.Fingerprint != target.Fingerprint() {
		t.Error("target host key fingerprint mismatch")
	}
}

func TestHostKeyLookupError(t *testing.T) {
	srv, err := sshtest.NewServer(sshtest.ServerOptions{Username: "alice", Password: "secret"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()
	svc := newService(t, func(context.Context, string) (*hostkey.Info, error) {
		return nil, errors.New("database unavailable")
	})
	_, err = svc.Dial(context.Background(), passwordTarget(srv, "alice", "secret"))
	if !errors.Is(err, ErrHostKeyLookup) {
		t.Errorf("error = %v, want ErrHostKeyLookup", err)
	}
}

func TestDialTimesOut(t *testing.T) {
	// A listener that accepts TCP connections but never speaks SSH.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				_, _ = io.Copy(io.Discard, c)
				_ = c.Close()
			}(conn)
		}
	}()
	host, portText, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("split listener addr: %v", err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatalf("parse listener port: %v", err)
	}
	svc, err := New(Options{Lookup: pinnedLookup(), Timeout: 150 * time.Millisecond})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	start := time.Now()
	_, err = svc.Dial(context.Background(), Target{
		Address: host, Port: port, Username: "alice",
		Auth: Auth{Type: "password", Password: "secret"},
	})
	if err == nil {
		t.Fatal("expected handshake timeout")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("Dial took %v, expected it to respect the 150ms timeout", elapsed)
	}
}

package hosts

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/database"
	"github.com/teemosun/dunlin/backend/internal/hostkey"
	"github.com/teemosun/dunlin/backend/internal/hoststore"
	"github.com/teemosun/dunlin/backend/internal/secretbox"
	"github.com/teemosun/dunlin/backend/internal/sshconn"
	"github.com/teemosun/dunlin/backend/internal/sshtest"
)

// newServiceForTest wires a host service against a real temporary SQLite
// database and the in-process SSH test server helpers.
func newServiceForTest(t *testing.T) *Service {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "hosts-test.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	clock := func() time.Time { return time.Now().UTC().Truncate(time.Second) }
	if err := database.Migrate(ctx, db, clock()); err != nil {
		t.Fatalf("database.Migrate: %v", err)
	}
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	box, err := secretbox.New(key)
	if err != nil {
		t.Fatalf("secretbox.New: %v", err)
	}
	signer, err := hostkey.NewTokenSigner(key, 10*time.Minute)
	if err != nil {
		t.Fatalf("hostkey.NewTokenSigner: %v", err)
	}
	hstore := hoststore.New(db)
	dialer, err := sshconn.New(sshconn.Options{
		Lookup: func(ctx context.Context, hostKey string) (*hostkey.Info, error) {
			kh, err := hstore.GetKnownHostByHostKey(ctx, hostKey)
			if errors.Is(err, hoststore.ErrNotFound) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			return &hostkey.Info{
				HostKey:     kh.HostKey,
				Algorithm:   kh.Algorithm,
				PublicKey:   kh.PublicKey,
				Fingerprint: kh.FingerprintSHA256,
			}, nil
		},
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("sshconn.New: %v", err)
	}
	svc, err := New(Options{
		Store:  hstore,
		Audit:  audit.New(db, clock),
		Box:    box,
		Dialer: dialer,
		Signer: signer,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:    clock,
	})
	if err != nil {
		t.Fatalf("hosts.New: %v", err)
	}
	return svc
}

func TestDialHostIsReusableForSFTP(t *testing.T) {
	ctx := context.Background()
	svc := newServiceForTest(t)
	srv, err := sshtest.NewServer(sshtest.ServerOptions{Username: "deploy", Password: "ssh-password"})
	if err != nil {
		t.Fatalf("sshtest.NewServer: %v", err)
	}
	defer srv.Close()
	actor := Actor{UserID: 1, Username: "admin", IP: "127.0.0.1"}

	host, err := svc.CreateHost(ctx, Input{
		Name: "App", Address: srv.Host(), Port: srv.Port(), Username: "deploy",
	}, actor)
	if err != nil {
		t.Fatalf("CreateHost: %v", err)
	}
	if _, err := svc.SetCredential(ctx, host.ID, CredentialInput{Password: "ssh-password"}, actor); err != nil {
		t.Fatalf("SetCredential: %v", err)
	}

	// An untrusted host key is refused; the caller receives the observed key and
	// a confirmation token instead of a connection.
	_, err = svc.DialHost(ctx, host.ID)
	var ce *ConnectionError
	if !errors.As(err, &ce) {
		t.Fatalf("DialHost error = %v, want *ConnectionError", err)
	}
	if ce.Code != ResultHostKeyUnverified || ce.HostKey == nil || ce.HostKey.Fingerprint != srv.Fingerprint() || ce.PendingToken == "" {
		t.Fatalf("unexpected unverified-key error: %+v", ce)
	}

	// After explicit confirmation the same entry point returns a usable client.
	if _, err := svc.TrustKnownHost(ctx, TrustInput{Token: ce.PendingToken}, actor); err != nil {
		t.Fatalf("TrustKnownHost: %v", err)
	}
	conn, err := svc.DialHost(ctx, host.ID)
	if err != nil {
		t.Fatalf("DialHost after trust: %v", err)
	}
	defer conn.Close()
	if conn.HostKey.Fingerprint != srv.Fingerprint() {
		t.Errorf("DialHost host key = %q, want %q", conn.HostKey.Fingerprint, srv.Fingerprint())
	}

	// SFTP (and terminal/monitoring callers) use the same client and therefore
	// the same proxy/jump path and host-key verification.
	session, err := conn.Client.NewSession()
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	if err := session.RequestSubsystem("sftp"); err != nil {
		t.Fatalf("RequestSubsystem(sftp): %v", err)
	}
	_ = session.Close()

	// Unknown hosts are reported as a domain not_found error.
	_, err = svc.DialHost(ctx, 999999)
	var hostErr *Error
	if !errors.As(err, &hostErr) || hostErr.Code != CodeNotFound {
		t.Errorf("DialHost(unknown) error = %v, want *Error not_found", err)
	}
}

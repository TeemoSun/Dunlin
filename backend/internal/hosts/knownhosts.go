package hosts

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/hoststore"
)

// ListKnownHosts returns all pinned SSH host keys ordered by host_key.
func (s *Service) ListKnownHosts(ctx context.Context) (KnownHostList, error) {
	rows, err := s.store.ListKnownHosts(ctx)
	if err != nil {
		return KnownHostList{}, err
	}
	out := make([]KnownHostView, 0, len(rows))
	for i := range rows {
		out = append(out, knownHostView(&rows[i]))
	}
	return KnownHostList{KnownHosts: out}, nil
}

// TrustKnownHost pins the host key described by a pending token.
//
// The token was issued by this server after observing the key during a
// connection attempt, so the client cannot forge a key. Trust is still bound to
// the authenticated administrator's explicit confirmation (this API call).
// If a different key is already pinned for the same host:port, the request is
// refused with 409 host_key_mismatch; the administrator must remove the pinned
// entry first.
func (s *Service) TrustKnownHost(ctx context.Context, in TrustInput, actor Actor) (TrustResult, error) {
	token := strings.TrimSpace(in.Token)
	if token == "" {
		return TrustResult{}, validationError("token is required")
	}
	info, err := s.signer.Verify(token, s.currentTime())
	if err != nil {
		return TrustResult{}, newError(CodeHostKeyTokenInvalid, "The host key confirmation token is invalid or has expired. Test the connection again.")
	}
	pinned, created, conflict, err := s.store.TrustKnownHost(
		ctx, info.HostKey, info.Algorithm, info.PublicKey, info.Fingerprint, s.currentTime(),
	)
	if err != nil {
		return TrustResult{}, err
	}
	if conflict != nil {
		return TrustResult{}, newError(CodeHostKeyMismatch,
			fmt.Sprintf("A different host key is already trusted for %s (pinned %s, presented %s). Remove the pinned key before trusting a new one.",
				info.HostKey, conflict.FingerprintSHA256, info.Fingerprint))
	}
	s.recordAudit(ctx, actor, audit.ActionKnownHostTrusted, "known_host", idString(pinned.ID), map[string]any{
		"host_key":           pinned.HostKey,
		"fingerprint_sha256": pinned.FingerprintSHA256,
		"created":            created,
	})
	return TrustResult{KnownHost: knownHostView(pinned)}, nil
}

// DeleteKnownHost forgets a pinned host key. Subsequent connections to that
// host:port require the administrator to confirm the key again.
func (s *Service) DeleteKnownHost(ctx context.Context, id int64, actor Actor) error {
	if id <= 0 {
		return notFoundError("known host")
	}
	kh, err := s.store.GetKnownHostByID(ctx, id)
	if errors.Is(err, hoststore.ErrNotFound) {
		return notFoundError("known host")
	}
	if err != nil {
		return err
	}
	if err := s.store.DeleteKnownHost(ctx, id); err != nil {
		if errors.Is(err, hoststore.ErrNotFound) {
			return notFoundError("known host")
		}
		return err
	}
	s.recordAudit(ctx, actor, audit.ActionKnownHostRemoved, "known_host", idString(id), map[string]any{
		"host_key":           kh.HostKey,
		"fingerprint_sha256": kh.FingerprintSHA256,
	})
	return nil
}

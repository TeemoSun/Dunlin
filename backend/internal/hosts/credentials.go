package hosts

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/hoststore"
)

// Credential field names. They are part of the AES-GCM associated data together
// with the host id, so a ciphertext cannot be moved to another host or field.
const (
	fieldPassword      = "password"
	fieldPrivateKey    = "private_key"
	fieldPassphrase    = "passphrase"
	fieldProxyPassword = "proxy_password"
)

func credentialAAD(hostID int64, field string) []byte {
	return []byte(fmt.Sprintf("dunlin:host:%d:%s:v1", hostID, field))
}

func (s *Service) sealSecret(hostID int64, field, value string) (string, error) {
	return s.box.Seal([]byte(value), credentialAAD(hostID, field))
}

func (s *Service) openSecret(hostID int64, field, sealed string) (string, error) {
	plain, err := s.box.Open(sealed, credentialAAD(hostID, field))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func internalError() *Error {
	return newError(CodeInternal, "An internal error occurred.")
}

// SetCredential replaces a host's SSH credential (password or private key plus
// optional passphrase). auth_type, when provided, is applied atomically; when
// omitted the host's current auth_type is used. The response never contains
// the credential itself.
func (s *Service) SetCredential(ctx context.Context, hostID int64, in CredentialInput, actor Actor) (HostView, error) {
	host, err := s.getHost(ctx, hostID)
	if err != nil {
		return HostView{}, err
	}
	authType := host.AuthType
	if strings.TrimSpace(in.AuthType) != "" {
		parsed, err := normalizeAuthType(in.AuthType)
		if err != nil {
			return HostView{}, validationError(err.Error())
		}
		authType = parsed
	}

	var passwordEnc, privateKeyEnc, passphraseEnc *string
	switch authType {
	case "password":
		if in.PrivateKey != "" || in.Passphrase != "" {
			return HostView{}, validationError("a password credential must not include private_key or passphrase")
		}
		if err := validateSecret(in.Password, "password", true); err != nil {
			return HostView{}, validationError(err.Error())
		}
		sealed, err := s.sealSecret(host.ID, fieldPassword, in.Password)
		if err != nil {
			s.logger.Error("seal host password failed", "host_id", host.ID, "error", err)
			return HostView{}, internalError()
		}
		passwordEnc = &sealed
	case "private_key":
		if in.Password != "" {
			return HostView{}, validationError("a private_key credential must not include password")
		}
		key, err := normalizePrivateKey(in.PrivateKey)
		if err != nil {
			return HostView{}, validationError(err.Error())
		}
		if err := validateSecret(in.Passphrase, "passphrase", false); err != nil {
			return HostView{}, validationError(err.Error())
		}
		if err := validatePrivateKey(key, in.Passphrase); err != nil {
			return HostView{}, validationError(err.Error())
		}
		sealedKey, err := s.sealSecret(host.ID, fieldPrivateKey, key)
		if err != nil {
			s.logger.Error("seal host private key failed", "host_id", host.ID, "error", err)
			return HostView{}, internalError()
		}
		privateKeyEnc = &sealedKey
		if in.Passphrase != "" {
			sealedPass, err := s.sealSecret(host.ID, fieldPassphrase, in.Passphrase)
			if err != nil {
				s.logger.Error("seal host passphrase failed", "host_id", host.ID, "error", err)
				return HostView{}, internalError()
			}
			passphraseEnc = &sealedPass
		}
	default:
		return HostView{}, validationError("auth_type must be password or private_key")
	}

	now := s.currentTime()
	if err := s.store.SetCredential(ctx, host.ID, authType, passwordEnc, privateKeyEnc, passphraseEnc, now); err != nil {
		if errors.Is(err, hoststore.ErrNotFound) {
			return HostView{}, notFoundError("host")
		}
		return HostView{}, err
	}
	details := map[string]any{
		"auth_type":   authType,
		"password":    passwordEnc != nil,
		"private_key": privateKeyEnc != nil,
		"passphrase":  passphraseEnc != nil,
	}
	s.recordAudit(ctx, actor, audit.ActionHostCredentialSet, "host", idString(host.ID), details)
	return s.reloadHostView(ctx, host.ID)
}

// RemoveCredential clears the stored SSH credential fields (the auth_type is
// kept).
func (s *Service) RemoveCredential(ctx context.Context, hostID int64, actor Actor) (HostView, error) {
	host, err := s.getHost(ctx, hostID)
	if err != nil {
		return HostView{}, err
	}
	if err := s.store.SetCredential(ctx, host.ID, host.AuthType, nil, nil, nil, s.currentTime()); err != nil {
		if errors.Is(err, hoststore.ErrNotFound) {
			return HostView{}, notFoundError("host")
		}
		return HostView{}, err
	}
	s.recordAudit(ctx, actor, audit.ActionHostCredentialRemove, "host", idString(host.ID), map[string]any{"auth_type": host.AuthType})
	return s.reloadHostView(ctx, host.ID)
}

// SetProxyCredential sets the write-only proxy password.
func (s *Service) SetProxyCredential(ctx context.Context, hostID int64, in ProxyCredentialInput, actor Actor) (HostView, error) {
	host, err := s.getHost(ctx, hostID)
	if err != nil {
		return HostView{}, err
	}
	if host.ProxyType == "" || host.ProxyType == "none" {
		return HostView{}, validationError("no proxy is configured for this host")
	}
	if err := validateSecret(in.Password, "password", true); err != nil {
		return HostView{}, validationError(err.Error())
	}
	sealed, err := s.sealSecret(host.ID, fieldProxyPassword, in.Password)
	if err != nil {
		s.logger.Error("seal proxy password failed", "host_id", host.ID, "error", err)
		return HostView{}, internalError()
	}
	if err := s.store.SetProxyPassword(ctx, host.ID, &sealed, s.currentTime()); err != nil {
		if errors.Is(err, hoststore.ErrNotFound) {
			return HostView{}, notFoundError("host")
		}
		return HostView{}, err
	}
	s.recordAudit(ctx, actor, audit.ActionHostProxyCredSet, "host", idString(host.ID), map[string]any{"proxy_type": host.ProxyType})
	return s.reloadHostView(ctx, host.ID)
}

// RemoveProxyCredential clears the stored proxy password.
func (s *Service) RemoveProxyCredential(ctx context.Context, hostID int64, actor Actor) (HostView, error) {
	host, err := s.getHost(ctx, hostID)
	if err != nil {
		return HostView{}, err
	}
	if err := s.store.SetProxyPassword(ctx, host.ID, nil, s.currentTime()); err != nil {
		if errors.Is(err, hoststore.ErrNotFound) {
			return HostView{}, notFoundError("host")
		}
		return HostView{}, err
	}
	s.recordAudit(ctx, actor, audit.ActionHostProxyCredRemove, "host", idString(host.ID), map[string]any{"proxy_type": host.ProxyType})
	return s.reloadHostView(ctx, host.ID)
}

func (s *Service) reloadHostView(ctx context.Context, id int64) (HostView, error) {
	h, err := s.store.GetHost(ctx, id)
	if errors.Is(err, hoststore.ErrNotFound) {
		return HostView{}, notFoundError("host")
	}
	if err != nil {
		return HostView{}, err
	}
	return s.viewForHost(ctx, h)
}

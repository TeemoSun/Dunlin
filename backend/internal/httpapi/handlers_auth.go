package httpapi

import (
	"net/http"
	"time"

	"github.com/teemosun/dunlin/backend/internal/auth"
)

type userResponse struct {
	ID                int64     `json:"id"`
	Username          string    `json:"username"`
	TOTPEnabled       bool      `json:"totp_enabled"`
	CreatedAt         time.Time `json:"created_at"`
	PasswordChangedAt time.Time `json:"password_changed_at"`
}

func makeUserResponse(u auth.User) userResponse {
	return userResponse{
		ID:                u.ID,
		Username:          u.Username,
		TOTPEnabled:       u.TOTPEnabled,
		CreatedAt:         u.CreatedAt,
		PasswordChangedAt: u.PasswordChangedAt,
	}
}

type sessionSummary struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

func makeSessionSummary(s auth.Session) sessionSummary {
	return sessionSummary{ID: s.ID, CreatedAt: s.CreatedAt, ExpiresAt: s.ExpiresAt}
}

// sessionResponse is returned by setup.
type sessionResponse struct {
	User      userResponse   `json:"user"`
	CSRFToken string         `json:"csrf_token"`
	Session   sessionSummary `json:"session"`
}

// loginResponse is returned by login and login/totp. Only the fields relevant
// to the step are populated.
type loginResponse struct {
	MFARequired        bool            `json:"mfa_required"`
	ChallengeToken     string          `json:"challenge_token,omitempty"`
	ChallengeExpiresAt *time.Time      `json:"challenge_expires_at,omitempty"`
	User               *userResponse   `json:"user,omitempty"`
	CSRFToken          string          `json:"csrf_token,omitempty"`
	Session            *sessionSummary `json:"session,omitempty"`
}

func sessionLoginResponse(p *auth.Principal) loginResponse {
	u := makeUserResponse(p.User)
	s := makeSessionSummary(p.Session)
	return loginResponse{
		MFARequired: false,
		User:        &u,
		CSRFToken:   p.Session.CSRF,
		Session:     &s,
	}
}

func makeSessionResponse(p *auth.Principal) sessionResponse {
	return sessionResponse{
		User:      makeUserResponse(p.User),
		CSRFToken: p.Session.CSRF,
		Session:   makeSessionSummary(p.Session),
	}
}

type statusResponse struct {
	Initialized        bool `json:"initialized"`
	SetupTokenRequired bool `json:"setup_token_required"`
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	initialized, err := s.auth.Initialized(r.Context())
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, statusResponse{
		Initialized:        initialized,
		SetupTokenRequired: s.auth.SetupTokenRequired(),
	})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	p, err := s.auth.Setup(r.Context(), req.Username, req.Password, r.Header.Get("X-Setup-Token"), s.meta(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	s.setSessionCookie(w, r, p.Session)
	writeJSON(w, http.StatusCreated, makeSessionResponse(p))
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	res, err := s.auth.Login(r.Context(), req.Username, req.Password, s.meta(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	if res.MFARequired {
		expires := res.ChallengeExpiresAt
		writeJSON(w, http.StatusOK, loginResponse{
			MFARequired:        true,
			ChallengeToken:     res.ChallengeToken,
			ChallengeExpiresAt: &expires,
		})
		return
	}
	s.setSessionCookie(w, r, res.Principal.Session)
	writeJSON(w, http.StatusOK, sessionLoginResponse(res.Principal))
}

func (s *Server) handleLoginTOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ChallengeToken string `json:"challenge_token"`
		Code           string `json:"code"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	res, err := s.auth.LoginTOTP(r.Context(), req.ChallengeToken, req.Code, s.meta(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	s.setSessionCookie(w, r, res.Principal.Session)
	writeJSON(w, http.StatusOK, sessionLoginResponse(res.Principal))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if p := principalFrom(r.Context()); p != nil {
		if err := s.auth.Logout(r.Context(), p, s.meta(r)); err != nil {
			s.writeRequestError(w, r, err)
			return
		}
	}
	s.clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

type meSession struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type meResponse struct {
	User      userResponse `json:"user"`
	CSRFToken string       `json:"csrf_token"`
	Session   meSession    `json:"session"`
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	writeJSON(w, http.StatusOK, meResponse{
		User:      makeUserResponse(p.User),
		CSRFToken: p.Session.CSRF,
		Session: meSession{
			ID:         p.Session.ID,
			CreatedAt:  p.Session.CreatedAt,
			LastSeenAt: p.Session.LastSeenAt,
			ExpiresAt:  p.Session.ExpiresAt,
		},
	})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	revoked, err := s.auth.ChangePassword(r.Context(), p, req.CurrentPassword, req.NewPassword, s.meta(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		SessionsRevoked int64 `json:"sessions_revoked"`
	}{SessionsRevoked: revoked})
}

type sessionItem struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	IP         string    `json:"ip"`
	UserAgent  string    `json:"user_agent"`
	Current    bool      `json:"current"`
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	infos, err := s.auth.ListSessions(r.Context(), p)
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	items := make([]sessionItem, 0, len(infos))
	for _, info := range infos {
		items = append(items, sessionItem{
			ID:         info.ID,
			CreatedAt:  info.CreatedAt,
			LastSeenAt: info.LastSeenAt,
			ExpiresAt:  info.ExpiresAt,
			IP:         info.IP,
			UserAgent:  info.UserAgent,
			Current:    info.Current,
		})
	}
	writeJSON(w, http.StatusOK, struct {
		Sessions []sessionItem `json:"sessions"`
	}{Sessions: items})
}

func (s *Server) handleRevokeSession(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	current, err := s.auth.RevokeSession(r.Context(), p, r.PathValue("id"), s.meta(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	if current {
		s.clearSessionCookie(w, r)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	res, err := s.auth.TOTPSetup(r.Context(), p, req.Password, s.meta(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Secret     string `json:"secret"`
		OtpauthURL string `json:"otpauth_url"`
		Issuer     string `json:"issuer"`
		Account    string `json:"account"`
	}{
		Secret:     res.Secret,
		OtpauthURL: res.ProvisioningURL,
		Issuer:     res.Issuer,
		Account:    res.Account,
	})
}

func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	codes, err := s.auth.TOTPEnable(r.Context(), p, req.Password, req.Code, s.meta(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		RecoveryCodes          []string `json:"recovery_codes"`
		RecoveryCodesRemaining int      `json:"recovery_codes_remaining"`
	}{
		RecoveryCodes:          codes,
		RecoveryCodesRemaining: len(codes),
	})
}

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	if err := s.auth.TOTPDisable(r.Context(), p, req.Password, req.Code, s.meta(r)); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

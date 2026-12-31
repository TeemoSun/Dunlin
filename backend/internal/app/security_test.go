package app_test

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/config"
	"github.com/teemosun/dunlin/backend/internal/database"
	"github.com/teemosun/dunlin/backend/internal/totp"
)

func TestAccountLockoutAndRecovery(t *testing.T) {
	e := newTestEnv(t, nil)
	e.setupAdmin(testAdminUsername, testPassword)
	client := e.newClient()
	bad := map[string]string{"username": testAdminUsername, "password": "definitely-wrong-password"}

	for i := 1; i <= 4; i++ {
		resp := e.request(client, "POST", "/api/v1/auth/login", bad, nil)
		expectError(t, resp, http.StatusUnauthorized, "invalid_credentials")
		if ra := resp.Header.Get("Retry-After"); ra != "" {
			t.Errorf("attempt %d: unexpected Retry-After %q", i, ra)
		}
	}
	// The fifth failure triggers a temporary account lock.
	resp := e.request(client, "POST", "/api/v1/auth/login", bad, nil)
	expectError(t, resp, http.StatusTooManyRequests, "account_locked")
	if resp.Header.Get("Retry-After") == "" {
		t.Error("locked response is missing Retry-After")
	}
	_, _, retry := resp.errorInfo()
	if retry < 1 || retry > 15*60 {
		t.Errorf("retry_after = %d, want 1..900", retry)
	}

	// Even the correct password is rejected while locked, and no cookie is set.
	resp = e.request(client, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, nil)
	expectError(t, resp, http.StatusTooManyRequests, "account_locked")
	if resp.Header.Get("Set-Cookie") != "" {
		t.Errorf("locked login set a cookie: %q", resp.Header.Get("Set-Cookie"))
	}

	// The lock expires on its own (no permanent lockout).
	e.clock.Advance(15*time.Minute + time.Second)
	sess := e.loginSession(testAdminUsername, testPassword)

	// All five failures are audited; the last one records that it locked the account.
	items, _ := e.auditLogs(sess, "/api/v1/audit-logs?action=auth.login&outcome=failure")
	if len(items) != 5 {
		t.Fatalf("failed login audit entries = %d, want 5", len(items))
	}
	if items[0].Details["account_locked"] != true {
		t.Errorf("fifth failure did not record account_locked: %+v", items[0].Details)
	}
	for _, it := range items {
		if it.Details["stage"] != "password" || it.Details["reason"] != "invalid_credentials" {
			t.Errorf("unexpected failure details: %+v", it.Details)
		}
		if it.ActorUsername != testAdminUsername || it.ActorUserID == nil {
			t.Errorf("unexpected failure actor: %+v", it)
		}
	}
}

func TestIPFailureRateLimit(t *testing.T) {
	e := newTestEnv(t, nil)
	client := e.newClient()
	bad := map[string]string{"username": "ghost", "password": "wrong-password-123"}

	// Twenty failures within the window do not lock a nonexistent account, but
	// they do block the client IP.
	for i := 1; i <= 20; i++ {
		resp := e.request(client, "POST", "/api/v1/auth/login", bad, nil)
		expectError(t, resp, http.StatusUnauthorized, "invalid_credentials")
	}
	resp := e.request(client, "POST", "/api/v1/auth/login", bad, nil)
	expectError(t, resp, http.StatusTooManyRequests, "rate_limited")
	if resp.Header.Get("Retry-After") == "" {
		t.Error("rate-limited response is missing Retry-After")
	}

	// Setup is not blocked by the login limiter.
	e.setupAdmin(testAdminUsername, testPassword)

	// The blocked IP cannot log in even with correct credentials.
	resp = e.request(client, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, nil)
	expectError(t, resp, http.StatusTooManyRequests, "rate_limited")
	if resp.Header.Get("Set-Cookie") != "" {
		t.Error("rate-limited login set a cookie")
	}

	// After the block expires login works again.
	e.clock.Advance(15*time.Minute + time.Second)
	_ = e.loginSession(testAdminUsername, testPassword)
}

func TestUnlockOnStartClearsPersistentLock(t *testing.T) {
	cfg := defaultTestConfig(t)
	clock := newFakeClock()
	envA := newTestEnvAt(t, cfg, clock)
	envA.setupAdmin(testAdminUsername, testPassword)

	client := envA.newClient()
	bad := map[string]string{"username": testAdminUsername, "password": "definitely-wrong-password"}
	for i := 1; i <= 5; i++ {
		resp := envA.request(client, "POST", "/api/v1/auth/login", bad, nil)
		if i < 5 {
			expectError(t, resp, http.StatusUnauthorized, "invalid_credentials")
		} else {
			expectError(t, resp, http.StatusTooManyRequests, "account_locked")
		}
	}

	// Simulate a restart with DUNLIN_UNLOCK_ON_START=true (same clock, so the
	// lock would otherwise still be active).
	envA.server.Close()
	if err := envA.app.Close(); err != nil {
		t.Fatalf("close app: %v", err)
	}
	cfgB := cfg
	cfgB.UnlockOnStart = true
	envB := newTestEnvAt(t, cfgB, clock)
	_ = envB.loginSession(testAdminUsername, testPassword)
}

func TestTOTPFlowAndRecoveryCodes(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)

	// Password re-authentication is required to start TOTP setup.
	resp := sess.post("/api/v1/auth/totp/setup", map[string]string{"password": "wrong-current-password"})
	expectError(t, resp, http.StatusBadRequest, "invalid_current_password")

	resp = sess.post("/api/v1/auth/totp/setup", map[string]string{"password": testPassword})
	expectStatus(t, resp, http.StatusOK)
	var setupOut struct {
		Secret     string `json:"secret"`
		OtpauthURL string `json:"otpauth_url"`
		Issuer     string `json:"issuer"`
		Account    string `json:"account"`
	}
	decodeBody(t, resp, &setupOut)
	if setupOut.Secret == "" || len(setupOut.Secret) < 32 {
		t.Fatalf("unexpected TOTP secret %q", setupOut.Secret)
	}
	if !strings.HasPrefix(setupOut.OtpauthURL, "otpauth://totp/Dunlin:admin?") {
		t.Errorf("otpauth_url = %q", setupOut.OtpauthURL)
	}
	if setupOut.Issuer != "Dunlin" || setupOut.Account != testAdminUsername {
		t.Errorf("issuer/account = %q / %q", setupOut.Issuer, setupOut.Account)
	}
	secretRaw, err := totp.DecodeSecret(setupOut.Secret)
	if err != nil {
		t.Fatalf("decode secret: %v", err)
	}

	validCode := totp.GenerateCode(secretRaw, e.clock.Now())
	wrongCode := "000000"
	if wrongCode == validCode {
		wrongCode = "111111"
	}

	// A wrong code does not enable TOTP.
	resp = sess.post("/api/v1/auth/totp/enable", map[string]string{"password": testPassword, "code": wrongCode})
	expectError(t, resp, http.StatusUnauthorized, "invalid_code")
	if e.me(sess).User.TOTPEnabled {
		t.Fatal("TOTP was enabled by an invalid code")
	}

	// Enabling returns ten one-time recovery codes.
	resp = sess.post("/api/v1/auth/totp/enable", map[string]string{"password": testPassword, "code": validCode})
	expectStatus(t, resp, http.StatusOK)
	var enableOut struct {
		RecoveryCodes []string `json:"recovery_codes"`
		Remaining     int      `json:"recovery_codes_remaining"`
	}
	decodeBody(t, resp, &enableOut)
	if len(enableOut.RecoveryCodes) != 10 || enableOut.Remaining != 10 {
		t.Fatalf("recovery codes = %d, remaining = %d; want 10/10", len(enableOut.RecoveryCodes), enableOut.Remaining)
	}
	seenCodes := map[string]bool{}
	for _, code := range enableOut.RecoveryCodes {
		if len(code) != 19 || strings.Count(code, "-") != 3 {
			t.Errorf("recovery code %q does not have the XXXX-XXXX-XXXX-XXXX shape", code)
		}
		if seenCodes[code] {
			t.Errorf("duplicate recovery code %q", code)
		}
		seenCodes[code] = true
	}
	if !e.me(sess).User.TOTPEnabled {
		t.Fatal("/auth/me does not report TOTP as enabled")
	}

	// Password login now yields an MFA challenge instead of a session.
	clientB := e.newClient()
	resp = e.request(clientB, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var pending struct {
		MFARequired        bool       `json:"mfa_required"`
		ChallengeToken     string     `json:"challenge_token"`
		ChallengeExpiresAt *time.Time `json:"challenge_expires_at"`
		CSRFToken          string     `json:"csrf_token"`
		User               any        `json:"user"`
		Session            any        `json:"session"`
	}
	decodeBody(t, resp, &pending)
	if !pending.MFARequired || pending.ChallengeToken == "" || pending.ChallengeExpiresAt == nil {
		t.Fatalf("unexpected MFA-pending login response: %s", resp.Body)
	}
	if pending.CSRFToken != "" || pending.User != nil || pending.Session != nil {
		t.Errorf("MFA-pending login must not return a session, user or CSRF token: %s", resp.Body)
	}
	if resp.Header.Get("Set-Cookie") != "" {
		t.Errorf("MFA-pending login set a cookie: %q", resp.Header.Get("Set-Cookie"))
	}
	expectError(t, e.request(clientB, "GET", "/api/v1/auth/me", nil, nil), http.StatusUnauthorized, "unauthenticated")

	// A wrong code is rejected without consuming the challenge.
	resp = e.request(clientB, "POST", "/api/v1/auth/login/totp", map[string]string{
		"challenge_token": pending.ChallengeToken, "code": wrongCode,
	}, nil)
	expectError(t, resp, http.StatusUnauthorized, "invalid_code")

	// A fresh TOTP code completes the login.
	e.clock.Advance(30 * time.Second)
	code1 := totp.GenerateCode(secretRaw, e.clock.Now())
	resp = e.request(clientB, "POST", "/api/v1/auth/login/totp", map[string]string{
		"challenge_token": pending.ChallengeToken, "code": code1,
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var sessionOut struct {
		MFARequired bool   `json:"mfa_required"`
		CSRFToken   string `json:"csrf_token"`
		User        struct {
			Username    string `json:"username"`
			TOTPEnabled bool   `json:"totp_enabled"`
		} `json:"user"`
		Session struct {
			ID string `json:"id"`
		} `json:"session"`
	}
	decodeBody(t, resp, &sessionOut)
	if sessionOut.MFARequired || sessionOut.CSRFToken == "" || sessionOut.User.Username != testAdminUsername || !sessionOut.User.TOTPEnabled {
		t.Fatalf("unexpected TOTP login response: %s", resp.Body)
	}
	if resp.cookie("dunlin_session") == nil {
		t.Fatal("TOTP login did not set the session cookie")
	}
	sessB := &session{e: e, client: clientB, csrf: sessionOut.CSRFToken}

	// Replaying the same code fails; a newer code works.
	clientC := e.newClient()
	resp = e.request(clientC, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var pendingC struct {
		ChallengeToken string `json:"challenge_token"`
	}
	decodeBody(t, resp, &pendingC)
	resp = e.request(clientC, "POST", "/api/v1/auth/login/totp", map[string]string{
		"challenge_token": pendingC.ChallengeToken, "code": code1,
	}, nil)
	expectError(t, resp, http.StatusUnauthorized, "invalid_code")
	e.clock.Advance(30 * time.Second)
	code2 := totp.GenerateCode(secretRaw, e.clock.Now())
	resp = e.request(clientC, "POST", "/api/v1/auth/login/totp", map[string]string{
		"challenge_token": pendingC.ChallengeToken, "code": code2,
	}, nil)
	expectStatus(t, resp, http.StatusOK)

	// Recovery code login accepts lower-case, space-separated input.
	clientD := e.newClient()
	resp = e.request(clientD, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var pendingD struct {
		ChallengeToken string `json:"challenge_token"`
	}
	decodeBody(t, resp, &pendingD)
	recoveryInput := strings.ToLower(strings.ReplaceAll(enableOut.RecoveryCodes[0], "-", " "))
	resp = e.request(clientD, "POST", "/api/v1/auth/login/totp", map[string]string{
		"challenge_token": pendingD.ChallengeToken, "code": recoveryInput,
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var recoveryOut struct {
		CSRFToken string `json:"csrf_token"`
	}
	decodeBody(t, resp, &recoveryOut)
	if recoveryOut.CSRFToken == "" {
		t.Fatal("recovery login response missing csrf_token")
	}
	sessD := &session{e: e, client: clientD, csrf: recoveryOut.CSRFToken}

	// The audit log records the recovery-code method and remaining count.
	loginItems, _ := e.auditLogs(sessD, "/api/v1/audit-logs?action=auth.login&outcome=success")
	foundRecovery := false
	for _, it := range loginItems {
		if it.Details["method"] == "recovery_code" {
			foundRecovery = true
			if it.Details["recovery_codes_remaining"] != float64(9) {
				t.Errorf("recovery_codes_remaining = %v, want 9", it.Details["recovery_codes_remaining"])
			}
		}
	}
	if !foundRecovery {
		t.Error("recovery-code login was not audited with method=recovery_code")
	}

	// The same recovery code cannot be used twice.
	clientE := e.newClient()
	resp = e.request(clientE, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var pendingE struct {
		ChallengeToken string `json:"challenge_token"`
	}
	decodeBody(t, resp, &pendingE)
	resp = e.request(clientE, "POST", "/api/v1/auth/login/totp", map[string]string{
		"challenge_token": pendingE.ChallengeToken, "code": recoveryInput,
	}, nil)
	expectError(t, resp, http.StatusUnauthorized, "invalid_code")

	// Disabling TOTP requires the password and a valid second factor.
	e.clock.Advance(30 * time.Second)
	code3 := totp.GenerateCode(secretRaw, e.clock.Now())
	resp = sessB.post("/api/v1/auth/totp/disable", map[string]string{"password": "wrong-password-123", "code": code3})
	expectError(t, resp, http.StatusBadRequest, "invalid_current_password")
	resp = sessB.post("/api/v1/auth/totp/disable", map[string]string{"password": testPassword, "code": code3})
	expectStatus(t, resp, http.StatusNoContent)
	if e.me(sessB).User.TOTPEnabled {
		t.Fatal("TOTP still enabled after disable")
	}

	// Password login no longer asks for a second factor.
	_ = e.loginSession(testAdminUsername, testPassword)

	// Audit coverage for the TOTP lifecycle.
	for _, action := range []string{"auth.totp.setup", "auth.totp.enable", "auth.totp.disable"} {
		items, _ := e.auditLogs(sessB, "/api/v1/audit-logs?action="+action)
		if len(items) == 0 {
			t.Errorf("no audit entries for %s", action)
		}
		if items[0].Outcome != "success" {
			t.Errorf("newest %s entry has outcome %q, want success", action, items[0].Outcome)
		}
	}

	// With TOTP disabled, the old enable/disable endpoints report 409.
	resp = sessB.post("/api/v1/auth/totp/disable", map[string]string{"password": testPassword, "code": code3})
	expectError(t, resp, http.StatusConflict, "totp_not_enabled")
	_ = sessD
}

func TestPasswordChangeInvalidatesPendingMFAChallenges(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)

	// Enable TOTP.
	resp := sess.post("/api/v1/auth/totp/setup", map[string]string{"password": testPassword})
	expectStatus(t, resp, http.StatusOK)
	var setupOut struct {
		Secret string `json:"secret"`
	}
	decodeBody(t, resp, &setupOut)
	secretRaw, err := totp.DecodeSecret(setupOut.Secret)
	if err != nil {
		t.Fatalf("decode secret: %v", err)
	}
	resp = sess.post("/api/v1/auth/totp/enable", map[string]string{
		"password": testPassword, "code": totp.GenerateCode(secretRaw, e.clock.Now()),
	})
	expectStatus(t, resp, http.StatusOK)

	// Start a second login with the old password; it receives a challenge.
	client := e.newClient()
	resp = e.request(client, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var pending struct {
		ChallengeToken string `json:"challenge_token"`
	}
	decodeBody(t, resp, &pending)
	if pending.ChallengeToken == "" {
		t.Fatal("missing challenge token")
	}

	// Changing the password invalidates the pending challenge.
	resp = sess.post("/api/v1/auth/password", map[string]string{
		"current_password": testPassword, "new_password": testNewPassword,
	})
	expectStatus(t, resp, http.StatusOK)

	e.clock.Advance(30 * time.Second)
	resp = e.request(client, "POST", "/api/v1/auth/login/totp", map[string]string{
		"challenge_token": pending.ChallengeToken,
		"code":            totp.GenerateCode(secretRaw, e.clock.Now()),
	}, nil)
	expectError(t, resp, http.StatusUnauthorized, "mfa_challenge_invalid")
	if resp.Header.Get("Set-Cookie") != "" {
		t.Error("a challenge started before the password change must not create a session")
	}
}

func TestMFAChallengeAttemptLimit(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)

	resp := sess.post("/api/v1/auth/totp/setup", map[string]string{"password": testPassword})
	expectStatus(t, resp, http.StatusOK)
	var setupOut struct {
		Secret string `json:"secret"`
	}
	decodeBody(t, resp, &setupOut)
	secretRaw, err := totp.DecodeSecret(setupOut.Secret)
	if err != nil {
		t.Fatalf("decode secret: %v", err)
	}
	valid := totp.GenerateCode(secretRaw, e.clock.Now())
	resp = sess.post("/api/v1/auth/totp/enable", map[string]string{"password": testPassword, "code": valid})
	expectStatus(t, resp, http.StatusOK)

	client := e.newClient()
	resp = e.request(client, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var pending struct {
		ChallengeToken string `json:"challenge_token"`
	}
	decodeBody(t, resp, &pending)
	if pending.ChallengeToken == "" {
		t.Fatal("missing challenge token")
	}

	wrong := "000000"
	if wrong == valid {
		wrong = "111111"
	}
	for i := 1; i <= 5; i++ {
		resp = e.request(client, "POST", "/api/v1/auth/login/totp", map[string]string{
			"challenge_token": pending.ChallengeToken, "code": wrong,
		}, nil)
		if i < 5 {
			expectError(t, resp, http.StatusUnauthorized, "invalid_code")
		} else {
			expectError(t, resp, http.StatusTooManyRequests, "too_many_attempts")
		}
	}

	// The challenge is destroyed after five failed attempts.
	resp = e.request(client, "POST", "/api/v1/auth/login/totp", map[string]string{
		"challenge_token": pending.ChallengeToken, "code": wrong,
	}, nil)
	expectError(t, resp, http.StatusUnauthorized, "mfa_challenge_invalid")

	// A fresh password login starts a new challenge that can be completed.
	e.clock.Advance(30 * time.Second)
	freshCode := totp.GenerateCode(secretRaw, e.clock.Now())
	resp = e.request(client, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var pending2 struct {
		ChallengeToken string `json:"challenge_token"`
	}
	decodeBody(t, resp, &pending2)
	resp = e.request(client, "POST", "/api/v1/auth/login/totp", map[string]string{
		"challenge_token": pending2.ChallengeToken, "code": freshCode,
	}, nil)
	expectStatus(t, resp, http.StatusOK)
}

func TestSecretsNotLoggedOrStoredInPlaintext(t *testing.T) {
	e := newTestEnv(t, nil)
	initialPassword := "Very-S3cret-Passw0rd-Initial!"
	newPassword := "An0ther-V3ry-S3cret-Passw0rd!"
	recoveryInput := func(code string) string { return strings.ReplaceAll(code, "-", "") }

	client := e.newClient()
	resp := e.request(client, "POST", "/api/v1/auth/setup", map[string]string{
		"username": testAdminUsername, "password": initialPassword,
	}, nil)
	expectStatus(t, resp, http.StatusCreated)
	var setupOut struct {
		CSRFToken string `json:"csrf_token"`
	}
	decodeBody(t, resp, &setupOut)
	setupCookie := resp.cookie("dunlin_session")
	if setupCookie == nil || setupCookie.Value == "" {
		t.Fatal("setup did not set a session cookie")
	}
	sess := &session{e: e, client: client, csrf: setupOut.CSRFToken}

	resp = sess.post("/api/v1/auth/totp/setup", map[string]string{"password": initialPassword})
	expectStatus(t, resp, http.StatusOK)
	var totpOut struct {
		Secret string `json:"secret"`
	}
	decodeBody(t, resp, &totpOut)
	secretRaw, err := totp.DecodeSecret(totpOut.Secret)
	if err != nil {
		t.Fatalf("decode secret: %v", err)
	}
	resp = sess.post("/api/v1/auth/totp/enable", map[string]string{
		"password": initialPassword, "code": totp.GenerateCode(secretRaw, e.clock.Now()),
	})
	expectStatus(t, resp, http.StatusOK)
	var enableOut struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	decodeBody(t, resp, &enableOut)
	if len(enableOut.RecoveryCodes) < 2 {
		t.Fatal("not enough recovery codes")
	}

	// TOTP login from a second client.
	e.clock.Advance(30 * time.Second)
	client2 := e.newClient()
	resp = e.request(client2, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": initialPassword,
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var loginOut struct {
		ChallengeToken string `json:"challenge_token"`
	}
	decodeBody(t, resp, &loginOut)
	resp = e.request(client2, "POST", "/api/v1/auth/login/totp", map[string]string{
		"challenge_token": loginOut.ChallengeToken,
		"code":            totp.GenerateCode(secretRaw, e.clock.Now()),
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var sessionOut2 struct {
		CSRFToken string `json:"csrf_token"`
	}
	decodeBody(t, resp, &sessionOut2)
	cookie2 := resp.cookie("dunlin_session")
	if cookie2 == nil {
		t.Fatal("TOTP login did not set a cookie")
	}
	sess2 := &session{e: e, client: client2, csrf: sessionOut2.CSRFToken}

	// Recovery-code login from a third client.
	client3 := e.newClient()
	resp = e.request(client3, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": initialPassword,
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var loginOut3 struct {
		ChallengeToken string `json:"challenge_token"`
	}
	decodeBody(t, resp, &loginOut3)
	resp = e.request(client3, "POST", "/api/v1/auth/login/totp", map[string]string{
		"challenge_token": loginOut3.ChallengeToken, "code": enableOut.RecoveryCodes[1],
	}, nil)
	expectStatus(t, resp, http.StatusOK)
	var sessionOut3 struct {
		CSRFToken string `json:"csrf_token"`
	}
	decodeBody(t, resp, &sessionOut3)
	cookie3 := resp.cookie("dunlin_session")
	if cookie3 == nil {
		t.Fatal("recovery login did not set a cookie")
	}

	// Change the password and log out the second session.
	resp = sess2.post("/api/v1/auth/password", map[string]string{
		"current_password": initialPassword, "new_password": newPassword,
	})
	expectStatus(t, resp, http.StatusOK)
	resp = sess2.post("/api/v1/auth/logout", nil)
	expectStatus(t, resp, http.StatusNoContent)

	sensitive := map[string]string{
		"initial password": initialPassword,
		"new password":     newPassword,
		"totp secret":      totpOut.Secret,
		"recovery code 0":  enableOut.RecoveryCodes[0],
		"recovery code 1":  enableOut.RecoveryCodes[1],
		"recovery code 1b": recoveryInput(enableOut.RecoveryCodes[1]),
		"session cookie":   setupCookie.Value,
		"session cookie 2": cookie2.Value,
		"session cookie 3": cookie3.Value,
		"csrf token":       setupOut.CSRFToken,
		"csrf token 2":     sessionOut2.CSRFToken,
		"csrf token 3":     sessionOut3.CSRFToken,
	}

	// Logs: access logs are present, but no secret value appears.
	logs := e.logs.String()
	if !strings.Contains(logs, `"msg":"http request"`) {
		t.Fatal("expected structured access logs to be written")
	}
	for name, value := range sensitive {
		if value != "" && strings.Contains(logs, value) {
			t.Errorf("%s leaked into logs", name)
		}
	}

	// Database: secrets are hashed or encrypted, never plaintext.
	ctx := context.Background()
	db, err := database.Open(ctx, e.cfg.DBPath)
	if err != nil {
		t.Fatalf("open database for inspection: %v", err)
	}
	defer db.Close()

	var passwordHash, totpSecret string
	var totpEnabled int
	if err := db.QueryRowContext(ctx,
		`SELECT password_hash, COALESCE(totp_secret, ''), totp_enabled FROM users WHERE id = 1`,
	).Scan(&passwordHash, &totpSecret, &totpEnabled); err != nil {
		t.Fatalf("read user row: %v", err)
	}
	if !strings.HasPrefix(passwordHash, "$argon2id$") {
		t.Errorf("password is not stored as an Argon2id PHC hash: %q", passwordHash)
	}
	if passwordHash == initialPassword || passwordHash == newPassword {
		t.Error("password is stored in plaintext")
	}
	if totpEnabled != 1 {
		t.Errorf("totp_enabled = %d, want 1", totpEnabled)
	}
	if totpSecret == "" || totpSecret == totpOut.Secret || strings.Contains(totpSecret, totpOut.Secret) {
		t.Errorf("TOTP secret is missing or stored in plaintext: %q", totpSecret)
	}

	// Session tokens are stored only as hashes.
	tokens := []string{setupCookie.Value, cookie2.Value, cookie3.Value}
	sessionRows, err := db.QueryContext(ctx, `SELECT token_hash FROM sessions`)
	if err != nil {
		t.Fatalf("read sessions: %v", err)
	}
	sessionHashes := 0
	for sessionRows.Next() {
		var hash string
		if err := sessionRows.Scan(&hash); err != nil {
			t.Fatalf("scan token_hash: %v", err)
		}
		sessionHashes++
		if len(hash) != 64 {
			t.Errorf("token_hash is not a SHA-256 hex digest: %q", hash)
		}
		for _, token := range tokens {
			if hash == token || strings.Contains(hash, token) {
				t.Errorf("session token stored in the database: %q", token)
			}
		}
	}
	sessionRows.Close()
	if sessionHashes == 0 {
		t.Error("expected session rows in the database")
	}

	// Recovery codes are stored only as hashes.
	recoveryRows, err := db.QueryContext(ctx, `SELECT code_hash FROM recovery_codes`)
	if err != nil {
		t.Fatalf("read recovery codes: %v", err)
	}
	recoveryHashes := 0
	for recoveryRows.Next() {
		var hash string
		if err := recoveryRows.Scan(&hash); err != nil {
			t.Fatalf("scan code_hash: %v", err)
		}
		recoveryHashes++
		if len(hash) != 64 {
			t.Errorf("code_hash is not a SHA-256 hex digest: %q", hash)
		}
		for _, code := range enableOut.RecoveryCodes {
			if hash == code || hash == recoveryInput(code) || strings.Contains(hash, recoveryInput(code)) {
				t.Errorf("recovery code stored in the database: %q", code)
			}
		}
	}
	recoveryRows.Close()
	if recoveryHashes != 10 {
		t.Errorf("recovery code rows = %d, want 10", recoveryHashes)
	}

	// Audit log columns and details never contain any secret value.
	auditRows, err := db.QueryContext(ctx, `
		SELECT actor_username, action, outcome, ip, user_agent, target_type, target_id, details, request_id
		FROM audit_logs`)
	if err != nil {
		t.Fatalf("read audit logs: %v", err)
	}
	actions := map[string]bool{}
	for auditRows.Next() {
		var cols [9]string
		if err := auditRows.Scan(&cols[0], &cols[1], &cols[2], &cols[3], &cols[4], &cols[5], &cols[6], &cols[7], &cols[8]); err != nil {
			t.Fatalf("scan audit row: %v", err)
		}
		actions[cols[1]] = true
		combined := strings.Join(cols[:], "\n")
		for name, value := range sensitive {
			if value != "" && strings.Contains(combined, value) {
				t.Errorf("%s leaked into audit log action %s", name, cols[1])
			}
		}
	}
	auditRows.Close()
	for _, action := range []string{"auth.setup", "auth.totp.setup", "auth.totp.enable", "auth.login", "auth.password.change", "auth.logout"} {
		if !actions[action] {
			t.Errorf("audit log has no %s entry", action)
		}
	}
}

func TestTrustedProxyClientIPAndSecureCookie(t *testing.T) {
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	})
	headers := map[string]string{
		"X-Forwarded-For":   "203.0.113.9",
		"X-Forwarded-Proto": "https",
	}

	client := e.newClient()
	resp := e.request(client, "POST", "/api/v1/auth/setup", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, headers)
	expectStatus(t, resp, http.StatusCreated)
	firstCookie := resp.cookie("dunlin_session")
	if firstCookie == nil || !firstCookie.Secure {
		t.Fatalf("forwarded https request should get a Secure cookie: %+v", firstCookie)
	}
	if resp.Header.Get("Strict-Transport-Security") == "" {
		t.Error("missing HSTS for a trusted forwarded https request")
	}
	var setupOut struct {
		CSRFToken string `json:"csrf_token"`
	}
	decodeBody(t, resp, &setupOut)
	token := firstCookie.Value

	// The browser would only send this Secure cookie over https; emulate that
	// by sending it manually with the forwarding headers.
	manual := map[string]string{
		"Cookie":            "dunlin_session=" + token,
		"X-Forwarded-For":   "203.0.113.9",
		"X-Forwarded-Proto": "https",
	}
	expectStatus(t, e.request(e.newClient(), "GET", "/api/v1/auth/me", nil, manual), http.StatusOK)

	auditResp := e.request(e.newClient(), "GET", "/api/v1/audit-logs?action=auth.setup", nil, manual)
	expectStatus(t, auditResp, http.StatusOK)
	var auditOut struct {
		Items []auditItem `json:"items"`
	}
	decodeBody(t, auditResp, &auditOut)
	if len(auditOut.Items) != 1 || auditOut.Items[0].IP != "203.0.113.9" {
		t.Errorf("audit IP = %+v, want 203.0.113.9", auditOut.Items)
	}
	if len(auditOut.Items) == 1 && auditOut.Items[0].RequestID == "" {
		t.Error("audit entry has no request id")
	}

	sessionsResp := e.request(e.newClient(), "GET", "/api/v1/auth/sessions", nil, manual)
	expectStatus(t, sessionsResp, http.StatusOK)
	var sessionsOut struct {
		Sessions []sessionListEntry `json:"sessions"`
	}
	decodeBody(t, sessionsResp, &sessionsOut)
	if len(sessionsOut.Sessions) != 1 || sessionsOut.Sessions[0].IP != "203.0.113.9" {
		t.Errorf("session IP = %+v, want 203.0.113.9", sessionsOut.Sessions)
	}

	// X-Forwarded-For chain: the rightmost untrusted address is the client.
	client2 := e.newClient()
	chainHeaders := map[string]string{
		"X-Forwarded-For":   "198.51.100.7, 203.0.113.9",
		"X-Forwarded-Proto": "https",
	}
	resp = e.request(client2, "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, chainHeaders)
	expectStatus(t, resp, http.StatusOK)
	secondCookie := resp.cookie("dunlin_session")
	if secondCookie == nil || !secondCookie.Secure {
		t.Fatalf("login over forwarded https should get a Secure cookie: %+v", secondCookie)
	}
	manual2 := map[string]string{
		"Cookie":            "dunlin_session=" + secondCookie.Value,
		"X-Forwarded-For":   "198.51.100.7, 203.0.113.9",
		"X-Forwarded-Proto": "https",
	}
	sessionsResp = e.request(e.newClient(), "GET", "/api/v1/auth/sessions", nil, manual2)
	expectStatus(t, sessionsResp, http.StatusOK)
	decodeBody(t, sessionsResp, &sessionsOut)
	if len(sessionsOut.Sessions) != 2 {
		t.Fatalf("sessions = %d, want 2", len(sessionsOut.Sessions))
	}
	for _, s := range sessionsOut.Sessions {
		if s.IP != "203.0.113.9" {
			t.Errorf("session IP = %q, want the rightmost untrusted XFF address 203.0.113.9", s.IP)
		}
	}

	// Without trusted proxies the forwarding headers are ignored.
	e2 := newTestEnv(t, nil)
	clientU := e2.newClient()
	resp = e2.request(clientU, "POST", "/api/v1/auth/setup", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, headers)
	expectStatus(t, resp, http.StatusCreated)
	if c := resp.cookie("dunlin_session"); c == nil || c.Secure {
		t.Errorf("untrusted X-Forwarded-Proto must not make the cookie Secure: %+v", c)
	}
	if got := resp.Header.Get("Strict-Transport-Security"); got != "" {
		t.Errorf("untrusted X-Forwarded-Proto must not enable HSTS: %q", got)
	}
	var setupU struct {
		CSRFToken string `json:"csrf_token"`
	}
	decodeBody(t, resp, &setupU)
	sessU := &session{e: e2, client: clientU, csrf: setupU.CSRFToken}
	list := e2.sessions(sessU)
	if len(list) != 1 || list[0].IP != "127.0.0.1" {
		t.Errorf("untrusted forwarded IP was trusted: %+v", list)
	}

	// DUNLIN_PUBLIC_URL pins the expected origin and forces Secure cookies.
	e3 := newTestEnv(t, func(cfg *config.Config) { cfg.PublicURL = "https://dunlin.example" })
	clientP := e3.newClient()
	resp = e3.request(clientP, "POST", "/api/v1/auth/setup", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, map[string]string{"Origin": "https://dunlin.example"})
	expectStatus(t, resp, http.StatusCreated)
	if c := resp.cookie("dunlin_session"); c == nil || !c.Secure {
		t.Errorf("pinned https public URL must yield a Secure cookie: %+v", c)
	}
	resp = e3.request(e3.newClient(), "POST", "/api/v1/auth/login", map[string]string{
		"username": testAdminUsername, "password": testPassword,
	}, map[string]string{"Origin": "https://evil.example"})
	expectError(t, resp, http.StatusForbidden, "origin_not_allowed")
}

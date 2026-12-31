package app_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/teemosun/dunlin/backend/internal/database"
	"github.com/teemosun/dunlin/backend/internal/hostkey"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/sshtest"
)

func newSSHServer(t *testing.T, opts sshtest.ServerOptions) *sshtest.Server {
	t.Helper()
	srv, err := sshtest.NewServer(opts)
	if err != nil {
		t.Fatalf("sshtest.NewServer: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

func newProxy(t *testing.T, kind, username, password string) *sshtest.Proxy {
	t.Helper()
	proxy, err := sshtest.NewProxy(kind, username, password)
	if err != nil {
		t.Fatalf("sshtest.NewProxy: %v", err)
	}
	t.Cleanup(func() { _ = proxy.Close() })
	return proxy
}

func trustKnownHost(t *testing.T, s *session, token string) hosts.KnownHostView {
	t.Helper()
	resp := s.post("/api/v1/known-hosts/trust", map[string]string{"token": token})
	expectStatus(t, resp, http.StatusOK)
	var out hosts.TrustResult
	decodeBody(t, resp, &out)
	if out.KnownHost.ID == 0 || out.KnownHost.FingerprintSHA256 == "" || out.KnownHost.PublicKey == "" {
		t.Fatalf("unexpected trust result: %s", resp.Body)
	}
	return out.KnownHost
}

func listKnownHosts(t *testing.T, s *session) []hosts.KnownHostView {
	t.Helper()
	resp := s.get("/api/v1/known-hosts")
	expectStatus(t, resp, http.StatusOK)
	var out hosts.KnownHostList
	decodeBody(t, resp, &out)
	return out.KnownHosts
}

func setHostCredential(t *testing.T, s *session, id int64, body any) hosts.HostView {
	t.Helper()
	resp := s.put(hostPath(id)+"/credential", body)
	expectStatus(t, resp, http.StatusOK)
	var out hosts.HostView
	decodeBody(t, resp, &out)
	return out
}

func requireTestResult(t *testing.T, res hosts.TestResult) {
	t.Helper()
	if res.OK && res.Code != "" {
		t.Fatalf("successful test result has a code: %+v", res)
	}
	if !res.OK && (res.Code == "" || res.Message == "") {
		t.Fatalf("failed test result lacks code/message: %+v", res)
	}
}

func TestHostKeyTrustAndMismatchFlow(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	srv := newSSHServer(t, sshtest.ServerOptions{Username: "deploy", Password: "ssh-pass-123"})
	addr := hostkey.HostKey(srv.Host(), srv.Port())

	host := e.createHost(sess, baseHostInput("Prod", srv.Host(), srv.Port(), "deploy"))
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})

	// First connection: the host key is unknown, so the server must refuse to
	// connect and return the observed fingerprint plus a confirmation token.
	res := e.hostTest(sess, host.ID)
	requireTestResult(t, res)
	if res.OK || res.Code != "host_key_unverified" {
		t.Fatalf("unexpected first test result: %+v", res)
	}
	if res.PendingToken == "" {
		t.Fatal("host_key_unverified result has no pending_token")
	}
	if res.HostKey == nil {
		t.Fatal("host_key_unverified result has no host_key")
	}
	if res.HostKey.HostKey != addr || res.HostKey.FingerprintSHA256 != srv.Fingerprint() {
		t.Errorf("observed host key = %+v, want %s / %s", res.HostKey, addr, srv.Fingerprint())
	}
	if res.HostKey.Algorithm != "ssh-ed25519" || res.HostKey.PublicKey == "" || res.HostKey.Trusted {
		t.Errorf("unexpected host_key details: %+v", res.HostKey)
	}
	if res.Expected != nil || res.LatencyMS != nil {
		t.Errorf("unexpected fields on unverified result: %+v", res)
	}

	// The untrusted key must not be pinned and the failed probe is recorded.
	h := e.getHost(sess, host.ID)
	if h.HostKey != nil {
		t.Errorf("host_key is pinned before confirmation: %+v", h.HostKey)
	}
	if h.LastProbe == nil || h.LastProbe.OK || h.LastProbe.ErrorCode != "host_key_unverified" || h.LastProbe.LatencyMS != nil {
		t.Errorf("unexpected last_probe after unverified key: %+v", h.LastProbe)
	}
	if got := listKnownHosts(t, sess); len(got) != 0 {
		t.Fatalf("known hosts not empty before confirmation: %+v", got)
	}

	// Tampered / empty tokens are rejected.
	resp := sess.post("/api/v1/known-hosts/trust", map[string]string{"token": res.PendingToken + "x"})
	expectError(t, resp, http.StatusBadRequest, "host_key_token_invalid")
	resp = sess.post("/api/v1/known-hosts/trust", map[string]string{"token": ""})
	expectError(t, resp, http.StatusBadRequest, "validation_error")
	expectError(t, sess.post("/api/v1/known-hosts/trust", map[string]string{"token": "not.a.token"}), http.StatusBadRequest, "host_key_token_invalid")

	// Explicit confirmation pins the observed key.
	token := res.PendingToken
	pinned := trustKnownHost(t, sess, token)
	if pinned.HostKey != addr || pinned.FingerprintSHA256 != srv.Fingerprint() || pinned.Algorithm != "ssh-ed25519" {
		t.Errorf("unexpected pinned host key: %+v", pinned)
	}
	if got := listKnownHosts(t, sess); len(got) != 1 || got[0].ID != pinned.ID {
		t.Errorf("known hosts = %+v, want the pinned entry", got)
	}
	if h := e.getHost(sess, host.ID); h.HostKey == nil || h.HostKey.FingerprintSHA256 != srv.Fingerprint() {
		t.Errorf("host view does not expose the pinned key: %+v", h.HostKey)
	}

	// Confirming the same token again is idempotent.
	if again := trustKnownHost(t, sess, token); again.ID != pinned.ID {
		t.Errorf("idempotent trust created a new row: %d vs %d", again.ID, pinned.ID)
	}
	if got := listKnownHosts(t, sess); len(got) != 1 {
		t.Errorf("known hosts = %d, want 1 after idempotent trust", len(got))
	}

	// Now the connection succeeds and records the probe latency/version.
	res = e.hostTest(sess, host.ID)
	requireTestResult(t, res)
	if !res.OK || res.Code != "" {
		t.Fatalf("test after trusting host key = %+v, want ok", res)
	}
	if res.LatencyMS == nil || *res.LatencyMS < 0 {
		t.Errorf("latency_ms = %v", res.LatencyMS)
	}
	if !strings.HasPrefix(res.ServerVersion, "SSH-2.0-DunlinTest") {
		t.Errorf("server_version = %q", res.ServerVersion)
	}
	if res.HostKey == nil || !res.HostKey.Trusted || res.HostKey.FingerprintSHA256 != srv.Fingerprint() {
		t.Errorf("success result host_key = %+v", res.HostKey)
	}
	if res.Expected != nil || res.PendingToken != "" {
		t.Errorf("unexpected fields on success result: %+v", res)
	}
	h = e.getHost(sess, host.ID)
	if h.LastProbe == nil || !h.LastProbe.OK || h.LastProbe.LatencyMS == nil || h.LastProbe.ErrorCode != "" {
		t.Errorf("last_probe after success = %+v", h.LastProbe)
	}

	// Wrong credentials: the pinned key still verifies, authentication fails.
	setHostCredential(t, sess, host.ID, map[string]string{"password": "wrong-password"})
	res = e.hostTest(sess, host.ID)
	requireTestResult(t, res)
	if res.OK || res.Code != "auth_failed" || res.PendingToken != "" {
		t.Fatalf("unexpected result for wrong password: %+v", res)
	}
	if h := e.getHost(sess, host.ID); h.LastProbe == nil || h.LastProbe.OK || h.LastProbe.ErrorCode != "auth_failed" {
		t.Errorf("last_probe after auth failure = %+v", h.LastProbe)
	}
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})

	// Simulate the server's key changing: replace the pinned key for the same
	// address with a different key and try to connect again.
	other, err := sshtest.NewClientKey()
	if err != nil {
		t.Fatalf("NewClientKey: %v", err)
	}
	otherInfo := hostkey.InfoFor(addr, other.PublicKey())
	db, err := database.Open(context.Background(), e.cfg.DBPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()
	if _, err := db.ExecContext(context.Background(),
		`UPDATE known_hosts SET algorithm = ?, public_key = ?, fingerprint_sha256 = ? WHERE host_key = ?`,
		otherInfo.Algorithm, otherInfo.PublicKey, otherInfo.Fingerprint, addr,
	); err != nil {
		t.Fatalf("replace pinned key: %v", err)
	}

	res = e.hostTest(sess, host.ID)
	requireTestResult(t, res)
	if res.OK || res.Code != "host_key_mismatch" {
		t.Fatalf("changed host key was not rejected: %+v", res)
	}
	if res.PendingToken != "" {
		t.Error("host_key_mismatch result must not include a pending token")
	}
	if res.HostKey == nil || res.HostKey.FingerprintSHA256 != srv.Fingerprint() || res.HostKey.Trusted {
		t.Errorf("observed key on mismatch = %+v", res.HostKey)
	}
	if res.Expected == nil || res.Expected.FingerprintSHA256 != otherInfo.Fingerprint || !res.Expected.Trusted {
		t.Errorf("expected key on mismatch = %+v, want pinned %s", res.Expected, otherInfo.Fingerprint)
	}
	if !strings.Contains(res.Message, "has changed") {
		t.Errorf("mismatch message = %q", res.Message)
	}

	// A still-valid token for the server's real key cannot overwrite a
	// different pinned key.
	resp = sess.post("/api/v1/known-hosts/trust", map[string]string{"token": token})
	expectError(t, resp, http.StatusConflict, "host_key_mismatch")

	// Forgetting the pinned key allows re-confirmation of the new key.
	if got := listKnownHosts(t, sess); len(got) != 1 {
		t.Fatalf("known hosts = %d, want 1", len(got))
	}
	expectStatus(t, sess.delete(knownHostPath(pinned.ID)), http.StatusNoContent)
	expectError(t, sess.delete(knownHostPath(pinned.ID)), http.StatusNotFound, "not_found")
	if got := listKnownHosts(t, sess); len(got) != 0 {
		t.Fatalf("known hosts = %d after delete, want 0", len(got))
	}

	res = e.hostTest(sess, host.ID)
	requireTestResult(t, res)
	if res.OK || res.Code != "host_key_unverified" || res.PendingToken == "" {
		t.Fatalf("after forgetting the pinned key: %+v", res)
	}
	rePinned := trustKnownHost(t, sess, res.PendingToken)
	if rePinned.FingerprintSHA256 != srv.Fingerprint() {
		t.Errorf("re-pinned fingerprint = %q, want %q", rePinned.FingerprintSHA256, srv.Fingerprint())
	}
	res = e.hostTest(sess, host.ID)
	if !res.OK {
		t.Fatalf("test after re-pinning = %+v, want ok", res)
	}

	// Audit entries.
	if items := e.hostAudit(sess, "known_host.trusted"); len(items) < 2 {
		t.Errorf("known_host.trusted entries = %d, want at least 2", len(items))
	}
	if items := e.hostAudit(sess, "known_host.removed"); len(items) < 1 {
		t.Errorf("known_host.removed entries = %d, want at least 1", len(items))
	}
}

func TestHostKeyTokenExpires(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	srv := newSSHServer(t, sshtest.ServerOptions{Username: "deploy", Password: "ssh-pass-123"})

	host := e.createHost(sess, baseHostInput("Prod", srv.Host(), srv.Port(), "deploy"))
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})

	res := e.hostTest(sess, host.ID)
	if res.Code != "host_key_unverified" || res.PendingToken == "" {
		t.Fatalf("expected unverified result, got %+v", res)
	}
	expiredToken := res.PendingToken
	e.clock.Advance(10*time.Minute + time.Second)
	resp := sess.post("/api/v1/known-hosts/trust", map[string]string{"token": expiredToken})
	expectError(t, resp, http.StatusBadRequest, "host_key_token_invalid")

	// A fresh probe issues a fresh token that can be confirmed.
	res = e.hostTest(sess, host.ID)
	if res.Code != "host_key_unverified" || res.PendingToken == "" || res.PendingToken == expiredToken {
		t.Fatalf("expected a fresh pending token, got %+v", res)
	}
	trustKnownHost(t, sess, res.PendingToken)
	if res := e.hostTest(sess, host.ID); !res.OK {
		t.Fatalf("test after trusting fresh token = %+v", res)
	}
}

func TestHostPrivateKeyConnection(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	key, err := sshtest.NewClientKey()
	if err != nil {
		t.Fatalf("NewClientKey: %v", err)
	}
	srv := newSSHServer(t, sshtest.ServerOptions{Username: "keyuser", PublicKeys: []ssh.PublicKey{key.PublicKey()}})
	encryptedPEM, err := key.EncryptedPrivateKeyPEM("Key-Passw0rd!")
	if err != nil {
		t.Fatalf("EncryptedPrivateKeyPEM: %v", err)
	}

	host := e.createHost(sess, baseHostInput("KeyHost", srv.Host(), srv.Port(), "keyuser"))
	setHostCredential(t, sess, host.ID, map[string]any{
		"auth_type":   "private_key",
		"private_key": string(encryptedPEM),
		"passphrase":  "Key-Passw0rd!",
	})

	res := e.hostTest(sess, host.ID)
	if res.Code != "host_key_unverified" || res.PendingToken == "" {
		t.Fatalf("first test with private key = %+v", res)
	}
	trustKnownHost(t, sess, res.PendingToken)
	res = e.hostTest(sess, host.ID)
	requireTestResult(t, res)
	if !res.OK {
		t.Fatalf("test with encrypted private key = %+v, want ok", res)
	}
}

func TestHostJumpPath(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	jump := newSSHServer(t, sshtest.ServerOptions{Username: "jump", Password: "jump-pass"})
	target := newSSHServer(t, sshtest.ServerOptions{Username: "target", Password: "target-pass"})

	jumpHost := e.createHost(sess, baseHostInput("Bastion", jump.Host(), jump.Port(), "jump"))
	setHostCredential(t, sess, jumpHost.ID, map[string]string{"password": "jump-pass"})

	tIn := baseHostInput("App", target.Host(), target.Port(), "target")
	tIn["jump_host_id"] = jumpHost.ID
	targetHost := e.createHost(sess, tIn)
	setHostCredential(t, sess, targetHost.ID, map[string]string{"password": "target-pass"})

	// Testing the target first surfaces the jump host's untrusted key.
	res := e.hostTest(sess, targetHost.ID)
	requireTestResult(t, res)
	if res.Code != "host_key_unverified" || res.HostKey == nil || res.HostKey.HostKey != hostkey.HostKey(jump.Host(), jump.Port()) {
		t.Fatalf("expected the jump host key to be reported, got %+v", res)
	}
	if res.PendingToken == "" {
		t.Fatal("missing pending token for jump host key")
	}
	trustKnownHost(t, sess, res.PendingToken)

	// Next the target's own key must be confirmed.
	res = e.hostTest(sess, targetHost.ID)
	requireTestResult(t, res)
	if res.Code != "host_key_unverified" || res.HostKey == nil || res.HostKey.HostKey != hostkey.HostKey(target.Host(), target.Port()) {
		t.Fatalf("expected the target host key to be reported, got %+v", res)
	}
	trustKnownHost(t, sess, res.PendingToken)

	res = e.hostTest(sess, targetHost.ID)
	requireTestResult(t, res)
	if !res.OK {
		t.Fatalf("test through jump host = %+v, want ok", res)
	}
	if jump.DirectTCPIPCount() < 1 {
		t.Errorf("jump host saw %d direct-tcpip channels, want at least 1", jump.DirectTCPIPCount())
	}

	// The jump host itself is testable with the same path.
	if res := e.hostTest(sess, jumpHost.ID); !res.OK {
		t.Fatalf("test of jump host = %+v, want ok", res)
	}

	// Quick connect can also use a saved jump host (and does not save the target).
	before := len(e.getHosts(sess))
	quick := map[string]any{
		"address": target.Host(), "port": target.Port(), "username": "target",
		"auth_type": "password", "password": "target-pass", "jump_host_id": jumpHost.ID,
	}
	resp := sess.post("/api/v1/ssh/test", quick)
	expectStatus(t, resp, http.StatusOK)
	var quickResult hosts.TestResult
	decodeBody(t, resp, &quickResult)
	if !quickResult.OK {
		t.Fatalf("quick connect through jump host = %+v, want ok", quickResult)
	}
	if after := len(e.getHosts(sess)); after != before {
		t.Errorf("quick connect created a host: %d -> %d", before, after)
	}
	if jump.DirectTCPIPCount() < 2 {
		t.Errorf("jump host channels = %d, want at least 2 after quick connect", jump.DirectTCPIPCount())
	}
}

func (e *testEnv) getHosts(s *session) []hosts.HostView {
	e.t.Helper()
	resp := s.get("/api/v1/hosts")
	expectStatus(e.t, resp, http.StatusOK)
	var list hosts.HostList
	decodeBody(e.t, resp, &list)
	return list.Hosts
}

func TestHostProxyPath(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	proxy := newProxy(t, "http", "proxy-user", "proxy-pass")
	target := newSSHServer(t, sshtest.ServerOptions{Username: "px", Password: "px-pass"})

	in := baseHostInput("ViaProxy", target.Host(), target.Port(), "px")
	in["proxy_type"] = "http"
	in["proxy_host"] = proxy.Host()
	in["proxy_port"] = proxy.Port()
	in["proxy_username"] = "proxy-user"
	host := e.createHost(sess, in)
	proxyCredPath := hostPath(host.ID) + "/proxy-credential"
	setHostCredential(t, sess, host.ID, map[string]string{"password": "px-pass"})
	resp := sess.put(proxyCredPath, map[string]string{"password": "proxy-pass"})
	expectStatus(t, resp, http.StatusOK)

	res := e.hostTest(sess, host.ID)
	if res.Code != "host_key_unverified" || res.PendingToken == "" {
		t.Fatalf("test through proxy = %+v", res)
	}
	if proxy.Connections() < 2 {
		// The connection uses the proxy; allow for an extra handshake connection.
		t.Logf("proxy connections so far: %d", proxy.Connections())
	}
	trustKnownHost(t, sess, res.PendingToken)
	res = e.hostTest(sess, host.ID)
	requireTestResult(t, res)
	if !res.OK {
		t.Fatalf("test through proxy = %+v, want ok", res)
	}
	if proxy.Connections() < 2 {
		t.Errorf("proxy accepted %d connections, want at least 2 (test through proxy)", proxy.Connections())
	}

	// Wrong proxy password fails the CONNECT request; the host is still online
	// but the probe reports a connection failure.
	resp = sess.put(proxyCredPath, map[string]string{"password": "wrong-proxy-pass"})
	expectStatus(t, resp, http.StatusOK)
	res = e.hostTest(sess, host.ID)
	requireTestResult(t, res)
	if res.OK || res.Code != "connection_failed" {
		t.Fatalf("test with wrong proxy password = %+v, want connection_failed", res)
	}
	if !strings.Contains(strings.ToLower(res.Message), "proxy") && !strings.Contains(res.Message, "407") {
		t.Errorf("proxy failure message = %q", res.Message)
	}

	// Restoring the proxy password works again.
	resp = sess.put(proxyCredPath, map[string]string{"password": "proxy-pass"})
	expectStatus(t, resp, http.StatusOK)
	res = e.hostTest(sess, host.ID)
	if !res.OK {
		t.Fatalf("test after restoring proxy password = %+v, want ok", res)
	}

	// Quick connect can also use an outbound proxy with credentials.
	quick := map[string]any{
		"address": target.Host(), "port": target.Port(), "username": "px",
		"auth_type": "password", "password": "px-pass",
		"proxy_type": "http", "proxy_host": proxy.Host(), "proxy_port": proxy.Port(),
		"proxy_username": "proxy-user", "proxy_password": "proxy-pass",
	}
	resp = sess.post("/api/v1/ssh/test", quick)
	expectStatus(t, resp, http.StatusOK)
	var quickResult hosts.TestResult
	decodeBody(t, resp, &quickResult)
	if !quickResult.OK {
		t.Fatalf("quick connect through proxy = %+v, want ok", quickResult)
	}
}

func TestQuickConnect(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	srv := newSSHServer(t, sshtest.ServerOptions{Username: "quick", Password: "quick-pass"})

	body := map[string]any{
		"address": srv.Host(), "port": srv.Port(), "username": "quick",
		"auth_type": "password", "password": "quick-pass",
	}

	// Unknown host key: returns a pending token and does not create a host.
	resp := sess.post("/api/v1/ssh/test", body)
	expectStatus(t, resp, http.StatusOK)
	var res hosts.TestResult
	decodeBody(t, resp, &res)
	requireTestResult(t, res)
	if res.OK || res.Code != "host_key_unverified" || res.PendingToken == "" {
		t.Fatalf("unexpected quick test result: %+v", res)
	}
	if res.HostKey == nil || res.HostKey.HostKey != hostkey.HostKey(srv.Host(), srv.Port()) {
		t.Errorf("quick test host key = %+v", res.HostKey)
	}
	if hosts := e.getHosts(sess); len(hosts) != 0 {
		t.Fatalf("quick connect created hosts: %+v", hosts)
	}

	trustKnownHost(t, sess, res.PendingToken)
	resp = sess.post("/api/v1/ssh/test", body)
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &res)
	if !res.OK || res.ServerVersion == "" || res.LatencyMS == nil {
		t.Fatalf("quick test after trust = %+v", res)
	}

	// Wrong password.
	wrong := map[string]any{
		"address": srv.Host(), "port": srv.Port(), "username": "quick",
		"auth_type": "password", "password": "wrong",
	}
	resp = sess.post("/api/v1/ssh/test", wrong)
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &res)
	if res.OK || res.Code != "auth_failed" {
		t.Fatalf("quick test with wrong password = %+v", res)
	}

	// Encrypted private key quick connect.
	key, err := sshtest.NewClientKey()
	if err != nil {
		t.Fatalf("NewClientKey: %v", err)
	}
	keyServer := newSSHServer(t, sshtest.ServerOptions{Username: "keyquick", PublicKeys: []ssh.PublicKey{key.PublicKey()}})
	encryptedPEM, err := key.EncryptedPrivateKeyPEM("Quick-Key-Pass!")
	if err != nil {
		t.Fatalf("EncryptedPrivateKeyPEM: %v", err)
	}
	keyBody := map[string]any{
		"address": keyServer.Host(), "port": keyServer.Port(), "username": "keyquick",
		"auth_type": "private_key", "private_key": string(encryptedPEM), "passphrase": "Quick-Key-Pass!",
	}
	resp = sess.post("/api/v1/ssh/test", keyBody)
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &res)
	if res.OK || res.Code != "host_key_unverified" || res.PendingToken == "" {
		t.Fatalf("quick test with private key = %+v", res)
	}
	trustKnownHost(t, sess, res.PendingToken)
	resp = sess.post("/api/v1/ssh/test", keyBody)
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &res)
	if !res.OK {
		t.Fatalf("quick test with encrypted private key after trust = %+v", res)
	}

	// Validation errors.
	for _, bad := range []map[string]any{
		{"address": "", "username": "u", "password": "p"},
		{"address": srv.Host(), "port": srv.Port(), "username": "quick", "auth_type": "password", "password": "p", "jump_host_id": int64(9999)},
		{"address": srv.Host(), "port": srv.Port(), "username": "quick", "auth_type": "password", "password": "p",
			"jump_host_id": int64(9999), "proxy_type": "socks5", "proxy_host": "127.0.0.1", "proxy_port": 1080},
		{"address": srv.Host(), "port": srv.Port(), "username": "quick", "auth_type": "private_key", "private_key": "garbage"},
	} {
		resp := sess.post("/api/v1/ssh/test", bad)
		expectError(t, resp, http.StatusBadRequest, "validation_error")
	}
	resp = sess.post("/api/v1/ssh/test", map[string]any{"address": srv.Host(), "username": "quick", "password": "x", "unknown": 1})
	expectError(t, resp, http.StatusBadRequest, "invalid_request")
}

func TestHostEndpointsRequireAuth(t *testing.T) {
	e := newTestEnv(t, nil)
	anon := e.newClient()
	for _, tc := range []struct {
		method string
		path   string
	}{
		{"GET", "/api/v1/hosts"},
		{"POST", "/api/v1/hosts"},
		{"GET", "/api/v1/hosts/1"},
		{"PUT", "/api/v1/hosts/1"},
		{"DELETE", "/api/v1/hosts/1"},
		{"POST", "/api/v1/hosts/1/test"},
		{"POST", "/api/v1/ssh/test"},
		{"GET", "/api/v1/host-groups"},
		{"POST", "/api/v1/host-groups"},
		{"GET", "/api/v1/known-hosts"},
		{"POST", "/api/v1/known-hosts/trust"},
	} {
		resp := e.request(anon, tc.method, tc.path, nil, nil)
		expectError(t, resp, http.StatusUnauthorized, "unauthenticated")
	}
}

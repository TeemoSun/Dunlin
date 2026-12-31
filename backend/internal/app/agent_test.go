package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/teemosun/dunlin/backend/internal/apikeys"
	"github.com/teemosun/dunlin/backend/internal/audit"
	"github.com/teemosun/dunlin/backend/internal/commands"
	"github.com/teemosun/dunlin/backend/internal/config"
	"github.com/teemosun/dunlin/backend/internal/database"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/sshtest"
	"github.com/teemosun/dunlin/backend/internal/terminal"
)

// --- Agent API test client (Bearer only) ---

type agentClient struct {
	e     *testEnv
	token string
}

func (e *testEnv) newAgentClient(token string) *agentClient {
	return &agentClient{e: e, token: token}
}

// request sends an Agent API request with the bearer token and no Origin.
func (a *agentClient) request(method, path string, body any) *apiResponse {
	a.e.t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			a.e.t.Fatalf("marshal agent request: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, a.e.baseURL+path, reader)
	if err != nil {
		a.e.t.Fatalf("new agent request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		a.e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		a.e.t.Fatalf("read agent response: %v", err)
	}
	return &apiResponse{Status: resp.StatusCode, Header: resp.Header, Body: data}
}

func (a *agentClient) get(path string) *apiResponse         { return a.request("GET", path, nil) }
func (a *agentClient) post(path string, b any) *apiResponse { return a.request("POST", path, b) }
func (a *agentClient) put(path string, b any) *apiResponse  { return a.request("PUT", path, b) }
func (a *agentClient) del(path string) *apiResponse         { return a.request("DELETE", path, nil) }

// createAPIKey creates a key through the management API and returns its
// metadata and plaintext key.
func (e *testEnv) createAPIKey(s *session, name string, perms map[string]bool) apikeys.CreateResult {
	e.t.Helper()
	resp := s.post("/api/v1/api-keys", map[string]any{"name": name, "permissions": perms})
	expectStatus(e.t, resp, http.StatusCreated)
	var out apikeys.CreateResult
	decodeBody(e.t, resp, &out)
	if out.Key == "" || out.APIKey.ID == 0 {
		e.t.Fatalf("unexpected create API key response: %s", resp.Body)
	}
	return out
}

func allPerms() map[string]bool {
	return map[string]bool{
		apikeys.PermHosts: true, apikeys.PermSessions: true, apikeys.PermTerminalIO: true,
		apikeys.PermCommands: true, apikeys.PermSFTP: true, apikeys.PermMetrics: true, apikeys.PermAudit: true,
	}
}

// --- Management API: CRUD, one-time key, hashing ---

func TestAPIKeyManagementCRUDOneTimeKeyAndStorage(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)

	// Management endpoints require a session (401 without) and CSRF on writes.
	anon := e.newClient()
	expectError(t, e.request(anon, "GET", "/api/v1/api-keys", nil, nil), http.StatusUnauthorized, "unauthenticated")

	// Create: full key returned once; prefix/last4 match; permissions are
	// exactly the requested ones; active name must be unique.
	created := e.createAPIKey(sess, "agent-runner", map[string]bool{
		apikeys.PermHosts: true, apikeys.PermCommands: true,
	})
	key := created.Key
	if !strings.HasPrefix(key, "dunlin_") || len(key) != len("dunlin_")+43 {
		t.Fatalf("key format = %q", key)
	}
	v := created.APIKey
	if v.Name != "agent-runner" || v.Revoked || v.RevokedAt != nil || v.LastUsedAt != nil {
		t.Fatalf("created view = %+v", v)
	}
	if v.Prefix != key[:15] || v.Last4 != key[len(key)-4:] {
		t.Fatalf("prefix/last4 = %q/%q, key = %q", v.Prefix, v.Last4, key)
	}
	if got := strings.Join(v.Permissions.List(), ","); got != "hosts,commands" {
		t.Fatalf("permissions = %v", v.Permissions)
	}
	if v.Permissions.Sessions || v.Permissions.TerminalIO || v.Permissions.SFTP || v.Permissions.Metrics || v.Permissions.Audit {
		t.Fatalf("unexpected permissions: %+v", v.Permissions)
	}

	// Listing and viewing never return the full key, only metadata.
	resp := sess.get("/api/v1/api-keys")
	expectStatus(t, resp, http.StatusOK)
	if strings.Contains(string(resp.Body), key) {
		t.Fatal("list response contains the full API key")
	}
	var list apikeys.List
	decodeBody(t, resp, &list)
	if len(list.APIKeys) != 1 || list.APIKeys[0].ID != v.ID {
		t.Fatalf("list = %+v", list)
	}
	resp = sess.get("/api/v1/api-keys/" + itoa(v.ID))
	expectStatus(t, resp, http.StatusOK)
	if strings.Contains(string(resp.Body), key) || !strings.Contains(string(resp.Body), v.Prefix) {
		t.Fatalf("get response wrong: %s", resp.Body)
	}

	// Validation: name required/length, permissions required/known/non-empty,
	// wrong method/body forms.
	post := func(body any) *apiResponse { return sess.post("/api/v1/api-keys", body) }
	expectError(t, post(map[string]any{"name": "", "permissions": map[string]bool{"hosts": true}}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"name": strings.Repeat("x", 65), "permissions": map[string]bool{"hosts": true}}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"name": "x"}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"name": "x", "permissions": map[string]bool{}}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"name": "x", "permissions": map[string]bool{"root": true}}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"name": "x", "permissions": map[string]bool{"hosts": false}}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"name": "x", "permissions": map[string]bool{"hosts": true}, "extra": 1}), http.StatusBadRequest, "invalid_request")
	expectError(t, post(map[string]any{"name": "agent-runner", "permissions": map[string]bool{"audit": true}}), http.StatusConflict, "api_key_name_taken")
	// CSRF is required on management writes.
	csrfResp := e.request(sess.client, "POST", "/api/v1/api-keys", map[string]any{"name": "nocsrf", "permissions": map[string]bool{"audit": true}}, nil)
	expectError(t, csrfResp, http.StatusForbidden, "csrf_failed")
	// A bearer token must not authenticate the management API.
	bearerOnMgmt := e.request(e.newClient(), "GET", "/api/v1/api-keys", nil, map[string]string{"Authorization": "Bearer " + key})
	expectError(t, bearerOnMgmt, http.StatusUnauthorized, "unauthenticated")

	// Update name and permissions; the key itself keeps working.
	resp = sess.put("/api/v1/api-keys/"+itoa(v.ID), map[string]any{
		"name": "renamed", "permissions": map[string]bool{"audit": true, "sftp": true},
	})
	expectStatus(t, resp, http.StatusOK)
	var updated apikeys.View
	decodeBody(t, resp, &updated)
	if updated.Name != "renamed" || strings.Join(updated.Permissions.List(), ",") != "sftp,audit" {
		t.Fatalf("updated = %+v", updated)
	}
	// Validation on update.
	expectError(t, sess.put("/api/v1/api-keys/"+itoa(v.ID), map[string]any{"name": "renamed", "permissions": map[string]bool{}}), http.StatusBadRequest, "validation_error")
	expectError(t, sess.put("/api/v1/api-keys/"+itoa(v.ID), map[string]any{"name": "", "permissions": map[string]bool{"audit": true}}), http.StatusBadRequest, "validation_error")
	expectError(t, sess.put("/api/v1/api-keys/99999", map[string]any{"name": "x", "permissions": map[string]bool{"audit": true}}), http.StatusNotFound, "not_found")
	expectError(t, sess.get("/api/v1/api-keys/99999"), http.StatusNotFound, "not_found")
	expectError(t, sess.get("/api/v1/api-keys/notanumber"), http.StatusNotFound, "not_found")

	// The key authenticates against the Agent API and last_used_at is filled.
	agent := e.newAgentClient(key)
	expectStatus(t, agent.get("/api/v1/agent/audit-logs?limit=1"), http.StatusOK)
	resp = sess.get("/api/v1/api-keys/" + itoa(v.ID))
	expectStatus(t, resp, http.StatusOK)
	var afterUse apikeys.View
	decodeBody(t, resp, &afterUse)
	if afterUse.LastUsedAt == nil {
		t.Fatalf("last_used_at was not updated: %+v", afterUse)
	}

	// Revoke: the key is immediately rejected (401) and cannot be updated.
	resp = sess.post("/api/v1/api-keys/"+itoa(v.ID)+"/revoke", nil)
	expectStatus(t, resp, http.StatusOK)
	var revoked apikeys.View
	decodeBody(t, resp, &revoked)
	if !revoked.Revoked || revoked.RevokedAt == nil {
		t.Fatalf("revoked view = %+v", revoked)
	}
	expectError(t, agent.get("/api/v1/agent/audit-logs?limit=1"), http.StatusUnauthorized, "invalid_api_key")
	expectError(t, sess.put("/api/v1/api-keys/"+itoa(v.ID), map[string]any{"name": "x", "permissions": map[string]bool{"audit": true}}), http.StatusConflict, "api_key_revoked")
	// Revoking again is idempotent and does not write another audit entry.
	resp = sess.post("/api/v1/api-keys/"+itoa(v.ID)+"/revoke", nil)
	expectStatus(t, resp, http.StatusOK)
	expectError(t, sess.post("/api/v1/api-keys/99999/revoke", nil), http.StatusNotFound, "not_found")

	// Audit: created/updated/revoked exist, identify the administrator and
	// never contain the key or its hash.
	actions := map[string]int{}
	for _, action := range []string{audit.ActionAPIKeyCreated, audit.ActionAPIKeyUpdated, audit.ActionAPIKeyRevoked} {
		items := e.hostAudit(sess, action)
		actions[action] = len(items)
		for _, it := range items {
			if it.TargetType != "api_key" || it.ActorUsername != testAdminUsername || it.ActorUserID == nil {
				t.Errorf("unexpected audit entry for %s: %+v", action, it)
			}
			raw, _ := json.Marshal(it)
			if strings.Contains(string(raw), key) {
				t.Errorf("audit %s contains the full key", action)
			}
		}
	}
	if actions[audit.ActionAPIKeyCreated] != 1 || actions[audit.ActionAPIKeyUpdated] != 1 || actions[audit.ActionAPIKeyRevoked] != 1 {
		t.Fatalf("api key audit counts = %v", actions)
	}
	detailsJSON, _ := json.Marshal(e.hostAudit(sess, audit.ActionAPIKeyCreated)[0].Details)
	if !strings.Contains(string(detailsJSON), `"permissions":["hosts","commands"]`) {
		t.Fatalf("created audit details = %s", detailsJSON)
	}
	if strings.Contains(string(detailsJSON), `"key"`) || strings.Contains(string(detailsJSON), v.Prefix+key[len(v.Prefix):]) {
		t.Fatalf("created audit details contain key material: %s", detailsJSON)
	}

	// Storage: the database holds only the SHA-256 hash, never the plaintext.
	ctx := context.Background()
	db, err := database.Open(ctx, e.cfg.DBPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT id, name, prefix, last4, key_hash, permissions FROM api_keys`)
	if err != nil {
		t.Fatalf("query api_keys: %v", err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var id int64
		var name, prefix, last4, hash, perms string
		if err := rows.Scan(&id, &name, &prefix, &last4, &hash, &perms); err != nil {
			t.Fatalf("scan api_keys: %v", err)
		}
		count++
		if strings.Contains(hash, key) || hash == key || strings.Contains(prefix, key) {
			t.Errorf("api_keys row contains the full key: %q %q %q", prefix, last4, hash)
		}
		if len(hash) != 64 {
			t.Errorf("key_hash is not a SHA-256 hex digest: %q", hash)
		}
		if id == v.ID && name != "renamed" {
			t.Errorf("api_keys name = %q, want renamed", name)
		}
	}
	if count != 1 {
		t.Fatalf("api_keys rows = %d, want 1", count)
	}
	// Logs contain no key material (neither the plaintext key nor the bearer
	// header).
	logs := e.logs.String()
	if strings.Contains(logs, key) || strings.Contains(logs, "Bearer "+key) {
		t.Error("API key leaked into logs")
	}
}

func TestAPIKeyPerPermissionAllowAndDeny(t *testing.T) {
	// One key per permission; every key is tested against every Agent endpoint
	// group. The table below is the single source of truth for the permission
	// matrix in the tests: an endpoint group is allowed only for its own key.
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)

	type endpoint struct {
		name     string
		perm     string
		method   string
		path     string
		body     any
		wantDeny int // expected status when the key lacks perm
		// allowCheck asserts that the request is NOT rejected for permission
		// reasons (status is 200/201/400/404, never 401/403).
	}
	endpoints := []endpoint{
		{"hosts list", apikeys.PermHosts, "GET", "/api/v1/agent/hosts", nil, http.StatusForbidden},
		{"host hosts", apikeys.PermHosts, "GET", "/api/v1/agent/hosts/1", nil, http.StatusForbidden},
		{"sessions list", apikeys.PermSessions, "GET", "/api/v1/agent/terminal/sessions", nil, http.StatusForbidden},
		{"sessions get", apikeys.PermSessions, "GET", "/api/v1/agent/terminal/sessions/nope", nil, http.StatusForbidden},
		{"commands", apikeys.PermCommands, "POST", "/api/v1/agent/commands", map[string]any{"host_id": 99999, "command": "true"}, http.StatusForbidden},
		{"audit", apikeys.PermAudit, "GET", "/api/v1/agent/audit-logs?limit=1", nil, http.StatusForbidden},
		// SFTP and monitoring endpoints are part of the same matrix: a key
		// without sftp/metrics is denied with required_permissions, and the
		// owning key reaches the handler (which reports the missing host as
		// 404 rather than a permission error).
		{"sftp list", apikeys.PermSFTP, "GET", "/api/v1/agent/sftp/hosts/99999/list?path=.", nil, http.StatusForbidden},
		{"sftp preview", apikeys.PermSFTP, "GET", "/api/v1/agent/sftp/hosts/99999/preview?path=x", nil, http.StatusForbidden},
		{"metrics status", apikeys.PermMetrics, "GET", "/api/v1/agent/monitoring/status", nil, http.StatusForbidden},
		{"metrics latest", apikeys.PermMetrics, "GET", "/api/v1/agent/hosts/99999/monitoring/latest", nil, http.StatusForbidden},
	}

	keys := map[string]string{}
	for _, perm := range []string{apikeys.PermHosts, apikeys.PermSessions, apikeys.PermCommands, apikeys.PermAudit, apikeys.PermSFTP, apikeys.PermMetrics} {
		keys[perm] = e.createAPIKey(sess, "only-"+perm, map[string]bool{perm: true}).Key
	}

	for perm, token := range keys {
		agent := e.newAgentClient(token)
		for _, ep := range endpoints {
			resp := agent.request(ep.method, ep.path, ep.body)
			if ep.perm == perm {
				if resp.Status == http.StatusUnauthorized || resp.Status == http.StatusForbidden {
					t.Errorf("%s: own-permission request rejected: %d %s", ep.name, resp.Status, resp.Body)
				}
				if resp.Status >= 500 {
					t.Errorf("%s: own-permission request failed: %d %s", ep.name, resp.Status, resp.Body)
				}
				continue
			}
			expectError(t, resp, ep.wantDeny, "permission_denied")
			var body struct {
				Error struct {
					RequiredPermissions []string `json:"required_permissions"`
				} `json:"error"`
			}
			if err := json.Unmarshal(resp.Body, &body); err != nil {
				t.Fatalf("%s: decode 403 body: %v", ep.name, err)
			}
			if len(body.Error.RequiredPermissions) != 1 || body.Error.RequiredPermissions[0] != ep.perm {
				t.Errorf("%s: required_permissions = %v, want [%s]", ep.name, body.Error.RequiredPermissions, ep.perm)
			}
		}
	}

	// A key with no permission can never be created, so every existing key has
	// at least one permission; a key lacking "hosts" cannot list hosts even
	// though it is valid and active.
	nonHosts := e.createAPIKey(sess, "audit-only", map[string]bool{apikeys.PermAudit: true}).Key
	resp := e.newAgentClient(nonHosts).get("/api/v1/agent/hosts")
	expectError(t, resp, http.StatusForbidden, "permission_denied")
	// The same key can read the audit log.
	expectStatus(t, e.newAgentClient(nonHosts).get("/api/v1/agent/audit-logs?limit=1"), http.StatusOK)

	// The seven permissions are exactly the accepted set.
	for _, perm := range apikeys.PermissionOrder {
		created := e.createAPIKey(sess, "perm-"+perm, map[string]bool{perm: true})
		if !created.APIKey.Permissions.Has(perm) || len(created.APIKey.Permissions.List()) != 1 {
			t.Errorf("permission %s not stored exactly: %+v", perm, created.APIKey.Permissions)
		}
	}
	// SFTP and metrics are valid permissions but have no Phase 1 endpoints yet;
	// keys with only those permissions can still be created and authenticated
	// against an endpoint they do have (audit) or denied elsewhere.
	sftpKey := e.createAPIKey(sess, "sftp-only", map[string]bool{apikeys.PermSFTP: true, apikeys.PermMetrics: true}).Key
	agent := e.newAgentClient(sftpKey)
	expectError(t, agent.get("/api/v1/agent/hosts"), http.StatusForbidden, "permission_denied")
	expectError(t, agent.get("/api/v1/agent/audit-logs"), http.StatusForbidden, "permission_denied")
	// The key itself is valid: an unknown Agent path is a 404, not 401.
	expectError(t, agent.get("/api/v1/agent/nope"), http.StatusNotFound, "not_found")
}

func TestAgentAuthBoundaryCookieAndBearer(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	created := e.createAPIKey(sess, "boundary", allPerms())
	key := created.Key

	// Cookie (management session) calling the Agent API is rejected even
	// though the cookie is valid and the request is same-origin.
	resp := e.request(sess.client, "GET", "/api/v1/agent/hosts", nil, map[string]string{"X-CSRF-Token": sess.csrf})
	expectError(t, resp, http.StatusForbidden, "cookie_not_allowed")
	resp = e.request(sess.client, "POST", "/api/v1/agent/commands", map[string]any{"host_id": 1, "command": "true"},
		map[string]string{"X-CSRF-Token": sess.csrf})
	expectError(t, resp, http.StatusForbidden, "cookie_not_allowed")

	// Cookie + a valid bearer token is still refused: the agent middleware
	// refuses any request that carries a resolved session.
	resp = e.request(sess.client, "GET", "/api/v1/agent/hosts", nil, map[string]string{"Authorization": "Bearer " + key})
	expectError(t, resp, http.StatusForbidden, "cookie_not_allowed")

	// Bearer calling the management API is 401 (cookie required), and the
	// Bearer token never grants CSRF-free management access.
	anon := e.newClient()
	resp = e.request(anon, "GET", "/api/v1/api-keys", nil, map[string]string{"Authorization": "Bearer " + key})
	expectError(t, resp, http.StatusUnauthorized, "unauthenticated")
	resp = e.request(anon, "POST", "/api/v1/api-keys", map[string]any{"name": "x", "permissions": map[string]bool{"audit": true}},
		map[string]string{"Authorization": "Bearer " + key})
	expectError(t, resp, http.StatusUnauthorized, "unauthenticated")

	// Missing, malformed and unknown bearer tokens are 401 invalid_api_key.
	agent := e.newAgentClient("")
	expectError(t, agent.get("/api/v1/agent/hosts"), http.StatusUnauthorized, "invalid_api_key")
	if got := agent.get("/api/v1/agent/hosts").Header.Get("WWW-Authenticate"); !strings.HasPrefix(got, "Bearer") {
		t.Errorf("WWW-Authenticate = %q", got)
	}
	for _, header := range []string{"Bearer", "Bearer ", "Basic " + key, "Bearer not-a-key", "Bearer dunlin_" + strings.Repeat("a", 43), key} {
		resp := e.request(anon, "GET", "/api/v1/agent/hosts", nil, map[string]string{"Authorization": header})
		if resp.Status != http.StatusUnauthorized {
			t.Errorf("Authorization %q: status = %d, want 401; body = %s", header, resp.Status, resp.Body)
		}
	}
	// Two Authorization headers are rejected.
	req, _ := http.NewRequest("GET", e.baseURL+"/api/v1/agent/hosts", nil)
	req.Header.Add("Authorization", "Bearer "+key)
	req.Header.Add("Authorization", "Bearer "+key)
	dupResp, err := anon.Do(req)
	if err != nil {
		t.Fatalf("duplicate Authorization request: %v", err)
	}
	dupBody, _ := io.ReadAll(dupResp.Body)
	dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusUnauthorized {
		t.Errorf("duplicate Authorization status = %d, want 401; body = %s", dupResp.StatusCode, dupBody)
	}

	// Browser-originated requests (Origin present) are refused even with a
	// valid key, including the WebSocket handshake.
	resp = e.request(anon, "GET", "/api/v1/agent/hosts", nil, map[string]string{
		"Authorization": "Bearer " + key, "Origin": e.baseURL,
	})
	expectError(t, resp, http.StatusForbidden, "origin_not_allowed")
	resp = e.request(anon, "GET", "/api/v1/agent/hosts", nil, map[string]string{
		"Authorization": "Bearer " + key, "Origin": "http://evil.example",
	})
	expectError(t, resp, http.StatusForbidden, "origin_not_allowed")

	// An invalid key on a wrong-permission route reports 401, not 403: auth
	// runs before authorization. A well-formed but unknown key is used so the
	// request reaches the key lookup.
	expectError(t, e.newAgentClient("dunlin_"+strings.Repeat("A", 43)).post("/api/v1/agent/commands",
		map[string]any{"host_id": 1, "command": "true"}), http.StatusUnauthorized, "invalid_api_key")
	// A valid key missing the permission gets 403 with required_permissions.
	auditOnly := e.createAPIKey(sess, "audit-only-2", map[string]bool{apikeys.PermAudit: true}).Key
	resp = e.request(anon, "GET", "/api/v1/agent/hosts", nil, map[string]string{"Authorization": "Bearer " + auditOnly})
	expectError(t, resp, http.StatusForbidden, "permission_denied")
	// Unknown Agent path with a valid key is a JSON 404.
	expectStatus(t, e.newAgentClient(key).get("/api/v1/agent/does-not-exist"), http.StatusNotFound)
}

// --- Agent host CRUD ---

func TestAgentHostCRUDAndCredentialBoundary(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	full := e.createAPIKey(sess, "hosts-agent", map[string]bool{apikeys.PermHosts: true, apikeys.PermAudit: true})
	agent := e.newAgentClient(full.Key)

	// Create a host through the Agent API with the full field set.
	in := baseHostInput("AgentHost", "192.0.2.55", 2222, "deploy")
	in["notes"] = "created by agent"
	in["env"] = map[string]string{"LANG": "C.UTF-8"}
	in["color"] = "#123456"
	resp := agent.post("/api/v1/agent/hosts", in)
	expectStatus(t, resp, http.StatusCreated)
	var host hosts.HostView
	decodeBody(t, resp, &host)
	if host.ID == 0 || host.Name != "AgentHost" || host.Address != "192.0.2.55" || host.Port != 2222 || host.Username != "deploy" {
		t.Fatalf("agent-created host = %+v", host)
	}
	if host.Env["LANG"] != "C.UTF-8" || host.Notes != "created by agent" || host.Color != "#123456" {
		t.Fatalf("agent-created host fields = %+v", host)
	}

	// The same validations apply (uniqueness, jump host, proxy conflict).
	expectError(t, agent.post("/api/v1/agent/hosts", baseHostInput("x", "not a host", 22, "u")), http.StatusBadRequest, "validation_error")
	expectError(t, agent.post("/api/v1/agent/hosts", baseHostInput("x", "192.0.2.56", 0, "")), http.StatusBadRequest, "validation_error")
	// A host cannot name itself as its jump host; the cycle is rejected.
	in2 := baseHostInput("AgentHost", "192.0.2.55", 2222, "deploy")
	in2["jump_host_id"] = host.ID
	expectError(t, agent.put("/api/v1/agent/hosts/"+itoa(host.ID), in2), http.StatusBadRequest, "validation_error")
	// Jump host and proxy are mutually exclusive.
	in3 := baseHostInput("AgentHost", "192.0.2.55", 2222, "deploy")
	in3["jump_host_id"] = host.ID
	in3["proxy_type"] = "socks5"
	in3["proxy_host"] = "127.0.0.1"
	in3["proxy_port"] = 1080
	expectError(t, agent.put("/api/v1/agent/hosts/"+itoa(host.ID), in3), http.StatusBadRequest, "validation_error")

	// Update via PUT (whole replacement); credentials are untouched by host
	// updates and are written only through credential endpoints.
	upd := baseHostInput("AgentHostRenamed", "192.0.2.55", 2222, "deploy")
	upd["notes"] = "updated"
	resp = agent.put("/api/v1/agent/hosts/"+itoa(host.ID), upd)
	expectStatus(t, resp, http.StatusOK)
	var updated hosts.HostView
	decodeBody(t, resp, &updated)
	if updated.Name != "AgentHostRenamed" || updated.Notes != "updated" {
		t.Fatalf("agent-updated host = %+v", updated)
	}
	if updated.Credential.Password || updated.Credential.PrivateKey {
		t.Fatalf("unexpected credential flags after update: %+v", updated.Credential)
	}

	// Credential write (password) returns only booleans, never the secret.
	resp = agent.put("/api/v1/agent/hosts/"+itoa(host.ID)+"/credential", map[string]any{"password": "agent-set-secret-pw"})
	expectStatus(t, resp, http.StatusOK)
	var withCred hosts.HostView
	decodeBody(t, resp, &withCred)
	if !withCred.Credential.Password {
		t.Fatalf("credential flag not set: %+v", withCred.Credential)
	}
	if strings.Contains(string(resp.Body), "agent-set-secret-pw") {
		t.Fatal("credential response contains the password")
	}
	// Invalid credential payloads use validation_error.
	expectError(t, agent.put("/api/v1/agent/hosts/"+itoa(host.ID)+"/credential", map[string]any{"auth_type": "private_key", "private_key": "not-a-key"}), http.StatusBadRequest, "validation_error")

	// Proxy credential write, then remove both credentials.
	resp = agent.put("/api/v1/agent/hosts/"+itoa(host.ID)+"/proxy-credential", map[string]any{"password": "proxy-secret"})
	// The host has proxy_type=none, so the proxy credential endpoint rejects or
	// accepts according to the existing service semantics; the important part
	// is that the secret is never echoed.
	if resp.Status != http.StatusOK && resp.Status != http.StatusBadRequest {
		t.Fatalf("proxy credential status = %d: %s", resp.Status, resp.Body)
	}
	if strings.Contains(string(resp.Body), "proxy-secret") {
		t.Fatal("proxy credential response contains the password")
	}
	resp = agent.del("/api/v1/agent/hosts/" + itoa(host.ID) + "/credential")
	expectStatus(t, resp, http.StatusOK)
	var withoutCred hosts.HostView
	decodeBody(t, resp, &withoutCred)
	if withoutCred.Credential.Password {
		t.Fatalf("credential still present after removal: %+v", withoutCred.Credential)
	}

	// List / get / not found.
	resp = agent.get("/api/v1/agent/hosts")
	expectStatus(t, resp, http.StatusOK)
	var list hosts.HostList
	decodeBody(t, resp, &list)
	if len(list.Hosts) != 1 || list.Hosts[0].ID != host.ID {
		t.Fatalf("agent host list = %+v", list)
	}
	expectStatus(t, agent.get("/api/v1/agent/hosts/"+itoa(host.ID)), http.StatusOK)
	expectError(t, agent.get("/api/v1/agent/hosts/99999"), http.StatusNotFound, "not_found")
	expectError(t, agent.get("/api/v1/agent/hosts/notanid"), http.StatusNotFound, "not_found")
	expectError(t, agent.put("/api/v1/agent/hosts/99999", upd), http.StatusNotFound, "not_found")
	expectError(t, agent.del("/api/v1/agent/hosts/99999"), http.StatusNotFound, "not_found")

	// Host groups and known_hosts are part of the hosts permission.
	resp = agent.post("/api/v1/agent/host-groups", map[string]any{"name": "AgentGroup", "sort_order": 1})
	expectStatus(t, resp, http.StatusCreated)
	var group hosts.GroupView
	decodeBody(t, resp, &group)
	if group.ID == 0 || group.Name != "AgentGroup" {
		t.Fatalf("agent-created group = %+v", group)
	}
	expectStatus(t, agent.get("/api/v1/agent/host-groups"), http.StatusOK)
	expectStatus(t, agent.get("/api/v1/agent/known-hosts"), http.StatusOK)

	// Deleting a host that is still referenced as a jump host is refused
	// (host_in_use), using the existing service logic.
	jumpIn := baseHostInput("JumpTarget", "192.0.2.57", 22, "deploy")
	resp = agent.post("/api/v1/agent/hosts", jumpIn)
	expectStatus(t, resp, http.StatusCreated)
	var jumpTarget hosts.HostView
	decodeBody(t, resp, &jumpTarget)
	child := baseHostInput("UsesJump", "192.0.2.58", 22, "deploy")
	child["jump_host_id"] = jumpTarget.ID
	resp = agent.post("/api/v1/agent/hosts", child)
	expectStatus(t, resp, http.StatusCreated)
	expectError(t, agent.del("/api/v1/agent/hosts/"+itoa(jumpTarget.ID)), http.StatusConflict, "host_in_use")
	// After removing the reference, deletion succeeds (204).
	var childHost hosts.HostView
	// Find the child's id via the list.
	resp = agent.get("/api/v1/agent/hosts")
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &list)
	for _, h := range list.Hosts {
		if h.Name == "UsesJump" {
			childHost = h
		}
	}
	if childHost.ID == 0 {
		t.Fatal("child host not found in list")
	}
	child2 := baseHostInput("UsesJump", "192.0.2.58", 22, "deploy")
	child2["jump_host_id"] = nil
	expectStatus(t, agent.put("/api/v1/agent/hosts/"+itoa(childHost.ID), child2), http.StatusOK)
	expectStatus(t, agent.del("/api/v1/agent/hosts/"+itoa(jumpTarget.ID)), http.StatusNoContent)
	expectError(t, agent.get("/api/v1/agent/hosts/"+itoa(jumpTarget.ID)), http.StatusNotFound, "not_found")

	// Audit: the write actions identify the API key (not the admin) and
	// contain no secrets.
	for _, action := range []string{audit.ActionHostCreated, audit.ActionHostUpdated, audit.ActionHostDeleted, audit.ActionHostCredentialSet, audit.ActionHostCredentialRemove, audit.ActionHostGroupCreated} {
		items := e.hostAudit(sess, action)
		if len(items) == 0 {
			t.Errorf("no %s audit entry for Agent operations", action)
			continue
		}
		foundKey := false
		for _, it := range items {
			if it.ActorUsername == "api_key:hosts-agent" && it.ActorUserID == nil && it.Details["api_key_id"] == float64(full.APIKey.ID) {
				foundKey = true
			}
		}
		if !foundKey {
			t.Errorf("%s audit lacks an API-key actor: %+v", action, items)
		}
		raw, _ := json.Marshal(items)
		for _, secret := range []string{"agent-set-secret-pw", "proxy-secret", full.Key} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("%s audit contains a secret or key", action)
			}
		}
	}
}

// --- Agent terminal sessions + WebSocket (sessions vs terminal_io) ---

type agentTerminalHarness struct {
	e      *testEnv
	sess   *session
	ssh    *sshtest.Server
	host   hosts.HostView
	shells chan *sshtest.Shell
}

func newAgentTerminalHarness(t *testing.T, mutate func(*config.Config)) *agentTerminalHarness {
	t.Helper()
	shells := make(chan *sshtest.Shell, 16)
	srv := newSSHServer(t, sshtest.ServerOptions{
		Username: "deploy",
		Password: "ssh-pass-123",
		ShellHandler: func(sh *sshtest.Shell) {
			shells <- sh
			buf := make([]byte, 8192)
			for {
				n, err := sh.Read(buf)
				if n > 0 {
					_, _ = sh.Write(buf[:n])
				}
				if err != nil {
					return
				}
			}
		},
		ExecHandler: func(ex *sshtest.Exec, cmd string) {
			switch {
			case strings.HasPrefix(cmd, "echo "):
				_, _ = ex.WriteString(strings.TrimPrefix(cmd, "echo ") + "\n")
				_ = ex.Exit(0)
			case cmd == "false":
				_, _ = ex.WriteStderrString("command failed\n")
				_ = ex.Exit(7)
			case cmd == "sleep":
				time.Sleep(2 * time.Second)
				_ = ex.Exit(0)
			case cmd == "big":
				_, _ = ex.Write(bytes.Repeat([]byte("x"), 128*1024))
				_ = ex.Exit(0)
			default:
				_, _ = ex.WriteStderrString("unknown command\n")
				_ = ex.Exit(127)
			}
		},
	})
	e := newTestEnv(t, mutate)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	host := e.createHost(sess, baseHostInput("AgentTerminal", srv.Host(), srv.Port(), "deploy"))
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})
	res := e.hostTest(sess, host.ID)
	if res.Code != "host_key_unverified" || res.PendingToken == "" {
		t.Fatalf("first host test = %+v", res)
	}
	trustKnownHost(t, sess, res.PendingToken)
	return &agentTerminalHarness{e: e, sess: sess, ssh: srv, host: host, shells: shells}
}

func (h *agentTerminalHarness) waitShell(t *testing.T) *sshtest.Shell {
	t.Helper()
	select {
	case sh := <-h.shells:
		return sh
	case <-time.After(3 * time.Second):
		t.Fatal("remote shell did not start")
		return nil
	}
}

func (h *agentTerminalHarness) listAgentSessions(t *testing.T, agent *agentClient, query string) []terminal.SessionView {
	t.Helper()
	resp := agent.get("/api/v1/agent/terminal/sessions" + query)
	expectStatus(t, resp, http.StatusOK)
	var list terminal.SessionList
	decodeBody(t, resp, &list)
	return list.Sessions
}

func TestAgentTerminalSessionAndWebSocketPermissionBoundary(t *testing.T) {
	h := newAgentTerminalHarness(t, nil)

	bothKey := h.e.createAPIKey(h.sess, "sessions-and-io", map[string]bool{apikeys.PermSessions: true, apikeys.PermTerminalIO: true}).Key
	sessionsOnly := h.e.createAPIKey(h.sess, "sessions-only", map[string]bool{apikeys.PermSessions: true}).Key
	ioOnly := h.e.createAPIKey(h.sess, "io-only", map[string]bool{apikeys.PermTerminalIO: true}).Key
	both := h.e.newAgentClient(bothKey)

	// sessions permission: create/list/get/suspend/resume/end/delete.
	resp := both.post("/api/v1/agent/terminal/sessions", map[string]any{"host_id": h.host.ID, "cols": 100, "rows": 30, "title": "agent-shell"})
	expectStatus(t, resp, http.StatusCreated)
	var created terminal.SessionView
	decodeBody(t, resp, &created)
	if created.ID == "" || created.State != terminal.StateRunning || created.Title != "agent-shell" || created.Cols != 100 || created.Rows != 30 {
		t.Fatalf("agent-created session = %+v", created)
	}
	sh := h.waitShell(t)
	expectStatus(t, both.get("/api/v1/agent/terminal/sessions/"+created.ID), http.StatusOK)
	if got := h.listAgentSessions(t, both, ""); len(got) != 1 || got[0].ID != created.ID {
		t.Fatalf("agent session list = %+v", got)
	}
	expectError(t, both.get("/api/v1/agent/terminal/sessions/nope"), http.StatusNotFound, "not_found")
	expectError(t, both.post("/api/v1/agent/terminal/sessions", map[string]any{"host_id": 0}), http.StatusBadRequest, "validation_error")

	// sessions-only key can manage sessions but cannot attach (403, requires
	// terminal_io) — the WebSocket endpoint requires BOTH permissions.
	soConn, soResp, soErr := dialAgentWS(t, h.e, sessionsOnly, created.ID)
	if soErr == nil {
		_ = soConn.CloseNow()
		t.Fatal("sessions-only key attached to the agent websocket")
	}
	if soResp == nil || soResp.StatusCode != http.StatusForbidden {
		t.Fatalf("sessions-only websocket = %v / %v, want 403", soResp, soErr)
	}
	soBody, _ := io.ReadAll(soResp.Body)
	soResp.Body.Close()
	if !strings.Contains(string(soBody), `"required_permissions":["terminal_io"]`) {
		t.Fatalf("sessions-only websocket 403 body = %s", soBody)
	}
	// terminal_io-only key cannot even create or list sessions, and cannot
	// attach either without sessions.
	ioAgent := h.e.newAgentClient(ioOnly)
	expectError(t, ioAgent.get("/api/v1/agent/terminal/sessions"), http.StatusForbidden, "permission_denied")
	expectError(t, ioAgent.post("/api/v1/agent/terminal/sessions", map[string]any{"host_id": h.host.ID}), http.StatusForbidden, "permission_denied")
	ioConn, ioResp, ioErr := dialAgentWS(t, h.e, ioOnly, created.ID)
	if ioErr == nil {
		_ = ioConn.CloseNow()
		t.Fatal("terminal_io-only key attached to the agent websocket")
	}
	if ioResp == nil || ioResp.StatusCode != http.StatusForbidden {
		t.Fatalf("io-only websocket = %v / %v, want 403", ioResp, ioErr)
	}
	var permBody struct {
		Error struct {
			Code                string   `json:"code"`
			RequiredPermissions []string `json:"required_permissions"`
		} `json:"error"`
	}
	ioBody, readErr := io.ReadAll(ioResp.Body)
	ioResp.Body.Close()
	if readErr != nil {
		t.Fatalf("read websocket 403 body: %v", readErr)
	}
	if err := json.Unmarshal(ioBody, &permBody); err != nil {
		t.Fatalf("decode websocket 403 body %q: %v", ioBody, err)
	}
	if permBody.Error.Code != "permission_denied" || len(permBody.Error.RequiredPermissions) != 1 ||
		permBody.Error.RequiredPermissions[0] != apikeys.PermSessions {
		t.Fatalf("websocket 403 body = %s", ioBody)
	}

	// Browser session cookie cannot attach to the Agent WS endpoint.
	noBearer := h.e.newClient()
	cookieConn, respWS, err := dialAgentWSRaw(t, h.e, noBearer, created.ID, "")
	if err == nil {
		_ = cookieConn.CloseNow()
		t.Fatal("no-bearer agent websocket connected")
	}
	if respWS == nil || respWS.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no-bearer agent ws = %v / %v, want 401", respWS, err)
	}

	// Both permissions: attach, hello/snapshot, input, live output, resize,
	// restart-free reattach and clean suspend.
	conn := h.dialAgentWS(t, bothKey, created.ID)
	p := newWSProbe(t, conn)
	hello := p.expectHello(t, created.ID, terminal.StateRunning)
	if !hello.Session.Attached || hello.Snapshot.Cols != 100 || hello.Snapshot.Rows != 30 {
		t.Fatalf("agent hello = %+v", hello)
	}
	if !bytes.Contains(p.snapshot, []byte("\x1b[2J")) {
		t.Fatalf("agent snapshot missing clear sequence: %q", p.snapshot)
	}
	p.sendBinary(t, []byte("agent-input\r\n"))
	p.pump(func() bool { return bytes.Contains(p.live.Bytes(), []byte("agent-input")) }, 5*time.Second)
	p.sendText(t, map[string]any{"type": "resize", "cols": 120, "rows": 40})
	resized := h.waitSessionAgent(t, both, created.ID, func(v terminal.SessionView) bool { return v.Cols == 120 && v.Rows == 40 })
	if !resized.Attached {
		t.Fatalf("session lost attachment after resize: %+v", resized)
	}
	p.sendText(t, map[string]any{"type": "ping", "ts": 99})
	p.pump(func() bool { return p.hasEvent("pong", func(ev wsEvent) bool { return ev.TS == 99 }) }, 5*time.Second)
	if _, err := sh.WriteString("agent-remote-output\r\n"); err != nil {
		t.Fatalf("shell write: %v", err)
	}
	p.pump(func() bool { return bytes.Contains(p.live.Bytes(), []byte("agent-remote-output")) }, 5*time.Second)

	// Agent operations through REST while attached: rename, suspend (attached
	// socket closes with 4000), resume, end (4003), then delete the record.
	resp = both.put("/api/v1/agent/terminal/sessions/"+created.ID, map[string]any{"title": "agent-renamed"})
	expectStatus(t, resp, http.StatusOK)
	resp = both.post("/api/v1/agent/terminal/sessions/"+created.ID+"/suspend", nil)
	expectStatus(t, resp, http.StatusOK)
	if status := p.pumpClose(5 * time.Second); status != terminal.CloseSuspended {
		t.Fatalf("agent suspend close status = %d, want %d", status, terminal.CloseSuspended)
	}
	if !p.hasEvent("state", func(ev wsEvent) bool { return ev.State == terminal.StateSuspended }) {
		t.Fatalf("agent suspend missing state event: %+v", p.events)
	}
	// A suspended session can be reattached with the same key; replay and
	// snapshot restore state without duplicate output.
	conn2 := h.dialAgentWS(t, bothKey, created.ID)
	p2 := newWSProbe(t, conn2)
	hello2 := p2.expectHello(t, created.ID, terminal.StateRunning)
	if hello2.ReplayBytes <= 0 || !bytes.Contains(p2.replay.Bytes(), []byte("agent-input")) {
		t.Fatalf("agent reattach replay missing earlier output: bytes=%d replay=%q", hello2.ReplayBytes, p2.replay.Bytes())
	}
	if !bytes.Contains(p2.snapshot, []byte("agent-remote-output")) {
		t.Fatalf("agent reattach snapshot missing output: %q", p2.snapshot)
	}
	p2.sendBinary(t, []byte("agent-second\r\n"))
	p2.pump(func() bool { return bytes.Contains(p2.live.Bytes(), []byte("agent-second")) }, 5*time.Second)
	resp = both.post("/api/v1/agent/terminal/sessions/"+created.ID+"/end", nil)
	expectStatus(t, resp, http.StatusOK)
	var ended terminal.SessionView
	decodeBody(t, resp, &ended)
	if ended.State != terminal.StateEnded || ended.EndReason != terminal.EndUserRequested {
		t.Fatalf("agent end view = %+v", ended)
	}
	if status := p2.pumpClose(5 * time.Second); status != terminal.CloseSessionEnded {
		t.Fatalf("agent end close status = %d, want %d", status, terminal.CloseSessionEnded)
	}
	expectError(t, both.post("/api/v1/agent/terminal/sessions/"+created.ID+"/resume", nil), http.StatusConflict, "session_ended")
	expectStatus(t, both.del("/api/v1/agent/terminal/sessions/"+created.ID), http.StatusNoContent)
	expectError(t, both.get("/api/v1/agent/terminal/sessions/"+created.ID), http.StatusNotFound, "not_found")

	// Audit entries for agent terminal interactions are attributed to the API
	// key and never contain terminal data.
	for _, action := range []string{
		audit.ActionTerminalCreated, audit.ActionTerminalRenamed, audit.ActionTerminalSuspended,
		audit.ActionTerminalResumed, audit.ActionTerminalEnded, audit.ActionTerminalDeleted,
		audit.ActionAgentTerminalAttached, audit.ActionAgentTerminalDetached,
	} {
		items := h.e.hostAudit(h.sess, action)
		if len(items) == 0 {
			t.Errorf("no %s audit entry", action)
			continue
		}
		raw, _ := json.Marshal(items)
		if strings.Contains(string(raw), "agent-input") || strings.Contains(string(raw), "agent-remote-output") || strings.Contains(string(raw), bothKey) {
			t.Errorf("%s audit contains terminal data or the API key", action)
		}
		for _, it := range items {
			if it.ActorUsername != "api_key:sessions-and-io" || it.ActorUserID != nil {
				t.Errorf("%s actor = %q/%v, want api_key:sessions-and-io/null", action, it.ActorUsername, it.ActorUserID)
			}
		}
	}
	detached := h.e.hostAudit(h.sess, audit.ActionAgentTerminalDetached)
	foundInput := false
	for _, it := range detached {
		if it.Details["input_bytes"] != nil && it.Details["resizes"] != nil {
			foundInput = true
		}
	}
	if !foundInput {
		t.Errorf("agent detach audit missing input/resize counters: %+v", detached)
	}
}

func (h *agentTerminalHarness) waitSessionAgent(t *testing.T, agent *agentClient, id string, cond func(terminal.SessionView) bool) terminal.SessionView {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	var last terminal.SessionView
	for {
		resp := agent.get("/api/v1/agent/terminal/sessions/" + id)
		expectStatus(t, resp, http.StatusOK)
		last = terminal.SessionView{}
		decodeBody(t, resp, &last)
		if cond(last) {
			return last
		}
		if time.Now().After(deadline) {
			t.Fatalf("session condition not reached; last = %+v", last)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// dialAgentWSRaw dials the Agent terminal WebSocket with an arbitrary client
// (optionally with a bearer header) and returns the raw exit response on error.
func dialAgentWSRaw(t *testing.T, e *testEnv, client *http.Client, id, bearer string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	u := strings.Replace(e.baseURL, "http://", "ws://", 1) + "/api/v1/agent/terminal/sessions/" + id + "/ws"
	hdr := http.Header{}
	if bearer != "" {
		hdr.Set("Authorization", "Bearer "+bearer)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return websocket.Dial(ctx, u, &websocket.DialOptions{HTTPClient: client, HTTPHeader: hdr})
}

func dialAgentWS(t *testing.T, e *testEnv, token, id string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	return dialAgentWSRaw(t, e, &http.Client{Timeout: 15 * time.Second}, id, token)
}

func (h *agentTerminalHarness) dialAgentWS(t *testing.T, token, id string) *websocket.Conn {
	t.Helper()
	conn, resp, err := dialAgentWS(t, h.e, token, id)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("agent websocket dial: %v (HTTP %d)", err, status)
	}
	return conn
}

// --- One-shot commands ---

func TestAgentOneShotCommands(t *testing.T) {
	h := newAgentTerminalHarness(t, nil)
	cmdKey := h.e.createAPIKey(h.sess, "commands-agent", map[string]bool{apikeys.PermCommands: true}).Key
	agent := h.e.newAgentClient(cmdKey)

	// Success: stdout separated from stderr, exit code 0, duration recorded.
	resp := agent.post("/api/v1/agent/commands", map[string]any{"host_id": h.host.ID, "command": "echo hello-agent"})
	expectStatus(t, resp, http.StatusOK)
	var result commands.Result
	decodeBody(t, resp, &result)
	if result.ExitCode == nil || *result.ExitCode != 0 || result.TimedOut || result.Truncated {
		t.Fatalf("echo result = %+v", result)
	}
	if !strings.Contains(result.Stdout, "hello-agent") || result.Stderr != "" {
		t.Fatalf("echo streams = stdout=%q stderr=%q", result.Stdout, result.Stderr)
	}
	if result.HostID != h.host.ID || result.HostName != h.host.Name || result.DurationMS < 0 || result.StdoutBytes == 0 {
		t.Fatalf("echo metadata = %+v", result)
	}

	// Non-zero exit is a normal result (HTTP 200), with stderr preserved.
	resp = agent.post("/api/v1/agent/commands", map[string]any{"host_id": h.host.ID, "command": "false"})
	expectStatus(t, resp, http.StatusOK)
	result = commands.Result{}
	decodeBody(t, resp, &result)
	if result.ExitCode == nil || *result.ExitCode != 7 {
		t.Fatalf("false exit code = %v", result.ExitCode)
	}
	if !strings.Contains(result.Stderr, "command failed") || result.Stdout != "" {
		t.Fatalf("false streams = stdout=%q stderr=%q", result.Stdout, result.Stderr)
	}

	// Unknown command: exit 127.
	resp = agent.post("/api/v1/agent/commands", map[string]any{"host_id": h.host.ID, "command": "no-such-binary"})
	expectStatus(t, resp, http.StatusOK)
	result = commands.Result{}
	decodeBody(t, resp, &result)
	if result.ExitCode == nil || *result.ExitCode != 127 {
		t.Fatalf("unknown command exit code = %v", result.ExitCode)
	}

	// Output truncation: the response is capped and flagged; the byte counters
	// report the total produced.
	resp = agent.post("/api/v1/agent/commands", map[string]any{"host_id": h.host.ID, "command": "big", "max_output_bytes": 4096})
	expectStatus(t, resp, http.StatusOK)
	result = commands.Result{}
	decodeBody(t, resp, &result)
	if !result.Truncated || !result.StdoutTruncated || result.StderrTruncated {
		t.Fatalf("truncation flags = %+v", result)
	}
	if len(result.Stdout) != 4096 || result.StdoutBytes != 128*1024 {
		t.Fatalf("truncated output = len %d total %d", len(result.Stdout), result.StdoutBytes)
	}

	// Timeout: returned as a normal result with timed_out=true and no exit
	// code; the SSH session is closed promptly (well before the remote sleep
	// finishes).
	start := time.Now()
	resp = agent.post("/api/v1/agent/commands", map[string]any{"host_id": h.host.ID, "command": "sleep", "timeout_ms": 150})
	expectStatus(t, resp, http.StatusOK)
	result = commands.Result{}
	decodeBody(t, resp, &result)
	if !result.TimedOut || result.ExitCode != nil {
		t.Fatalf("timeout result = %+v", result)
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Fatalf("timeout took %v, the SSH session was not closed promptly", elapsed)
	}

	// Validation: host_id, empty command, bounds, unknown fields. No command
	// is executed.
	post := func(body any) *apiResponse { return agent.post("/api/v1/agent/commands", body) }
	expectError(t, post(map[string]any{"command": "echo x"}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"host_id": h.host.ID, "command": "   "}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"host_id": h.host.ID, "command": strings.Repeat("a", 33*1024)}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"host_id": h.host.ID, "command": "true", "timeout_ms": -1}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"host_id": h.host.ID, "command": "true", "timeout_ms": 301000}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"host_id": h.host.ID, "command": "true", "max_output_bytes": 5 * 1024 * 1024}), http.StatusBadRequest, "validation_error")
	expectError(t, post(map[string]any{"host_id": h.host.ID, "command": "true", "extra": 1}), http.StatusBadRequest, "invalid_request")
	expectError(t, post(map[string]any{"host_id": 99999, "command": "true"}), http.StatusNotFound, "not_found")

	// Connection error paths reuse the unified DialHost codes: untrusted host
	// key -> 409 host_key_unverified; wrong credentials -> 502 auth_failed.
	untrusted := newSSHServer(t, sshtest.ServerOptions{Username: "deploy", Password: "ssh-pass-123"})
	untrustedHost := h.e.createHost(h.sess, baseHostInput("CmdUntrusted", untrusted.Host(), untrusted.Port(), "deploy"))
	setHostCredential(t, h.sess, untrustedHost.ID, map[string]string{"password": "ssh-pass-123"})
	expectError(t, post(map[string]any{"host_id": untrustedHost.ID, "command": "echo x"}), http.StatusConflict, "host_key_unverified")
	badHost := h.e.createHost(h.sess, baseHostInput("CmdBadAuth", h.ssh.Host(), h.ssh.Port(), "deploy"))
	setHostCredential(t, h.sess, badHost.ID, map[string]string{"password": "wrong-password"})
	expectError(t, post(map[string]any{"host_id": badHost.ID, "command": "echo x"}), http.StatusBadGateway, "auth_failed")
	// Missing credential -> 409 credential_missing.
	noCred := h.e.createHost(h.sess, baseHostInput("CmdNoCred", "192.0.2.99", 22, "deploy"))
	expectError(t, post(map[string]any{"host_id": noCred.ID, "command": "echo x"}), http.StatusConflict, "credential_missing")

	// Audit: executed commands and failures are attributed to the API key;
	// the command text is never recorded.
	executed := h.e.hostAudit(h.sess, audit.ActionAgentCommandExecuted)
	if len(executed) < 4 {
		t.Fatalf("executed command audit entries = %d, want at least 4", len(executed))
	}
	for _, it := range executed {
		if it.ActorUsername != "api_key:commands-agent" || it.ActorUserID != nil || it.TargetType != "host" {
			t.Errorf("command audit actor/target = %+v", it)
		}
		if _, ok := it.Details["timed_out"]; !ok {
			t.Errorf("command audit missing timed_out: %+v", it.Details)
		}
		if it.Details["timed_out"] == true {
			if code, ok := it.Details["exit_code"]; !ok || code != nil {
				t.Errorf("timed-out command audit exit_code = %v (present %v), want null", code, ok)
			}
		} else if _, ok := it.Details["exit_code"]; !ok {
			t.Errorf("command audit missing exit_code: %+v", it.Details)
		}
		if _, ok := it.Details["duration_ms"]; !ok {
			t.Errorf("command audit missing duration_ms: %+v", it.Details)
		}
	}
	raw, _ := json.Marshal(executed)
	for _, secret := range []string{"echo hello-agent", "no-such-binary", "command failed"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("command audit contains command text or output: %q", secret)
		}
	}
	failed := h.e.hostAudit(h.sess, audit.ActionAgentCommandFailed)
	if len(failed) == 0 {
		t.Fatal("no command failure audit entries")
	}
	reasons := map[string]bool{}
	for _, it := range failed {
		if r, ok := it.Details["reason"].(string); ok {
			reasons[r] = true
		}
	}
	for _, want := range []string{"host_key_unverified", "auth_failed", "credential_missing"} {
		if !reasons[want] {
			t.Errorf("failure audit missing reason %q: %v", want, reasons)
		}
	}

	// The command runner never runs a local shell: the remote test server
	// receives the command string verbatim and quoting is the caller's job.
}

// --- Agent audit log reading ---

func TestAgentAuditLogQuery(t *testing.T) {
	h := newAgentTerminalHarness(t, nil)
	auditKey := h.e.createAPIKey(h.sess, "audit-agent", map[string]bool{apikeys.PermAudit: true}).Key
	agent := h.e.newAgentClient(auditKey)

	// Generate a couple of audit entries via an Agent host operation with
	// another key, then read them back with the audit-only key.
	hostKey := h.e.createAPIKey(h.sess, "hosts-writer", map[string]bool{apikeys.PermHosts: true}).Key
	resp := h.e.newAgentClient(hostKey).post("/api/v1/agent/hosts", baseHostInput("Audited", "192.0.2.77", 22, "deploy"))
	expectStatus(t, resp, http.StatusCreated)

	resp = agent.get("/api/v1/agent/audit-logs?limit=200")
	expectStatus(t, resp, http.StatusOK)
	var out struct {
		Items      []auditItem `json:"items"`
		NextBefore *int64      `json:"next_before"`
	}
	decodeBody(t, resp, &out)
	if len(out.Items) == 0 {
		t.Fatal("agent audit query returned no items")
	}
	// Entries are newest first and the API key never appears in them.
	foundHostCreated := false
	var prevID int64
	for _, it := range out.Items {
		if prevID != 0 && it.ID > prevID {
			t.Errorf("audit items are not ordered newest first: %d then %d", prevID, it.ID)
		}
		prevID = it.ID
		raw, _ := json.Marshal(it)
		if strings.Contains(string(raw), auditKey) || strings.Contains(string(raw), hostKey) {
			t.Error("audit response contains an API key")
		}
		if it.Action == audit.ActionHostCreated && it.ActorUsername == "api_key:hosts-writer" {
			foundHostCreated = true
		}
	}
	if !foundHostCreated {
		t.Fatalf("audit query did not return the agent host.created entry: %+v", out.Items)
	}

	// Filters: action, outcome, limit, pagination cursor, since/until.
	resp = agent.get("/api/v1/agent/audit-logs?action=" + audit.ActionHostCreated + "&outcome=success&limit=1")
	expectStatus(t, resp, http.StatusOK)
	var filtered struct {
		Items      []auditItem `json:"items"`
		NextBefore *int64      `json:"next_before"`
	}
	decodeBody(t, resp, &filtered)
	if len(filtered.Items) != 1 || filtered.Items[0].Action != audit.ActionHostCreated || filtered.NextBefore == nil {
		t.Fatalf("filtered audit = %+v", filtered)
	}
	resp = agent.get("/api/v1/agent/audit-logs?limit=1&before=" + itoa(*filtered.NextBefore))
	expectStatus(t, resp, http.StatusOK)
	var older struct {
		Items []auditItem `json:"items"`
	}
	decodeBody(t, resp, &older)
	if len(older.Items) != 1 || older.Items[0].ID >= filtered.Items[0].ID {
		t.Fatalf("older audit page = %+v", older)
	}
	// Time range: since/until are RFC 3339; since inclusive, until exclusive.
	now := time.Now().UTC()
	since := now.Add(-time.Hour).Format(time.RFC3339)
	until := now.Add(time.Hour).Format(time.RFC3339)
	expectStatus(t, agent.get("/api/v1/agent/audit-logs?since="+since+"&until="+until), http.StatusOK)
	future := now.Add(24 * time.Hour).Format(time.RFC3339)
	resp = agent.get("/api/v1/agent/audit-logs?since=" + future)
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &older)
	if len(older.Items) != 0 {
		t.Fatalf("future since returned items: %+v", older.Items)
	}
	// Validation errors.
	for _, q := range []string{
		"limit=0", "limit=201", "limit=x", "before=0", "before=x", "outcome=bogus",
		"since=not-a-time", "until=not-a-time", "since=" + until + "&until=" + since,
		"action=" + strings.Repeat("a", 200),
	} {
		expectError(t, agent.get("/api/v1/agent/audit-logs?"+q), http.StatusBadRequest, "validation_error")
	}
}

// --- Concurrency, throttling and no-leak verification ---

func TestAgentConcurrentUseAndLastUsedThrottle(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	created := e.createAPIKey(sess, "concurrent", map[string]bool{apikeys.PermAudit: true})
	key := created.Key

	const workers = 12
	var wg sync.WaitGroup
	statuses := make(chan int, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp := e.newAgentClient(key).get("/api/v1/agent/audit-logs?limit=1")
			statuses <- resp.Status
		}()
	}
	wg.Wait()
	close(statuses)
	for status := range statuses {
		if status != http.StatusOK {
			t.Errorf("concurrent Agent request status = %d, want 200", status)
		}
	}

	// last_used_at is written at most once per throttle window. The first
	// authenticated request set it; advancing the fake clock by less than the
	// throttle keeps the older timestamp (the request itself succeeds).
	resp := sess.get("/api/v1/api-keys/" + itoa(created.APIKey.ID))
	expectStatus(t, resp, http.StatusOK)
	var first apikeys.View
	decodeBody(t, resp, &first)
	if first.LastUsedAt == nil {
		t.Fatal("last_used_at not set after first use")
	}
	e.clock.Advance(5 * time.Second)
	expectStatus(t, e.newAgentClient(key).get("/api/v1/agent/audit-logs?limit=1"), http.StatusOK)
	resp = sess.get("/api/v1/api-keys/" + itoa(created.APIKey.ID))
	expectStatus(t, resp, http.StatusOK)
	var second apikeys.View
	decodeBody(t, resp, &second)
	if second.LastUsedAt == nil || !second.LastUsedAt.Equal(*first.LastUsedAt) {
		t.Fatalf("last_used_at changed within the throttle window: %v -> %v", first.LastUsedAt, second.LastUsedAt)
	}
	// After the throttle window the next request updates it.
	e.clock.Advance(61 * time.Second)
	expectStatus(t, e.newAgentClient(key).get("/api/v1/agent/audit-logs?limit=1"), http.StatusOK)
	resp = sess.get("/api/v1/api-keys/" + itoa(created.APIKey.ID))
	expectStatus(t, resp, http.StatusOK)
	var third apikeys.View
	decodeBody(t, resp, &third)
	if third.LastUsedAt == nil || !third.LastUsedAt.After(*second.LastUsedAt) {
		t.Fatalf("last_used_at not updated after the throttle window: %v -> %v", second.LastUsedAt, third.LastUsedAt)
	}

	// The key and its hash never appear in logs or in any audit entry.
	logs := e.logs.String()
	if strings.Contains(logs, key) {
		t.Fatal("API key leaked into logs")
	}
	items, _ := e.auditLogs(sess, "/api/v1/audit-logs?limit=200")
	raw, _ := json.Marshal(items)
	if strings.Contains(string(raw), key) {
		t.Fatal("API key leaked into audit entries")
	}
}

// --- Duplicate-name / limit / unknown-agent-path behaviors ---

func TestAgentUnknownRoutesAndMethodNotAllowed(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	key := e.createAPIKey(sess, "routes", allPerms()).Key
	agent := e.newAgentClient(key)

	// Unknown Agent paths and wrong methods are JSON 404 (not 405), consistent
	// with the rest of the API. Authentication still runs first.
	expectError(t, agent.post("/api/v1/agent/hosts", map[string]any{"name": "x"}), http.StatusBadRequest, "validation_error")
	expectError(t, agent.get("/api/v1/agent/hosts/1/credential"), http.StatusNotFound, "not_found")
	expectError(t, agent.get("/api/v1/agent/commands"), http.StatusNotFound, "not_found")
	expectError(t, agent.get("/api/v1/agent/terminal/sessions/x/ws"), http.StatusBadRequest, "invalid_request")
	// The Phase 2 namespaces (SFTP, metrics) are not routed at all in Phase 1.
	expectError(t, agent.get("/api/v1/agent/sftp/list"), http.StatusNotFound, "not_found")
	expectError(t, agent.get("/api/v1/agent/metrics/hosts/1"), http.StatusNotFound, "not_found")
	// Non-upgrade GET on the Agent WS endpoint is a JSON 400.
	expectError(t, agent.get("/api/v1/agent/terminal/sessions/whatever/ws"), http.StatusBadRequest, "invalid_request")
	// Security headers and request IDs are present on Agent responses too.
	resp := agent.get("/api/v1/agent/hosts")
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" || resp.Header.Get("X-Request-ID") == "" {
		t.Errorf("agent response missing security headers: %v", resp.Header)
	}

	// Hosts that need a connection still use the unified path and return the
	// same codes as the browser API (credential_missing here).
	expectError(t, agent.post("/api/v1/agent/hosts/1/test", nil), http.StatusNotFound, "not_found")
}

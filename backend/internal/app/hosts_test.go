package app_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/teemosun/dunlin/backend/internal/database"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/sshtest"
)

func (s *session) put(path string, body any) *apiResponse {
	return s.e.request(s.client, "PUT", path, body, map[string]string{"X-CSRF-Token": s.csrf})
}

func hostPath(id int64) string      { return "/api/v1/hosts/" + itoa(id) }
func groupPath(id int64) string     { return "/api/v1/host-groups/" + itoa(id) }
func knownHostPath(id int64) string { return "/api/v1/known-hosts/" + itoa(id) }

func baseHostInput(name, address string, port int, username string) map[string]any {
	return map[string]any{
		"name": name, "address": address, "port": port, "username": username,
		"term": "xterm-256color", "env": map[string]string{}, "group_id": nil, "sort_order": 0,
		"color": "", "icon": "", "notes": "", "auth_type": "password", "jump_host_id": nil,
		"proxy_type": "none", "proxy_host": "", "proxy_port": 0, "proxy_username": "",
	}
}

func (e *testEnv) createHost(s *session, in map[string]any) hosts.HostView {
	e.t.Helper()
	resp := s.post("/api/v1/hosts", in)
	expectStatus(e.t, resp, http.StatusCreated)
	var view hosts.HostView
	decodeBody(e.t, resp, &view)
	if view.ID == 0 {
		e.t.Fatalf("created host has no id: %s", resp.Body)
	}
	return view
}

func (e *testEnv) getHost(s *session, id int64) hosts.HostView {
	e.t.Helper()
	resp := s.get(hostPath(id))
	expectStatus(e.t, resp, http.StatusOK)
	var view hosts.HostView
	decodeBody(e.t, resp, &view)
	return view
}

func (e *testEnv) hostTest(s *session, id int64) hosts.TestResult {
	e.t.Helper()
	resp := s.post(hostPath(id)+"/test", nil)
	expectStatus(e.t, resp, http.StatusOK)
	var result hosts.TestResult
	decodeBody(e.t, resp, &result)
	return result
}

func (e *testEnv) hostAudit(s *session, action string) []auditItem {
	e.t.Helper()
	items, _ := e.auditLogs(s, "/api/v1/audit-logs?limit=200&action="+action)
	return items
}

func TestHostCRUDGroupsAndValidation(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)

	// Creating a host requires a session and CSRF token.
	resp := e.request(sess.client, "POST", "/api/v1/hosts", baseHostInput("NAS", "192.168.1.10", 2222, "admin"), nil)
	expectError(t, resp, http.StatusForbidden, "csrf_failed")

	// Groups.
	resp = sess.post("/api/v1/host-groups", map[string]any{"name": "Lab", "sort_order": 2})
	expectStatus(t, resp, http.StatusCreated)
	var lab hosts.GroupView
	decodeBody(t, resp, &lab)
	if lab.ID == 0 || lab.Name != "Lab" || lab.SortOrder != 2 {
		t.Fatalf("unexpected group: %+v", lab)
	}
	resp = sess.post("/api/v1/host-groups", map[string]any{"name": "Lab", "sort_order": 0})
	expectError(t, resp, http.StatusConflict, "group_name_taken")
	resp = sess.post("/api/v1/host-groups", map[string]any{"name": "Home", "sort_order": 1})
	expectStatus(t, resp, http.StatusCreated)
	var home hosts.GroupView
	decodeBody(t, resp, &home)
	resp = sess.post("/api/v1/host-groups", map[string]any{"name": "   ", "sort_order": 0})
	expectError(t, resp, http.StatusBadRequest, "validation_error")

	// Validation cases for host creation.
	validationCases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"missing name", func(in map[string]any) { in["name"] = "  " }},
		{"name with control char", func(in map[string]any) { in["name"] = "bad\nname" }},
		{"address with port", func(in map[string]any) { in["address"] = "host:22" }},
		{"address with path", func(in map[string]any) { in["address"] = "http://host" }},
		{"bad port", func(in map[string]any) { in["port"] = 70000 }},
		{"bad username", func(in map[string]any) { in["username"] = "bad user" }},
		{"bad term", func(in map[string]any) { in["term"] = "xterm 256" }},
		{"bad env key", func(in map[string]any) { in["env"] = map[string]string{"1BAD": "x"} }},
		{"bad auth type", func(in map[string]any) { in["auth_type"] = "kerberos" }},
		{"bad proxy type", func(in map[string]any) { in["proxy_type"] = "socks4" }},
		{"proxy none with host set", func(in map[string]any) { in["proxy_host"] = "127.0.0.1" }},
		{"proxy missing port", func(in map[string]any) {
			in["proxy_type"] = "socks5"
			in["proxy_host"] = "127.0.0.1"
		}},
		{"missing group", func(in map[string]any) { in["group_id"] = int64(9999) }},
		{"missing jump host", func(in map[string]any) { in["jump_host_id"] = int64(9999) }},
		{"jump and proxy together", func(in map[string]any) {
			in["jump_host_id"] = int64(9999)
			in["proxy_type"] = "socks5"
			in["proxy_host"] = "127.0.0.1"
			in["proxy_port"] = 1080
		}},
	}
	for _, tc := range validationCases {
		t.Run(tc.name, func(t *testing.T) {
			in := baseHostInput("x", "192.168.1.10", 22, "u")
			tc.mutate(in)
			resp := sess.post("/api/v1/hosts", in)
			expectError(t, resp, http.StatusBadRequest, "validation_error")
		})
	}
	bad := baseHostInput("x", "192.168.1.10", 22, "u")
	bad["unknown_field"] = "x"
	expectError(t, sess.post("/api/v1/hosts", bad), http.StatusBadRequest, "invalid_request")
	expectError(t, sess.post("/api/v1/hosts", map[string]any{}), http.StatusBadRequest, "validation_error")

	// Create a host with all editable fields.
	in := baseHostInput("NAS", "192.168.1.10", 2222, "admin")
	in["group_id"] = lab.ID
	in["sort_order"] = 5
	in["color"] = "#3b82f6"
	in["icon"] = "server"
	in["notes"] = "first line\nsecond line"
	in["term"] = "screen-256color"
	in["env"] = map[string]string{"LANG": "en_US.UTF-8"}
	resp = sess.post("/api/v1/hosts", in)
	expectStatus(t, resp, http.StatusCreated)
	var nas hosts.HostView
	decodeBody(t, resp, &nas)
	if nas.Name != "NAS" || nas.Address != "192.168.1.10" || nas.Port != 2222 || nas.Username != "admin" {
		t.Errorf("unexpected host core fields: %+v", nas)
	}
	if nas.GroupID == nil || *nas.GroupID != lab.ID || nas.SortOrder != 5 || nas.Color != "#3b82f6" || nas.Icon != "server" {
		t.Errorf("unexpected host presentation fields: %+v", nas)
	}
	if nas.Notes != "first line\nsecond line" || nas.Term != "screen-256color" || nas.Env["LANG"] != "en_US.UTF-8" {
		t.Errorf("unexpected host settings: %+v", nas)
	}
	if nas.AuthType != "password" || nas.Credential.Password || nas.Credential.PrivateKey || nas.Credential.Passphrase {
		t.Errorf("unexpected credential metadata: %+v", nas)
	}
	if nas.JumpHostID != nil || nas.Proxy.Type != "none" || nas.LastProbe != nil || nas.HostKey != nil {
		t.Errorf("unexpected default fields: %+v", nas)
	}
	if nas.CreatedAt.IsZero() || nas.UpdatedAt.IsZero() {
		t.Error("timestamps are missing")
	}
	for _, forbidden := range []string{"password_enc", "private_key_enc", "passphrase_enc", "proxy_password_enc"} {
		if strings.Contains(string(resp.Body), forbidden) {
			t.Errorf("host response exposes internal column %q", forbidden)
		}
	}

	// Address/port/term defaults and normalization for a second host.
	in2 := baseHostInput("Box", "Example.COM.", 0, "root")
	in2["sort_order"] = 1
	box := e.createHost(sess, in2)
	if box.Address != "example.com" {
		t.Errorf("address = %q, want normalized example.com", box.Address)
	}
	if box.Port != 22 || box.Term != "xterm-256color" {
		t.Errorf("defaults not applied: port=%d term=%q", box.Port, box.Term)
	}
	if box.Env == nil || len(box.Env) != 0 {
		t.Errorf("env = %v, want empty object", box.Env)
	}

	// Lists are ordered by sort_order then id.
	resp = sess.get("/api/v1/hosts")
	expectStatus(t, resp, http.StatusOK)
	var list hosts.HostList
	decodeBody(t, resp, &list)
	if len(list.Hosts) != 2 || list.Hosts[0].ID != box.ID || list.Hosts[1].ID != nas.ID {
		t.Fatalf("host order = %+v, want box then nas", list.Hosts)
	}
	resp = sess.get("/api/v1/host-groups")
	expectStatus(t, resp, http.StatusOK)
	var groups hosts.GroupList
	decodeBody(t, resp, &groups)
	if len(groups.Groups) != 2 || groups.Groups[0].ID != home.ID || groups.Groups[1].ID != lab.ID {
		t.Fatalf("group order = %+v, want home then lab", groups.Groups)
	}

	// GET one host.
	if got := e.getHost(sess, nas.ID); got.Name != "NAS" || got.Port != 2222 {
		t.Errorf("GET host returned %+v", got)
	}
	expectError(t, sess.get(hostPath(9999)), http.StatusNotFound, "not_found")
	expectError(t, sess.get("/api/v1/hosts/not-a-number"), http.StatusNotFound, "not_found")

	// PUT replaces the full configuration.
	upd := baseHostInput("NAS-2", "NAS.LAN.", 0, "ops")
	upd["group_id"] = nil
	upd["sort_order"] = 7
	upd["notes"] = "updated"
	resp = sess.put(hostPath(nas.ID), upd)
	expectStatus(t, resp, http.StatusOK)
	var updated hosts.HostView
	decodeBody(t, resp, &updated)
	if updated.Name != "NAS-2" || updated.Address != "nas.lan" || updated.Port != 22 || updated.Username != "ops" || updated.SortOrder != 7 {
		t.Errorf("unexpected updated host: %+v", updated)
	}
	if updated.GroupID != nil || updated.Notes != "updated" || updated.LastProbe != nil {
		t.Errorf("PUT did not replace/clear fields: %+v", updated)
	}
	expectError(t, sess.put(hostPath(9999), baseHostInput("x", "example.com", 22, "u")), http.StatusNotFound, "not_found")

	// Groups: update, rename conflict, missing.
	resp = sess.put(groupPath(lab.ID), map[string]any{"name": "Lab 2", "sort_order": 0})
	expectStatus(t, resp, http.StatusOK)
	var labUpdated hosts.GroupView
	decodeBody(t, resp, &labUpdated)
	if labUpdated.Name != "Lab 2" || labUpdated.SortOrder != 0 {
		t.Errorf("unexpected updated group: %+v", labUpdated)
	}
	expectError(t, sess.put(groupPath(lab.ID), map[string]any{"name": "Home", "sort_order": 0}), http.StatusConflict, "group_name_taken")
	expectError(t, sess.put(groupPath(9999), map[string]any{"name": "Nope", "sort_order": 0}), http.StatusNotFound, "not_found")

	// Deleting a group ungroups its hosts.
	upd["group_id"] = lab.ID
	expectStatus(t, sess.put(hostPath(nas.ID), upd), http.StatusOK)
	expectStatus(t, sess.delete(groupPath(lab.ID)), http.StatusNoContent)
	if h := e.getHost(sess, nas.ID); h.GroupID != nil {
		t.Errorf("host still belongs to a deleted group: %+v", h.GroupID)
	}
	expectError(t, sess.delete(groupPath(lab.ID)), http.StatusNotFound, "not_found")

	// Deleting a host.
	expectStatus(t, sess.delete(hostPath(box.ID)), http.StatusNoContent)
	expectError(t, sess.get(hostPath(box.ID)), http.StatusNotFound, "not_found")
	expectError(t, sess.delete(hostPath(box.ID)), http.StatusNotFound, "not_found")

	// Audit trail.
	for action, wantMin := range map[string]int{
		"host.created":       2,
		"host.updated":       2,
		"host.deleted":       1,
		"host_group.created": 2,
		"host_group.updated": 1,
		"host_group.deleted": 1,
	} {
		items := e.hostAudit(sess, action)
		if len(items) < wantMin {
			t.Errorf("audit action %s has %d entries, want at least %d", action, len(items), wantMin)
		}
		for _, it := range items {
			if it.ActorUsername != testAdminUsername || it.ActorUserID == nil {
				t.Errorf("%s entry has unexpected actor: %+v", action, it)
			}
			if it.Action != action && it.Action != "" {
				// filter already guarantees it; keep the check explicit.
				t.Errorf("%s filter returned action %q", action, it.Action)
			}
		}
	}
	if items := e.hostAudit(sess, "host.created"); len(items) > 0 {
		if items[0].Details["name"] == nil {
			t.Errorf("host.created details missing name: %+v", items[0].Details)
		}
	}
}

func TestHostJumpChainValidationAndDeleteProtection(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)

	jump := e.createHost(sess, baseHostInput("Jump", "10.0.0.2", 22, "root"))
	tIn := baseHostInput("Target", "10.0.0.5", 22, "root")
	tIn["jump_host_id"] = jump.ID
	target := e.createHost(sess, tIn)

	// A host cannot jump to itself.
	self := baseHostInput("Target", "10.0.0.5", 22, "root")
	self["jump_host_id"] = target.ID
	expectError(t, sess.put(hostPath(target.ID), self), http.StatusBadRequest, "validation_error")

	// A jump cycle is rejected.
	cycle := baseHostInput("Jump", "10.0.0.2", 22, "root")
	cycle["jump_host_id"] = target.ID
	expectError(t, sess.put(hostPath(jump.ID), cycle), http.StatusBadRequest, "validation_error")

	// A host used as a jump host cannot be deleted.
	expectError(t, sess.delete(hostPath(jump.ID)), http.StatusConflict, "host_in_use")

	// A chain of five hops is allowed; a sixth hop is rejected.
	prev := int64(0)
	for i := 0; i <= 5; i++ {
		in := baseHostInput(fmt.Sprintf("H%d", i), fmt.Sprintf("10.0.1.%d", i+1), 22, "root")
		if prev != 0 {
			in["jump_host_id"] = prev
		}
		prev = e.createHost(sess, in).ID
	}
	tooDeep := baseHostInput("H6", "10.0.1.6", 22, "root")
	tooDeep["jump_host_id"] = prev
	expectError(t, sess.post("/api/v1/hosts", tooDeep), http.StatusBadRequest, "validation_error")

	// Jump host and outbound proxy are mutually exclusive on one host.
	conflict := baseHostInput("Bad", "10.0.0.9", 22, "root")
	conflict["jump_host_id"] = jump.ID
	conflict["proxy_type"] = "socks5"
	conflict["proxy_host"] = "127.0.0.1"
	conflict["proxy_port"] = 1080
	expectError(t, sess.post("/api/v1/hosts", conflict), http.StatusBadRequest, "validation_error")

	// Deleting the dependent host frees the jump host.
	expectStatus(t, sess.delete(hostPath(target.ID)), http.StatusNoContent)
	expectStatus(t, sess.delete(hostPath(jump.ID)), http.StatusNoContent)
}

func TestHostCredentialsWriteOnlyAndEncryptedAtRest(t *testing.T) {
	e := newTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)

	ctx := context.Background()
	db, err := database.Open(ctx, e.cfg.DBPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	host := e.createHost(sess, baseHostInput("Vault", "192.0.2.10", 22, "admin"))
	credPath := hostPath(host.ID) + "/credential"
	proxyCredPath := hostPath(host.ID) + "/proxy-credential"

	// With no credential stored the connection test fails without dialing.
	result := e.hostTest(sess, host.ID)
	if result.OK || result.Code != "credential_missing" || result.PendingToken != "" || result.HostKey != nil {
		t.Fatalf("unexpected test result without credentials: %+v", result)
	}
	h := e.getHost(sess, host.ID)
	if h.LastProbe == nil || h.LastProbe.OK || h.LastProbe.ErrorCode != "credential_missing" {
		t.Errorf("probe status not recorded: %+v", h.LastProbe)
	}

	// Password credential: accepted, never echoed, never stored in plaintext.
	sshPassword := "ssh-Passw0rd-Very-Secret!"
	resp := sess.put(credPath, map[string]string{"password": sshPassword})
	expectStatus(t, resp, http.StatusOK)
	if strings.Contains(string(resp.Body), sshPassword) {
		t.Fatal("credential response echoed the password")
	}
	var view hosts.HostView
	decodeBody(t, resp, &view)
	if !view.Credential.Password || view.Credential.PrivateKey || view.Credential.Passphrase {
		t.Errorf("credential flags = %+v, want password only", view.Credential)
	}
	if view.LastProbe != nil {
		t.Error("setting a credential should reset the last probe status")
	}
	listResp := sess.get("/api/v1/hosts")
	if strings.Contains(string(listResp.Body), sshPassword) {
		t.Fatal("host list leaked the password")
	}

	var passwordEnc, privateKeyEnc, passphraseEnc, proxyPasswordEnc sql.NullString
	var authType string
	readCreds := func() {
		t.Helper()
		if err := db.QueryRowContext(ctx,
			`SELECT auth_type, password_enc, private_key_enc, passphrase_enc, proxy_password_enc FROM hosts WHERE id = ?`,
			host.ID,
		).Scan(&authType, &passwordEnc, &privateKeyEnc, &passphraseEnc, &proxyPasswordEnc); err != nil {
			t.Fatalf("read credential columns: %v", err)
		}
	}
	readCreds()
	if authType != "password" || !passwordEnc.Valid || passwordEnc.String == sshPassword || strings.Contains(passwordEnc.String, sshPassword) {
		t.Errorf("password not encrypted at rest: auth=%q enc=%q", authType, passwordEnc.String)
	}
	if privateKeyEnc.Valid || passphraseEnc.Valid || proxyPasswordEnc.Valid {
		t.Error("unexpected credential columns set after storing only a password")
	}

	// Generate key material for the private-key credential tests.
	key, err := sshtest.NewClientKey()
	if err != nil {
		t.Fatalf("NewClientKey: %v", err)
	}
	plainPEM, err := key.PrivateKeyPEM()
	if err != nil {
		t.Fatalf("PrivateKeyPEM: %v", err)
	}
	keyPassphrase := "Key-Passw0rd-Secret!"
	encryptedPEM, err := key.EncryptedPrivateKeyPEM(keyPassphrase)
	if err != nil {
		t.Fatalf("EncryptedPrivateKeyPEM: %v", err)
	}

	// Invalid replacements are rejected and leave the stored credential intact.
	invalidBodies := []struct {
		name string
		body map[string]any
	}{
		{"encrypted key without passphrase", map[string]any{"auth_type": "private_key", "private_key": string(encryptedPEM)}},
		{"encrypted key with wrong passphrase", map[string]any{"auth_type": "private_key", "private_key": string(encryptedPEM), "passphrase": "wrong-passphrase"}},
		{"invalid key", map[string]any{"auth_type": "private_key", "private_key": "not a private key"}},
		{"private key with password", map[string]any{"auth_type": "private_key", "private_key": string(plainPEM), "password": "x"}},
		{"password with private key", map[string]any{"auth_type": "password", "password": "x", "private_key": string(plainPEM)}},
		{"empty password", map[string]any{"auth_type": "password", "password": ""}},
	}
	for _, tc := range invalidBodies {
		t.Run(tc.name, func(t *testing.T) {
			resp := sess.put(credPath, tc.body)
			expectError(t, resp, http.StatusBadRequest, "validation_error")
		})
	}
	if h := e.getHost(sess, host.ID); !h.Credential.Password || h.Credential.PrivateKey {
		t.Errorf("invalid credential updates changed stored flags: %+v", h.Credential)
	}
	expectError(t, sess.put(credPath, map[string]any{"password": "x", "extra": "y"}), http.StatusBadRequest, "invalid_request")
	expectError(t, sess.put(hostPath(9999)+"/credential", map[string]string{"password": "x"}), http.StatusNotFound, "not_found")

	// Private key with passphrase replaces the password credential.
	resp = sess.put(credPath, map[string]any{"auth_type": "private_key", "private_key": string(encryptedPEM), "passphrase": keyPassphrase})
	expectStatus(t, resp, http.StatusOK)
	if strings.Contains(string(resp.Body), "PRIVATE KEY") || strings.Contains(string(resp.Body), keyPassphrase) {
		t.Fatal("credential response leaked private key material")
	}
	decodeBody(t, resp, &view)
	if view.Credential.Password || !view.Credential.PrivateKey || !view.Credential.Passphrase || view.AuthType != "private_key" {
		t.Errorf("credential flags/auth after private key: %+v auth=%q", view.Credential, view.AuthType)
	}
	readCreds()
	if authType != "private_key" || passwordEnc.Valid {
		t.Errorf("auth_type/password_enc after private key: %q / %v", authType, passwordEnc.Valid)
	}
	if !privateKeyEnc.Valid || privateKeyEnc.String == string(encryptedPEM) || strings.Contains(privateKeyEnc.String, "PRIVATE KEY") {
		t.Error("private key is not encrypted at rest")
	}
	if !passphraseEnc.Valid || passphraseEnc.String == keyPassphrase || strings.Contains(passphraseEnc.String, keyPassphrase) {
		t.Error("passphrase is not encrypted at rest")
	}

	// Switching back to a password clears the private key material.
	secondPassword := "second-ssh-Passw0rd!"
	resp = sess.put(credPath, map[string]any{"auth_type": "password", "password": secondPassword})
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &view)
	if !view.Credential.Password || view.Credential.PrivateKey || view.Credential.Passphrase {
		t.Errorf("credential flags after switching back to password: %+v", view.Credential)
	}
	readCreds()
	if authType != "password" || !passwordEnc.Valid || privateKeyEnc.Valid || passphraseEnc.Valid {
		t.Errorf("credential columns after switching to password: auth=%q password=%v key=%v passphrase=%v", authType, passwordEnc.Valid, privateKeyEnc.Valid, passphraseEnc.Valid)
	}
	if passwordEnc.String == secondPassword {
		t.Error("second password stored in plaintext")
	}

	// Proxy password is write-only and encrypted.
	proxyPassword := "proxy-Passw0rd-Secret!"
	proxyHostIn := baseHostInput("Vault", "192.0.2.10", 22, "admin")
	proxyHostIn["proxy_type"] = "http"
	proxyHostIn["proxy_host"] = "Proxy.Example.COM."
	proxyHostIn["proxy_port"] = 8080
	proxyHostIn["proxy_username"] = "puser"
	resp = sess.put(hostPath(host.ID), proxyHostIn)
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &view)
	if view.Proxy.Type != "http" || view.Proxy.Host != "proxy.example.com" || view.Proxy.Port != 8080 || view.Proxy.Username != "puser" || view.Proxy.HasPassword {
		t.Errorf("unexpected proxy view: %+v", view.Proxy)
	}
	resp = sess.put(proxyCredPath, map[string]string{"password": proxyPassword})
	expectStatus(t, resp, http.StatusOK)
	if strings.Contains(string(resp.Body), proxyPassword) {
		t.Fatal("proxy credential response leaked the password")
	}
	decodeBody(t, resp, &view)
	if !view.Proxy.HasPassword {
		t.Error("proxy has_password = false after setting the proxy password")
	}
	readCreds()
	if !proxyPasswordEnc.Valid || proxyPasswordEnc.String == proxyPassword || strings.Contains(proxyPasswordEnc.String, proxyPassword) {
		t.Error("proxy password is not encrypted at rest")
	}
	expectError(t, sess.put(proxyCredPath, map[string]string{"password": ""}), http.StatusBadRequest, "validation_error")
	resp = sess.delete(proxyCredPath)
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &view)
	if view.Proxy.HasPassword {
		t.Error("proxy has_password = true after removing the proxy password")
	}
	readCreds()
	if proxyPasswordEnc.Valid {
		t.Error("proxy password column not cleared")
	}

	// Disabling the proxy clears its password.
	resp = sess.put(proxyCredPath, map[string]string{"password": proxyPassword})
	expectStatus(t, resp, http.StatusOK)
	disabled := baseHostInput("Vault", "192.0.2.10", 22, "admin")
	resp = sess.put(hostPath(host.ID), disabled)
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &view)
	if view.Proxy.Type != "none" || view.Proxy.HasPassword {
		t.Errorf("proxy not cleared when disabled: %+v", view.Proxy)
	}
	readCreds()
	if proxyPasswordEnc.Valid {
		t.Error("proxy password column not cleared when disabling the proxy")
	}
	expectError(t, sess.put(proxyCredPath, map[string]string{"password": proxyPassword}), http.StatusBadRequest, "validation_error")

	// Removing the SSH credential clears all three fields.
	resp = sess.delete(credPath)
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &view)
	if view.Credential.Password || view.Credential.PrivateKey || view.Credential.Passphrase {
		t.Errorf("credential flags not cleared: %+v", view.Credential)
	}
	readCreds()
	if passwordEnc.Valid || privateKeyEnc.Valid || passphraseEnc.Valid {
		t.Error("credential columns not cleared")
	}

	// Audit entries for credential changes contain no secrets.
	for action, wantMin := range map[string]int{
		"host.credential.updated":       3,
		"host.credential.removed":       1,
		"host.proxy_credential.updated": 2,
		"host.proxy_credential.removed": 1,
	} {
		items := e.hostAudit(sess, action)
		if len(items) < wantMin {
			t.Errorf("audit action %s has %d entries, want at least %d", action, len(items), wantMin)
		}
	}
	secrets := map[string]string{
		"ssh password":      sshPassword,
		"second password":   secondPassword,
		"private key":       string(encryptedPEM),
		"key passphrase":    keyPassphrase,
		"proxy password":    proxyPassword,
		"plain private key": string(plainPEM),
	}
	logs := e.logs.String()
	for name, secret := range secrets {
		if strings.Contains(logs, secret) {
			t.Errorf("%s leaked into logs", name)
		}
	}
	auditRows, err := db.QueryContext(ctx, `SELECT details FROM audit_logs WHERE action LIKE 'host.%' OR action LIKE 'host_group.%' OR action LIKE 'known_host.%'`)
	if err != nil {
		t.Fatalf("read audit details: %v", err)
	}
	defer auditRows.Close()
	for auditRows.Next() {
		var details string
		if err := auditRows.Scan(&details); err != nil {
			t.Fatalf("scan audit details: %v", err)
		}
		for name, secret := range secrets {
			if strings.Contains(details, secret) {
				t.Errorf("%s leaked into audit details", name)
			}
		}
	}
}

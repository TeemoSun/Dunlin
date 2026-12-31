package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/apikeys"
	"github.com/teemosun/dunlin/backend/internal/database"
	"github.com/teemosun/dunlin/backend/internal/hostkey"
	"github.com/teemosun/dunlin/backend/internal/monitoring"
	"github.com/teemosun/dunlin/backend/internal/sftp"
	"github.com/teemosun/dunlin/backend/internal/sshtest"
)

// agentSFTPRequest sends a raw (possibly streaming) request to the Agent SFTP
// namespace with a bearer token and no Origin/CSRF, returning the raw response.
func agentSFTPRequest(t *testing.T, e *testEnv, token, method, path string, body io.Reader, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, e.baseURL+path, body)
	if err != nil {
		t.Fatalf("new agent sftp request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return resp
}

func readAllAndClose(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read agent sftp response: %v", err)
	}
	return data
}

func TestAgentSFTPListDownloadRangeAndPreview(t *testing.T) {
	h := newSFTPHarness(t, nil)
	key := h.e.createAPIKey(h.sess, "sftp-reader", map[string]bool{apikeys.PermSFTP: true}).Key
	agent := h.e.newAgentClient(key)
	base := fmt.Sprintf("/api/v1/agent/sftp/hosts/%d", h.host.ID)

	content := []byte("agent sftp content\n")
	h.writeLocal(t, "notes.txt", content, 0o644)
	h.writeLocal(t, "sub/inner.txt", []byte("inner\n"), 0o644)
	h.writeLocal(t, "page.html", []byte("<html><script>alert(1)</script></html>"), 0o644)
	h.writeLocal(t, "image.png", []byte("\x89PNG\r\n\x1a\nfake"), 0o644)

	// list (read, not audited)
	resp := agent.get(base + "/list?path=.")
	expectStatus(t, resp, http.StatusOK)
	var listing sftp.ListResult
	decodeBody(t, resp, &listing)
	if listing.Home == "" || len(listing.Entries) != 4 {
		t.Fatalf("agent listing = %+v", listing)
	}
	names := map[string]sftp.Entry{}
	for _, en := range listing.Entries {
		names[en.Name] = en
	}
	if en, ok := names["notes.txt"]; !ok || en.Type != sftp.TypeFile || en.Size != int64(len(content)) || en.Mode != "0644" {
		t.Errorf("notes entry = %+v", en)
	}
	if en, ok := names["sub"]; !ok || en.Type != sftp.TypeDirectory {
		t.Errorf("sub entry = %+v", en)
	}
	// Path safety and remote errors use the same codes as the Web SFTP API.
	expectError(t, agent.get(base+"/list?path=missing"), http.StatusNotFound, "no_such_file")
	expectError(t, agent.get(base+"/list?path=notes.txt"), http.StatusConflict, "not_directory")
	expectError(t, agent.get(base+"/list?path=bad%0Aname"), http.StatusBadRequest, "validation_error")
	expectError(t, agent.get("/api/v1/agent/sftp/hosts/99999/list?path=."), http.StatusNotFound, "not_found")
	expectError(t, agent.get("/api/v1/agent/sftp/hosts/abc/list?path=."), http.StatusNotFound, "not_found")

	// Full download.
	dl := agentSFTPRequest(t, h.e, key, "GET", base+"/download?path=notes.txt", nil, nil)
	if dl.StatusCode != http.StatusOK {
		t.Fatalf("agent download status = %d body=%s", dl.StatusCode, readAllAndClose(t, dl))
	}
	if got := readAllAndClose(t, dl); !bytes.Equal(got, content) {
		t.Fatalf("agent download body = %q", got)
	}
	if got := dl.Header.Get("Content-Type"); got != "application/octet-stream" {
		t.Errorf("download Content-Type = %q", got)
	}
	if got := dl.Header.Get("Accept-Ranges"); got != "bytes" {
		t.Errorf("download Accept-Ranges = %q", got)
	}
	if dl.Header.Get("ETag") == "" {
		t.Error("download missing ETag")
	}

	// Range resume (206) and suffix range.
	rr := agentSFTPRequest(t, h.e, key, "GET", base+"/download?path=notes.txt", nil, map[string]string{"Range": "bytes=6-9"})
	if rr.StatusCode != http.StatusPartialContent {
		t.Fatalf("agent range status = %d", rr.StatusCode)
	}
	if got := readAllAndClose(t, rr); !bytes.Equal(got, content[6:10]) {
		t.Fatalf("agent range body = %q", got)
	}
	if got := rr.Header.Get("Content-Range"); got != fmt.Sprintf("bytes 6-9/%d", len(content)) {
		t.Errorf("agent Content-Range = %q", got)
	}
	rr = agentSFTPRequest(t, h.e, key, "GET", base+"/download?path=notes.txt", nil, map[string]string{"Range": "bytes=-4"})
	if rr.StatusCode != http.StatusPartialContent || !bytes.Equal(readAllAndClose(t, rr), content[len(content)-4:]) {
		t.Fatalf("agent suffix range failed: status %d", rr.StatusCode)
	}
	// Invalid range -> 416 invalid_range.
	rr = agentSFTPRequest(t, h.e, key, "GET", base+"/download?path=notes.txt", nil, map[string]string{"Range": "bytes=999-"})
	badBody := readAllAndClose(t, rr)
	if rr.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("agent bad range status = %d body=%s", rr.StatusCode, badBody)
	}
	if code, _, _ := errorInfoFromBody(badBody); code != "invalid_range" {
		t.Errorf("agent bad range code = %q", code)
	}
	// HEAD works and returns headers without a body.
	head := agentSFTPRequest(t, h.e, key, "HEAD", base+"/download?path=notes.txt", nil, nil)
	if head.StatusCode != http.StatusOK || head.Header.Get("Content-Length") == "" {
		t.Errorf("agent HEAD status=%d headers=%v", head.StatusCode, head.Header)
	}
	if data := readAllAndClose(t, head); len(data) != 0 {
		t.Errorf("agent HEAD returned a body of %d bytes", len(data))
	}
	// Directory download is rejected.
	dir := agentSFTPRequest(t, h.e, key, "GET", base+"/download?path=sub", nil, nil)
	if body := readAllAndClose(t, dir); dir.StatusCode != http.StatusConflict {
		t.Fatalf("agent directory download status = %d body=%s", dir.StatusCode, body)
	} else if code, _, _ := errorInfoFromBody(body); code != "is_directory" {
		t.Errorf("agent directory download code = %q", code)
	}

	// Preview JSON (text) and image content URL in the Agent namespace.
	resp = agent.get(base + "/preview?path=notes.txt")
	expectStatus(t, resp, http.StatusOK)
	var pv sftp.Preview
	decodeBody(t, resp, &pv)
	if pv.Kind != sftp.PreviewText || pv.Text == nil || *pv.Text != string(content) {
		t.Fatalf("agent text preview = %+v", pv)
	}
	resp = agent.get(base + "/preview?path=page.html")
	expectStatus(t, resp, http.StatusOK)
	pv = sftp.Preview{}
	decodeBody(t, resp, &pv)
	if pv.Kind != sftp.PreviewText || pv.MIME != "text/plain; charset=utf-8" {
		t.Errorf("agent html preview = %+v", pv)
	}
	resp = agent.get(base + "/preview?path=image.png")
	expectStatus(t, resp, http.StatusOK)
	pv = sftp.Preview{}
	decodeBody(t, resp, &pv)
	if pv.Kind != sftp.PreviewImage || !pv.Previewable || pv.ContentURL == "" {
		t.Fatalf("agent image preview = %+v", pv)
	}
	if !strings.HasPrefix(pv.ContentURL, fmt.Sprintf("/api/v1/agent/sftp/hosts/%d/preview/content", h.host.ID)) {
		t.Fatalf("agent preview ContentURL = %q, want agent namespace", pv.ContentURL)
	}
	// The Agent namespace content URL works with the bearer token and keeps
	// the sandbox CSP and nosniff headers.
	cr := agentSFTPRequest(t, h.e, key, "GET", pv.ContentURL, nil, nil)
	if cr.StatusCode != http.StatusOK {
		t.Fatalf("agent preview content status = %d body=%s", cr.StatusCode, readAllAndClose(t, cr))
	}
	if got := cr.Header.Get("Content-Type"); got != "image/png" {
		t.Errorf("agent preview content type = %q", got)
	}
	if csp := cr.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") {
		t.Errorf("agent preview content CSP = %q, want sandbox", csp)
	}
	if got := cr.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("agent preview content nosniff = %q", got)
	}
	readAllAndClose(t, cr)
	// Active content is not served inline, and the Web content URL is not
	// usable with a bearer token (that endpoint is cookie-only).
	act := agentSFTPRequest(t, h.e, key, "GET", base+"/preview/content?path=page.html", nil, nil)
	if body := readAllAndClose(t, act); act.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("agent active preview content status = %d body=%s", act.StatusCode, body)
	}
	webURL := fmt.Sprintf("/api/v1/sftp/hosts/%d/list?path=.", h.host.ID)
	web := agentSFTPRequest(t, h.e, key, "GET", webURL, nil, nil)
	if body := readAllAndClose(t, web); web.StatusCode != http.StatusUnauthorized {
		t.Errorf("bearer on Web SFTP status = %d body=%s, want 401", web.StatusCode, body)
	}

	// Reads are not audited: no sftp.* entries exist for any read operation.
	for _, action := range []string{"sftp.list", "sftp.download", "sftp.preview", "sftp.zip"} {
		if items := h.e.hostAudit(h.sess, action); len(items) != 0 {
			t.Errorf("read action %s should not be audited: %+v", action, items)
		}
	}
}

func TestAgentSFTPWriteOperationsAndAudit(t *testing.T) {
	h := newSFTPHarness(t, nil)
	key := h.e.createAPIKey(h.sess, "sftp-writer", map[string]bool{apikeys.PermSFTP: true}).Key
	agent := h.e.newAgentClient(key)
	base := fmt.Sprintf("/api/v1/agent/sftp/hosts/%d", h.host.ID)
	h.writeLocal(t, "a.txt", []byte("aaa"), 0o644)
	h.writeLocal(t, "tree/one.txt", []byte("one"), 0o644)
	h.writeLocal(t, "tree/nested/two.txt", []byte("two"), 0o644)

	// mkdir
	resp := agent.post(base+"/mkdir", map[string]any{"path": "newdir"})
	expectStatus(t, resp, http.StatusCreated)
	var entry sftp.Entry
	decodeBody(t, resp, &entry)
	if entry.Type != sftp.TypeDirectory || entry.Name != "newdir" {
		t.Errorf("mkdir entry = %+v", entry)
	}
	expectError(t, agent.post(base+"/mkdir", map[string]any{"path": "newdir"}), http.StatusConflict, "file_exists")

	// rename
	resp = agent.post(base+"/rename", map[string]any{"path": "a.txt", "new_name": "b.txt"})
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &entry)
	if entry.Name != "b.txt" {
		t.Errorf("rename entry = %+v", entry)
	}
	expectError(t, agent.post(base+"/rename", map[string]any{"path": "b.txt", "new_name": "bad/name"}), http.StatusBadRequest, "validation_error")

	// copy (non-recursive, then recursive)
	resp = agent.post(base+"/copy", map[string]any{"from": "b.txt", "to": "copy.txt"})
	expectStatus(t, resp, http.StatusOK)
	if data, _ := os.ReadFile(h.local("copy.txt")); string(data) != "aaa" {
		t.Errorf("copied content = %q", data)
	}
	expectError(t, agent.post(base+"/copy", map[string]any{"from": "tree", "to": "tree2"}), http.StatusBadRequest, "recursive_required")
	resp = agent.post(base+"/copy", map[string]any{"from": "tree", "to": "tree2", "recursive": true})
	expectStatus(t, resp, http.StatusOK)
	if data, _ := os.ReadFile(h.local("tree2/nested/two.txt")); string(data) != "two" {
		t.Errorf("recursive copy content = %q", data)
	}
	expectError(t, agent.post(base+"/copy", map[string]any{"from": "tree", "to": "tree/inside", "recursive": true}), http.StatusBadRequest, "validation_error")

	// move
	resp = agent.post(base+"/move", map[string]any{"from": "copy.txt", "to": "newdir/copy.txt"})
	expectStatus(t, resp, http.StatusOK)
	if _, err := os.Stat(h.local("newdir/copy.txt")); err != nil {
		t.Errorf("moved file missing: %v", err)
	}

	// chmod
	resp = agent.post(base+"/chmod", map[string]any{"path": "newdir/copy.txt", "mode": "600"})
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &entry)
	if entry.Mode != "0600" {
		t.Errorf("chmod mode = %q", entry.Mode)
	}
	fi, err := os.Stat(h.local("newdir/copy.txt"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("on-disk mode = %v err=%v", fi.Mode().Perm(), err)
	}
	expectError(t, agent.post(base+"/chmod", map[string]any{"path": "newdir/copy.txt", "mode": "4755"}), http.StatusBadRequest, "validation_error")

	// upload (raw streaming body, overwrite flag)
	payload := bytes.Repeat([]byte("agent-upload-"), 1024)
	up := agentSFTPRequest(t, h.e, key, "POST", base+"/upload?path=uploaded.bin", bytes.NewReader(payload), nil)
	upBody := readAllAndClose(t, up)
	if up.StatusCode != http.StatusCreated {
		t.Fatalf("agent upload status = %d body=%s", up.StatusCode, upBody)
	}
	var upRes sftp.UploadResult
	if err := json.Unmarshal(upBody, &upRes); err != nil {
		t.Fatalf("agent upload body: %v", err)
	}
	if upRes.Entry.Size != int64(len(payload)) || upRes.Overwritten {
		t.Errorf("agent upload result = %+v", upRes)
	}
	if onDisk, err := os.ReadFile(h.local("uploaded.bin")); err != nil || !bytes.Equal(onDisk, payload) {
		t.Fatalf("agent uploaded content mismatch: %v", err)
	}
	again := agentSFTPRequest(t, h.e, key, "POST", base+"/upload?path=uploaded.bin", strings.NewReader("second"), nil)
	againBody := readAllAndClose(t, again)
	if again.StatusCode != http.StatusConflict {
		t.Fatalf("agent re-upload status = %d body=%s", again.StatusCode, againBody)
	}
	if code, _, _ := errorInfoFromBody(againBody); code != "file_exists" {
		t.Errorf("agent re-upload code = %q", code)
	}
	over := agentSFTPRequest(t, h.e, key, "POST", base+"/upload?path=uploaded.bin&overwrite=true", strings.NewReader("second"), nil)
	if body := readAllAndClose(t, over); over.StatusCode != http.StatusCreated {
		t.Fatalf("agent overwrite upload status = %d body=%s", over.StatusCode, body)
	}
	if onDisk, _ := os.ReadFile(h.local("uploaded.bin")); string(onDisk) != "second" {
		t.Errorf("agent overwrite content = %q", onDisk)
	}

	// delete (recursive for directories; files without recursive)
	expectError(t, agent.post(base+"/delete", map[string]any{"paths": []string{"tree"}, "recursive": false}), http.StatusBadRequest, "recursive_required")
	resp = agent.post(base+"/delete", map[string]any{"paths": []string{"b.txt"}})
	expectStatus(t, resp, http.StatusOK)
	if _, err := os.Stat(h.local("b.txt")); !os.IsNotExist(err) {
		t.Errorf("file still exists after agent delete")
	}
	resp = agent.post(base+"/delete", map[string]any{"paths": []string{"tree", "tree2"}, "recursive": true})
	expectStatus(t, resp, http.StatusOK)
	if _, err := os.Stat(h.local("tree")); !os.IsNotExist(err) {
		t.Errorf("tree still exists after agent recursive delete")
	}

	// Validate error mapping and input validation on the Agent namespace.
	expectError(t, agent.post(base+"/delete", map[string]any{"paths": []string{"/"}, "recursive": true}), http.StatusBadRequest, "path_not_allowed")
	expectError(t, agent.post(base+"/chmod", map[string]any{"path": "uploaded.bin", "mode": "999"}), http.StatusBadRequest, "validation_error")
	expectError(t, agent.post(base+"/mkdir", map[string]any{"path": "x", "extra": 1}), http.StatusBadRequest, "invalid_request")
	expectError(t, agent.post(base+"/mkdir", map[string]any{"path": "missing/parent/dir"}), http.StatusNotFound, "no_such_file")

	// Audit: every write action is attributed to the API key (null user id,
	// api_key:<name>), has api_key_id, never contains file contents, and
	// never contains the full API key.
	want := []string{"sftp.mkdir", "sftp.rename", "sftp.copy", "sftp.move", "sftp.chmod", "sftp.upload", "sftp.delete"}
	for _, action := range want {
		items := h.e.hostAudit(h.sess, action)
		if len(items) == 0 {
			t.Errorf("missing agent audit action %s", action)
			continue
		}
		for _, it := range items {
			if it.ActorUsername != "api_key:sftp-writer" || it.ActorUserID != nil || it.TargetType != "host" {
				t.Errorf("%s audit actor/target = %+v", action, it)
			}
			if it.Details["api_key_id"] == nil {
				t.Errorf("%s audit missing api_key_id: %+v", action, it.Details)
			}
		}
		raw, _ := json.Marshal(items)
		for _, secret := range []string{key, "agent-upload-", "aaa"} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("%s audit contains a secret or file content: %q", action, secret)
			}
		}
	}
	// Web-SFTP actor behavior is unchanged: admin operations still write the
	// admin id (verified indirectly: the agent entries are the only ones, so
	// the Web admin id is never substituted for the key).
	logs := h.e.logs.String()
	if strings.Contains(logs, key) || strings.Contains(logs, "ssh-pass-123") {
		t.Error("logs contain the API key or host password")
	}
}

func TestAgentSFTPZipDownload(t *testing.T) {
	h := newSFTPHarness(t, nil)
	key := h.e.createAPIKey(h.sess, "sftp-zipper", map[string]bool{apikeys.PermSFTP: true}).Key
	base := fmt.Sprintf("/api/v1/agent/sftp/hosts/%d", h.host.ID)
	big := bytes.Repeat([]byte("0123456789abcdef"), 4096)
	h.writeLocal(t, "one.txt", []byte("first"), 0o644)
	h.writeLocal(t, "dir/a.txt", []byte("A"), 0o640)
	h.writeLocal(t, "dir/nested/b.bin", big, 0o644)

	resp := agentSFTPRequest(t, h.e, key, "POST", base+"/download/zip", strings.NewReader(`{"paths":["one.txt","dir"]}`),
		map[string]string{"Content-Type": "application/json"})
	data := readAllAndClose(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("agent zip status = %d body=%s", resp.StatusCode, data)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/zip" {
		t.Errorf("agent zip Content-Type = %q", got)
	}
	if got := resp.Header.Get("Accept-Ranges"); got != "none" {
		t.Errorf("agent zip Accept-Ranges = %q", got)
	}
	if got := resp.Header.Get("Content-Length"); got != "" {
		t.Errorf("agent zip must be streamed without Content-Length, got %q", got)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("agent zip reader: %v", err)
	}
	got := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open agent zip entry %s: %v", f.Name, err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		got[f.Name] = b
	}
	for _, name := range []string{"one.txt", "dir/", "dir/a.txt", "dir/nested/", "dir/nested/b.bin"} {
		if _, ok := got[name]; !ok {
			t.Errorf("agent zip missing entry %q; have %v", name, keysOf(got))
		}
	}
	if string(got["one.txt"]) != "first" || !bytes.Equal(got["dir/nested/b.bin"], big) {
		t.Error("agent zip entry content mismatch")
	}
	// Validation and error mapping are shared with the Web API.
	for _, tc := range []struct {
		body   string
		status int
		code   string
	}{
		{`{"paths":[]}`, http.StatusBadRequest, "validation_error"},
		{`{"paths":["dir","dir/a.txt"]}`, http.StatusBadRequest, "validation_error"},
		{`{"paths":["/"]}`, http.StatusBadRequest, "path_not_allowed"},
		{`{"paths":["missing"]}`, http.StatusNotFound, "no_such_file"},
	} {
		rr := agentSFTPRequest(t, h.e, key, "POST", base+"/download/zip", strings.NewReader(tc.body), map[string]string{"Content-Type": "application/json"})
		body := readAllAndClose(t, rr)
		if rr.StatusCode != tc.status {
			t.Errorf("agent zip %s status = %d body=%s, want %d", tc.body, rr.StatusCode, body, tc.status)
			continue
		}
		if code, _, _ := errorInfoFromBody(body); code != tc.code {
			t.Errorf("agent zip %s code = %q, want %q", tc.body, code, tc.code)
		}
	}
	// zip is a read: no audit entry.
	if items := h.e.hostAudit(h.sess, "sftp.download"); len(items) != 0 {
		t.Errorf("zip download should not be audited: %+v", items)
	}
}

func TestAgentSFTPHostKeyAcknowledgementAndErrors(t *testing.T) {
	h := newSFTPHarness(t, nil)
	key := h.e.createAPIKey(h.sess, "sftp-hostkey", map[string]bool{apikeys.PermSFTP: true}).Key
	agent := h.e.newAgentClient(key)
	h.writeLocal(t, "a.txt", []byte("a"), 0o644)

	// Unknown host id is 404 not_found (Agent namespace).
	expectError(t, agent.get("/api/v1/agent/sftp/hosts/9999/list?path=."), http.StatusNotFound, "not_found")

	// Shared address host: missing credential -> 409 credential_missing;
	// wrong password -> 502 auth_failed.
	other := h.e.createHost(h.sess, baseHostInput("Other", h.ssh.Host(), h.ssh.Port(), "deploy"))
	expectError(t, agent.get(fmt.Sprintf("/api/v1/agent/sftp/hosts/%d/list?path=.", other.ID)), http.StatusConflict, "credential_missing")
	setHostCredential(t, h.sess, other.ID, map[string]string{"password": "wrong"})
	expectError(t, agent.get(fmt.Sprintf("/api/v1/agent/sftp/hosts/%d/list?path=.", other.ID)), http.StatusBadGateway, "auth_failed")

	// Untrusted host key: 409 host_key_unverified with host_key + pending_token
	// in the standard SFTP error shape; trust via the Agent known-hosts
	// endpoint (hosts permission is not on this key, so use the admin session)
	// and the same request succeeds.
	fresh := newSSHServer(t, sshtest.ServerOptions{Username: "deploy", Password: "ssh-pass-123", SFTPRoot: t.TempDir()})
	unverified := h.e.createHost(h.sess, baseHostInput("Unverified", fresh.Host(), fresh.Port(), "deploy"))
	setHostCredential(t, h.sess, unverified.ID, map[string]string{"password": "ssh-pass-123"})
	resp := agent.get(fmt.Sprintf("/api/v1/agent/sftp/hosts/%d/list?path=.", unverified.ID))
	expectError(t, resp, http.StatusConflict, "host_key_unverified")
	var hkErr struct {
		Error struct {
			Code         string `json:"code"`
			Message      string `json:"message"`
			PendingToken string `json:"pending_token"`
			HostKey      *struct {
				HostKey           string `json:"host_key"`
				FingerprintSHA256 string `json:"fingerprint_sha256"`
				Trusted           bool   `json:"trusted"`
			} `json:"host_key"`
		} `json:"error"`
	}
	decodeBody(t, resp, &hkErr)
	if hkErr.Error.PendingToken == "" || hkErr.Error.HostKey == nil ||
		hkErr.Error.HostKey.FingerprintSHA256 != fresh.Fingerprint() || hkErr.Error.HostKey.Trusted {
		t.Fatalf("agent unverified SFTP error lacks host-key details: %s", resp.Body)
	}
	if strings.Contains(string(resp.Body), "ssh-pass-123") {
		t.Error("agent host_key_unverified response leaked the password")
	}
	trustKnownHost(t, h.sess, hkErr.Error.PendingToken)
	expectStatus(t, agent.get(fmt.Sprintf("/api/v1/agent/sftp/hosts/%d/list?path=.", unverified.ID)), http.StatusOK)

	// Host key mismatch: replace the pinned key, then call through the Agent
	// SFTP endpoint; it reports observed + expected but never a pending token.
	db, err := database.Open(context.Background(), h.e.cfg.DBPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	otherKey, err := sshtest.NewClientKey()
	if err != nil {
		t.Fatalf("NewClientKey: %v", err)
	}
	hostKeyAddr := hostkey.HostKey(h.ssh.Host(), h.ssh.Port())
	info := hostkey.InfoFor(hostKeyAddr, otherKey.PublicKey())
	if _, err := db.ExecContext(context.Background(),
		`UPDATE known_hosts SET algorithm = ?, public_key = ?, fingerprint_sha256 = ? WHERE host_key = ?`,
		info.Algorithm, info.PublicKey, info.Fingerprint, hostKeyAddr,
	); err != nil {
		t.Fatalf("replace pinned key: %v", err)
	}
	resp = agent.get(fmt.Sprintf("/api/v1/agent/sftp/hosts/%d/list?path=.", h.host.ID))
	expectError(t, resp, http.StatusConflict, "host_key_mismatch")
	var mm struct {
		Error struct {
			Code         string `json:"code"`
			PendingToken string `json:"pending_token"`
			HostKey      *struct {
				FingerprintSHA256 string `json:"fingerprint_sha256"`
			} `json:"host_key"`
			Expected *struct {
				FingerprintSHA256 string `json:"fingerprint_sha256"`
			} `json:"expected"`
		} `json:"error"`
	}
	decodeBody(t, resp, &mm)
	if mm.Error.PendingToken != "" || mm.Error.HostKey == nil || mm.Error.Expected == nil {
		t.Fatalf("agent mismatch SFTP error shape unexpected: %s", resp.Body)
	}
	if mm.Error.HostKey.FingerprintSHA256 != h.ssh.Fingerprint() || mm.Error.Expected.FingerprintSHA256 != info.Fingerprint {
		t.Errorf("agent mismatch fingerprints = observed %q expected %q", mm.Error.HostKey.FingerprintSHA256, mm.Error.Expected.FingerprintSHA256)
	}

	// Write operations also use the unified host-key path: an unverified host
	// rejects mkdir before touching the remote filesystem.
	fresh2 := newSSHServer(t, sshtest.ServerOptions{Username: "deploy", Password: "ssh-pass-123", SFTPRoot: t.TempDir()})
	unverified2 := h.e.createHost(h.sess, baseHostInput("Unverified2", fresh2.Host(), fresh2.Port(), "deploy"))
	setHostCredential(t, h.sess, unverified2.ID, map[string]string{"password": "ssh-pass-123"})
	expectError(t, agent.post(fmt.Sprintf("/api/v1/agent/sftp/hosts/%d/mkdir", unverified2.ID), map[string]any{"path": "x"}),
		http.StatusConflict, "host_key_unverified")
	// No audit entry is written for a failed operation.
	if items := h.e.hostAudit(h.sess, "sftp.mkdir"); len(items) != 0 {
		t.Errorf("failed mkdir wrote audit: %+v", items)
	}
}

func TestAgentSFTPPermissionsAndBoundaries(t *testing.T) {
	h := newSFTPHarness(t, nil)
	h.writeLocal(t, "a.txt", []byte("a"), 0o644)
	base := fmt.Sprintf("/api/v1/agent/sftp/hosts/%d", h.host.ID)

	sftpKey := h.e.createAPIKey(h.sess, "only-sftp", map[string]bool{apikeys.PermSFTP: true}).Key
	hostsKey := h.e.createAPIKey(h.sess, "only-hosts", map[string]bool{apikeys.PermHosts: true}).Key
	metricKey := h.e.createAPIKey(h.sess, "only-metrics", map[string]bool{apikeys.PermMetrics: true}).Key

	// sftp key: allowed on every SFTP endpoint (read and write).
	agent := h.e.newAgentClient(sftpKey)
	expectStatus(t, agent.get(base+"/list?path=."), http.StatusOK)
	expectStatus(t, agent.get(base+"/preview?path=a.txt"), http.StatusOK)
	resp := agent.post(base+"/mkdir", map[string]any{"path": "d"})
	expectStatus(t, resp, http.StatusCreated)

	// Non-sftp keys are denied with the required permission listed, even if
	// they hold other permissions (hosts / metrics).
	for _, tc := range []struct {
		name  string
		token string
	}{
		{"hosts key", hostsKey},
		{"metrics key", metricKey},
	} {
		for _, ep := range []struct {
			method, path string
			body         any
		}{
			{"GET", base + "/list?path=.", nil},
			{"GET", base + "/download?path=a.txt", nil},
			{"GET", base + "/preview?path=a.txt", nil},
			{"POST", base + "/mkdir", map[string]any{"path": "x"}},
			{"POST", base + "/upload?path=x", nil},
			{"POST", base + "/download/zip", map[string]any{"paths": []string{"a.txt"}}},
		} {
			resp := h.e.newAgentClient(tc.token).request(ep.method, ep.path, ep.body)
			expectError(t, resp, http.StatusForbidden, "permission_denied")
			var body struct {
				Error struct {
					RequiredPermissions []string `json:"required_permissions"`
				} `json:"error"`
			}
			if err := json.Unmarshal(resp.Body, &body); err != nil {
				t.Fatalf("%s %s %s: decode 403: %v", tc.name, ep.method, ep.path, err)
			}
			if len(body.Error.RequiredPermissions) != 1 || body.Error.RequiredPermissions[0] != apikeys.PermSFTP {
				t.Errorf("%s %s %s: required_permissions = %v", tc.name, ep.method, ep.path, body.Error.RequiredPermissions)
			}
		}
	}

	// The sftp key cannot use hosts or monitoring endpoints.
	expectError(t, agent.get("/api/v1/agent/hosts"), http.StatusForbidden, "permission_denied")
	expectError(t, agent.get("/api/v1/agent/monitoring/status"), http.StatusForbidden, "permission_denied")
	// Missing/revoked keys: 401 before any permission check.
	expectError(t, h.e.newAgentClient("").get(base+"/list?path=."), http.StatusUnauthorized, "invalid_api_key")
	created := h.e.createAPIKey(h.sess, "revoked-sftp", map[string]bool{apikeys.PermSFTP: true})
	rev := h.e.newAgentClient(created.Key)
	expectStatus(t, rev.get(base+"/list?path=."), http.StatusOK)
	expectStatus(t, h.sess.post("/api/v1/api-keys/"+itoa(created.APIKey.ID)+"/revoke", nil), http.StatusOK)
	expectError(t, rev.get(base+"/list?path=."), http.StatusUnauthorized, "invalid_api_key")

	// Cookie-authenticated callers and browser-originated requests are
	// rejected on every Agent SFTP endpoint (including streaming ones).
	cookieResp := h.e.request(h.sess.client, "GET", base+"/list?path=.", nil, map[string]string{"X-CSRF-Token": h.sess.csrf})
	expectError(t, cookieResp, http.StatusForbidden, "cookie_not_allowed")
	// The streaming download endpoint rejects cookie callers the same way.
	req, _ := http.NewRequest("GET", h.e.baseURL+base+"/download?path=a.txt", nil)
	cookieDLResp, err := h.sess.client.Do(req)
	if err != nil {
		t.Fatalf("cookie download: %v", err)
	}
	cookieDLBody := readAllAndClose(t, cookieDLResp)
	if cookieDLResp.StatusCode != http.StatusForbidden {
		t.Errorf("cookie agent sftp download status = %d body=%d bytes", cookieDLResp.StatusCode, len(cookieDLBody))
	}
	if code, _, _ := errorInfoFromBody(cookieDLBody); code != "cookie_not_allowed" {
		t.Errorf("cookie agent sftp download code = %q", code)
	}
	// Origin header with a valid key -> 403 origin_not_allowed.
	originResp := agentSFTPRequest(t, h.e, sftpKey, "GET", base+"/list?path=.", nil, map[string]string{"Origin": h.e.baseURL})
	originBody := readAllAndClose(t, originResp)
	if originResp.StatusCode != http.StatusForbidden {
		t.Errorf("origin agent sftp status = %d body=%s", originResp.StatusCode, originBody)
	}
	if code, _, _ := errorInfoFromBody(originBody); code != "origin_not_allowed" {
		t.Errorf("origin agent sftp code = %q", code)
	}
	// A bearer token on the Web SFTP namespace is 401 unauthenticated.
	web := h.e.request(h.e.newClient(), "GET", fmt.Sprintf("/api/v1/sftp/hosts/%d/list?path=.", h.host.ID), nil,
		map[string]string{"Authorization": "Bearer " + sftpKey})
	expectError(t, web, http.StatusUnauthorized, "unauthenticated")

	// The two writer keys' audit entries carry the right key identity: the
	// mkdir above was performed by only-sftp, and no other key's name appears.
	items := h.e.hostAudit(h.sess, "sftp.mkdir")
	if len(items) != 1 || items[0].ActorUsername != "api_key:only-sftp" || items[0].Details["api_key_id"] == nil {
		t.Fatalf("sftp.mkdir audit = %+v", items)
	}
	raw, _ := json.Marshal(items)
	if strings.Contains(string(raw), sftpKey) || strings.Contains(string(raw), hostsKey) {
		t.Error("sftp audit contains an API key")
	}
}

// --- Agent monitoring reads ---

func TestAgentMonitoringReads(t *testing.T) {
	e := monitoringTestEnv(t, nil)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	srv := newMonitoringSSHServer(t, nil, nil)
	host := addMonitoredHost(t, e, sess, srv, "Alpha")
	metricKey := e.createAPIKey(sess, "metrics-agent", map[string]bool{apikeys.PermMetrics: true}).Key
	agent := e.newAgentClient(metricKey)
	hostBase := "/api/v1/agent/hosts/" + itoa(host.ID) + "/monitoring"

	// Before collection: pending status, no sample, empty history; all via the
	// Agent namespace and identical to the Web API.
	resp := agent.get(hostBase + "/latest")
	expectStatus(t, resp, http.StatusOK)
	var latest monitoring.Snapshot
	decodeBody(t, resp, &latest)
	if latest.Sample != nil || len(latest.Processes) != 0 || latest.Status != monitoring.StatusPending || !latest.Enabled || !latest.NeverSampled {
		t.Fatalf("agent latest before collection = %+v", latest)
	}
	resp = agent.get(hostBase + "/history?range=1h")
	expectStatus(t, resp, http.StatusOK)
	var history monitoring.HistoryResult
	decodeBody(t, resp, &history)
	if history.HostID != host.ID || len(history.Points) != 0 {
		t.Fatalf("agent history before collection = %+v", history)
	}
	resp = agent.get(hostBase + "/processes")
	expectStatus(t, resp, http.StatusOK)
	var procResp struct {
		At        *time.Time               `json:"at"`
		Processes []monitoring.ProcessView `json:"processes"`
	}
	decodeBody(t, resp, &procResp)
	if procResp.At != nil || len(procResp.Processes) != 0 {
		t.Fatalf("agent processes before collection = %+v", procResp)
	}

	// Collect once at the fake clock and read the same data as the Web API.
	e.monitoringSweep(t)
	latest = monitoring.Snapshot{}
	resp = agent.get(hostBase + "/latest")
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &latest)
	if latest.Sample == nil || latest.Status != monitoring.StatusOK || latest.HostID != host.ID || latest.HostName != "Alpha" {
		t.Fatalf("agent latest after collection = %+v", latest)
	}
	if latest.Sample.CPUPct == nil || *latest.Sample.CPUPct != 25 {
		t.Errorf("agent latest cpu_pct = %v", latest.Sample.CPUPct)
	}
	if len(latest.Processes) != 2 || latest.Processes[0].PID != 101 || latest.Processes[1].Name != "bash" {
		t.Errorf("agent latest processes = %+v", latest.Processes)
	}
	// Same snapshot as the Web session API (identical read logic).
	webLatest := e.monitoringLatest(sess, host.ID)
	if webLatest.Sample == nil || latest.Sample == nil || *webLatest.Sample.CPUPct != *latest.Sample.CPUPct {
		t.Errorf("agent/web latest differ: %+v vs %+v", latest.Sample, webLatest.Sample)
	}

	history = monitoring.HistoryResult{}
	resp = agent.get(hostBase + "/history?range=1h&bucket=60")
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &history)
	if history.HostName != "Alpha" || history.BucketSeconds != 60 || len(history.Points) != 1 || history.Points[0].SampleCount != 1 {
		t.Fatalf("agent history after collection = %+v", history)
	}
	if history.Points[0].CPUPct == nil || *history.Points[0].CPUPct != 25 {
		t.Errorf("agent history cpu = %v", history.Points[0].CPUPct)
	}

	// Processes at the exact sample time; a non-matching time is 404
	// sample_not_found; malformed time is 400 validation_error.
	at := e.clock.Now().UTC().Format(time.RFC3339)
	resp = agent.get(hostBase + "/processes?at=" + at)
	expectStatus(t, resp, http.StatusOK)
	procResp = struct {
		At        *time.Time               `json:"at"`
		Processes []monitoring.ProcessView `json:"processes"`
	}{}
	decodeBody(t, resp, &procResp)
	if procResp.At == nil || !procResp.At.Equal(e.clock.Now()) || len(procResp.Processes) != 2 {
		t.Errorf("agent processes at = %+v", procResp)
	}
	expectError(t, agent.get(hostBase+"/processes?at=2020-01-01T00:00:00Z"), http.StatusNotFound, "sample_not_found")
	expectError(t, agent.get(hostBase+"/processes?at=not-a-time"), http.StatusBadRequest, "validation_error")

	// Status list.
	resp = agent.get("/api/v1/agent/monitoring/status")
	expectStatus(t, resp, http.StatusOK)
	var st monitoring.StatusList
	decodeBody(t, resp, &st)
	if !st.Enabled || len(st.Hosts) != 1 || st.Hosts[0].HostID != host.ID || st.Hosts[0].Status != monitoring.StatusOK {
		t.Fatalf("agent monitoring status = %+v", st)
	}

	// Parameter validation is shared with the Web API.
	for _, q := range []string{
		"?range=abc", "?range=-1h", "?range=1h&from=2026-01-01T00:00:00Z", "?from=not-a-time",
		"?from=2026-03-01T00:00:00Z&to=2026-02-01T00:00:00Z", "?range=1h&bucket=0", "?range=1h&max_points=0",
		"?range=1h&max_points=1441", "?range=1h&max_points=abc",
	} {
		expectError(t, agent.get(hostBase+"/history"+q), http.StatusBadRequest, "validation_error")
	}
	// Missing hosts and malformed ids map to 404 not_found; only GET is routed.
	expectError(t, agent.get("/api/v1/agent/hosts/99999/monitoring/history?range=1h"), http.StatusNotFound, "not_found")
	expectError(t, agent.get("/api/v1/agent/hosts/99999/monitoring/latest"), http.StatusNotFound, "not_found")
	expectError(t, agent.get("/api/v1/agent/hosts/99999/monitoring/processes"), http.StatusNotFound, "not_found")
	expectError(t, agent.get("/api/v1/agent/hosts/abc/monitoring/latest"), http.StatusNotFound, "not_found")
	expectError(t, agent.post("/api/v1/agent/hosts/"+itoa(host.ID)+"/monitoring/latest", nil), http.StatusNotFound, "not_found")
	expectError(t, agent.post("/api/v1/agent/monitoring/status", nil), http.StatusNotFound, "not_found")

	// Monitoring reads are never audited.
	for _, action := range []string{"monitoring.read", "monitoring.history", "monitoring.latest", "monitoring.processes", "monitoring.status"} {
		if items := e.hostAudit(sess, action); len(items) != 0 {
			t.Errorf("monitoring read action %s should not be audited: %+v", action, items)
		}
	}

	// Permission boundary: hosts, audit and sftp keys are denied (403 with
	// required_permissions); a metrics key cannot use host or sftp endpoints.
	for _, perm := range []string{apikeys.PermHosts, apikeys.PermAudit, apikeys.PermSFTP} {
		other := e.createAPIKey(sess, "not-metrics-"+perm, map[string]bool{perm: true}).Key
		oauth := e.newAgentClient(other)
		resp := oauth.get(hostBase + "/latest")
		expectError(t, resp, http.StatusForbidden, "permission_denied")
		var body struct {
			Error struct {
				RequiredPermissions []string `json:"required_permissions"`
			} `json:"error"`
		}
		if err := json.Unmarshal(resp.Body, &body); err != nil {
			t.Fatalf("decode 403: %v", err)
		}
		if len(body.Error.RequiredPermissions) != 1 || body.Error.RequiredPermissions[0] != apikeys.PermMetrics {
			t.Errorf("%s key 403 required_permissions = %v", perm, body.Error.RequiredPermissions)
		}
	}
	expectError(t, agent.get("/api/v1/agent/hosts"), http.StatusForbidden, "permission_denied")
	expectError(t, agent.get("/api/v1/agent/sftp/hosts/"+itoa(host.ID)+"/list?path=."), http.StatusForbidden, "permission_denied")

	// Cookie/Origin/bearer boundaries on monitoring endpoints.
	cookieResp := e.request(sess.client, "GET", hostBase+"/latest", nil, nil)
	expectError(t, cookieResp, http.StatusForbidden, "cookie_not_allowed")
	originResp := e.request(e.newClient(), "GET", hostBase+"/latest", nil,
		map[string]string{"Authorization": "Bearer " + metricKey, "Origin": e.baseURL})
	expectError(t, originResp, http.StatusForbidden, "origin_not_allowed")
	expectError(t, e.newAgentClient("").get(hostBase+"/latest"), http.StatusUnauthorized, "invalid_api_key")
	// Bearer on the Web monitoring API is 401; the Web read needs a cookie.
	web := e.request(e.newClient(), "GET", "/api/v1/hosts/"+itoa(host.ID)+"/monitoring/latest", nil,
		map[string]string{"Authorization": "Bearer " + metricKey})
	expectError(t, web, http.StatusUnauthorized, "unauthenticated")

	// Concurrent reads with the same key.
	const workers = 8
	done := make(chan int, workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			c := e.newAgentClient(metricKey)
			r := c.get(hostBase + "/latest")
			if r.Status != http.StatusOK {
				done <- r.Status
				return
			}
			done <- http.StatusOK
		}(i)
	}
	for i := 0; i < workers; i++ {
		if status := <-done; status != http.StatusOK {
			t.Errorf("concurrent monitoring read status = %d, want 200", status)
		}
	}
}

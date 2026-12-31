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
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/teemosun/dunlin/backend/internal/config"
	"github.com/teemosun/dunlin/backend/internal/database"
	"github.com/teemosun/dunlin/backend/internal/hostkey"
	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/sftp"
	"github.com/teemosun/dunlin/backend/internal/sshtest"
)

// sftpHarness is an app test environment with a real in-process SFTP server
// rooted at a temporary directory, a trusted host and a logged-in admin.
type sftpHarness struct {
	e    *testEnv
	sess *session
	ssh  *sshtest.Server
	host hosts.HostView
	root string
}

func newSFTPHarness(t *testing.T, mutate func(cfg *config.Config)) *sftpHarness {
	t.Helper()
	root := t.TempDir()
	srv := newSSHServer(t, sshtest.ServerOptions{
		Username: "deploy",
		Password: "ssh-pass-123",
		SFTPRoot: root,
	})
	e := newTestEnv(t, mutate)
	sess := e.setupAdmin(testAdminUsername, testPassword)
	host := e.createHost(sess, baseHostInput("SFTP", srv.Host(), srv.Port(), "deploy"))
	setHostCredential(t, sess, host.ID, map[string]string{"password": "ssh-pass-123"})
	res := e.hostTest(sess, host.ID)
	if res.Code != "host_key_unverified" || res.PendingToken == "" {
		t.Fatalf("first host test = %+v, want host_key_unverified with token", res)
	}
	trustKnownHost(t, sess, res.PendingToken)
	return &sftpHarness{e: e, sess: sess, ssh: srv, host: host, root: root}
}

func (h *sftpHarness) url(suffix string) string {
	return fmt.Sprintf("/api/v1/sftp/hosts/%d/%s", h.host.ID, suffix)
}

func (h *sftpHarness) local(rel string) string {
	return filepath.Join(h.root, filepath.FromSlash(rel))
}

func (h *sftpHarness) writeLocal(t *testing.T, rel string, data []byte, mode os.FileMode) {
	t.Helper()
	p := h.local(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(p), err)
	}
	if err := os.WriteFile(p, data, mode); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	// The test process may run under a restrictive umask; make the requested
	// permission bits explicit so listing/chmod assertions are deterministic.
	if err := os.Chmod(p, mode); err != nil {
		t.Fatalf("chmod %s: %v", p, err)
	}
}

func (h *sftpHarness) list(t *testing.T, path string) sftp.ListResult {
	t.Helper()
	resp := h.sess.get(h.url("list") + "?path=" + path)
	expectStatus(t, resp, http.StatusOK)
	var out sftp.ListResult
	decodeBody(t, resp, &out)
	return out
}

func (h *sftpHarness) request(method, path string, body io.Reader) (*http.Response, error) {
	return rawRequest(h.e, h.sess, method, path, body)
}

func rawRequest(e *testEnv, s *session, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequest(method, e.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = -1
	}
	req.Header.Set("X-CSRF-Token", s.csrf)
	return s.client.Do(req)
}

func readAllResponse(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	return data
}

func errorInfoFromBody(body []byte) (code, message string, retryAfter int) {
	var out struct {
		Error struct {
			Code       string `json:"code"`
			Message    string `json:"message"`
			RetryAfter int    `json:"retry_after"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &out)
	return out.Error.Code, out.Error.Message, out.Error.RetryAfter
}

func TestSFTPListUploadDownloadAndRange(t *testing.T) {
	h := newSFTPHarness(t, nil)
	content := []byte("hello sftp world\n")
	h.writeLocal(t, "notes.txt", content, 0o644)
	h.writeLocal(t, "sub/inner.txt", []byte("inner\n"), 0o644)

	listing := h.list(t, ".")
	if listing.Home == "" || listing.Path == "" {
		t.Fatalf("listing lacks home/path: %+v", listing)
	}
	if len(listing.Entries) != 2 {
		t.Fatalf("entries = %+v, want notes.txt and sub", listing.Entries)
	}
	if listing.Entries[0].Name != "notes.txt" || listing.Entries[0].Type != sftp.TypeFile ||
		listing.Entries[0].Size != int64(len(content)) || listing.Entries[0].Mode != "0644" {
		t.Errorf("unexpected file entry: %+v", listing.Entries[0])
	}
	if listing.Entries[1].Name != "sub" || listing.Entries[1].Type != sftp.TypeDirectory {
		t.Errorf("unexpected directory entry: %+v", listing.Entries[1])
	}
	sub := h.list(t, "sub")
	if len(sub.Entries) != 1 || sub.Entries[0].Name != "inner.txt" {
		t.Fatalf("sub listing = %+v", sub.Entries)
	}

	// Download the whole file.
	resp, err := h.request("GET", h.url("download")+"?path=notes.txt", nil)
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("download status = %d body=%s", resp.StatusCode, readAllResponse(t, resp))
	}
	body := readAllResponse(t, resp)
	if !bytes.Equal(body, content) {
		t.Fatalf("download body = %q", body)
	}
	if got := resp.Header.Get("Accept-Ranges"); got != "bytes" {
		t.Errorf("Accept-Ranges = %q", got)
	}
	if got := resp.Header.Get("Content-Length"); got != fmt.Sprint(len(content)) {
		t.Errorf("Content-Length = %q", got)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/octet-stream" {
		t.Errorf("Content-Type = %q", got)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "notes.txt") {
		t.Errorf("Content-Disposition = %q", cd)
	}
	if got := resp.Header.Get("ETag"); got == "" {
		t.Error("missing ETag")
	}

	// Resume: a byte range returns exactly those bytes with 206.
	rangeGet := func(header string) *http.Response {
		req, _ := http.NewRequest("GET", h.e.baseURL+h.url("download")+"?path=notes.txt", nil)
		req.Header.Set("Range", header)
		rr, err := h.sess.client.Do(req)
		if err != nil {
			t.Fatalf("range download %q: %v", header, err)
		}
		return rr
	}
	rr := rangeGet("bytes=6-9")
	if rr.StatusCode != http.StatusPartialContent {
		t.Fatalf("range status = %d", rr.StatusCode)
	}
	if !bytes.Equal(readAllResponse(t, rr), content[6:10]) {
		t.Fatalf("range body mismatch")
	}
	if got := rr.Header.Get("Content-Range"); got != fmt.Sprintf("bytes 6-9/%d", len(content)) {
		t.Errorf("Content-Range = %q", got)
	}
	rr = rangeGet("bytes=-4")
	if rr.StatusCode != http.StatusPartialContent || !bytes.Equal(readAllResponse(t, rr), content[len(content)-4:]) {
		t.Fatalf("suffix range failed: status %d", rr.StatusCode)
	}
	rr = rangeGet("bytes=999-")
	data := readAllResponse(t, rr)
	if rr.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("bad range status = %d body=%s", rr.StatusCode, data)
	}
	if got := rr.Header.Get("Content-Range"); got != fmt.Sprintf("bytes */%d", len(content)) {
		t.Errorf("bad range Content-Range = %q", got)
	}
	if code, _, _ := errorInfoFromBody(data); code != "invalid_range" {
		t.Errorf("bad range code = %q", code)
	}
	rr = rangeGet("bytes=0-1,3-4")
	readAllResponse(t, rr)
	if rr.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		t.Errorf("multi range status = %d", rr.StatusCode)
	}

	// Downloading a directory is rejected with a clear code.
	resp2, err := h.request("GET", h.url("download")+"?path=sub", nil)
	if err != nil {
		t.Fatalf("directory download: %v", err)
	}
	data2 := readAllResponse(t, resp2)
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("directory download status = %d body=%s", resp2.StatusCode, data2)
	}
	if code, _, _ := errorInfoFromBody(data2); code != "is_directory" {
		t.Errorf("directory download code = %q", code)
	}

	// Upload a new file through the raw streaming endpoint.
	payload := bytes.Repeat([]byte("uploaded-data-"), 4096)
	resp3, err := h.request("POST", h.url("upload")+"?path=uploaded.bin", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	data3 := readAllResponse(t, resp3)
	if resp3.StatusCode != http.StatusCreated {
		t.Fatalf("upload status = %d body=%s", resp3.StatusCode, data3)
	}
	var up sftp.UploadResult
	if err := json.Unmarshal(data3, &up); err != nil {
		t.Fatalf("upload response: %v", err)
	}
	if up.Entry.Size != int64(len(payload)) || up.Overwritten {
		t.Errorf("unexpected upload result: %+v", up)
	}
	onDisk, err := os.ReadFile(h.local("uploaded.bin"))
	if err != nil || !bytes.Equal(onDisk, payload) {
		t.Fatalf("uploaded file content mismatch: %v", err)
	}
	// The temporary upload file must not remain.
	entries, _ := os.ReadDir(h.root)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".dunlin-upload-") {
			t.Fatalf("temporary upload file left behind: %s", e.Name())
		}
	}
	// Uploading again without overwrite is a conflict; overwrite=true replaces.
	resp4, err := h.request("POST", h.url("upload")+"?path=uploaded.bin", strings.NewReader("second"))
	if err != nil {
		t.Fatalf("re-upload: %v", err)
	}
	data4 := readAllResponse(t, resp4)
	if resp4.StatusCode != http.StatusConflict {
		t.Fatalf("re-upload without overwrite status = %d body=%s, want 409", resp4.StatusCode, data4)
	}
	if code, _, _ := errorInfoFromBody(data4); code != "file_exists" {
		t.Errorf("re-upload code = %q", code)
	}
	resp5, err := h.request("POST", h.url("upload")+"?path=uploaded.bin&overwrite=true", strings.NewReader("second"))
	if err != nil {
		t.Fatalf("overwrite upload: %v", err)
	}
	data5 := readAllResponse(t, resp5)
	if resp5.StatusCode != http.StatusCreated {
		t.Fatalf("overwrite upload status = %d body=%s, want 201", resp5.StatusCode, data5)
	}
	onDisk, _ = os.ReadFile(h.local("uploaded.bin"))
	if string(onDisk) != "second" {
		t.Fatalf("overwrite content = %q", onDisk)
	}
	entries, _ = os.ReadDir(h.root)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".dunlin-upload-") {
			t.Fatalf("temporary upload file left behind after overwrite: %s", e.Name())
		}
	}
	if items := h.e.hostAudit(h.sess, "sftp.upload"); len(items) < 2 {
		t.Errorf("sftp.upload audit entries = %d, want at least 2", len(items))
	}
	// File contents (and the host password) must never appear in logs.
	logs := h.e.logs.String()
	if strings.Contains(logs, "uploaded-data") || strings.Contains(logs, "ssh-pass-123") {
		t.Errorf("logs leaked file content or password")
	}

	// Control characters in a path are rejected before any remote call, so a
	// remote name containing CR/LF can never reach a response header.
	expectError(t, h.sess.get(h.url("download")+"?path="+queryEscape("odd\r\nname.txt")), http.StatusBadRequest, "validation_error")
	// A name with quotes and semicolons is still allowed, but
	// Content-Disposition must quote it safely.
	h.writeLocal(t, `odd\"name;.txt`, []byte("x"), 0o644)
	resp6, err := h.request("GET", h.url("download")+"?path="+queryEscape(`odd\"name;.txt`), nil)
	if err != nil {
		t.Fatalf("weird-name download: %v", err)
	}
	readAllResponse(t, resp6)
	if resp6.StatusCode != http.StatusOK {
		t.Fatalf("weird-name download status = %d", resp6.StatusCode)
	}
	for _, v := range resp6.Header.Values("Content-Disposition") {
		if strings.ContainsAny(v, "\r\n") {
			t.Errorf("Content-Disposition contains CR/LF: %q", v)
		}
	}
}

func queryEscape(s string) string {
	const hex = "0123456789ABCDEF"
	var b []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b = append(b, c)
			continue
		}
		b = append(b, '%', hex[c>>4], hex[c&0x0F])
	}
	return string(b)
}

func TestSFTPOperations(t *testing.T) {
	h := newSFTPHarness(t, nil)
	h.writeLocal(t, "a.txt", []byte("aaa"), 0o644)
	h.writeLocal(t, "tree/one.txt", []byte("one"), 0o644)
	h.writeLocal(t, "tree/nested/two.txt", []byte("two"), 0o644)

	post := func(path string, body map[string]any) *apiResponse {
		return h.sess.post(h.url(path), body)
	}

	// mkdir
	resp := post("mkdir", map[string]any{"path": "newdir"})
	expectStatus(t, resp, http.StatusCreated)
	var entry sftp.Entry
	decodeBody(t, resp, &entry)
	if entry.Type != sftp.TypeDirectory || entry.Name != "newdir" {
		t.Errorf("mkdir entry = %+v", entry)
	}
	expectError(t, post("mkdir", map[string]any{"path": "newdir"}), http.StatusConflict, "file_exists")
	expectError(t, post("mkdir", map[string]any{"path": "missing/parent/dir"}), http.StatusNotFound, "no_such_file")

	// rename
	resp = post("rename", map[string]any{"path": "a.txt", "new_name": "b.txt"})
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &entry)
	if entry.Name != "b.txt" || entry.Path == "" {
		t.Errorf("rename entry = %+v", entry)
	}
	expectError(t, post("rename", map[string]any{"path": "missing", "new_name": "x"}), http.StatusNotFound, "no_such_file")
	expectError(t, post("rename", map[string]any{"path": "b.txt", "new_name": "tree"}), http.StatusConflict, "file_exists")
	expectError(t, post("rename", map[string]any{"path": "b.txt", "new_name": "bad/name"}), http.StatusBadRequest, "validation_error")

	// copy file
	resp = post("copy", map[string]any{"from": "b.txt", "to": "copy.txt"})
	expectStatus(t, resp, http.StatusOK)
	if data, _ := os.ReadFile(h.local("copy.txt")); string(data) != "aaa" {
		t.Errorf("copied content = %q", data)
	}
	expectError(t, post("copy", map[string]any{"from": "tree", "to": "tree2"}), http.StatusBadRequest, "recursive_required")
	resp = post("copy", map[string]any{"from": "tree", "to": "tree2", "recursive": true})
	expectStatus(t, resp, http.StatusOK)
	if data, _ := os.ReadFile(h.local("tree2/nested/two.txt")); string(data) != "two" {
		t.Errorf("recursive copy content = %q", data)
	}
	expectError(t, post("copy", map[string]any{"from": "tree", "to": "tree/inside", "recursive": true}), http.StatusBadRequest, "validation_error")
	expectError(t, post("copy", map[string]any{"from": "tree", "to": "tree2", "recursive": true}), http.StatusConflict, "file_exists")

	// move
	resp = post("move", map[string]any{"from": "copy.txt", "to": "newdir/copy.txt"})
	expectStatus(t, resp, http.StatusOK)
	if _, err := os.Stat(h.local("newdir/copy.txt")); err != nil {
		t.Errorf("moved file missing: %v", err)
	}
	if _, err := os.Stat(h.local("copy.txt")); !os.IsNotExist(err) {
		t.Errorf("source still exists after move")
	}
	expectError(t, post("move", map[string]any{"from": "b.txt", "to": "tree2"}), http.StatusConflict, "file_exists")

	// chmod
	resp = post("chmod", map[string]any{"path": "newdir/copy.txt", "mode": "600"})
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &entry)
	if entry.Mode != "0600" {
		t.Errorf("chmod mode = %q", entry.Mode)
	}
	fi, err := os.Stat(h.local("newdir/copy.txt"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("on-disk mode = %v, err %v", fi.Mode().Perm(), err)
	}
	expectError(t, post("chmod", map[string]any{"path": "newdir/copy.txt", "mode": "999"}), http.StatusBadRequest, "validation_error")
	expectError(t, post("chmod", map[string]any{"path": "newdir/copy.txt", "mode": "4755"}), http.StatusBadRequest, "validation_error")
	expectError(t, post("chmod", map[string]any{"path": "missing", "mode": "755"}), http.StatusNotFound, "no_such_file")

	// delete: directories require recursive; files do not.
	expectError(t, post("delete", map[string]any{"paths": []string{"tree"}, "recursive": false}), http.StatusBadRequest, "recursive_required")
	resp = post("delete", map[string]any{"paths": []string{"b.txt"}})
	expectStatus(t, resp, http.StatusOK)
	if _, err := os.Stat(h.local("b.txt")); !os.IsNotExist(err) {
		t.Errorf("file still exists after delete")
	}
	expectError(t, post("delete", map[string]any{"paths": []string{"missing"}}), http.StatusNotFound, "no_such_file")
	expectError(t, post("delete", map[string]any{"paths": []string{"tree", "tree/one.txt"}, "recursive": true}), http.StatusBadRequest, "validation_error")
	expectError(t, post("delete", map[string]any{"paths": []string{"/"}, "recursive": true}), http.StatusBadRequest, "path_not_allowed")
	expectError(t, post("delete", map[string]any{"paths": []string{}}), http.StatusBadRequest, "validation_error")
	resp = post("delete", map[string]any{"paths": []string{"tree", "tree2"}, "recursive": true})
	expectStatus(t, resp, http.StatusOK)
	if _, err := os.Stat(h.local("tree")); !os.IsNotExist(err) {
		t.Errorf("tree still exists after recursive delete")
	}
	if _, err := os.Stat(h.local("tree2")); !os.IsNotExist(err) {
		t.Errorf("tree2 still exists after recursive delete")
	}

	// Audit entries exist for each write operation and never include content.
	for _, action := range []string{
		"sftp.mkdir", "sftp.rename", "sftp.copy", "sftp.move", "sftp.delete", "sftp.chmod",
	} {
		items := h.e.hostAudit(h.sess, action)
		if len(items) == 0 {
			t.Errorf("missing audit action %s", action)
		}
	}
	for _, item := range h.e.hostAudit(h.sess, "sftp.copy") {
		if _, ok := item.Details["content"]; ok {
			t.Errorf("audit leaked content field: %+v", item.Details)
		}
	}
	// Reads are not audited.
	if items := h.e.hostAudit(h.sess, "sftp.list"); len(items) != 0 {
		t.Errorf("list should not be audited, got %d entries", len(items))
	}
}

func TestSFTPZipDownload(t *testing.T) {
	h := newSFTPHarness(t, nil)
	big := bytes.Repeat([]byte("0123456789abcdef"), 8192) // 128 KiB
	h.writeLocal(t, "one.txt", []byte("first"), 0o644)
	h.writeLocal(t, "dir/a.txt", []byte("A"), 0o640)
	h.writeLocal(t, "dir/nested/b.bin", big, 0o644)
	h.writeLocal(t, "dir/nested/c.txt", []byte("C"), 0o644)

	resp := h.sess.post(h.url("download/zip"), map[string]any{"paths": []string{"one.txt", "dir"}})
	expectStatus(t, resp, http.StatusOK)
	if got := resp.Header.Get("Content-Type"); got != "application/zip" {
		t.Errorf("zip Content-Type = %q", got)
	}
	if got := resp.Header.Get("Accept-Ranges"); got != "none" {
		t.Errorf("zip Accept-Ranges = %q", got)
	}
	if got := resp.Header.Get("Content-Length"); got != "" {
		t.Errorf("zip must be streamed without Content-Length, got %q", got)
	}
	if got := resp.Header.Get("Content-Disposition"); !strings.Contains(got, "dunlin-files.zip") {
		t.Errorf("zip Content-Disposition = %q", got)
	}
	if got := resp.Header.Get("X-Dunlin-Zip-Files"); got == "" {
		t.Error("missing X-Dunlin-Zip-Files")
	}
	zr, err := zip.NewReader(bytes.NewReader(resp.Body), int64(len(resp.Body)))
	if err != nil {
		t.Fatalf("zip reader: %v", err)
	}
	got := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open zip entry %s: %v", f.Name, err)
		}
		data, _ := io.ReadAll(rc)
		rc.Close()
		got[f.Name] = data
	}
	for _, name := range []string{"one.txt", "dir/", "dir/a.txt", "dir/nested/", "dir/nested/b.bin", "dir/nested/c.txt"} {
		if _, ok := got[name]; !ok {
			t.Errorf("zip missing entry %q; have %v", name, keysOf(got))
		}
	}
	if string(got["one.txt"]) != "first" || string(got["dir/a.txt"]) != "A" || !bytes.Equal(got["dir/nested/b.bin"], big) {
		t.Error("zip entry content mismatch")
	}
	for name := range got {
		if strings.HasPrefix(name, "/") || strings.Contains(name, "..") || strings.Contains(name, "\\") {
			t.Errorf("unsafe zip entry name %q", name)
		}
	}

	// Zip of one directory is named after the directory and rooted inside it.
	resp = h.sess.post(h.url("download/zip"), map[string]any{"paths": []string{"dir"}})
	expectStatus(t, resp, http.StatusOK)
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "dir.zip") {
		t.Errorf("single-directory zip Content-Disposition = %q", cd)
	}
	zr, err = zip.NewReader(bytes.NewReader(resp.Body), int64(len(resp.Body)))
	if err != nil {
		t.Fatalf("zip reader (dir): %v", err)
	}
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "dir/") {
			t.Errorf("zip entry %q is not relative to selected directory", f.Name)
		}
	}

	// Empty selection, descendant+parent overlaps and root are rejected.
	expectError(t, h.sess.post(h.url("download/zip"), map[string]any{"paths": []string{}}), http.StatusBadRequest, "validation_error")
	expectError(t, h.sess.post(h.url("download/zip"), map[string]any{"paths": []string{"dir", "dir/a.txt"}}), http.StatusBadRequest, "validation_error")
	expectError(t, h.sess.post(h.url("download/zip"), map[string]any{"paths": []string{"/"}}), http.StatusBadRequest, "path_not_allowed")
	expectError(t, h.sess.post(h.url("download/zip"), map[string]any{"paths": []string{"missing"}}), http.StatusNotFound, "no_such_file")
}

func keysOf(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestSFTPPreviewAndSafety(t *testing.T) {
	h := newSFTPHarness(t, nil)
	h.writeLocal(t, "note.txt", []byte("line one\nline two\n"), 0o644)
	h.writeLocal(t, "page.html", []byte("<html><script>alert(1)</script></html>"), 0o644)
	h.writeLocal(t, "icon.svg", []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"><script>alert(1)</script></svg>"), 0o644)
	h.writeLocal(t, "blob.bin", []byte{0, 1, 2, 3, 4, 0xff}, 0o644)
	h.writeLocal(t, "unknown.zzz", []byte("plain text"), 0o644)
	h.writeLocal(t, "image.png", []byte("\x89PNG\r\n\x1a\nfake"), 0o644)
	h.writeLocal(t, "doc.pdf", []byte("%PDF-1.4 fake"), 0o644)
	h.writeLocal(t, "big.txt", bytes.Repeat([]byte("x"), 300*1024), 0o644)

	resp := h.sess.get(h.url("preview") + "?path=note.txt")
	expectStatus(t, resp, http.StatusOK)
	var pv sftp.Preview
	decodeBody(t, resp, &pv)
	if pv.Kind != sftp.PreviewText || !pv.Previewable || pv.MIME != "text/plain; charset=utf-8" {
		t.Fatalf("text preview = %+v", pv)
	}
	if pv.Text == nil || *pv.Text != "line one\nline two\n" {
		t.Errorf("text preview content = %v", pv.Text)
	}

	// HTML and SVG are previewed as text, never as active content.
	for _, name := range []string{"page.html", "icon.svg"} {
		resp = h.sess.get(h.url("preview") + "?path=" + name)
		expectStatus(t, resp, http.StatusOK)
		var hp sftp.Preview
		decodeBody(t, resp, &hp)
		if hp.Kind != sftp.PreviewText || hp.MIME != "text/plain; charset=utf-8" || !hp.Previewable {
			t.Errorf("%s preview = %+v", name, hp)
		}
		cr, err := h.request("GET", h.url("preview/content")+"?path="+name, nil)
		if err != nil {
			t.Fatalf("preview content %s: %v", name, err)
		}
		readAllResponse(t, cr)
		if cr.StatusCode == http.StatusOK {
			t.Errorf("active content %s served as inline content", name)
		}
	}

	// Binary content is reported as not previewable.
	resp = h.sess.get(h.url("preview") + "?path=blob.bin")
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &pv)
	if pv.Previewable || pv.Kind != sftp.PreviewBinary {
		t.Errorf("binary preview = %+v", pv)
	}
	// Unknown extension containing text sniffs as text.
	resp = h.sess.get(h.url("preview") + "?path=unknown.zzz")
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &pv)
	if pv.Kind != sftp.PreviewText || pv.Text == nil || *pv.Text != "plain text" {
		t.Errorf("unknown preview = %+v", pv)
	}

	// Images and PDF return a content URL and are served with a sandbox CSP.
	for _, tc := range []struct{ name, mime, kind string }{
		{"image.png", "image/png", sftp.PreviewImage},
		{"doc.pdf", "application/pdf", sftp.PreviewPDF},
	} {
		resp = h.sess.get(h.url("preview") + "?path=" + tc.name)
		expectStatus(t, resp, http.StatusOK)
		decodeBody(t, resp, &pv)
		if pv.Kind != tc.kind || pv.MIME != tc.mime || pv.ContentURL == "" || !pv.Previewable {
			t.Errorf("%s manifest = %+v", tc.name, pv)
			continue
		}
		cr, err := h.request("GET", pv.ContentURL, nil)
		if err != nil {
			t.Fatalf("preview content %s: %v", tc.name, err)
		}
		data := readAllResponse(t, cr)
		if cr.StatusCode != http.StatusOK {
			t.Errorf("%s content status = %d body=%s", tc.name, cr.StatusCode, data)
		}
		if got := cr.Header.Get("Content-Type"); got != tc.mime {
			t.Errorf("%s content type = %q", tc.name, got)
		}
		if got := cr.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s nosniff = %q", tc.name, got)
		}
		if csp := cr.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") {
			t.Errorf("%s CSP = %q, want sandbox", tc.name, csp)
		}
	}

	// A text file over the preview limit is truncated, not read fully.
	resp = h.sess.get(h.url("preview") + "?path=big.txt")
	expectStatus(t, resp, http.StatusOK)
	decodeBody(t, resp, &pv)
	if !pv.Truncated || pv.Text == nil || len(*pv.Text) > 256*1024 {
		t.Errorf("large text preview not truncated: truncated=%v textlen=%d", pv.Truncated, len(*pv.Text))
	}

	// Directory preview is rejected; paths with control characters are rejected
	// before any remote call.
	expectError(t, h.sess.get(h.url("preview")+"?path=."), http.StatusConflict, "is_directory")
	expectError(t, h.sess.get(h.url("preview")+"?path=missing"), http.StatusNotFound, "no_such_file")
	expectError(t, h.sess.get(h.url("list")+"?path=bad%0Aname"), http.StatusBadRequest, "validation_error")
}

func TestSFTPAuthCSRFAndHostKeyMapping(t *testing.T) {
	h := newSFTPHarness(t, nil)
	h.writeLocal(t, "a.txt", []byte("a"), 0o644)

	// Unauthenticated GET is rejected.
	anon := h.e.newClient()
	resp := h.e.request(anon, "GET", h.url("list")+"?path=.", nil, nil)
	expectError(t, resp, http.StatusUnauthorized, "unauthenticated")

	// Authenticated request without the CSRF token is rejected.
	resp = h.e.request(h.sess.client, "POST", h.url("mkdir"), map[string]any{"path": "x"}, nil)
	expectError(t, resp, http.StatusForbidden, "csrf_failed")

	// Cross-origin unsafe request is rejected before CSRF.
	headers := map[string]string{"X-CSRF-Token": h.sess.csrf, "Origin": "https://evil.example"}
	resp = h.e.request(h.sess.client, "POST", h.url("mkdir"), map[string]any{"path": "x"}, headers)
	expectError(t, resp, http.StatusForbidden, "origin_not_allowed")

	// Unknown host is 404, not 500.
	expectError(t, h.sess.get("/api/v1/sftp/hosts/9999/list?path=."), http.StatusNotFound, "not_found")
	expectError(t, h.sess.get("/api/v1/sftp/hosts/abc/list?path=."), http.StatusNotFound, "not_found")

	// A second host on the same address (host key already pinned): remove its
	// credential -> 409 credential_missing; wrong password -> 502 auth_failed.
	other := h.e.createHost(h.sess, baseHostInput("Other", h.ssh.Host(), h.ssh.Port(), "deploy"))
	resp = h.sess.get(fmt.Sprintf("/api/v1/sftp/hosts/%d/list?path=.", other.ID))
	expectError(t, resp, http.StatusConflict, "credential_missing")
	setHostCredential(t, h.sess, other.ID, map[string]string{"password": "wrong"})
	resp = h.sess.get(fmt.Sprintf("/api/v1/sftp/hosts/%d/list?path=.", other.ID))
	expectError(t, resp, http.StatusBadGateway, "auth_failed")

	// Host key unverified: a new address (new server, same credentials) has no
	// pinned key yet, so the SFTP API returns 409 host_key_unverified.
	fresh := newSSHServer(t, sshtest.ServerOptions{Username: "deploy", Password: "ssh-pass-123", SFTPRoot: t.TempDir()})
	unverifiedHost := h.e.createHost(h.sess, baseHostInput("Unverified", fresh.Host(), fresh.Port(), "deploy"))
	setHostCredential(t, h.sess, unverifiedHost.ID, map[string]string{"password": "ssh-pass-123"})
	resp = h.sess.get(fmt.Sprintf("/api/v1/sftp/hosts/%d/list?path=.", unverifiedHost.ID))
	expectError(t, resp, http.StatusConflict, "host_key_unverified")
	// The error carries the observed key and a pending token so the frontend
	// can complete the normal known-hosts trust flow.
	var hkErr struct {
		Error struct {
			Code         string `json:"code"`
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
		t.Errorf("unverified SFTP error lacks host key details: %s", resp.Body)
	}
	// Trusting the returned token (the standard known-hosts flow) makes the
	// same SFTP request succeed.
	trustKnownHost(t, h.sess, hkErr.Error.PendingToken)
	resp = h.sess.get(fmt.Sprintf("/api/v1/sftp/hosts/%d/list?path=.", unverifiedHost.ID))
	expectStatus(t, resp, http.StatusOK)

	// Host key mismatch: replace the pinned key for the shared address with a
	// different key, then call through the SFTP API.
	db, err := database.Open(context.Background(), h.e.cfg.DBPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	otherKey, err := sshtest.NewClientKey()
	if err != nil {
		t.Fatalf("NewClientKey: %v", err)
	}
	hostKey := hostkey.HostKey(h.ssh.Host(), h.ssh.Port())
	info := hostkey.InfoFor(hostKey, otherKey.PublicKey())
	if _, err := db.ExecContext(context.Background(),
		`UPDATE known_hosts SET algorithm = ?, public_key = ?, fingerprint_sha256 = ? WHERE host_key = ?`,
		info.Algorithm, info.PublicKey, info.Fingerprint, hostKey,
	); err != nil {
		t.Fatalf("replace pinned key: %v", err)
	}
	resp = h.sess.get(h.url("list") + "?path=.")
	expectError(t, resp, http.StatusConflict, "host_key_mismatch")
	// Mismatch reports the observed and pinned keys but never a pending token.
	var mm struct {
		Error struct {
			Code         string `json:"code"`
			PendingToken string `json:"pending_token"`
			HostKey      *struct {
				FingerprintSHA256 string `json:"fingerprint_sha256"`
				Trusted           bool   `json:"trusted"`
			} `json:"host_key"`
			Expected *struct {
				FingerprintSHA256 string `json:"fingerprint_sha256"`
				Trusted           bool   `json:"trusted"`
			} `json:"expected"`
		} `json:"error"`
	}
	decodeBody(t, resp, &mm)
	if mm.Error.PendingToken != "" || mm.Error.HostKey == nil || mm.Error.Expected == nil {
		t.Errorf("mismatch SFTP error shape unexpected: %s", resp.Body)
	}
	if mm.Error.HostKey != nil && mm.Error.HostKey.FingerprintSHA256 != h.ssh.Fingerprint() {
		t.Errorf("observed fingerprint = %q, want %q", mm.Error.HostKey.FingerprintSHA256, h.ssh.Fingerprint())
	}
	if mm.Error.Expected != nil && mm.Error.Expected.FingerprintSHA256 != info.Fingerprint {
		t.Errorf("expected fingerprint = %q, want %q", mm.Error.Expected.FingerprintSHA256, info.Fingerprint)
	}

	// The mismatch error must not leak the password anywhere in the response.
	if strings.Contains(string(resp.Body), "ssh-pass-123") {
		t.Error("response leaked the host password")
	}
}

func TestSFTPTransferLimits(t *testing.T) {
	h := newSFTPHarness(t, func(cfg *config.Config) {
		cfg.SFTPMaxUploadBytes = 64
		cfg.SFTPMaxDownloadBytes = 64
		cfg.SFTPPreviewMaxBytes = 8
		cfg.SFTPZipMaxFiles = 2
		cfg.SFTPZipMaxBytes = 128
		cfg.SFTPListMaxEntries = 2
	})
	for i := 0; i < 3; i++ {
		h.writeLocal(t, fmt.Sprintf("f%d.txt", i), []byte("0123456789"), 0o644)
	}

	// Oversize upload: rejected while streaming, 413, and neither the target
	// nor a temporary file is left behind.
	big := bytes.Repeat([]byte("a"), 65)
	resp, err := h.request("POST", h.url("upload")+"?path=big.bin", bytes.NewReader(big))
	if err != nil {
		t.Fatalf("oversize upload: %v", err)
	}
	data := readAllResponse(t, resp)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize upload status = %d body=%s", resp.StatusCode, data)
	}
	if code, _, _ := errorInfoFromBody(data); code != "file_too_large" {
		t.Errorf("oversize upload code = %q", code)
	}
	for _, name := range []string{"big.bin"} {
		if _, err := os.Stat(h.local(name)); !os.IsNotExist(err) {
			t.Errorf("oversize upload left %s behind", name)
		}
	}
	for _, e := range mustReadDir(t, h.root) {
		if strings.HasPrefix(e.Name(), ".dunlin-upload-") {
			t.Errorf("oversize upload left temp file %s", e.Name())
		}
	}
	// A declared Content-Length over the limit is rejected before uploading.
	req, _ := http.NewRequest("POST", h.e.baseURL+h.url("upload")+"?path=big2.bin", bytes.NewReader(big))
	req.ContentLength = int64(len(big))
	req.Header.Set("X-CSRF-Token", h.sess.csrf)
	rr, err := h.sess.client.Do(req)
	if err != nil {
		t.Fatalf("declared-length oversize upload: %v", err)
	}
	readAllResponse(t, rr)
	if rr.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("declared-length oversize upload status = %d", rr.StatusCode)
	}

	// Upload exactly at the limit succeeds; a second, larger file is refused.
	resp, err = h.request("POST", h.url("upload")+"?path=edge.bin", bytes.NewReader(bytes.Repeat([]byte("b"), 64)))
	if err != nil {
		t.Fatalf("at-limit upload: %v", err)
	}
	readAllResponse(t, resp)
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("at-limit upload status = %d, want 201", resp.StatusCode)
	}

	// Download over the limit is 413.
	h.writeLocal(t, "large.bin", bytes.Repeat([]byte("c"), 65), 0o644)
	resp, err = h.request("GET", h.url("download")+"?path=large.bin", nil)
	if err != nil {
		t.Fatalf("oversize download: %v", err)
	}
	data = readAllResponse(t, resp)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize download status = %d body=%s", resp.StatusCode, data)
	}

	// Text preview is truncated to PreviewMaxBytes.
	h.writeLocal(t, "text.txt", []byte("abcdefghij"), 0o644)
	jsonResp := h.sess.get(h.url("preview") + "?path=text.txt")
	expectStatus(t, jsonResp, http.StatusOK)
	var pv sftp.Preview
	decodeBody(t, jsonResp, &pv)
	if !pv.Truncated || pv.Text == nil || len(*pv.Text) != 8 {
		t.Errorf("preview limit not applied: truncated=%v text=%v", pv.Truncated, pv.Text)
	}

	// List limit truncates the sorted listing.
	listing := h.list(t, ".")
	if !listing.Truncated || len(listing.Entries) != 2 {
		t.Errorf("list limit not applied: truncated=%v entries=%d", listing.Truncated, len(listing.Entries))
	}

	// Zip file-count limit.
	expectError(t, h.sess.post(h.url("download/zip"), map[string]any{"paths": []string{"f0.txt", "f1.txt", "edge.bin"}}), http.StatusUnprocessableEntity, "too_many_files")

	// Zip total-size limit: 3 files each 100 bytes would exceed 128 only if
	// size accounting includes all; use two 100-byte files under a directory.
	h.writeLocal(t, "z/a.bin", bytes.Repeat([]byte("z"), 200), 0o644)
	expectError(t, h.sess.post(h.url("download/zip"), map[string]any{"paths": []string{"z"}}), http.StatusRequestEntityTooLarge, "file_too_large")

	// A previewable image over the download limit is not previewable inline.
	h.writeLocal(t, "pic.png", bytes.Repeat([]byte("p"), 65), 0o644)
	jsonResp = h.sess.get(h.url("preview") + "?path=pic.png")
	expectStatus(t, jsonResp, http.StatusOK)
	decodeBody(t, jsonResp, &pv)
	if pv.Previewable || pv.Reason != "too_large" {
		t.Errorf("oversize image preview = %+v", pv)
	}
}

func mustReadDir(t *testing.T, dir string) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	return entries
}

// TestSFTPConcurrentLimitAndCancel exercises the non-blocking concurrency
// limiter: a blocked upload holds the only slot, a second request gets a
// retryable 429, and cancelling the first releases the slot and cleans up.
func TestSFTPConcurrentLimitAndCancel(t *testing.T) {
	h := newSFTPHarness(t, func(cfg *config.Config) {
		cfg.SFTPMaxConcurrent = 1
		cfg.SFTPTransferTimeout = 10 * time.Second
	})

	pr, pw := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	uploadDone := make(chan struct{})
	go func() {
		defer close(uploadDone)
		req, _ := http.NewRequestWithContext(ctx, "POST", h.e.baseURL+h.url("upload")+"?path=partial.bin", pr)
		req.Header.Set("X-CSRF-Token", h.sess.csrf)
		resp, err := h.sess.client.Do(req)
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}()
	if _, err := pw.Write(bytes.Repeat([]byte("x"), 1024)); err != nil {
		t.Fatalf("pipe write: %v", err)
	}
	// Wait until the server has acquired the only slot and created its hidden
	// temporary file; writing to the pipe only proves the client sent bytes.
	tempDeadline := time.Now().Add(5 * time.Second)
	for {
		tempSeen := false
		for _, e := range mustReadDir(t, h.root) {
			if strings.HasPrefix(e.Name(), ".dunlin-upload-") {
				tempSeen = true
			}
		}
		if tempSeen {
			break
		}
		if time.Now().After(tempDeadline) {
			t.Fatal("upload did not acquire the slot (no temp file appeared)")
		}
		time.Sleep(10 * time.Millisecond)
	}
	deadline := time.Now().Add(5 * time.Second)
	var status int
	var body []byte
	for {
		req, _ := http.NewRequest("GET", h.e.baseURL+h.url("list")+"?path=.", nil)
		resp, err := h.sess.client.Do(req)
		if err != nil {
			t.Fatalf("list during upload: %v", err)
		}
		body, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		status = resp.StatusCode
		if status == http.StatusTooManyRequests || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status != http.StatusTooManyRequests {
		t.Fatalf("second request status = %d, want 429; body=%s", status, body)
	}
	if code, _, _ := errorInfoFromBody(body); code != "too_many_sftp_requests" {
		t.Errorf("busy code = %q", code)
	}
	cancel()
	_ = pw.Close()
	select {
	case <-uploadDone:
	case <-time.After(10 * time.Second):
		t.Fatal("cancelled upload did not return")
	}
	final := time.Now().Add(15 * time.Second)
	for {
		found := ""
		for _, e := range mustReadDir(t, h.root) {
			if strings.HasPrefix(e.Name(), ".dunlin-upload-") || e.Name() == "partial.bin" {
				found = e.Name()
			}
		}
		if found == "" {
			break
		}
		if time.Now().After(final) {
			t.Fatalf("cancelled upload left file behind: %s", found)
		}
		time.Sleep(50 * time.Millisecond)
	}
	deadline = time.Now().Add(10 * time.Second)
	for {
		req, _ := http.NewRequest("GET", h.e.baseURL+h.url("list")+"?path=.", nil)
		resp, err := h.sess.client.Do(req)
		if err != nil {
			t.Fatalf("list after cancel: %v", err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("slot not released after cancel: status %d", resp.StatusCode)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestSFTPPermissionDenied checks remote permission errors map to 403
// permission_denied for both read and write operations.
func TestSFTPPermissionDenied(t *testing.T) {
	h := newSFTPHarness(t, nil)
	h.writeLocal(t, "secret.txt", []byte("secret"), 0o600)
	if err := os.Chmod(h.local("secret.txt"), 0); err != nil {
		t.Fatalf("chmod 000: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(h.local("secret.txt"), 0o600) })

	resp, err := h.request("GET", h.url("download")+"?path=secret.txt", nil)
	if err != nil {
		t.Fatalf("download unreadable: %v", err)
	}
	data := readAllResponse(t, resp)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("download unreadable status = %d body=%s", resp.StatusCode, data)
	}
	if code, _, _ := errorInfoFromBody(data); code != "permission_denied" {
		t.Errorf("download unreadable code = %q", code)
	}

	// Uploading into a read-only directory is denied as well.
	if err := os.Mkdir(h.local("ro"), 0o500); err != nil {
		t.Fatalf("mkdir ro: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(h.local("ro"), 0o700) })
	resp, err = h.request("POST", h.url("upload")+"?path=ro/new.txt", strings.NewReader("x"))
	if err != nil {
		t.Fatalf("upload into ro dir: %v", err)
	}
	data = readAllResponse(t, resp)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("upload into ro dir status = %d body=%s", resp.StatusCode, data)
	}
	if code, _, _ := errorInfoFromBody(data); code != "permission_denied" {
		t.Errorf("upload into ro dir code = %q", code)
	}
	// Listing an unreadable directory is denied too.
	if err := os.Mkdir(h.local("locked"), 0o000); err != nil {
		t.Fatalf("mkdir locked: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(h.local("locked"), 0o700) })
	expectError(t, h.sess.get(h.url("list")+"?path=locked"), http.StatusForbidden, "permission_denied")
}

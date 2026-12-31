package webui

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// Handler serves a built front-end from an fs.FS and falls back to index.html
// for client-side routes. It is a plain http.Handler: the caller routes only
// non-API, non-/healthz requests to it.
type Handler struct {
	fsys   fs.FS
	files  http.Handler
	notice string
}

// Options configures a Handler.
type Options struct {
	// Notice, when non-empty, is inserted as an HTML comment into index.html
	// responses (after any doctype). It distinguishes a placeholder build for
	// tests and diagnostics without changing the page's structure. The notice
	// is HTML-escaped and cannot inject markup.
	Notice string
}

// New builds a Handler for the given front-end bundle. The bundle must contain
// a root index.html; an invalid bundle returns an error so the caller can
// still start and surface the problem.
func New(fsys fs.FS, opts Options) (*Handler, error) {
	if fsys == nil {
		return nil, fmt.Errorf("webui: nil filesystem")
	}
	if !HasIndex(fsys) {
		return nil, fmt.Errorf("webui: front-end bundle has no root index.html")
	}
	return &Handler{
		fsys:   fsys,
		files:  http.FileServer(http.FS(fsys)),
		notice: opts.Notice,
	}, nil
}

// Cache-Control values for static files. Vite emits content-hashed names under
// assets/, so those are immutable. Stable names (theme-init.js, mark.svg) must
// revalidate so a new release takes effect on the next load. Fonts are short
// caches. index.html and the SPA fallback are always no-store.
const (
	cacheImmutable  = "public, max-age=31536000, immutable"
	cacheShort      = "public, max-age=86400"
	cacheRevalidate = "no-cache"
	cacheNoStore    = "no-store"
)

// cacheControlFor returns the Cache-Control header for a static file path.
func cacheControlFor(name string) string {
	switch {
	case strings.HasPrefix(name, "assets/"):
		return cacheImmutable
	case strings.HasPrefix(name, "fonts/"):
		return cacheShort
	default:
		return cacheRevalidate
	}
}

// ServeHTTP implements the SPA contract:
//   - GET/HEAD / and unknown non-asset paths -> index.html (200, text/html)
//   - existing static files -> file with its Content-Type and cache policy
//   - missing asset-like paths (assets/, fonts/, any extension) -> 404
//   - directories -> 404 (never a listing)
//   - other methods -> 405 JSON
//
// Path traversal is prevented by cleaning the path and rejecting any ".."
// segment; the fs.FS is read-only.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only GET and HEAD are supported.")
		return
	}

	name, ok := safePath(r.URL.Path)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "The requested resource was not found.")
		return
	}
	if name == "" || name == "index.html" {
		h.serveIndex(w, r)
		return
	}
	// A trailing slash names a directory, never a file: an asset-style
	// directory request (e.g. /assets/app.js/) is a 404, not the file.
	if strings.HasSuffix(r.URL.Path, "/") && isAssetPath(name) {
		writeJSONError(w, http.StatusNotFound, "not_found", "The requested resource was not found.")
		return
	}

	info, err := fs.Stat(h.fsys, name)
	switch {
	case err == nil && info.IsDir():
		// No directory listings; a directory is not a front-end route.
		writeJSONError(w, http.StatusNotFound, "not_found", "The requested resource was not found.")
		return
	case err == nil:
		h.serveStatic(w, r, name, cacheControlFor(name))
		return
	case !errors.Is(err, fs.ErrNotExist):
		writeJSONError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred.")
		return
	}

	// Missing path. Asset-like paths must 404: returning index.html for a
	// broken script or stylesheet would surface as a confusing MIME error.
	if isAssetPath(name) {
		writeJSONError(w, http.StatusNotFound, "not_found", "The requested resource was not found.")
		return
	}
	h.serveIndex(w, r)
}

// isAssetPath reports whether a path belongs to the static asset namespace.
func isAssetPath(name string) bool {
	if strings.HasPrefix(name, "assets/") || strings.HasPrefix(name, "fonts/") {
		return true
	}
	return path.Ext(name) != ""
}

// safePath cleans the URL path into a slash-separated fs.FS name and rejects
// anything that could escape the bundle. An empty result means the root.
func safePath(raw string) (string, bool) {
	if raw == "" {
		return "", true
	}
	if strings.ContainsRune(raw, '\x00') || strings.Contains(raw, "\\") {
		return "", false
	}
	for _, seg := range strings.Split(raw, "/") {
		// Reject parent segments and dotfiles outright. Dotfiles such as
		// the .gitkeep marker must not be served; "." is normalised away.
		if seg == ".." || (strings.HasPrefix(seg, ".") && seg != ".") {
			return "", false
		}
	}
	cleaned := path.Clean("/" + raw)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "." || cleaned == "" {
		return "", true
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false
	}
	return cleaned, true
}

// serveIndex writes index.html with no-store so a deployment picks up a new
// shell immediately.
func (h *Handler) serveIndex(w http.ResponseWriter, r *http.Request) {
	data, err := fs.ReadFile(h.fsys, "index.html")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred.")
		return
	}
	if h.notice != "" {
		data = injectNotice(data, h.notice)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", cacheNoStore)
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

// serveStatic serves one regular file. It rewrites the request path to the
// cleaned name so http.FileServer serves exactly that file and never redirects
// or lists directories.
func (h *Handler) serveStatic(w http.ResponseWriter, r *http.Request, name, cache string) {
	req := r.Clone(r.Context())
	req.URL.Path = "/" + name
	req.URL.RawPath = ""
	// Overwrite the middleware's global no-store with the static policy.
	w.Header().Set("Cache-Control", cache)
	h.files.ServeHTTP(w, req)
}

// injectNotice prepends an HTML comment to the document, right after a leading
// doctype if present.
func injectNotice(doc []byte, notice string) []byte {
	safe := strings.ReplaceAll(html.EscapeString(notice), "--", "- -")
	comment := []byte("<!-- " + safe + " -->\n")
	trimmed := bytes.TrimSpace(doc)
	if strings.HasPrefix(strings.ToLower(string(trimmed)), "<!doctype") {
		if idx := bytes.IndexByte(trimmed, '>'); idx >= 0 {
			var b bytes.Buffer
			b.Write(trimmed[:idx+1])
			b.WriteByte('\n')
			b.Write(comment)
			b.Write(trimmed[idx+1:])
			return b.Bytes()
		}
	}
	return append(comment, trimmed...)
}

// writeJSONError writes the API error envelope for handler-level failures. The
// HTML layer (httpapi) has the same shape; keeping it local avoids a dependency
// cycle and lets this package be tested standalone.
func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "{\"error\":{\"code\":%q,\"message\":%q}}\n", code, message)
}

// init registers the web MIME types explicitly so Content-Type does not depend
// on the runtime image's /etc/mime.types (the Alpine runtime image is minimal
// and may lack font/woff2 etc.).
func init() {
	for ext, typ := range map[string]string{
		".js":    "text/javascript; charset=utf-8",
		".mjs":   "text/javascript; charset=utf-8",
		".css":   "text/css; charset=utf-8",
		".html":  "text/html; charset=utf-8",
		".svg":   "image/svg+xml",
		".json":  "application/json",
		".map":   "application/json",
		".woff2": "font/woff2",
		".woff":  "font/woff",
		".txt":   "text/plain; charset=utf-8",
	} {
		_ = mime.AddExtensionType(ext, typ)
	}
}

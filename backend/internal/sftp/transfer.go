package sftp

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"sort"
	"strconv"
	"time"
	"unicode/utf8"

	pkgsftp "github.com/pkg/sftp"
	"github.com/teemosun/dunlin/backend/internal/audit"
)

// cleanupTimeout bounds the re-dialed cleanup of a temporary upload file
// after the original connection was aborted by cancellation/timeout.
const cleanupTimeout = 15 * time.Second

// streamBufferBytes is the fixed buffer used by all copy loops.
const streamBufferBytes = 32 * 1024

func (s *Service) transferCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return s.withTimeout(ctx, s.limits.TransferTimeout)
}

// isUnsupported reports whether the remote server rejected an SFTP extension
// request (used to fall back from posix-rename to remove+rename).
func isUnsupported(err error) bool {
	var statusErr *pkgsftp.StatusError
	if errors.As(err, &statusErr) {
		return statusErr.FxCode() == pkgsftp.ErrSSHFxOpUnsupported
	}
	return errors.Is(err, pkgsftp.ErrSSHFxOpUnsupported)
}

// cleanupTemp removes a temporary upload file. When the request context is
// still alive the existing SFTP connection is reused. After cancellation or a
// timeout the original connection has been closed to unblock I/O, so a fresh
// short-lived connection is opened just for the cleanup.
func (s *Service) cleanupTemp(hostID int64, c *conn, temp string, ctx context.Context) {
	if ctx.Err() == nil {
		if err := c.sf.Remove(temp); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.logger.Warn("remove temporary upload file failed", "host_id", hostID, "error", err)
		}
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	cc, _, err := s.open(cleanupCtx, hostID)
	if err != nil {
		s.logger.Warn("reconnect for upload cleanup failed", "host_id", hostID, "error", err)
		return
	}
	defer cc.close()
	if err := cc.sf.Remove(temp); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.logger.Warn("remove temporary upload file after cancel failed", "host_id", hostID, "error", err)
	}
}

// Upload writes one file. The request body is streamed to a hidden temporary
// file in the target directory, then renamed into place. Nothing is buffered
// in memory beyond streamBufferBytes. With overwrite=false an existing target
// is rejected with file_exists; with overwrite=true the rename replaces it
// (posix-rename when available, otherwise remove+rename).
//
// Cancelling the request removes the temporary file and never leaves a
// partially uploaded target.
func (s *Service) Upload(
	ctx context.Context, hostID int64, rawPath string, overwrite bool, sizeHint int64, body io.Reader, actor Actor,
) (UploadResult, error) {
	if sizeHint > s.limits.MaxUploadBytes {
		return UploadResult{}, newError(CodeFileTooLarge, "The uploaded file exceeds the configured size limit.")
	}
	release, err := s.acquire()
	if err != nil {
		return UploadResult{}, err
	}
	defer release()
	ctx, cancel := s.transferCtx(ctx)
	defer cancel()

	c, home, err := s.open(ctx, hostID)
	if err != nil {
		return UploadResult{}, err
	}
	defer c.close()

	abs, err := cleanRemotePath(home, rawPath)
	if err != nil {
		return UploadResult{}, err
	}
	if baseName(abs) == "" {
		return UploadResult{}, newError(CodeValidation, "A file path is required.")
	}
	parent := parentRemote(abs)
	pfi, err := c.sf.Stat(parent)
	if err != nil {
		return UploadResult{}, mapRemoteError(err)
	}
	if !pfi.IsDir() {
		return UploadResult{}, newError(CodeNotDirectory, "The parent path is not a directory.")
	}
	existed := false
	if tfi, err := c.sf.Lstat(abs); err == nil {
		if tfi.IsDir() {
			return UploadResult{}, newError(CodeIsDirectory, "The target is a directory.")
		}
		if !overwrite {
			return UploadResult{}, newError(CodeFileExists, "A file with that name already exists.")
		}
		existed = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return UploadResult{}, mapRemoteError(err)
	}

	temp, err := tempRemoteName(parent)
	if err != nil {
		return UploadResult{}, newError(CodeInternal, "Could not create a temporary file name.")
	}
	f, err := c.sf.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return UploadResult{}, mapRemoteError(err)
	}
	// Limit the stream to max+1 bytes so an oversized body is detected without
	// ever writing more than one byte past the limit.
	buf := make([]byte, streamBufferBytes)
	written, copyErr := io.CopyBuffer(f, io.LimitReader(body, s.limits.MaxUploadBytes+1), buf)
	closeErr := f.Close()

	fail := func(cause error) (UploadResult, error) {
		s.cleanupTemp(hostID, c, temp, ctx)
		if ctx.Err() != nil && cause == nil {
			return UploadResult{}, newError(CodeTransferTimeout, "The upload was cancelled or timed out.")
		}
		return UploadResult{}, cause
	}
	if copyErr != nil {
		if ctx.Err() != nil {
			return fail(nil)
		}
		return fail(newError(CodeValidation, "The upload body could not be read."))
	}
	if closeErr != nil {
		return fail(mapRemoteError(closeErr))
	}
	if written > s.limits.MaxUploadBytes {
		return fail(newError(CodeFileTooLarge, "The uploaded file exceeds the configured size limit."))
	}
	if ctx.Err() != nil {
		return fail(nil)
	}

	// Move the temporary file into place. Replacing an existing file needs
	// the server's atomic posix-rename extension; without it we refuse rather
	// than delete the old file before the new one is safely in place.
	if existed {
		if _, ok := c.sf.HasExtension("posix-rename@openssh.com"); !ok {
			s.cleanupTemp(hostID, c, temp, ctx)
			return UploadResult{}, newError(CodeNotSupported,
				"The remote server does not support atomic overwrite; delete the existing file first.")
		}
		err = c.sf.PosixRename(temp, abs)
		if err != nil && isUnsupported(err) {
			s.cleanupTemp(hostID, c, temp, ctx)
			return UploadResult{}, newError(CodeNotSupported,
				"The remote server does not support atomic overwrite; delete the existing file first.")
		}
	} else {
		err = c.sf.Rename(temp, abs)
	}
	if err != nil {
		s.cleanupTemp(hostID, c, temp, ctx)
		return UploadResult{}, mapRemoteError(err)
	}
	fi, err := c.sf.Stat(abs)
	if err != nil {
		return UploadResult{}, mapRemoteError(err)
	}
	entry := statEntry(c.sf, abs, fi)
	entry.Name = baseName(abs)
	entry.Type = TypeFile
	result := UploadResult{Path: abs, Entry: entry, Overwritten: existed}
	s.recordAudit(ctx, actor, audit.ActionSFTPUpload, idString(hostID), map[string]any{
		"host_id": hostID, "host_name": s.hostName(ctx, hostID),
		"path": abs, "size": written, "overwritten": existed,
	})
	return result, nil
}

// parseRange parses a single byte range. It returns start, end (inclusive),
// and ok=false when the header should be ignored. Malformed or unsatisfiable
// ranges return an error with HTTP 416.
func parseRange(header string, size int64) (start, end int64, ok bool, err error) {
	if header == "" {
		return 0, 0, false, nil
	}
	const prefix = "bytes="
	if len(header) < len(prefix) || header[:len(prefix)] != prefix {
		return 0, 0, false, errInvalidRange
	}
	spec := header[len(prefix):]
	if spec == "" || stringsContains(spec, ",") {
		// Multiple ranges are not supported; treat as an invalid single range.
		return 0, 0, false, errInvalidRange
	}
	dash := -1
	for i := 0; i < len(spec); i++ {
		if spec[i] == '-' {
			dash = i
			break
		}
	}
	if dash < 0 {
		return 0, 0, false, errInvalidRange
	}
	left, right := spec[:dash], spec[dash+1:]
	if left == "" {
		// Suffix range: the last N bytes.
		n, perr := strconv.ParseInt(right, 10, 64)
		if perr != nil || n <= 0 {
			return 0, 0, false, errInvalidRange
		}
		if size == 0 {
			return 0, 0, false, errInvalidRange
		}
		if n > size {
			n = size
		}
		return size - n, size - 1, true, nil
	}
	start, perr := strconv.ParseInt(left, 10, 64)
	if perr != nil || start < 0 {
		return 0, 0, false, errInvalidRange
	}
	if start >= size {
		return 0, 0, false, errInvalidRange
	}
	if right == "" {
		return start, size - 1, true, nil
	}
	end, perr = strconv.ParseInt(right, 10, 64)
	if perr != nil || end < start {
		return 0, 0, false, errInvalidRange
	}
	if end >= size {
		end = size - 1
	}
	return start, end, true, nil
}

// errInvalidRange is an internal sentinel; requests turn it into CodeInvalidRange.
var errInvalidRange = errors.New("invalid byte range")

func stringsContains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// contentDisposition builds a safe Content-Disposition value. mime.FormatMediaType
// percent-encodes CR/LF and quotes/backslashes, so a hostile remote file name
// cannot inject header parameters or lines.
func contentDisposition(kind, name string) string {
	if v := mime.FormatMediaType(kind, map[string]string{"filename": name}); v != "" {
		return v
	}
	return kind
}

// Download streams one file, optionally a single byte range. The whole file
// is never buffered. Range support is what makes interrupted downloads
// resumable; multi-range requests are rejected. If-Range is honoured only for
// the ETag returned by this endpoint.
func (s *Service) Download(
	ctx context.Context, hostID int64, rawPath, rangeHeader, ifRange string, w http.ResponseWriter, head bool,
) error {
	release, err := s.acquire()
	if err != nil {
		return err
	}
	defer release()
	ctx, cancel := s.transferCtx(ctx)
	defer cancel()

	c, home, err := s.open(ctx, hostID)
	if err != nil {
		return err
	}
	defer c.close()

	abs, err := cleanRemotePath(home, rawPath)
	if err != nil {
		return err
	}
	name := baseName(abs)
	if name == "" {
		return newError(CodeIsDirectory, "The path is a directory; use the zip download for directories.")
	}
	fi, err := c.sf.Stat(abs)
	if err != nil {
		return mapRemoteError(err)
	}
	if fi.IsDir() {
		return newError(CodeIsDirectory, "The path is a directory; use the zip download for directories.")
	}
	if fi.Size() > s.limits.MaxDownloadBytes {
		return newError(CodeFileTooLarge, "The file exceeds the configured download size limit.")
	}
	size := fi.Size()
	mod := fi.ModTime().UTC().Truncate(time.Second)
	etag := fmt.Sprintf(`"%x-%x"`, size, mod.Unix())
	start, end, partial := int64(0), size-1, false
	if rangeHeader != "" && (ifRange == "" || ifRange == etag) {
		rs, re, ok, perr := parseRange(rangeHeader, size)
		if perr != nil {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", size))
			return newError(CodeInvalidRange, "The requested byte range is not satisfiable.")
		}
		if ok {
			start, end, partial = rs, re, true
		}
	}
	length := end - start + 1
	if length < 0 {
		length = 0
	}

	// Open and position the file before committing headers so that common
	// failures (deleted between stat and open, permission denied, seek error)
	// still produce a clean JSON error instead of a truncated 200 response.
	var f *pkgsftp.File
	if !head && length > 0 {
		f, err = c.sf.Open(abs)
		if err != nil {
			return mapRemoteError(err)
		}
		defer f.Close()
		if start > 0 {
			if _, err := f.Seek(start, io.SeekStart); err != nil {
				return mapRemoteError(err)
			}
		}
	}

	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", contentDisposition("attachment", name))
	h.Set("Accept-Ranges", "bytes")
	h.Set("ETag", etag)
	h.Set("Last-Modified", mod.Format(http.TimeFormat))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Length", strconv.FormatInt(length, 10))
	status := http.StatusOK
	if partial {
		status = http.StatusPartialContent
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, size))
	}
	w.WriteHeader(status)
	if head || length == 0 {
		return nil
	}
	if _, err := io.CopyN(w, f, length); err != nil {
		return mapRemoteError(err)
	}
	return nil
}

// zipEntry describes one archive member collected before streaming starts.
type zipEntry struct {
	name      string
	path      string
	mode      os.FileMode
	size      int64
	modified  time.Time
	isSymlink bool
	link      string
}

// DownloadZip streams a zip archive containing the selected files and
// directories (directories recursively). Structurally it cannot be resumed:
// the archive is produced on the fly and has no Content-Length. No temporary
// file is created on the server and no archive bytes are held in memory.
func (s *Service) DownloadZip(ctx context.Context, hostID int64, rawPaths []string, w http.ResponseWriter, head bool) error {
	if len(rawPaths) == 0 {
		return newError(CodeValidation, "At least one path is required.")
	}
	release, err := s.acquire()
	if err != nil {
		return err
	}
	defer release()
	ctx, cancel := s.transferCtx(ctx)
	defer cancel()

	c, home, err := s.open(ctx, hostID)
	if err != nil {
		return err
	}
	defer c.close()

	// Resolve and de-duplicate the top-level selection.
	var roots []string
	seen := make(map[string]struct{}, len(rawPaths))
	for _, raw := range rawPaths {
		abs, err := cleanRemotePath(home, raw)
		if err != nil {
			return err
		}
		if isRootPath(abs) {
			return newError(CodeRefusedPath, "The root directory cannot be downloaded as a zip.")
		}
		if _, dup := seen[abs]; dup {
			continue
		}
		seen[abs] = struct{}{}
		roots = append(roots, abs)
	}
	for i, a := range roots {
		for j, b := range roots {
			if i != j && withinPath(b, a) {
				return newError(CodeValidation, "The selection must not contain a path and one of its descendants.")
			}
		}
	}
	if len(roots) > s.limits.ZipMaxFiles {
		return newError(CodeTooManyFiles, "Too many files were selected for one archive.")
	}

	var entries []zipEntry
	var totalBytes int64
	names := make(map[string]struct{})
	var walk func(p, name string, fi os.FileInfo, depth int) error
	walk = func(p, name string, fi os.FileInfo, depth int) error {
		if depth > maxCopyDepth {
			return newError(CodeRemoteFailure, "The directory tree is too deep to archive.")
		}
		if len(entries) >= s.limits.ZipMaxFiles {
			return errZipTooMany
		}
		// Only the final path component is a remote name; entry names may
		// contain "/" as their relative directory separator.
		if name == "" || !safeName(baseName(p)) {
			return errZipUnsafe
		}
		for _, part := range splitZipName(name) {
			if part == "" || part == "." || part == ".." {
				return errZipUnsafe
			}
		}
		if _, dup := names[name]; dup {
			return newError(CodeValidation, "The selected paths produce duplicate archive entries.")
		}
		switch {
		case fi.Mode()&os.ModeSymlink != 0:
			target, err := c.sf.ReadLink(p)
			if err != nil {
				return mapRemoteError(err)
			}
			names[name] = struct{}{}
			entries = append(entries, zipEntry{
				name: name, path: p, mode: fi.Mode(), size: int64(len(target)),
				modified: fi.ModTime(), isSymlink: true, link: target,
			})
			totalBytes += int64(len(target))
		case fi.IsDir():
			names[name] = struct{}{}
			entries = append(entries, zipEntry{
				name: name + "/", path: p, mode: fi.Mode() | os.ModeDir,
				modified: fi.ModTime(),
			})
			infos, err := c.sf.ReadDir(p)
			if err != nil {
				return mapRemoteError(err)
			}
			sort.Slice(infos, func(i, j int) bool { return infos[i].Name() < infos[j].Name() })
			for _, child := range infos {
				cn := child.Name()
				if cn == "." || cn == ".." {
					continue
				}
				if !safeName(cn) {
					return errZipUnsafe
				}
				if err := walk(path.Join(p, cn), name+"/"+cn, child, depth+1); err != nil {
					return err
				}
			}
		case fi.Mode().IsRegular():
			if fi.Size() > s.limits.ZipMaxBytes-totalBytes {
				return errZipTooLarge
			}
			totalBytes += fi.Size()
			names[name] = struct{}{}
			entries = append(entries, zipEntry{
				name: name, path: p, mode: fi.Mode(), size: fi.Size(), modified: fi.ModTime(),
			})
		default:
			// Devices, sockets and FIFOs are not archived.
		}
		if totalBytes > s.limits.ZipMaxBytes {
			return errZipTooLarge
		}
		return nil
	}
	for _, root := range roots {
		fi, err := c.sf.Lstat(root)
		if err != nil {
			return mapRemoteError(err)
		}
		top := baseName(root)
		entryName, err := zipEntryName("", top)
		if err != nil {
			return err
		}
		if err := walk(root, entryName, fi, 0); err != nil {
			return remapTransfer(err)
		}
	}

	fileName := "dunlin-files.zip"
	if len(roots) == 1 {
		fileName = baseName(roots[0]) + ".zip"
	}
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", contentDisposition("attachment", fileName))
	h.Set("Accept-Ranges", "none")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Dunlin-Zip-Files", strconv.Itoa(len(entries)))
	h.Set("X-Dunlin-Zip-Bytes", strconv.FormatInt(totalBytes, 10))
	w.WriteHeader(http.StatusOK)
	if head {
		return nil
	}
	// Commit the headers immediately so the response is sent chunked (there
	// is no archive length upfront) and the browser can start receiving data.
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}

	zw := zip.NewWriter(w)
	buf := make([]byte, streamBufferBytes)
	for _, e := range entries {
		fh := &zip.FileHeader{Name: e.name, Modified: e.modified}
		if e.isSymlink {
			fh.Method = zip.Store
			fh.SetMode(e.mode)
			w2, err := zw.CreateHeader(fh)
			if err != nil {
				_ = zw.Close()
				return mapRemoteError(err)
			}
			if _, err := w2.Write([]byte(e.link)); err != nil {
				_ = zw.Close()
				return mapRemoteError(err)
			}
			continue
		}
		if e.mode.IsDir() {
			fh.Method = zip.Store
			fh.SetMode(e.mode | os.ModeDir)
			if _, err := zw.CreateHeader(fh); err != nil {
				_ = zw.Close()
				return mapRemoteError(err)
			}
			continue
		}
		fh.Method = zip.Deflate
		fh.SetMode(e.mode)
		w2, err := zw.CreateHeader(fh)
		if err != nil {
			_ = zw.Close()
			return mapRemoteError(err)
		}
		f, err := c.sf.Open(e.path)
		if err != nil {
			_ = zw.Close()
			return mapRemoteError(err)
		}
		// Copy at most the scanned size so a file that grew mid-scan cannot
		// make the archive exceed the reported limits.
		_, copyErr := io.CopyBuffer(w2, io.LimitReader(f, e.size), buf)
		closeErr := f.Close()
		if copyErr != nil {
			_ = zw.Close()
			return mapRemoteError(copyErr)
		}
		if closeErr != nil {
			_ = zw.Close()
			return mapRemoteError(closeErr)
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return nil
}

func splitZipName(name string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(name); i++ {
		if name[i] == '/' {
			parts = append(parts, name[start:i])
			start = i + 1
		}
	}
	parts = append(parts, name[start:])
	return parts
}

// previewContentTypes maps safe raster image extensions to their MIME type.
// SVG is deliberately absent: it is active content and is only shown as text.
var previewImageTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".bmp":  "image/bmp",
	".ico":  "image/x-icon",
	".avif": "image/avif",
}

// previewTextTypes are extensions that are known to be textual. HTML, SVG and
// XML are in this list but are always returned as text/plain (or as a JSON
// string), never with their active MIME type.
var previewTextTypes = map[string]bool{
	".txt": true, ".md": true, ".markdown": true, ".log": true, ".csv": true, ".tsv": true,
	".json": true, ".yaml": true, ".yml": true, ".toml": true, ".ini": true, ".conf": true,
	".cfg": true, ".xml": true, ".html": true, ".htm": true, ".xhtml": true, ".svg": true,
	".css": true, ".js": true, ".mjs": true, ".cjs": true, ".jsx": true, ".ts": true, ".tsx": true,
	".sh": true, ".bash": true, ".zsh": true, ".fish": true, ".py": true, ".go": true, ".rs": true,
	".c": true, ".h": true, ".cc": true, ".cpp": true, ".hpp": true, ".java": true, ".kt": true,
	".rb": true, ".php": true, ".pl": true, ".sql": true, ".env": true, ".properties": true,
	".dockerfile": true, ".makefile": true, ".gitignore": true, ".diff": true, ".patch": true,
}

// detectPreviewKind classifies a file by extension. An empty kind means the
// extension is unknown and the content must be sniffed.
func detectPreviewKind(name string) string {
	ext := lowerExt(name)
	if _, ok := previewImageTypes[ext]; ok {
		return PreviewImage
	}
	if ext == ".pdf" {
		return PreviewPDF
	}
	if previewTextTypes[ext] {
		return PreviewText
	}
	return ""
}

func lowerExt(name string) string {
	for i := len(name) - 1; i >= 0; i-- {
		switch name[i] {
		case '/':
			return ""
		case '.':
			ext := name[i:]
			b := make([]byte, len(ext))
			for j := 0; j < len(ext); j++ {
				c := ext[j]
				if c >= 'A' && c <= 'Z' {
					c += 'a' - 'A'
				}
				b[j] = c
			}
			return string(b)
		}
	}
	return ""
}

// Preview returns a manifest for one file. Text content (bounded by
// DUNLIN_SFTP_PREVIEW_MAX_BYTES, possibly truncated) is returned inline as a
// JSON string. Images and PDF are described by a content URL served by
// PreviewContent. Binary/unknown content returns previewable=false.
func (s *Service) Preview(ctx context.Context, hostID int64, rawPath string) (Preview, error) {
	release, err := s.acquire()
	if err != nil {
		return Preview{}, err
	}
	defer release()
	ctx, cancel := s.withTimeout(ctx, s.limits.OpTimeout)
	defer cancel()

	c, home, err := s.open(ctx, hostID)
	if err != nil {
		return Preview{}, err
	}
	defer c.close()

	abs, err := cleanRemotePath(home, rawPath)
	if err != nil {
		return Preview{}, err
	}
	fi, err := c.sf.Stat(abs)
	if err != nil {
		return Preview{}, mapRemoteError(err)
	}
	if fi.IsDir() {
		return Preview{}, newError(CodeIsDirectory, "The path is a directory.")
	}
	name := baseName(abs)
	kind := detectPreviewKind(name)
	preview := Preview{
		Path:       abs,
		Name:       name,
		Type:       TypeFile,
		Kind:       kind,
		MIME:       "application/octet-stream",
		Size:       fi.Size(),
		ModifiedAt: fi.ModTime().UTC(),
	}
	query := "path=" + queryEscape(abs)
	if kind == PreviewImage {
		preview.MIME = previewImageTypes[lowerExt(name)]
		if fi.Size() > s.limits.MaxDownloadBytes {
			preview.Kind = PreviewImage
			preview.Previewable = false
			preview.Reason = "too_large"
			return preview, nil
		}
		preview.Previewable = true
		preview.ContentURL = previewContentBasePath(hostID) + "/preview/content?" + query
		return preview, nil
	}
	if kind == PreviewPDF {
		preview.MIME = "application/pdf"
		if fi.Size() > s.limits.MaxDownloadBytes {
			preview.Previewable = false
			preview.Reason = "too_large"
			return preview, nil
		}
		preview.Previewable = true
		preview.ContentURL = previewContentBasePath(hostID) + "/preview/content?" + query
		return preview, nil
	}
	// Text or unknown: read at most PreviewMaxBytes+1 bytes to sniff/truncate.
	f, err := c.sf.Open(abs)
	if err != nil {
		return Preview{}, mapRemoteError(err)
	}
	data, readErr := io.ReadAll(io.LimitReader(f, s.limits.PreviewMaxBytes+1))
	closeErr := f.Close()
	if readErr != nil {
		return Preview{}, mapRemoteError(readErr)
	}
	if closeErr != nil {
		return Preview{}, mapRemoteError(closeErr)
	}
	truncated := int64(len(data)) > s.limits.PreviewMaxBytes
	if truncated {
		data = data[:s.limits.PreviewMaxBytes]
	}
	sniffed := kind
	if sniffed == "" {
		if isTextData(data) {
			sniffed = PreviewText
		} else {
			sniffed = PreviewBinary
		}
		preview.Kind = sniffed
	}
	switch sniffed {
	case PreviewText:
		if !isTextData(data) {
			preview.Kind = PreviewBinary
			preview.Previewable = false
			preview.MIME = "application/octet-stream"
			preview.Reason = "not_text"
			return preview, nil
		}
		if truncated {
			data = trimUTF8Suffix(data)
		}
		preview.Kind = PreviewText
		preview.MIME = "text/plain; charset=utf-8"
		preview.Previewable = true
		preview.Truncated = truncated
		text := string(data)
		preview.Text = &text
		return preview, nil
	default:
		preview.Kind = PreviewBinary
		preview.Previewable = false
		preview.MIME = "application/octet-stream"
		preview.Reason = "binary"
		return preview, nil
	}
}

func isTextData(data []byte) bool {
	for _, b := range data {
		if b == 0 {
			return false
		}
	}
	// Allow a trailing partial UTF-8 rune caused by the read limit.
	return validUTF8Prefix(data)
}

func validUTF8Prefix(data []byte) bool {
	// Trim an incomplete trailing rune (up to 3 bytes) before checking.
	for i := 0; i < 4 && len(data) > 0; i++ {
		if utf8.Valid(data) {
			return true
		}
		data = data[:len(data)-1]
	}
	return utf8.Valid(data)
}

// PreviewContent streams the raw bytes of a previewable image or PDF with a
// sandboxed CSP and nosniff. It refuses every other kind of file, so HTML,
// SVG and scripts are never served as executable same-origin documents.
func (s *Service) PreviewContent(ctx context.Context, hostID int64, rawPath string, w http.ResponseWriter, head bool) error {
	release, err := s.acquire()
	if err != nil {
		return err
	}
	defer release()
	ctx, cancel := s.transferCtx(ctx)
	defer cancel()

	c, home, err := s.open(ctx, hostID)
	if err != nil {
		return err
	}
	defer c.close()

	abs, err := cleanRemotePath(home, rawPath)
	if err != nil {
		return err
	}
	name := baseName(abs)
	kind := detectPreviewKind(name)
	var mimeType string
	switch kind {
	case PreviewImage:
		mimeType = previewImageTypes[lowerExt(name)]
	case PreviewPDF:
		mimeType = "application/pdf"
	default:
		return newError(CodeNotPreviewable, "This file type cannot be shown inline; download it instead.")
	}
	fi, err := c.sf.Stat(abs)
	if err != nil {
		return mapRemoteError(err)
	}
	if fi.IsDir() {
		return newError(CodeIsDirectory, "The path is a directory.")
	}
	if fi.Size() > s.limits.MaxDownloadBytes {
		return newError(CodeFileTooLarge, "The file exceeds the inline preview size limit.")
	}
	var f *pkgsftp.File
	if !head && fi.Size() > 0 {
		f, err = c.sf.Open(abs)
		if err != nil {
			return mapRemoteError(err)
		}
		defer f.Close()
	}
	h := w.Header()
	h.Set("Content-Type", mimeType)
	h.Set("Content-Disposition", contentDisposition("inline", name))
	h.Set("Content-Length", strconv.FormatInt(fi.Size(), 10))
	h.Set("X-Content-Type-Options", "nosniff")
	// User content must never run as a same-origin page. The sandbox CSP
	// blocks scripts and privileges even if a browser ignores nosniff.
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Accept-Ranges", "none")
	w.WriteHeader(http.StatusOK)
	if head || fi.Size() == 0 {
		return nil
	}
	buf := make([]byte, streamBufferBytes)
	if _, err := io.CopyBuffer(w, io.LimitReader(f, fi.Size()), buf); err != nil {
		return mapRemoteError(err)
	}
	return nil
}

// URL helpers. The service returns relative content URLs so responses do not
// embed a deployment origin.
func previewContentBasePath(hostID int64) string {
	return "/api/v1/sftp/hosts/" + strconv.FormatInt(hostID, 10)
}

func queryEscape(s string) string {
	// Percent-encode everything except unreserved characters and '/'.
	const hex = "0123456789ABCDEF"
	var b []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' || c == '/' {
			b = append(b, c)
			continue
		}
		b = append(b, '%', hex[c>>4], hex[c&0x0F])
	}
	return string(b)
}

// remapTransfer maps internal sentinels to stable domain errors.
func remapTransfer(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errZipTooLarge):
		return newError(CodeFileTooLarge, "The archive would exceed the configured total size limit.")
	case errors.Is(err, errZipTooMany):
		return newError(CodeTooManyFiles, "The archive would contain too many files.")
	case errors.Is(err, errZipUnsafe):
		return newError(CodeRefusedPath, "A selected path cannot be stored safely in the archive.")
	case errors.Is(err, errUploadTooLarge):
		return newError(CodeFileTooLarge, "The uploaded file exceeds the configured size limit.")
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return mapRemoteError(err)
}

// transfer sentinels used by upload and zip.
var (
	errUploadTooLarge = errors.New("upload too large")
	errZipTooLarge    = errors.New("zip too large")
	errZipTooMany     = errors.New("zip too many")
	errZipUnsafe      = errors.New("zip unsafe")
)

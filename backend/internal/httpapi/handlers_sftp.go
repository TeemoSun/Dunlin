package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/teemosun/dunlin/backend/internal/auth"
	"github.com/teemosun/dunlin/backend/internal/sftp"
)

// sftpActor derives the audit actor for SFTP file operations.
func sftpActor(p *auth.Principal, meta auth.Meta) sftp.Actor {
	return sftp.Actor{
		UserID:    p.User.ID,
		Username:  p.User.Username,
		IP:        meta.IP,
		UserAgent: meta.UserAgent,
		RequestID: meta.RequestID,
	}
}

// sftpHostID extracts the {host} path segment. Invalid ids become 0, which the
// host service treats as "not found".
func sftpHostID(r *http.Request) int64 {
	id, err := strconv.ParseInt(r.PathValue("host"), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

func sftpPathQuery(r *http.Request) string { return r.URL.Query().Get("path") }

// writeStreamError writes a JSON error unless the response is already
// streaming. After headers are sent the only safe action is to stop writing;
// the client sees a truncated download/archive (Content-Length mismatch or an
// invalid zip) and retries.
func (s *Server) writeStreamError(w http.ResponseWriter, r *http.Request, err error) {
	if hw, ok := w.(interface{ HeaderWritten() bool }); ok && hw.HeaderWritten() {
		code := "internal_error"
		var se *sftp.Error
		if errors.As(err, &se) {
			code = se.Code
		}
		s.log.Warn("sftp response aborted after headers",
			"request_id", requestIDFrom(r.Context()), "code", code)
		return
	}
	s.writeRequestError(w, r, err)
}

// extendSFTPWriteDeadline pushes the HTTP connection write deadline out to
// cover a streaming download/zip/preview. The production server's short
// default (60s) would otherwise cut large transfers; the SFTP service enforces
// DUNLIN_SFTP_TRANSFER_TIMEOUT itself.
func extendSFTPWriteDeadline(w http.ResponseWriter, d time.Duration) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(d + time.Second))
}

// extendSFTPUploadDeadlines covers a streaming upload. The read deadline is
// what stops a slow or stalled body: it is set slightly past the transfer
// timeout so the handler's own timeout context fires first. The write deadline
// leaves room for the final JSON response after the body is consumed.
func extendSFTPUploadDeadlines(w http.ResponseWriter, d time.Duration) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(d + time.Second))
	_ = rc.SetWriteDeadline(time.Now().Add(d + time.Minute))
}

func (s *Server) handleSFTPList(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	result, err := s.sftp.List(r.Context(), sftpHostID(r), sftpPathQuery(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleSFTPMkdir(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sftp.MkdirInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	entry, err := s.sftp.Mkdir(r.Context(), sftpHostID(r), in, sftpActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) handleSFTPRename(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sftp.RenameInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	entry, err := s.sftp.Rename(r.Context(), sftpHostID(r), in, sftpActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handleSFTPCopy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sftp.CopyInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	entry, err := s.sftp.Copy(r.Context(), sftpHostID(r), in, sftpActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handleSFTPMove(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sftp.MoveInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	entry, err := s.sftp.Move(r.Context(), sftpHostID(r), in, sftpActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handleSFTPDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sftp.DeleteInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	n, err := s.sftp.Delete(r.Context(), sftpHostID(r), in, sftpActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"deleted": n})
}

func (s *Server) handleSFTPChmod(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sftp.ChmodInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	entry, err := s.sftp.Chmod(r.Context(), sftpHostID(r), in, sftpActor(p, s.meta(r)))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

// handleSFTPUpload accepts one raw file body per request. Multi-file and
// folder uploads are driven by the browser: one request per file plus
// /directories calls for the folder structure, which lets the browser report
// per-file progress, cancel individual transfers and retry them independently.
/*
 * Request: POST /api/v1/sftp/hosts/{host}/upload?path=/remote/file[&overwrite=true]
 * Body: raw file bytes (not multipart, not JSON).
 * The body limit is enforced while streaming (DUNLIN_SFTP_MAX_UPLOAD_BYTES);
 * a declared Content-Length above the limit is rejected before connecting.
 */
func (s *Server) handleSFTPUpload(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	overwrite := false
	if raw := r.URL.Query().Get("overwrite"); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			s.writeRequestError(w, r, newAPIError(http.StatusBadRequest, "validation_error", "overwrite must be true or false."))
			return
		}
		overwrite = parsed
	}
	extendSFTPUploadDeadlines(w, s.sftp.TransferTimeout())
	result, err := s.sftp.Upload(
		r.Context(), sftpHostID(r), sftpPathQuery(r), overwrite, r.ContentLength, r.Body, sftpActor(p, s.meta(r)),
	)
	if err != nil {
		s.writeStreamError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) handleSFTPDownload(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	head := r.Method == http.MethodHead
	extendSFTPWriteDeadline(w, s.sftp.TransferTimeout())
	if err := s.sftp.Download(
		r.Context(), sftpHostID(r), sftpPathQuery(r), r.Header.Get("Range"), r.Header.Get("If-Range"), w, head,
	); err != nil {
		s.writeStreamError(w, r, err)
	}
}

type sftpZipInput struct {
	Paths []string `json:"paths"`
}

func (s *Server) handleSFTPDownloadZip(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	var in sftpZipInput
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	head := r.Method == http.MethodHead
	extendSFTPWriteDeadline(w, s.sftp.TransferTimeout())
	if err := s.sftp.DownloadZip(r.Context(), sftpHostID(r), in.Paths, w, head); err != nil {
		s.writeStreamError(w, r, err)
	}
}

func (s *Server) handleSFTPPreview(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	preview, err := s.sftp.Preview(r.Context(), sftpHostID(r), sftpPathQuery(r))
	if err != nil {
		s.writeRequestError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleSFTPPreviewContent(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	head := r.Method == http.MethodHead
	extendSFTPWriteDeadline(w, s.sftp.TransferTimeout())
	if err := s.sftp.PreviewContent(r.Context(), sftpHostID(r), sftpPathQuery(r), w, head); err != nil {
		s.writeStreamError(w, r, err)
	}
}

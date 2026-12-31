package sftp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/teemosun/dunlin/backend/internal/audit"
)

// maxDeletePaths bounds one delete request. Paths are processed in order;
// deletion is not atomic.
const maxDeletePaths = 1000

// maxAuditPaths is how many paths are copied into an audit entry.
const maxAuditPaths = 20

// maxCopyDepth guards recursive copy against pathological trees.
const maxCopyDepth = 256

// List returns one remote directory. Relative or empty paths resolve against
// the SSH account's working directory. Entries are sorted by name; at most
// DUNLIN_SFTP_LIST_MAX_ENTRIES are returned (truncated=true when more exist).
func (s *Service) List(ctx context.Context, hostID int64, rawPath string) (ListResult, error) {
	release, err := s.acquire()
	if err != nil {
		return ListResult{}, err
	}
	defer release()
	ctx, cancel := s.withTimeout(ctx, s.limits.OpTimeout)
	defer cancel()

	c, home, err := s.open(ctx, hostID)
	if err != nil {
		return ListResult{}, err
	}
	defer c.close()

	abs, err := cleanRemotePath(home, rawPath)
	if err != nil {
		return ListResult{}, err
	}
	fi, err := c.sf.Stat(abs)
	if err != nil {
		return ListResult{}, mapRemoteError(err)
	}
	if !fi.IsDir() {
		return ListResult{}, newError(CodeNotDirectory, "The path is not a directory.")
	}
	infos, err := c.sf.ReadDirContext(ctx, abs)
	if err != nil {
		return ListResult{}, mapRemoteError(err)
	}
	entries := make([]Entry, 0, len(infos))
	for _, info := range infos {
		name := info.Name()
		if name == "." || name == ".." || !safeName(name) {
			continue
		}
		entries = append(entries, statEntry(c.sf, path.Join(abs, name), info))
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	truncated := false
	if len(entries) > s.limits.ListMaxEntries {
		entries = entries[:s.limits.ListMaxEntries]
		truncated = true
	}
	parent := parentRemote(abs)
	if abs == "/" {
		parent = "/"
	}
	return ListResult{
		Path:      abs,
		Parent:    parent,
		Home:      home,
		Entries:   entries,
		Truncated: truncated,
	}, nil
}

// safeName reports whether a remote entry name can be safely addressed by
// this API (valid UTF-8, no control characters). Entries with such names are
// omitted from listings because the API would reject them as paths.
func safeName(name string) bool {
	if name == "" || name == "." || name == ".." || !utf8.ValidString(name) {
		return false
	}
	if strings.ContainsAny(name, "/\\") {
		return false
	}
	for _, r := range name {
		if r == 0 || r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// Mkdir creates one directory. The parent must already exist.
func (s *Service) Mkdir(ctx context.Context, hostID int64, in MkdirInput, actor Actor) (Entry, error) {
	release, err := s.acquire()
	if err != nil {
		return Entry{}, err
	}
	defer release()
	ctx, cancel := s.withTimeout(ctx, s.limits.OpTimeout)
	defer cancel()

	c, home, err := s.open(ctx, hostID)
	if err != nil {
		return Entry{}, err
	}
	defer c.close()

	abs, err := cleanRemotePath(home, in.Path)
	if err != nil {
		return Entry{}, err
	}
	if isRootPath(abs) {
		return Entry{}, newError(CodeFileExists, "The root directory already exists.")
	}
	if _, err := c.sf.Lstat(abs); err == nil {
		return Entry{}, newError(CodeFileExists, "A file or directory with that name already exists.")
	} else if !errors.Is(err, os.ErrNotExist) {
		return Entry{}, mapRemoteError(err)
	}
	if err := c.sf.Mkdir(abs); err != nil {
		if pfi, perr := c.sf.Stat(parentRemote(abs)); perr == nil && !pfi.IsDir() {
			return Entry{}, newError(CodeNotDirectory, "The parent path is not a directory.")
		}
		return Entry{}, mapRemoteError(err)
	}
	fi, err := c.sf.Lstat(abs)
	if err != nil {
		return Entry{}, mapRemoteError(err)
	}
	entry := statEntry(c.sf, abs, fi)
	s.recordAudit(ctx, actor, audit.ActionSFTPMkdir, idString(hostID), map[string]any{
		"host_id": hostID, "host_name": s.hostName(ctx, hostID), "path": abs,
	})
	return entry, nil
}

// Rename renames one entry in place. The new name is a single path component;
// the destination must not already exist.
func (s *Service) Rename(ctx context.Context, hostID int64, in RenameInput, actor Actor) (Entry, error) {
	release, err := s.acquire()
	if err != nil {
		return Entry{}, err
	}
	defer release()
	ctx, cancel := s.withTimeout(ctx, s.limits.OpTimeout)
	defer cancel()

	c, home, err := s.open(ctx, hostID)
	if err != nil {
		return Entry{}, err
	}
	defer c.close()

	abs, err := cleanRemotePath(home, in.Path)
	if err != nil {
		return Entry{}, err
	}
	if isRootPath(abs) {
		return Entry{}, newError(CodeRefusedPath, "The root directory cannot be renamed.")
	}
	dest, err := joinRemote(parentRemote(abs), in.NewName)
	if err != nil {
		return Entry{}, err
	}
	if err := requireNoConflict(c, abs, dest); err != nil {
		return Entry{}, err
	}
	if err := c.sf.Rename(abs, dest); err != nil {
		return Entry{}, mapRemoteError(err)
	}
	fi, err := c.sf.Lstat(dest)
	if err != nil {
		return Entry{}, mapRemoteError(err)
	}
	entry := statEntry(c.sf, dest, fi)
	s.recordAudit(ctx, actor, audit.ActionSFTPRename, idString(hostID), map[string]any{
		"host_id": hostID, "host_name": s.hostName(ctx, hostID), "path": abs, "to": dest,
	})
	return entry, nil
}

// requireNoConflict verifies that src exists and dest does not, and rejects a
// no-op rename/move.
func requireNoConflict(c *conn, src, dest string) error {
	if src == dest {
		return newError(CodeFileExists, "The destination is the same as the source.")
	}
	if _, err := c.sf.Lstat(src); err != nil {
		return mapRemoteError(err)
	}
	if _, err := c.sf.Lstat(dest); err == nil {
		return newError(CodeFileExists, "A file or directory with that name already exists.")
	} else if !errors.Is(err, os.ErrNotExist) {
		return mapRemoteError(err)
	}
	return nil
}

// Copy copies a file, symlink or (with recursive=true) a directory tree to a
// new destination. It is not atomic: on failure Dunlin removes the partially
// created destination. Existing destinations are never overwritten.
func (s *Service) Copy(ctx context.Context, hostID int64, in CopyInput, actor Actor) (Entry, error) {
	release, err := s.acquire()
	if err != nil {
		return Entry{}, err
	}
	defer release()
	ctx, cancel := s.withTimeout(ctx, s.limits.TransferTimeout)
	defer cancel()

	c, home, err := s.open(ctx, hostID)
	if err != nil {
		return Entry{}, err
	}
	defer c.close()

	from, err := cleanRemotePath(home, in.From)
	if err != nil {
		return Entry{}, err
	}
	to, err := cleanRemotePath(home, in.To)
	if err != nil {
		return Entry{}, err
	}
	if isRootPath(from) {
		return Entry{}, newError(CodeRefusedPath, "The root directory cannot be copied.")
	}
	if from == to || withinPath(to, from) {
		return Entry{}, newError(CodeValidation, "The destination must not be the source or inside it.")
	}
	fi, err := c.sf.Lstat(from)
	if err != nil {
		return Entry{}, mapRemoteError(err)
	}
	if fi.IsDir() && !in.Recursive {
		return Entry{}, newError(CodeRecursiveRequired, "Copying a directory requires recursive=true.")
	}
	if _, err := c.sf.Lstat(to); err == nil {
		return Entry{}, newError(CodeFileExists, "A file or directory with that name already exists.")
	} else if !errors.Is(err, os.ErrNotExist) {
		return Entry{}, mapRemoteError(err)
	}
	if err := copyNode(c, from, to, fi, 0); err != nil {
		// Best-effort rollback of the partially created destination. The
		// destination did not exist before this request.
		_ = c.sf.RemoveAll(to)
		return Entry{}, err
	}
	dfi, err := c.sf.Lstat(to)
	if err != nil {
		return Entry{}, mapRemoteError(err)
	}
	entry := statEntry(c.sf, to, dfi)
	s.recordAudit(ctx, actor, audit.ActionSFTPCopy, idString(hostID), map[string]any{
		"host_id": hostID, "host_name": s.hostName(ctx, hostID),
		"from": from, "to": to, "recursive": in.Recursive,
	})
	return entry, nil
}

// copyNode copies one entry. Symlinks are recreated as symlinks (not
// followed); directories are copied recursively and their permissions applied
// after their children so a restrictive mode cannot block the copy.
func copyNode(c *conn, src, dst string, fi os.FileInfo, depth int) error {
	if depth > maxCopyDepth {
		return newError(CodeRemoteFailure, "The directory tree is too deep to copy.")
	}
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		target, err := c.sf.ReadLink(src)
		if err != nil {
			return mapRemoteError(err)
		}
		if err := c.sf.Symlink(target, dst); err != nil {
			return mapRemoteError(err)
		}
		return nil
	case fi.IsDir():
		if err := c.sf.Mkdir(dst); err != nil {
			return mapRemoteError(err)
		}
		infos, err := c.sf.ReadDir(src)
		if err != nil {
			return mapRemoteError(err)
		}
		for _, child := range infos {
			name := child.Name()
			if name == "." || name == ".." {
				continue
			}
			if !safeName(name) {
				return newError(CodeRefusedPath, "The directory contains a name that cannot be copied safely.")
			}
			if err := copyNode(c, path.Join(src, name), path.Join(dst, name), child, depth+1); err != nil {
				return err
			}
		}
		if err := c.sf.Chmod(dst, fi.Mode().Perm()); err != nil {
			return mapRemoteError(err)
		}
		return nil
	default:
		return copyFile(c, src, dst, fi.Mode().Perm())
	}
}

// copyFile streams one file with a fixed-size buffer; the whole file is never
// held in memory.
func copyFile(c *conn, src, dst string, perm os.FileMode) error {
	in, err := c.sf.Open(src)
	if err != nil {
		return mapRemoteError(err)
	}
	defer in.Close()
	out, err := c.sf.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return mapRemoteError(err)
	}
	buf := make([]byte, 32*1024)
	_, copyErr := io.CopyBuffer(out, struct{ io.Reader }{in}, buf)
	closeErr := out.Close()
	if copyErr != nil {
		return mapRemoteError(copyErr)
	}
	if closeErr != nil {
		return mapRemoteError(closeErr)
	}
	if err := c.sf.Chmod(dst, perm); err != nil {
		return mapRemoteError(err)
	}
	return nil
}

// Move renames an entry. It uses the SFTP rename operation, so it works only
// within one filesystem/server view; cross-filesystem moves (EXDEV) fail and
// should be done as copy + delete. Existing destinations are never overwritten.
func (s *Service) Move(ctx context.Context, hostID int64, in MoveInput, actor Actor) (Entry, error) {
	release, err := s.acquire()
	if err != nil {
		return Entry{}, err
	}
	defer release()
	ctx, cancel := s.withTimeout(ctx, s.limits.OpTimeout)
	defer cancel()

	c, home, err := s.open(ctx, hostID)
	if err != nil {
		return Entry{}, err
	}
	defer c.close()

	from, err := cleanRemotePath(home, in.From)
	if err != nil {
		return Entry{}, err
	}
	to, err := cleanRemotePath(home, in.To)
	if err != nil {
		return Entry{}, err
	}
	if isRootPath(from) || isRootPath(to) {
		return Entry{}, newError(CodeRefusedPath, "The root directory cannot be moved.")
	}
	if from == to || withinPath(to, from) {
		return Entry{}, newError(CodeValidation, "The destination must not be the source or inside it.")
	}
	if err := requireNoConflict(c, from, to); err != nil {
		return Entry{}, err
	}
	if err := c.sf.Rename(from, to); err != nil {
		return Entry{}, mapRemoteError(err)
	}
	fi, err := c.sf.Lstat(to)
	if err != nil {
		return Entry{}, mapRemoteError(err)
	}
	entry := statEntry(c.sf, to, fi)
	s.recordAudit(ctx, actor, audit.ActionSFTPMove, idString(hostID), map[string]any{
		"host_id": hostID, "host_name": s.hostName(ctx, hostID), "from": from, "to": to,
	})
	return entry, nil
}

// Delete removes files, symlinks or (with recursive=true) directory trees.
// Paths are processed in order and the operation is not atomic. The root
// directory can never be deleted.
func (s *Service) Delete(ctx context.Context, hostID int64, in DeleteInput, actor Actor) (int, error) {
	if len(in.Paths) == 0 {
		return 0, newError(CodeValidation, "At least one path is required.")
	}
	if len(in.Paths) > maxDeletePaths {
		return 0, newError(CodeValidation, fmt.Sprintf("At most %d paths can be deleted per request.", maxDeletePaths))
	}
	release, err := s.acquire()
	if err != nil {
		return 0, err
	}
	defer release()
	ctx, cancel := s.withTimeout(ctx, s.limits.TransferTimeout)
	defer cancel()

	c, home, err := s.open(ctx, hostID)
	if err != nil {
		return 0, err
	}
	defer c.close()

	paths := make([]string, 0, len(in.Paths))
	seen := make(map[string]struct{}, len(in.Paths))
	for _, raw := range in.Paths {
		abs, err := cleanRemotePath(home, raw)
		if err != nil {
			return 0, err
		}
		if isRootPath(abs) {
			return 0, newError(CodeRefusedPath, "The root directory cannot be deleted.")
		}
		if _, dup := seen[abs]; dup {
			continue
		}
		seen[abs] = struct{}{}
		paths = append(paths, abs)
	}
	// Reject deleting a path and one of its descendants in the same request:
	// the order would change the result and the second delete would fail.
	for i, a := range paths {
		for j, b := range paths {
			if i != j && withinPath(b, a) {
				return 0, newError(CodeValidation, "A request cannot delete a path and its parent together.")
			}
		}
	}

	deleted := 0
	for _, abs := range paths {
		fi, err := c.sf.Lstat(abs)
		if err != nil {
			return deleted, mapRemoteError(err)
		}
		if fi.IsDir() {
			if !in.Recursive {
				return deleted, newError(CodeRecursiveRequired, "Deleting a directory requires recursive=true.")
			}
			if err := c.sf.RemoveAll(abs); err != nil {
				return deleted, mapRemoteError(err)
			}
		} else {
			if err := c.sf.Remove(abs); err != nil {
				return deleted, mapRemoteError(err)
			}
		}
		deleted++
	}
	s.recordAudit(ctx, actor, audit.ActionSFTPDelete, idString(hostID), map[string]any{
		"host_id": hostID, "host_name": s.hostName(ctx, hostID),
		"paths": auditPaths(paths), "path_count": len(paths), "recursive": in.Recursive,
	})
	return deleted, nil
}

// Chmod changes the permission bits of a file or directory. Only 0000-0777
// are accepted; the root directory is refused.
func (s *Service) Chmod(ctx context.Context, hostID int64, in ChmodInput, actor Actor) (Entry, error) {
	mode, err := parseOctalMode(in.Mode)
	if err != nil {
		return Entry{}, err
	}
	release, err := s.acquire()
	if err != nil {
		return Entry{}, err
	}
	defer release()
	ctx, cancel := s.withTimeout(ctx, s.limits.OpTimeout)
	defer cancel()

	c, home, err := s.open(ctx, hostID)
	if err != nil {
		return Entry{}, err
	}
	defer c.close()

	abs, err := cleanRemotePath(home, in.Path)
	if err != nil {
		return Entry{}, err
	}
	if isRootPath(abs) {
		return Entry{}, newError(CodeRefusedPath, "The root directory cannot be changed.")
	}
	if _, err := c.sf.Lstat(abs); err != nil {
		return Entry{}, mapRemoteError(err)
	}
	if err := c.sf.Chmod(abs, os.FileMode(mode)); err != nil {
		return Entry{}, mapRemoteError(err)
	}
	fi, err := c.sf.Lstat(abs)
	if err != nil {
		return Entry{}, mapRemoteError(err)
	}
	entry := statEntry(c.sf, abs, fi)
	s.recordAudit(ctx, actor, audit.ActionSFTPChmod, idString(hostID), map[string]any{
		"host_id": hostID, "host_name": s.hostName(ctx, hostID), "path": abs, "mode": formatOctalMode(mode),
	})
	return entry, nil
}

// auditPaths limits the number of paths copied into an audit entry.
func auditPaths(paths []string) []string {
	if len(paths) <= maxAuditPaths {
		return append([]string(nil), paths...)
	}
	out := make([]string, 0, maxAuditPaths+1)
	out = append(out, paths[:maxAuditPaths]...)
	out = append(out, "…")
	return out
}

// idString formats a numeric id.
func idString(id int64) string { return fmt.Sprintf("%d", id) }

// trimUTF8Suffix removes an incomplete UTF-8 rune from the end of b after a
// read was cut at a byte limit.
func trimUTF8Suffix(b []byte) []byte {
	for i := 0; i < 4 && len(b) > 0; i++ {
		if utf8.Valid(b) {
			return b
		}
		b = b[:len(b)-1]
	}
	return b
}

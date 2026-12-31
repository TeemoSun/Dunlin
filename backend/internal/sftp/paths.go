package sftp

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path"
	"strings"
	"unicode/utf8"
)

// maxRemotePathBytes bounds a remote path supplied by the client. SFTP paths
// are POSIX byte strings; this is a local sanity limit, not a server limit.
const maxRemotePathBytes = 4096

// cleanRemotePath validates a client-supplied SFTP path and returns a cleaned
// absolute POSIX path. An empty path, "." or ".." selects the home directory.
// Relative paths are resolved against home (the target's working directory).
//
// This is not a sandbox: the returned path may be anywhere the SSH account can
// reach. The validation only rejects NUL, other control characters, invalid
// UTF-8 and over-long paths so that names cannot break response headers, zip
// entries or logs.
func cleanRemotePath(home, raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", newError(CodeValidation, "The path must be valid UTF-8.")
	}
	if len(raw) > maxRemotePathBytes {
		return "", newError(CodeValidation, "The path is too long.")
	}
	for _, r := range raw {
		if r == 0 || (r < 0x20) || r == 0x7f {
			return "", newError(CodeValidation, "The path must not contain control characters.")
		}
	}
	home = cleanHome(home)
	if raw == "" {
		return home, nil
	}
	var p string
	if strings.HasPrefix(raw, "/") {
		p = path.Clean(raw)
	} else {
		p = path.Join(home, raw)
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if p == "" {
		p = "/"
	}
	return p, nil
}

// cleanHome normalizes the SFTP working directory returned by Getwd.
func cleanHome(home string) string {
	if home == "" {
		return "/"
	}
	if !strings.HasPrefix(home, "/") {
		home = "/" + home
	}
	return path.Clean(home)
}

// joinRemote joins a directory and a single name, checking that name is one
// safe path component (used for "new_name", upload targets and zip entries).
func joinRemote(dir, name string) (string, error) {
	if name == "" || name == "." || name == ".." {
		return "", newError(CodeValidation, "The file name is invalid.")
	}
	if strings.ContainsAny(name, "/\\") {
		return "", newError(CodeValidation, "The file name must not contain a path separator.")
	}
	if !utf8.ValidString(name) {
		return "", newError(CodeValidation, "The file name must be valid UTF-8.")
	}
	if len(name) > 255 {
		return "", newError(CodeValidation, "The file name is too long.")
	}
	for _, r := range name {
		if r == 0 || r < 0x20 || r == 0x7f {
			return "", newError(CodeValidation, "The file name must not contain control characters.")
		}
	}
	return path.Join(dir, name), nil
}

// parentRemote returns the parent directory of an absolute remote path.
func parentRemote(p string) string {
	parent := path.Dir(p)
	if parent == "" {
		return "/"
	}
	return parent
}

// isRootPath reports whether p is the filesystem root.
func isRootPath(p string) bool { return p == "/" }

// withinPath reports whether p is equal to or below dir. Both must be cleaned
// absolute paths. It is used to reject recursive copies into a source subtree
// and to build zip entry names.
func withinPath(p, dir string) bool {
	if p == dir {
		return true
	}
	if dir == "/" {
		return strings.HasPrefix(p, "/")
	}
	return strings.HasPrefix(p, dir+"/")
}

// baseName returns the final component of an absolute remote path.
func baseName(p string) string {
	b := path.Base(p)
	if b == "." || b == "/" {
		return ""
	}
	return b
}

// zipEntryName converts a remote path into a safe relative zip entry name.
// It strips leading slashes and resolves "." and ".." components; the result
// can never be absolute or escape the archive root. An empty result means the
// path itself is not a valid entry (for example the root directory).
func zipEntryName(root, p string) (string, error) {
	name := strings.TrimPrefix(p, "/")
	if root != "" && root != "/" {
		// Entries inside a selected directory are stored relative to that
		// directory; the directory's own base name is the top-level prefix.
		rel := strings.TrimPrefix(p, root)
		rel = strings.TrimPrefix(rel, "/")
		base := baseName(root)
		if rel == "" {
			name = base
		} else {
			name = path.Join(base, rel)
		}
	} else if strings.HasPrefix(p, "/") {
		name = strings.TrimPrefix(p, "/")
	}
	name = path.Clean("/" + name)
	name = strings.TrimPrefix(name, "/")
	if name == "" || name == "." || name == ".." {
		return "", newError(CodeRefusedPath, "The path cannot be represented as a zip entry.")
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return "", newError(CodeRefusedPath, "The path cannot be represented as a zip entry.")
		}
	}
	return name, nil
}

// randomToken returns a short hex token used for temporary remote names.
func randomToken() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("sftp: random token: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

// tempRemoteName picks a hidden temporary name in dir for an upload. It does
// not include the original file name, so long or hostile names cannot break
// the temp path or the 255-byte component limit.
func tempRemoteName(dir string) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	return path.Join(dir, ".dunlin-upload-"+token+".part"), nil
}

// parseOctalMode parses a chmod mode such as "755" or "0755". Only permission
// bits are accepted (0000-0777); setuid/setgid/sticky are rejected rather than
// silently dropped.
func parseOctalMode(raw string) (uint32, error) {
	if len(raw) < 3 || len(raw) > 4 {
		return 0, newError(CodeValidation, "Mode must be an octal permission string such as 755 or 0644.")
	}
	var v uint32
	for _, r := range raw {
		if r < '0' || r > '7' {
			return 0, newError(CodeValidation, "Mode must be an octal permission string such as 755 or 0644.")
		}
		v = v*8 + uint32(r-'0')
	}
	if v > 0o777 {
		return 0, newError(CodeValidation, "Mode must be between 0000 and 0777; setuid/setgid/sticky bits are not supported.")
	}
	return v, nil
}

// formatOctalMode renders permission bits as four octal digits ("0755").
func formatOctalMode(mode uint32) string {
	return fmt.Sprintf("%04o", mode&0o7777)
}

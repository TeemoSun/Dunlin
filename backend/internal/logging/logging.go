// Package logging builds Dunlin's structured (JSON) logger and provides an
// optional size-based rotating file writer.
//
// By default the process logs to stdout, which is what Docker and systemd
// deployments should use so the runtime can collect and rotate output. Setting
// DUNLIN_LOG_FILE switches the same JSON slog stream to a file that is rotated
// by size, keeping a bounded number of numbered backups (optionally gzipped).
package logging

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const (
	// DefaultMaxSize is the built-in rotation threshold (50 MiB), matching the
	// DUNLIN_LOG_MAX_SIZE default in internal/config.
	DefaultMaxSize int64 = 50 << 20
	// DefaultMaxBackups is the built-in number of old files to keep, matching
	// the DUNLIN_LOG_MAX_BACKUPS default in internal/config.
	DefaultMaxBackups = 5
)

// LoggerOptions configures NewLogger.
type LoggerOptions struct {
	// Level is the minimum slog level; the zero value is slog.LevelInfo.
	Level slog.Level
	// File is the log file path. Empty (the default) writes JSON to Stdout
	// (os.Stdout), preserving the historical behaviour. When set, MaxSize must
	// be positive and MaxBackups must not be negative.
	File string
	// MaxSize is the rotation threshold in bytes.
	MaxSize int64
	// MaxBackups is how many rotated files to keep; 0 discards old content.
	MaxBackups int
	// Compress gzips rotated backups.
	Compress bool
	// Stdout overrides os.Stdout when File is empty; tests use it to capture
	// output. Nil means os.Stdout.
	Stdout io.Writer
}

// NewLogger returns a JSON slog logger and a closer for its output. Callers
// must close the closer during graceful shutdown, after the last log call.
//
// With an empty File the logger writes to Stdout and the closer is a no-op.
// Otherwise the log file is opened immediately; an error (missing parent
// directory, permissions, path is a directory, ...) is returned so the process
// can fail at startup instead of silently dropping logs.
func NewLogger(opts LoggerOptions) (*slog.Logger, io.Closer, error) {
	out := opts.Stdout
	if out == nil {
		out = os.Stdout
	}
	closer := io.Closer(nopCloser{})
	if opts.File != "" {
		writer, err := NewWriter(WriterOptions{
			Filename:   opts.File,
			MaxSize:    opts.MaxSize,
			MaxBackups: opts.MaxBackups,
			Compress:   opts.Compress,
		})
		if err != nil {
			return nil, nil, err
		}
		out = writer
		closer = writer
	}
	logger := slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: opts.Level}))
	return logger, closer, nil
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }

// WriterOptions configures a rotating file writer.
type WriterOptions struct {
	// Filename is the active log file path. Its parent directory must exist.
	Filename string
	// MaxSize is the rotation threshold in bytes; must be positive.
	MaxSize int64
	// MaxBackups is how many rotated backups to keep; 0 keeps none and must
	// not be negative.
	MaxBackups int
	// Compress gzips backups (name.N -> name.N.gz).
	Compress bool
}

// Writer is an io.Writer that appends to a file, rotating it by size while
// keeping a bounded number of numbered backups. It is safe for concurrent use.
//
// Backups are named "<file>.1", "<file>.2", ... with .1 being the newest; when
// compression is enabled backups are stored as "<file>.N.gz". Rotation happens
// before a write when adding that write would exceed MaxSize, so a single
// record larger than MaxSize is written whole and the file may exceed the
// threshold by one record.
type Writer struct {
	filename   string
	maxSize    int64
	maxBackups int
	compress   bool

	mu     sync.Mutex
	file   *os.File
	size   int64
	closed bool
}

// NewWriter validates opts, opens (or creates) the log file for append and
// returns the writer. It never creates the parent directory: a missing path or
// permission problem is returned to the caller as a startup error.
func NewWriter(opts WriterOptions) (*Writer, error) {
	if opts.Filename == "" {
		return nil, errors.New("log file path is required")
	}
	if opts.MaxSize <= 0 {
		return nil, errors.New("log max size must be greater than zero")
	}
	if opts.MaxBackups < 0 {
		return nil, errors.New("log max backups must not be negative")
	}
	w := &Writer{
		filename:   opts.Filename,
		maxSize:    opts.MaxSize,
		maxBackups: opts.MaxBackups,
		compress:   opts.Compress,
	}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

// open opens the active file for append and records its current size.
func (w *Writer) open() error {
	f, err := os.OpenFile(w.filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open log file %q: %w", w.filename, err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("stat log file %q: %w", w.filename, err)
	}
	w.file = f
	w.size = info.Size()
	return nil
}

// Write appends p, rotating first if the write would cross the size
// threshold. If rotating fails, the current record is still written to the
// reopened active file when possible and the rotation error is returned
// alongside the byte count (slog ignores writer errors).
func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return 0, os.ErrClosed
	}
	if len(p) == 0 {
		return 0, nil
	}

	var rotateErr error
	if w.size > 0 && w.size+int64(len(p)) > w.maxSize {
		rotateErr = w.rotate()
	}
	if w.file == nil {
		return 0, rotateErr
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	if err != nil {
		if rotateErr != nil {
			err = errors.Join(rotateErr, err)
		}
		return n, err
	}
	return n, rotateErr
}

// Close flushes (syncs) and closes the active file. It is idempotent; writes
// after Close fail with os.ErrClosed.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	if w.file == nil {
		return nil
	}
	syncErr := w.file.Sync()
	closeErr := w.file.Close()
	w.file = nil
	return errors.Join(syncErr, closeErr)
}

// backupFile describes a rotated file found on disk.
type backupFile struct {
	index int
	path  string
	gz    bool
}

// backupPath returns the canonical name for backup index.
func (w *Writer) backupPath(index int, gz bool) string {
	p := w.filename + "." + strconv.Itoa(index)
	if gz {
		p += ".gz"
	}
	return p
}

// listBackups scans the log directory for backups of w.filename, keyed by
// index. A plain and a compressed copy of the same index must not both be
// kept: the plain copy is the complete source of any compression, so it wins
// and a duplicate .gz is removed. Stale files from an interrupted compression
// are removed as well.
func (w *Writer) listBackups() (map[int]backupFile, error) {
	dir := filepath.Dir(w.filename)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read log directory %q: %w", dir, err)
	}
	prefix := filepath.Base(w.filename) + "."
	out := make(map[int]backupFile)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		rest, ok := strings.CutPrefix(e.Name(), prefix)
		if !ok {
			continue
		}
		if stem, ok := strings.CutSuffix(rest, ".gz.tmp"); ok {
			if idx, perr := strconv.Atoi(stem); perr == nil && idx >= 1 {
				if rerr := os.Remove(filepath.Join(dir, e.Name())); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
					return nil, fmt.Errorf("remove stale log temp file %q: %w", e.Name(), rerr)
				}
			}
			continue
		}

		gz := false
		if stem, ok := strings.CutSuffix(rest, ".gz"); ok {
			gz = true
			rest = stem
		}
		idx, perr := strconv.Atoi(rest)
		if perr != nil || idx < 1 {
			continue
		}
		p := filepath.Join(dir, e.Name())
		prev, exists := out[idx]
		if !exists {
			out[idx] = backupFile{index: idx, path: p, gz: gz}
			continue
		}
		switch {
		case !prev.gz && gz:
			// Keep the complete plain backup; drop the redundant compressed one.
			if rerr := os.Remove(p); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				return nil, fmt.Errorf("remove duplicate log backup %q: %w", p, rerr)
			}
		case prev.gz && !gz:
			if rerr := os.Remove(prev.path); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				return nil, fmt.Errorf("remove duplicate log backup %q: %w", prev.path, rerr)
			}
			out[idx] = backupFile{index: idx, path: p}
		}
	}
	return out, nil
}

// rotate closes the active file, shifts backups, renames the active file to
// .1 (then compresses it and any other plain backups when enabled), and
// reopens a fresh active file. The deferred reopen guarantees that a failed
// rotation does not leave the writer without a file when the active file can
// still be opened.
func (w *Writer) rotate() (err error) {
	if w.file != nil {
		if cerr := w.file.Close(); cerr != nil && !errors.Is(cerr, os.ErrClosed) {
			err = errors.Join(err, fmt.Errorf("close log file %q: %w", w.filename, cerr))
		}
		w.file = nil
		w.size = 0
	}
	defer func() {
		if w.file == nil {
			if oerr := w.open(); oerr != nil {
				err = errors.Join(err, oerr)
			}
		}
	}()

	if w.maxBackups == 0 {
		if rerr := os.Remove(w.filename); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("rotate log file %q: remove: %w", w.filename, rerr))
		}
		return err
	}

	backups, lerr := w.listBackups()
	if lerr != nil {
		return errors.Join(err, lerr)
	}
	for idx, b := range backups {
		if idx < w.maxBackups {
			continue
		}
		if rerr := os.Remove(b.path); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			return errors.Join(err, fmt.Errorf("rotate log file %q: remove old backup %q: %w", w.filename, b.path, rerr))
		}
		delete(backups, idx)
	}
	// Shift highest index first so each rename target is already free.
	for i := w.maxBackups - 1; i >= 1; i-- {
		b, ok := backups[i]
		if !ok {
			continue
		}
		target := w.backupPath(i+1, b.gz)
		if rerr := os.Rename(b.path, target); rerr != nil {
			return errors.Join(err, fmt.Errorf("rotate log file %q: shift backup %q: %w", w.filename, b.path, rerr))
		}
		delete(backups, i)
		backups[i+1] = backupFile{index: i + 1, path: target, gz: b.gz}
	}

	activeBackup := w.backupPath(1, false)
	if rerr := os.Rename(w.filename, activeBackup); rerr != nil {
		return errors.Join(err, fmt.Errorf("rotate log file %q: %w", w.filename, rerr))
	}
	backups[1] = backupFile{index: 1, path: activeBackup}

	if w.compress {
		for i := 1; i <= w.maxBackups; i++ {
			b, ok := backups[i]
			if !ok || b.gz {
				continue
			}
			gzPath, cerr := compressBackup(b.path)
			if cerr != nil {
				err = errors.Join(err, cerr)
				continue
			}
			backups[i] = backupFile{index: i, path: gzPath, gz: true}
		}
	}
	return err
}

// compressBackup gzips path to path+".gz" via a temporary file, then removes
// the original only after the compressed copy is complete. On failure the
// original plain backup is left untouched.
func compressBackup(path string) (string, error) {
	src, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("compress log backup %q: open: %w", path, err)
	}
	defer func() { _ = src.Close() }()

	gzPath := path + ".gz"
	tmpPath := gzPath + ".tmp"
	dst, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", fmt.Errorf("compress log backup %q: create temp: %w", path, err)
	}
	zw := gzip.NewWriter(dst)
	_, copyErr := io.Copy(zw, src)
	closeGzipErr := zw.Close()
	closeDstErr := dst.Close()
	if err := errors.Join(copyErr, closeGzipErr, closeDstErr); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("compress log backup %q: %w", path, err)
	}
	if err := os.Rename(tmpPath, gzPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("compress log backup %q: rename: %w", path, err)
	}
	if err := os.Remove(path); err != nil {
		return "", fmt.Errorf("compress log backup %q: remove original: %w", path, err)
	}
	return gzPath, nil
}

package logging

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

// readAll returns the active log and any backups sorted newest-first, keyed by
// file name. It fails the test on read errors.
func readAll(t *testing.T, dir, base string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	out := make(map[string]string)
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), base) {
			continue
		}
		p := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", p, err)
		}
		if strings.HasSuffix(e.Name(), ".gz") {
			zr, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("gzip.NewReader(%s): %v", p, err)
			}
			plain, err := io.ReadAll(zr)
			if err != nil {
				t.Fatalf("read gzip %s: %v", p, err)
			}
			if err := zr.Close(); err != nil {
				t.Fatalf("close gzip %s: %v", p, err)
			}
			data = plain
		}
		out[e.Name()] = string(data)
	}
	return out
}

func TestNewLoggerDefaultStdout(t *testing.T) {
	var buf bytes.Buffer
	logger, closer, err := NewLogger(LoggerOptions{Level: slog.LevelInfo, Stdout: &buf})
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}
	logger.Info("hello", "n", 1)
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, buf.String())
	}
	if record["msg"] != "hello" || record["level"] != "INFO" {
		t.Errorf("unexpected record: %v", record)
	}
	if record["n"] != float64(1) {
		t.Errorf("n = %v, want 1", record["n"])
	}
}

func TestNewLoggerFileWritesJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dunlin.log")
	logger, closer, err := NewLogger(LoggerOptions{
		Level: slog.LevelDebug, File: path, MaxSize: 1 << 20, MaxBackups: 3,
	})
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}
	logger.Debug("debug line", "k", "v")
	logger.Info("info line", "k", "v")
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2: %q", len(lines), data)
	}
	for i, line := range lines {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("line %d is not JSON: %v", i, err)
		}
	}
	var second map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatal(err)
	}
	if second["msg"] != "info line" || second["k"] != "v" {
		t.Errorf("unexpected record: %v", second)
	}
}

func TestNewLoggerOpenError(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "no-such-dir", "dunlin.log")
	if _, _, err := NewLogger(LoggerOptions{File: missing, MaxSize: 1024, MaxBackups: 1}); err == nil {
		t.Fatal("expected an error for a missing parent directory")
	} else if !strings.Contains(err.Error(), "open log file") {
		t.Errorf("error %q does not name the log file", err)
	}
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("log file was created despite the error: %v", err)
	}

	// A directory at the log path must fail too.
	dirPath := filepath.Join(dir, "as-dir")
	if err := os.Mkdir(dirPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := NewLogger(LoggerOptions{File: dirPath, MaxSize: 1024, MaxBackups: 1}); err == nil {
		t.Fatal("expected an error when the log path is a directory")
	}

	// A file inside an unwritable directory must fail (skip when running as root).
	if os.Geteuid() != 0 {
		ro := filepath.Join(dir, "readonly")
		if err := os.Mkdir(ro, 0o500); err != nil {
			t.Fatal(err)
		}
		if _, _, err := NewLogger(LoggerOptions{File: filepath.Join(ro, "dunlin.log"), MaxSize: 1024, MaxBackups: 1}); err == nil {
			t.Fatal("expected a permission error for an unwritable directory")
		}
	}
}

func TestNewWriterValidation(t *testing.T) {
	if _, err := NewWriter(WriterOptions{Filename: "", MaxSize: 1, MaxBackups: 1}); err == nil {
		t.Error("empty filename accepted")
	}
	if _, err := NewWriter(WriterOptions{Filename: filepath.Join(t.TempDir(), "x.log"), MaxSize: 0, MaxBackups: 1}); err == nil {
		t.Error("zero max size accepted")
	}
	if _, err := NewWriter(WriterOptions{Filename: filepath.Join(t.TempDir(), "x.log"), MaxSize: 1, MaxBackups: -1}); err == nil {
		t.Error("negative max backups accepted")
	}
}

func TestWriterAppendsOnReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dunlin.log")
	if err := os.WriteFile(path, []byte("existing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := NewWriter(WriterOptions{Filename: path, MaxSize: 1 << 20, MaxBackups: 2})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	if _, err := w.Write([]byte("new\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "existing\nnew\n" {
		t.Errorf("content = %q", data)
	}
}

func TestWriterRotatesBySize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dunlin.log")
	w, err := NewWriter(WriterOptions{Filename: path, MaxSize: 20, MaxBackups: 5})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	// Each record is 10 bytes; the third write crosses the 20-byte threshold.
	for i := 1; i <= 5; i++ {
		if _, err := w.Write([]byte(fmt.Sprintf("line-%04d\n", i))); err != nil {
			t.Fatalf("Write %d: %v", i, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	files := readAll(t, dir, "dunlin.log")
	if got, want := files["dunlin.log"], "line-0005\n"; got != want {
		t.Errorf("active = %q, want %q", got, want)
	}
	if got, want := files["dunlin.log.1"], "line-0003\nline-0004\n"; got != want {
		t.Errorf("backup 1 = %q, want %q", got, want)
	}
	if got, want := files["dunlin.log.2"], "line-0001\nline-0002\n"; got != want {
		t.Errorf("backup 2 = %q, want %q", got, want)
	}
	if len(files) != 3 {
		t.Errorf("files = %v", files)
	}
}

func TestWriterMaxBackupsDropsOldest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dunlin.log")
	w, err := NewWriter(WriterOptions{Filename: path, MaxSize: 10, MaxBackups: 2})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	// One 10-byte record per file; each subsequent write forces a rotation.
	for i := 1; i <= 6; i++ {
		if _, err := w.Write([]byte(fmt.Sprintf("line-%04d\n", i))); err != nil {
			t.Fatalf("Write %d: %v", i, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	files := readAll(t, dir, "dunlin.log")
	if len(files) != 3 {
		t.Fatalf("got %d files, want 3: %v", len(files), files)
	}
	if files["dunlin.log"] != "line-0006\n" {
		t.Errorf("active = %q", files["dunlin.log"])
	}
	if files["dunlin.log.1"] != "line-0005\n" {
		t.Errorf(".1 = %q", files["dunlin.log.1"])
	}
	if files["dunlin.log.2"] != "line-0004\n" {
		t.Errorf(".2 = %q", files["dunlin.log.2"])
	}
	if _, ok := files["dunlin.log.3"]; ok {
		t.Error("backup .3 should have been deleted")
	}
}

func TestWriterMaxBackupsZero(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dunlin.log")
	w, err := NewWriter(WriterOptions{Filename: path, MaxSize: 10, MaxBackups: 0})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	for i := 1; i <= 3; i++ {
		if _, err := w.Write([]byte(fmt.Sprintf("line-%04d\n", i))); err != nil {
			t.Fatalf("Write %d: %v", i, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	files := readAll(t, dir, "dunlin.log")
	if len(files) != 1 || files["dunlin.log"] != "line-0003\n" {
		t.Errorf("files = %v, want only the active file with the last record", files)
	}
}

func TestWriterCompressAndReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dunlin.log")
	w, err := NewWriter(WriterOptions{Filename: path, MaxSize: 20, MaxBackups: 2, Compress: true})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	for i := 1; i <= 5; i++ {
		if _, err := w.Write([]byte(fmt.Sprintf("line-%04d\n", i))); err != nil {
			t.Fatalf("Write %d: %v", i, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	want := []string{"dunlin.log", "dunlin.log.1.gz", "dunlin.log.2.gz"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("files = %v, want %v", names, want)
	}
	files := readAll(t, dir, "dunlin.log")
	if files["dunlin.log.1.gz"] != "line-0003\nline-0004\n" {
		t.Errorf("backup 1 content = %q", files["dunlin.log.1.gz"])
	}
	if files["dunlin.log.2.gz"] != "line-0001\nline-0002\n" {
		t.Errorf("backup 2 content = %q", files["dunlin.log.2.gz"])
	}

	// Reopen the existing file set: new writes continue the active file and
	// the next rotation shifts compressed backups without decompressing them.
	w2, err := NewWriter(WriterOptions{Filename: path, MaxSize: 20, MaxBackups: 2, Compress: true})
	if err != nil {
		t.Fatalf("NewWriter reopen: %v", err)
	}
	for i := 6; i <= 10; i++ {
		if _, err := w2.Write([]byte(fmt.Sprintf("line-%04d\n", i))); err != nil {
			t.Fatalf("Write %d: %v", i, err)
		}
	}
	if err := w2.Close(); err != nil {
		t.Fatalf("Close reopen: %v", err)
	}
	files = readAll(t, dir, "dunlin.log")
	if len(files) != 3 {
		t.Fatalf("files after reopen = %v", files)
	}
	if files["dunlin.log"] != "line-0009\nline-0010\n" {
		t.Errorf("active after reopen = %q", files["dunlin.log"])
	}
	if files["dunlin.log.1.gz"] != "line-0007\nline-0008\n" {
		t.Errorf(".1 after reopen = %q", files["dunlin.log.1.gz"])
	}
	if files["dunlin.log.2.gz"] != "line-0005\nline-0006\n" {
		t.Errorf(".2 after reopen = %q", files["dunlin.log.2.gz"])
	}
}

func TestWriterCompressHousekeeping(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dunlin.log")
	// Simulate an interrupted compression and a leftover plain backup of an
	// index that also has a complete .gz copy.
	if err := os.WriteFile(path+".1.gz.tmp", []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".2", []byte("complete plain\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".2.gz", []byte("stale gz"), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := NewWriter(WriterOptions{Filename: path, MaxSize: 1, MaxBackups: 5, Compress: true})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	if _, err := w.Write([]byte("trigger rotation\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if _, err := w.Write([]byte("second write\n")); err != nil {
		t.Fatalf("second Write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	files := readAll(t, dir, "dunlin.log")
	if _, ok := files["dunlin.log.1.gz.tmp"]; ok {
		t.Error("stale temporary file was not removed")
	}
	if _, ok := files["dunlin.log.2.gz"]; ok {
		t.Error("stale compressed copy should have been removed in favour of the plain backup")
	}
	if _, ok := files["dunlin.log.2"]; ok {
		t.Error("backup should have been shifted to index 3")
	}
	if files["dunlin.log.1.gz"] != "trigger rotation\n" {
		t.Errorf(".1.gz content = %q", files["dunlin.log.1.gz"])
	}
	if files["dunlin.log.3.gz"] != "complete plain\n" {
		t.Errorf("plain backup was not preserved and compressed: %q", files["dunlin.log.3.gz"])
	}
	if files["dunlin.log"] != "second write\n" {
		t.Errorf("active = %q", files["dunlin.log"])
	}
}

func TestWriterOversizedRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dunlin.log")
	w, err := NewWriter(WriterOptions{Filename: path, MaxSize: 10, MaxBackups: 3})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	big := []byte("0123456789abcdef\n")
	if n, err := w.Write(big); err != nil || n != len(big) {
		t.Fatalf("Write big: n=%d err=%v", n, err)
	}
	if _, err := w.Write([]byte("next\n")); err != nil {
		t.Fatalf("Write next: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	files := readAll(t, dir, "dunlin.log")
	if files["dunlin.log"] != "next\n" {
		t.Errorf("active = %q", files["dunlin.log"])
	}
	if files["dunlin.log.1"] != string(big) {
		t.Errorf(".1 = %q", files["dunlin.log.1"])
	}
}

func TestWriterCloseIdempotentAndFlushes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dunlin.log")
	w, err := NewWriter(WriterOptions{Filename: path, MaxSize: 1 << 20, MaxBackups: 1})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	if _, err := w.Write([]byte("flush me\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "flush me\n" {
		t.Errorf("content after close = %q", data)
	}
	if _, err := w.Write([]byte("after close\n")); !errors.Is(err, os.ErrClosed) {
		t.Errorf("Write after Close error = %v, want os.ErrClosed", err)
	}
}

func TestWriterConcurrentWrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dunlin.log")
	const (
		goroutines   = 16
		perGoroutine = 80
	)
	w, err := NewWriter(WriterOptions{
		Filename: path, MaxSize: 2048, MaxBackups: 1000,
	})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < perGoroutine; i++ {
				// Fixed-length records let us verify no partial/interleaved lines.
				line := fmt.Sprintf("g=%02d i=%03d payload=xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\n", g, i)
				if _, err := w.Write([]byte(line)); err != nil {
					t.Errorf("Write: %v", err)
					return
				}
			}
		}(g)
	}
	wg.Wait()
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	files := readAll(t, dir, "dunlin.log")
	seen := make(map[string]bool)
	total := 0
	for _, content := range files {
		sc := bufio.NewScanner(strings.NewReader(content))
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "g=") || !strings.Contains(line, " payload=") {
				t.Fatalf("corrupt/interleaved line: %q", line)
			}
			if seen[line] {
				t.Fatalf("duplicate line: %q", line)
			}
			seen[line] = true
			total++
		}
		if err := sc.Err(); err != nil {
			t.Fatalf("scan: %v", err)
		}
	}
	if total != goroutines*perGoroutine {
		t.Fatalf("got %d lines, want %d", total, goroutines*perGoroutine)
	}
	for g := 0; g < goroutines; g++ {
		for i := 0; i < perGoroutine; i++ {
			line := fmt.Sprintf("g=%02d i=%03d payload=xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx", g, i)
			if !seen[line] {
				t.Fatalf("missing line: %q", line)
			}
		}
	}
}

func TestWriterConcurrentWritesWithBackupsLimiting(t *testing.T) {
	// High concurrency with a small backup count exercises deletion and
	// shifting under the lock; we only require that writes never panic, never
	// error, and every kept file contains complete untorn lines.
	dir := t.TempDir()
	path := filepath.Join(dir, "dunlin.log")
	w, err := NewWriter(WriterOptions{Filename: path, MaxSize: 256, MaxBackups: 3, Compress: true})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 60; i++ {
				if _, err := w.Write([]byte(fmt.Sprintf("g=%02d i=%03d\n", g, i))); err != nil {
					t.Errorf("Write: %v", err)
					return
				}
			}
		}(g)
	}
	wg.Wait()
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	files := readAll(t, dir, "dunlin.log")
	if len(files) != 4 {
		t.Fatalf("got %d files, want active + 3 backups: %v", len(files), files)
	}
	for name, content := range files {
		for _, line := range strings.Split(strings.TrimSuffix(content, "\n"), "\n") {
			if !strings.HasPrefix(line, "g=") || len(line) != len("g=00 i=000") {
				t.Errorf("%s has corrupt line %q", name, line)
			}
		}
	}
}

func TestCompressBackupFailureLeavesOriginal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dunlin.log.1")
	if err := os.WriteFile(path, []byte("original\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A directory where the .gz.tmp file should go makes compression fail.
	if err := os.Mkdir(path+".gz.tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := compressBackup(path); err == nil {
		t.Fatal("expected compression to fail")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("original backup was removed on failure: %v", err)
	}
	if string(data) != "original\n" {
		t.Errorf("original backup changed: %q", data)
	}
}

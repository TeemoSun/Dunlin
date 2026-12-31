package sftp

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// benchPath is a realistic absolute path for a user file.
const benchPath = "/home/deploy/projects/dunlin/internal/sftp/transfer.go"

func BenchmarkCleanRemotePath(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := cleanRemotePath("/home/deploy", benchPath); err != nil {
			b.Fatalf("cleanRemotePath: %v", err)
		}
	}
}

func BenchmarkJoinRemote(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := joinRemote("/home/deploy/projects", "release-2026-03-01.tar.gz"); err != nil {
			b.Fatalf("joinRemote: %v", err)
		}
	}
}

func BenchmarkZipEntryName(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := zipEntryName("/home/deploy/projects", "/home/deploy/projects/dunlin/internal/sftp/transfer.go"); err != nil {
			b.Fatalf("zipEntryName: %v", err)
		}
	}
}

func BenchmarkParseRange(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, ok, err := parseRange("bytes=1024-2047", 4096); err != nil || !ok {
			b.Fatalf("parseRange: ok=%v err=%v", ok, err)
		}
	}
}

func BenchmarkContentDisposition(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := contentDisposition("attachment", "release notes (final).tar.gz"); got == "" {
			b.Fatal("empty Content-Disposition")
		}
	}
}

func BenchmarkParseOctalMode(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := parseOctalMode("0644"); err != nil {
			b.Fatalf("parseOctalMode: %v", err)
		}
	}
}

func BenchmarkDetectPreviewKind(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := detectPreviewKind("screenshot.png"); got != PreviewImage {
			b.Fatalf("detectPreviewKind = %q", got)
		}
	}
}

// BenchmarkStreamCopy32KiB measures the fixed-buffer copy loop used by every
// upload/download/copy/zip transfer: 32 KiB buffer, streaming source to sink
// with no whole-file buffering. The "data" sink discards bytes so the number
// reflects the SFTP service's own buffering overhead, not disk or network.
func BenchmarkStreamCopy32KiB(b *testing.B) {
	const size = 4 << 20
	payload := bytes.Repeat([]byte("dunlin-streaming-payload-"), size/24)
	src := bytes.NewReader(payload)
	buf := make([]byte, streamBufferBytes)
	b.ReportAllocs()
	b.SetBytes(int64(len(payload)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		src.Reset(payload)
		if _, err := io.CopyBuffer(io.Discard, struct{ io.Reader }{src}, buf); err != nil {
			b.Fatalf("copy: %v", err)
		}
	}
}

// BenchmarkZipNameSplit exercises splitting a remote path into zip entry
// components for a deeply nested file.
func BenchmarkZipNameSplit(b *testing.B) {
	name := strings.TrimPrefix(benchPath, "/")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if parts := splitZipName(name); len(parts) == 0 {
			b.Fatal("no zip name parts")
		}
	}
}

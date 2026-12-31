package terminal

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"charm.land/cvt"

	"github.com/teemosun/dunlin/backend/internal/hosts"
	"github.com/teemosun/dunlin/backend/internal/termstore"
)

func TestReplayRingKeepsNewestBytes(t *testing.T) {
	r := newReplayRing(10)
	r.append([]byte("abc"))
	if got := string(r.bytes()); got != "abc" || r.len() != 3 || r.wasTruncated() {
		t.Fatalf("after small append: %q len=%d truncated=%v", got, r.len(), r.wasTruncated())
	}
	r.append([]byte("defghij"))
	if got := string(r.bytes()); got != "abcdefghij" || r.len() != 10 || r.wasTruncated() {
		t.Fatalf("exact fill: %q len=%d truncated=%v", got, r.len(), r.wasTruncated())
	}
	r.append([]byte("KLM"))
	if got := string(r.bytes()); got != "defghijKLM" || r.len() != 10 || !r.wasTruncated() {
		t.Fatalf("overflow: %q len=%d truncated=%v", got, r.len(), r.wasTruncated())
	}
	// A single chunk larger than the ring keeps only its tail.
	r.append([]byte("0123456789ABCDEF"))
	if got := string(r.bytes()); got != "6789ABCDEF" || r.len() != 10 || !r.wasTruncated() {
		t.Fatalf("large chunk: %q len=%d truncated=%v", got, r.len(), r.wasTruncated())
	}
	// bytes() returns a copy.
	if !bytes.Equal(r.bytes(), []byte("6789ABCDEF")) {
		t.Fatalf("unexpected bytes: %q", r.bytes())
	}
}

func TestReplayRingWrapsMultipleTimes(t *testing.T) {
	r := newReplayRing(5)
	for _, s := range []string{"ab", "cd", "ef", "gh", "ij", "kl"} {
		r.append([]byte(s))
	}
	if got := string(r.bytes()); got != "hijkl" {
		t.Fatalf("wrapped ring = %q, want hijkl", got)
	}
}

func TestOutQueueInitialFramesAndCap(t *testing.T) {
	q := newOutQueue([]outFrame{
		{text: true, data: []byte("hello")},
		{text: false, tag: TagSnapshot, data: []byte("snap")},
	}, 5)
	// Initial frames are preloaded and the cap includes them.
	frames, ok := q.next()
	if !ok || len(frames) != 2 || string(frames[0].data) != "hello" || string(frames[1].data) != "snap" {
		t.Fatalf("next = %+v ok=%v", frames, ok)
	}
	if err := q.push(outFrame{tag: TagOutput, data: []byte("12345")}, 0); err != nil {
		t.Fatalf("push within cap: %v", err)
	}
	// maxBytes = 5 (buffer) + 9 (initial) = 14; currently 0 queued + 5 pushed.
	if err := q.push(outFrame{tag: TagOutput, data: []byte("1234567890")}, 0); err != errQueueWouldBlock {
		t.Fatalf("push over cap = %v, want errQueueWouldBlock", err)
	}
	q.release(9)
	q.release(5)
	if err := q.push(outFrame{tag: TagOutput, data: []byte("1234567890")}, 0); err != nil {
		t.Fatalf("push after release: %v", err)
	}
}

func TestOutQueueTimeoutAndClose(t *testing.T) {
	q := newOutQueue(nil, 4)
	if err := q.push(outFrame{tag: TagOutput, data: []byte("12345678")}, 0); err != errQueueWouldBlock {
		t.Fatalf("over-cap push = %v", err)
	}
	start := time.Now()
	err := q.push(outFrame{tag: TagOutput, data: []byte("12345678")}, 20*time.Millisecond)
	if err != errQueueTimeout {
		t.Fatalf("blocked push = %v, want timeout", err)
	}
	if time.Since(start) < 15*time.Millisecond {
		t.Fatalf("blocked push returned too quickly: %v", time.Since(start))
	}
	q.discard()
	if err := q.push(outFrame{tag: TagOutput, data: []byte("x")}, 0); err != errQueueClosed {
		t.Fatalf("push after discard = %v", err)
	}
	if frames, ok := q.next(); ok || frames != nil {
		t.Fatalf("next after discard = %+v, %v", frames, ok)
	}
}

func TestBuildInitialFramesOrderAndTags(t *testing.T) {
	replay := bytes.Repeat([]byte("a"), replayChunkBytes+10)
	snap := []byte("\x1b[2Jsnapshot")
	frames := buildInitialFrames(serverHello{Type: msgHello, Protocol: ProtocolVersion}, replay, snap)
	if len(frames) != 4 {
		t.Fatalf("frames = %d, want hello + 2 replay chunks + snapshot", len(frames))
	}
	if !frames[0].text || !strings.Contains(string(frames[0].data), `"type":"hello"`) {
		t.Fatalf("first frame is not hello JSON: %+v", frames[0])
	}
	if frames[1].text || frames[1].tag != TagReplay || len(frames[1].data) != replayChunkBytes {
		t.Fatalf("second frame = %+v", frames[1])
	}
	if frames[2].text || frames[2].tag != TagReplay || len(frames[2].data) != 10 {
		t.Fatalf("third frame = %+v", frames[2])
	}
	if frames[3].text || frames[3].tag != TagSnapshot || string(frames[3].data) != string(snap) {
		t.Fatalf("snapshot frame = %+v", frames[3])
	}
}

func TestSnapshotReproducesScreenAndCursor(t *testing.T) {
	emu := cvt.NewSafeEmulator(20, 4)
	s := &session{
		emulator: emu,
		replay:   newReplayRing(64),
		title:    "fallback",
		cols:     20,
		rows:     4,
	}
	if _, err := emu.Write([]byte("prompt$ ls\r\n\x1b[31mfile\x1b[0m\r\n")); err != nil {
		t.Fatalf("emulator write: %v", err)
	}
	snap, info := s.snapshotLocked()
	text := string(snap)
	if !strings.Contains(text, "prompt$ ls") || !strings.Contains(text, "file") {
		t.Fatalf("snapshot does not contain screen text: %q", text)
	}
	if !strings.Contains(text, "\r\n") {
		t.Fatalf("snapshot lines are not CRLF-joined: %q", text)
	}
	if !strings.Contains(text, "\x1b[2J") {
		t.Fatalf("snapshot does not clear the screen: %q", text)
	}
	if info.Cols != 20 || info.Rows != 4 || info.Title != "fallback" {
		t.Fatalf("snapshot info = %+v", info)
	}
	pos := emu.CursorPosition()
	if info.CursorX != pos.X || info.CursorY != pos.Y {
		t.Fatalf("snapshot cursor = (%d,%d), emulator = (%d,%d)", info.CursorX, info.CursorY, pos.X, pos.Y)
	}
	// The snapshot moves the cursor to the emulator's position (1-based).
	want := "\x1b[" + itoa(pos.Y+1) + ";" + itoa(pos.X+1) + "H"
	if !strings.Contains(text, want) {
		t.Fatalf("snapshot lacks cursor positioning %q: %q", want, text)
	}
	if info.CursorHidden {
		t.Fatalf("cursor should be visible by default")
	}
	if _, err := emu.Write([]byte("\x1b[?25l")); err != nil {
		t.Fatalf("hide cursor: %v", err)
	}
	snap, info = s.snapshotLocked()
	if !info.CursorHidden || !strings.Contains(string(snap), "\x1b[?25l") {
		t.Fatalf("hidden cursor not reflected: info=%+v snap=%q", info, snap)
	}
	// Alternate screen mode is reproduced.
	if _, err := emu.Write([]byte("\x1b[?1049h")); err != nil {
		t.Fatalf("alt screen: %v", err)
	}
	snap, info = s.snapshotLocked()
	if !info.AlternateScreen || !strings.Contains(string(snap), "\x1b[?1049h") {
		t.Fatalf("alt screen not reflected: info=%+v snap=%q", info, snap)
	}
}

func TestNormalizeTitleAndSize(t *testing.T) {
	if got, err := normalizeTitle("  build logs  ", true); err != nil || got != "build logs" {
		t.Fatalf("normalizeTitle = %q, %v", got, err)
	}
	if got, err := normalizeTitle("   ", false); err != nil || got != "" {
		t.Fatalf("optional empty title = %q, %v", got, err)
	}
	if _, err := normalizeTitle("   ", true); err == nil {
		t.Fatal("required empty title accepted")
	}
	if _, err := normalizeTitle(strings.Repeat("x", maxTitleRunes+1), false); err == nil {
		t.Fatal("too-long title accepted")
	}
	if _, err := normalizeTitle("line\nbreak", false); err == nil {
		t.Fatal("control character accepted in title")
	}
	cols, rows, err := normalizeSize(0, 0)
	if err != nil || cols != 80 || rows != 24 {
		t.Fatalf("defaults = %d x %d, %v", cols, rows, err)
	}
	if _, _, err := normalizeSize(-1, 24); err == nil {
		t.Fatal("negative cols accepted")
	}
	if _, _, err := normalizeSize(80, maxSessionRows+1); err == nil {
		t.Fatal("too many rows accepted")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func TestViewFromRecord(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	rec := termstore.Record{
		ID: "abc", Title: "t", HostName: "h", Port: 22, Cols: 80, Rows: 24,
		State: StateEnded, EndReason: EndShellExited, CreatedAt: now, UpdatedAt: now.Add(time.Minute),
	}
	v := viewFromRecord(rec)
	if v.WSURL != "/api/v1/terminal/sessions/abc/ws" || v.Attached || v.EndReason != EndShellExited {
		t.Fatalf("view = %+v", v)
	}
	if v.Quick {
		t.Fatal("saved-host record must not be marked quick")
	}
	rec.Quick = true
	if v := viewFromRecord(rec); !v.Quick {
		t.Fatal("quick flag lost in viewFromRecord")
	}
}

func TestQuickTitle(t *testing.T) {
	if got := quickTitle(hosts.QuickTarget{Address: "192.0.2.10", Port: 22, Username: "deploy"}); got != "deploy@192.0.2.10:22" {
		t.Errorf("IPv4 quick title = %q", got)
	}
	if got := quickTitle(hosts.QuickTarget{Address: "2001:db8::1", Port: 2222, Username: "deploy"}); got != "deploy@[2001:db8::1]:2222" {
		t.Errorf("IPv6 quick title = %q", got)
	}
}

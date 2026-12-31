package terminal

import (
	"bytes"
	"encoding/json"
	"testing"

	"charm.land/cvt"
)

// benchOutput is a representative slice of colored shell output with cursor
// movement and occasional clear-line sequences. It is generated once so the
// benchmark measures the VT/replay/queue paths rather than string building.
var benchOutput = func() []byte {
	line := []byte("\x1b[32muser@host\x1b[0m:\x1b[34m~/project\x1b[0m$ ls -la --color=auto\r\n" +
		"-rw-r--r-- 1 user user  4096 Mar  1 12:00 \x1b[1mREADME.md\x1b[0m\r\n" +
		"drwxr-xr-x 3 user user  4096 Mar  1 12:00 \x1b[34msrc\x1b[0m\r\n" +
		"\x1b[K\x1b[2K\x1b[1G")
	buf := make([]byte, 0, 4096)
	for len(buf) < 4096 {
		buf = append(buf, line...)
	}
	return buf[:4096]
}()

func benchEmulator(cols, rows, scrollback int) *cvt.SafeEmulator {
	emu := cvt.NewSafeEmulator(cols, rows)
	emu.SetScrollbackSize(scrollback)
	return emu
}

func BenchmarkReplayRingAppend(b *testing.B) {
	ring := newReplayRing(2 << 20)
	chunk := benchOutput[:1024]
	b.ReportAllocs()
	b.SetBytes(int64(len(chunk)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ring.append(chunk)
	}
	b.StopTimer()
}

func BenchmarkReplayRingBytes2MiB(b *testing.B) {
	ring := newReplayRing(2 << 20)
	chunk := benchOutput[:4096]
	for ring.len() < ring.capacity {
		ring.append(chunk)
	}
	b.ReportAllocs()
	b.SetBytes(int64(ring.len()))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := ring.bytes(); len(got) != ring.capacity {
			b.Fatalf("replay length = %d, want %d", len(got), ring.capacity)
		}
	}
}

func BenchmarkBuildInitialFrames2MiBReplay(b *testing.B) {
	replay := bytes.Repeat(benchOutput, (2<<20)/len(benchOutput)+1)[:2<<20]
	snapshot := []byte("\x1b[?1049l\x1b[2J\x1b[Hsome screen\r\n\x1b[5;3H\x1b[?25h")
	for _, hello := range []serverHello{
		{Type: msgHello, Protocol: ProtocolVersion, ReplayBytes: len(replay), Snapshot: SnapshotInfo{Cols: 120, Rows: 40}},
	} {
		b.Run("hello", func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if frames := buildInitialFrames(hello, replay, snapshot); len(frames) < 2 {
					b.Fatal("no frames built")
				}
			}
		})
	}
}

func BenchmarkOutQueuePushNext(b *testing.B) {
	// A bounded 256 KiB queue with an active consumer: the steady state of a
	// fast browser reading live output (one 4 KiB chunk per frame).
	chunk := benchOutput
	b.ReportAllocs()
	b.SetBytes(int64(len(chunk)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		q := newOutQueue(nil, 256<<10)
		for j := 0; j < 16; j++ {
			if err := q.push(outFrame{tag: TagOutput, data: chunk}, 0); err != nil {
				b.Fatalf("push: %v", err)
			}
		}
		frames, ok := q.next()
		if !ok || len(frames) != 16 {
			b.Fatalf("next = %d frames, ok=%v", len(frames), ok)
		}
		q.release(16 * len(chunk))
		q.close()
	}
}

func BenchmarkOutQueuePushPopSteady(b *testing.B) {
	// Same queue, but reused across iterations so only push/next/cond wakeups
	// are measured.
	q := newOutQueue(nil, 256<<10)
	chunk := benchOutput
	b.ReportAllocs()
	b.SetBytes(int64(len(chunk)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		q.release(len(chunk))
		if err := q.push(outFrame{tag: TagOutput, data: chunk}, 0); err != nil {
			b.Fatalf("push: %v", err)
		}
		frames, ok := q.next()
		if !ok || len(frames) != 1 {
			b.Fatalf("next = %d frames, ok=%v", len(frames), ok)
		}
	}
	b.StopTimer()
	q.close()
}

func BenchmarkVTEscapedOutputWrite(b *testing.B) {
	emu := benchEmulator(120, 40, 5000)
	defer emu.Close()
	b.ReportAllocs()
	b.SetBytes(int64(len(benchOutput)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := emu.Write(benchOutput); err != nil {
			b.Fatalf("emulator write: %v", err)
		}
	}
}

func BenchmarkSessionFeedNoViewer(b *testing.B) {
	// The SSH reader path for a suspended session: VT emulation + replay ring
	// with no browser attached (the common background-output case).
	s := &session{
		emulator: benchEmulator(120, 40, 5000),
		replay:   newReplayRing(2 << 20),
	}
	defer s.emulator.Close()
	b.ReportAllocs()
	b.SetBytes(int64(len(benchOutput)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.feed(benchOutput)
	}
}

func BenchmarkSessionSnapshot(b *testing.B) {
	s := &session{
		emulator: benchEmulator(120, 40, 5000),
		replay:   newReplayRing(2 << 20),
		title:    "build logs",
		cols:     120,
		rows:     40,
	}
	defer s.emulator.Close()
	for i := 0; i < 200; i++ {
		if _, err := s.emulator.Write(benchOutput); err != nil {
			b.Fatalf("emulator write: %v", err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		snap, info := s.snapshotLocked()
		if len(snap) == 0 || info.Cols != 120 {
			b.Fatal("empty snapshot")
		}
	}
}

func BenchmarkServerHelloEncode(b *testing.B) {
	hello := serverHello{
		Type:                msgHello,
		Protocol:            ProtocolVersion,
		Session:             SessionView{ID: "0123456789abcdef0123456789abcdef", Title: "build", State: StateRunning, Cols: 120, Rows: 40, WSURL: "/api/v1/terminal/sessions/0123456789abcdef0123456789abcdef/ws"},
		HeartbeatIntervalMS: 15000,
		HeartbeatTimeoutMS:  45000,
		ReplayBytes:         2 << 20,
		Snapshot:            SnapshotInfo{Cols: 120, Rows: 40, Title: "build"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := json.Marshal(hello); err != nil {
			b.Fatalf("marshal hello: %v", err)
		}
	}
}

func BenchmarkServerEventEncode(b *testing.B) {
	// Title/ping/state events carry only a few fields; they are emitted for
	// every remote title change and heartbeat.
	ev := serverEvent{Type: msgTitle, Title: "user@host: ~/project"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := json.Marshal(ev); err != nil {
			b.Fatalf("marshal event: %v", err)
		}
	}
}

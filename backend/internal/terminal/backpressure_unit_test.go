package terminal

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"charm.land/cvt"
)

// TestSessionFeedBackpressureReleasesSessionLock verifies the backpressure
// contract documented in README ("SSH 读取协程在会话锁之外等待（不阻塞
// attach/detach/rename）"): when the attachment's output queue is full, feed
// blocks waiting for room but must not hold the session mutex, so attach,
// detach and rename proceed. Draining the queue lets feed complete and the
// output is still applied to the VT emulator and replay ring exactly once.
func TestSessionFeedBackpressureReleasesSessionLock(t *testing.T) {
	m := &Manager{
		logger:             slog.New(slog.NewTextHandler(io.Discard, nil)),
		slowConsumerGraceD: 5 * time.Second,
		outputBufferBytes:  16,
		replayBytes:        1024,
	}
	emu := cvt.NewSafeEmulator(20, 4)
	defer emu.Close()
	s := newSession(m, "bp", time.Now(), emu)
	q := newOutQueue(nil, 16) // 16-byte cap, no writer draining it
	att := &attachment{session: s, queue: q, done: make(chan struct{})}
	s.attached = att

	// First chunk fills the queue. feed takes the session lock, updates the
	// VT state and replay, and pushes the frame.
	first := []byte("1234567890abcdef")
	s.feed(first)
	if q.bytes != len(first) {
		t.Fatalf("queue bytes = %d, want %d", q.bytes, len(first))
	}

	// A second chunk cannot fit: feed must wait outside the session lock.
	second := []byte("ABCDEFGHIJKLMNOP")
	done := make(chan struct{})
	go func() {
		s.feed(second)
		close(done)
	}()

	// The session lock must be free while feed waits. Lock and unlock with a
	// short timeout via a goroutine so a regression (holding the lock across
	// the wait) fails the test instead of hanging it.
	lockAcquired := make(chan struct{})
	go func() {
		s.mu.Lock()
		close(lockAcquired)
		s.mu.Unlock()
	}()
	select {
	case <-lockAcquired:
	case <-time.After(2 * time.Second):
		t.Fatal("feed holds the session lock while waiting for queue space")
	}

	// feed must still be blocked (queue remains full).
	select {
	case <-done:
		t.Fatal("feed returned although the queue was full")
	case <-time.After(50 * time.Millisecond):
	}

	// Drain the queue; feed's blocked push should now succeed and return.
	frames, ok := q.next()
	if !ok {
		t.Fatal("queue has no frames")
	}
	total := 0
	for _, f := range frames {
		total += len(f.data)
	}
	q.release(total)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("feed did not resume after the queue drained")
	}

	// The second chunk reached the VT/replay state and the queue.
	if got := len(s.replay.bytes()); got != len(first)+len(second) {
		t.Fatalf("replay length = %d, want %d", got, len(first)+len(second))
	}
	frames, ok = q.next()
	if !ok || len(frames) != 1 || string(frames[0].data) != string(second) {
		t.Fatalf("queued second frame = %+v, ok=%v", frames, ok)
	}
}

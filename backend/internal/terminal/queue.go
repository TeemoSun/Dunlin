package terminal

import (
	"errors"
	"sync"
	"time"
)

var (
	errQueueClosed     = errors.New("terminal: output queue closed")
	errQueueWouldBlock = errors.New("terminal: output queue full")
	errQueueTimeout    = errors.New("terminal: output queue push timed out")
)

// outFrame is one frame queued for a browser attachment.
type outFrame struct {
	text bool
	tag  byte
	data []byte
}

// outQueue is a byte-bounded FIFO between the SSH reader/event producers and
// the WebSocket writer. Producers never block while the session lock is held:
// a full queue makes feed wait outside the lock, which is the backpressure
// signal that eventually reaches the remote shell.
type outQueue struct {
	mu       sync.Mutex
	cond     *sync.Cond
	frames   []outFrame
	bytes    int
	maxBytes int
	closed   bool
}

// newOutQueue creates a queue preloaded with initial frames. The byte cap is
// the configured output buffer plus the initial frames (hello/replay/snapshot)
// so the handshake can never be dropped by the cap.
func newOutQueue(initial []outFrame, outputBufferBytes int) *outQueue {
	q := &outQueue{}
	q.cond = sync.NewCond(&q.mu)
	total := 0
	for _, f := range initial {
		total += len(f.data)
	}
	q.maxBytes = outputBufferBytes + total
	q.frames = append(q.frames, initial...)
	q.bytes = total
	return q
}

// push appends a frame. wait <= 0 only tries; a positive wait blocks until
// there is room, the wait expires (errQueueTimeout) or the queue is closed
// (errQueueClosed).
func (q *outQueue) push(f outFrame, wait time.Duration) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return errQueueClosed
	}
	if q.bytes+len(f.data) > q.maxBytes {
		if wait <= 0 {
			return errQueueWouldBlock
		}
		deadline := time.Now().Add(wait)
		timer := time.AfterFunc(wait, func() {
			q.mu.Lock()
			q.cond.Broadcast()
			q.mu.Unlock()
		})
		defer timer.Stop()
		for !q.closed && q.bytes+len(f.data) > q.maxBytes {
			if !time.Now().Before(deadline) {
				return errQueueTimeout
			}
			q.cond.Wait()
		}
		if q.closed {
			return errQueueClosed
		}
	}
	q.frames = append(q.frames, f)
	q.bytes += len(f.data)
	q.cond.Broadcast()
	return nil
}

// next returns the frames queued so far and clears the pending list. It
// blocks until frames are available or the queue is closed and empty.
func (q *outQueue) next() ([]outFrame, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.frames) == 0 && !q.closed {
		q.cond.Wait()
	}
	if len(q.frames) == 0 {
		return nil, false
	}
	frames := q.frames
	q.frames = nil
	return frames, true
}

// release accounts for bytes that have been written and wakes blocked
// producers/waiter.
func (q *outQueue) release(n int) {
	q.mu.Lock()
	q.bytes -= n
	if q.bytes < 0 {
		q.bytes = 0
	}
	q.cond.Broadcast()
	q.mu.Unlock()
}

// discard drops all queued frames and wakes everyone.
func (q *outQueue) discard() {
	q.mu.Lock()
	q.frames = nil
	q.bytes = 0
	q.closed = true
	q.cond.Broadcast()
	q.mu.Unlock()
}

// close stops accepting new frames; the writer drains what is queued.
func (q *outQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.cond.Broadcast()
	q.mu.Unlock()
}

// waitDrained waits up to d for queued frames to be written.
func (q *outQueue) waitDrained(d time.Duration) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.bytes == 0 {
		return
	}
	deadline := time.Now().Add(d)
	timer := time.AfterFunc(d, func() {
		q.mu.Lock()
		q.cond.Broadcast()
		q.mu.Unlock()
	})
	defer timer.Stop()
	for q.bytes > 0 && time.Now().Before(deadline) {
		q.cond.Wait()
	}
}

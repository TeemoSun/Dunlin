package terminal

// replayRing is a bounded byte ring that keeps the most recent raw terminal
// output so a reattaching browser can replay it before the VT snapshot.
//
// It is not safe for concurrent use: callers hold the owning session's mutex.
type replayRing struct {
	buf       []byte
	start     int
	length    int
	capacity  int
	truncated bool
}

// newReplayRing creates a ring holding at most capacity bytes.
func newReplayRing(capacity int) *replayRing {
	if capacity < 1 {
		capacity = 1
	}
	return &replayRing{capacity: capacity}
}

// append adds p, dropping the oldest bytes when the ring is full and marking
// the ring as truncated.
func (r *replayRing) append(p []byte) {
	if len(p) == 0 || r.capacity == 0 {
		return
	}
	if len(p) >= r.capacity {
		// The new chunk alone fills the ring; keep its tail.
		if r.buf == nil {
			r.buf = make([]byte, r.capacity)
		}
		copy(r.buf, p[len(p)-r.capacity:])
		r.start = 0
		r.length = r.capacity
		r.truncated = true
		return
	}
	if r.buf == nil {
		r.buf = make([]byte, r.capacity)
	}
	drop := r.length + len(p) - r.capacity
	if drop > 0 {
		r.start = (r.start + drop) % r.capacity
		r.length -= drop
		r.truncated = true
	}
	end := (r.start + r.length) % r.capacity
	first := copy(r.buf[end:], p)
	copy(r.buf, p[first:])
	r.length += len(p)
}

// bytes returns a copy of the retained bytes, oldest first.
func (r *replayRing) bytes() []byte {
	if r.length == 0 {
		return nil
	}
	out := make([]byte, r.length)
	first := copy(out, r.buf[r.start:min(r.start+r.length, r.capacity)])
	copy(out[first:], r.buf[:r.length-first])
	return out
}

// len returns the number of retained bytes.
func (r *replayRing) len() int { return r.length }

// wasTruncated reports whether older bytes were dropped.
func (r *replayRing) wasTruncated() bool { return r.truncated }

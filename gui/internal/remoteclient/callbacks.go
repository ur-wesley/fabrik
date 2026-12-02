package remoteclient

import "sync"

// callbackQueue is an unbounded FIFO of callbacks. Push never blocks, so the
// socket's read loop can always keep reading even when the consumer is stuck.
type callbackQueue struct {
	mu     sync.Mutex
	items  []func()
	closed bool
	// signal holds at most one wake-up. A consumer that finds the queue empty
	// waits on it. A push that finds a wake-up already pending does not block.
	signal chan struct{}
}

func newCallbackQueue() *callbackQueue {
	return &callbackQueue{signal: make(chan struct{}, 1)}
}

// push appends fn. It is dropped once the queue is closed.
func (q *callbackQueue) push(fn func()) {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.items = append(q.items, fn)
	q.mu.Unlock()
	q.wake()
}

// close stops accepting callbacks. Pop still returns what is already queued.
func (q *callbackQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.wake()
}

func (q *callbackQueue) wake() {
	select {
	case q.signal <- struct{}{}:
	default:
	}
}

// pop returns the oldest callback. It blocks while the queue is empty. It
// returns false once the queue is closed and drained, or when stop is closed.
func (q *callbackQueue) pop(stop <-chan struct{}) (func(), bool) {
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			fn := q.items[0]
			q.items[0] = nil
			q.items = q.items[1:]
			q.mu.Unlock()
			return fn, true
		}
		closed := q.closed
		q.mu.Unlock()
		if closed {
			return nil, false
		}
		select {
		case <-q.signal:
		case <-stop:
			return nil, false
		}
	}
}

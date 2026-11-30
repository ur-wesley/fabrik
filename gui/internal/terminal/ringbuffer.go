package terminal

import "sync"

type ringBuffer struct {
	mu   sync.Mutex
	data []byte
	cap  int
}

func newRingBuffer(capacity int) *ringBuffer {
	if capacity <= 0 {
		capacity = ringBufferBytes
	}
	return &ringBuffer{cap: capacity}
}

func (b *ringBuffer) Write(chunk []byte) {
	if len(chunk) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(chunk) >= b.cap {
		b.data = append(b.data[:0], chunk[len(chunk)-b.cap:]...)
		return
	}
	total := len(b.data) + len(chunk)
	if total > b.cap {
		drop := total - b.cap
		copy(b.data, b.data[drop:])
		b.data = b.data[:len(b.data)-drop]
	}
	b.data = append(b.data, chunk...)
}

func (b *ringBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.data)
}

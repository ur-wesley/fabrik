package terminal

import "sync"

type ringBuffer struct {
	data []byte
	cap  int
	mu   sync.Mutex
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
		tail := chunk[len(chunk)-b.cap:]
		for len(tail) > 0 && (tail[0]&0xC0) == 0x80 {
			tail = tail[1:]
		}
		b.data = append(b.data[:0], tail...)
		return
	}
	total := len(b.data) + len(chunk)
	if total > b.cap {
		drop := total - b.cap
		for drop < len(b.data) && (b.data[drop]&0xC0) == 0x80 {
			drop++
		}
		if drop >= len(b.data) {
			b.data = b.data[:0]
		} else {
			copy(b.data, b.data[drop:])
			b.data = b.data[:len(b.data)-drop]
		}
	}
	b.data = append(b.data, chunk...)
}

func (b *ringBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.data)
}

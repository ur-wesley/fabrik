package trimproxy

import (
	"container/list"
	"crypto/sha256"
	"sync"
	"sync/atomic"
)

const (
	// defaultBlockCacheEntries bounds the number of remembered block results.
	defaultBlockCacheEntries = 512
	// defaultBlockCacheBytes bounds the total size of remembered outputs.
	defaultBlockCacheBytes = 32 << 20
)

// blockKey identifies one trim2.Compress result: the exact block text, the
// query it was trimmed against, and the operating point. A block whose text,
// query, and mode all match must produce the same output, so the cache never
// changes what the proxy sends.
type blockKey struct {
	text  [32]byte
	query [32]byte
	mode  string
}

// blockValue is one cached compression outcome. changed is false when the
// block compressed to nothing worth sending, which is itself worth remembering.
type blockValue struct {
	output       string
	removedLines int
	savedChars   int
	changed      bool
}

// blockCache is a bounded LRU of compression results. Multi-turn LLM requests
// resend the same historical tool_result blocks on every turn; caching keeps
// the proxy from re-running trim2.Compress over the same bytes each time.
type blockCache struct {
	mu       sync.Mutex
	ll       *list.List
	items    map[blockKey]*list.Element
	bytes    int
	maxItems int
	maxBytes int
	hits     atomic.Int64
	misses   atomic.Int64
}

// cachedBlock pairs a key with its value inside the LRU list.
type cachedBlock struct {
	key   blockKey
	value blockValue
}

func newBlockCache(maxItems, maxBytes int) *blockCache {
	return &blockCache{
		ll:       list.New(),
		items:    make(map[blockKey]*list.Element, maxItems),
		maxItems: maxItems,
		maxBytes: maxBytes,
	}
}

// blockKeyFor hashes the block text and query once per request block.
func blockKeyFor(text, query, mode string) blockKey {
	return blockKey{text: sha256.Sum256([]byte(text)), query: sha256.Sum256([]byte(query)), mode: mode}
}

// get returns the cached value and marks it most-recently used.
func (c *blockCache) get(k blockKey) (blockValue, bool) {
	if c == nil {
		return blockValue{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[k]
	if !ok {
		c.misses.Add(1)
		return blockValue{}, false
	}
	c.ll.MoveToFront(el)
	c.hits.Add(1)
	return el.Value.(*cachedBlock).value, true
}

// put records a value, evicting least-recently used entries past either cap.
func (c *blockCache) put(k blockKey, v blockValue) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[k]; ok {
		cb := el.Value.(*cachedBlock)
		c.bytes += len(v.output) - len(cb.value.output)
		cb.value = v
		c.ll.MoveToFront(el)
	} else {
		el = c.ll.PushFront(&cachedBlock{key: k, value: v})
		c.items[k] = el
		c.bytes += len(v.output)
	}
	for c.ll.Len() > c.maxItems || c.bytes > c.maxBytes {
		back := c.ll.Back()
		if back == nil {
			break
		}
		cb := back.Value.(*cachedBlock)
		c.bytes -= len(cb.value.output)
		c.ll.Remove(back)
		delete(c.items, cb.key)
	}
}

// len reports the current entry count (tests and status only).
func (c *blockCache) len() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ll.Len()
}

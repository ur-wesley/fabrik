package sqliteutil

// DSN builds the modernc.org/sqlite connection string shared by every store.
//
// The connection-level pragmas travel in the DSN so each connection the
// database/sql pool opens gets them, not just the first one that
// setPragmas happens to touch:
//   - foreign_keys(1): enforce declared keys
//   - journal_mode(WAL): readers never block the writer
//   - synchronous(NORMAL): WAL-safe durability without an fsync per commit
//   - cache_size(-16000): 16 MiB page cache per connection (negative = KiB)
//   - busy_timeout(5000): wait instead of failing on a held lock
//   - _txlock=immediate: take the RESERVED lock up front (no read->write upgrade)
func DSN(path string) string {
	return path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)&_pragma=cache_size(-16000)" +
		"&_pragma=busy_timeout(5000)&_txlock=immediate"
}

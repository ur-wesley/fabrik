// Package store is shared by services using the polyglot fixture.
package store

// Fetch loads a record by key.
func Fetch(key string) string {
	return lookup(key)
}

func lookup(key string) string {
	return key
}

// Counter tracks totals.
type Counter struct {
	N int
}

// Inc bumps the counter.
func (c *Counter) Inc() int {
	c.N++
	return c.N
}

// SameName exists in Go too (ambiguity candidate).
func SameName() string { return "go" }

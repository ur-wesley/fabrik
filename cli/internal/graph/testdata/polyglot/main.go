package main

import (
	"fmt"

	"example.com/polyglot/store"
)

// Run exercises the store package.
func Run() {
	c := &store.Counter{}
	fmt.Println(store.Fetch("k"), store.SameName())
	c.Inc()
	Other()
	fmt.Println(SameName())
}

// SameName is the ambiguous duplicate (same short name, another file).
func SameName() string { return "main" }

func Other() {}

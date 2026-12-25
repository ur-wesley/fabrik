//go:build !headless && !server

package main

// runEntry is the desktop entry point.
func runEntry() error { return run() }

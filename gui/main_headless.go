//go:build headless

package main

import "os"

func main() {
	os.Exit(runServerCLI(os.Args[1:]))
}

package main

import (
	"os"
)

// repoDirFlag is the persistent --repo override shared by all commands.
//
//nolint:gochecknoglobals // cobra persistent flag storage: single process-wide CLI flag.
var repoDirFlag string

func repoStartDir() string {
	if repoDirFlag != "" {
		return repoDirFlag
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

//go:build !windows

package selfupdate

import (
	"fmt"
	"os"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
)

// swap installs bin over exe without ever writing onto exe directly:
//  1. copy bin to exe.new (same directory, so the final rename is atomic)
//  2. rename exe to exe.old (kept as the rollback copy)
//  3. rename exe.new to exe
//
// On failure the previous binary is restored and exe.new is removed. The
// running process keeps its old image; the new one takes effect on next launch.
// Returns an empty note on success.
func swap(exe, bin string) (string, error) {
	old := exe + ".old"
	staged := exe + ".new"

	if rmErr := os.Remove(staged); rmErr != nil && !os.IsNotExist(rmErr) {
		return "", rmErr
	}
	if err := fileutil.CopyFile(bin, staged, fileutil.ExePerm); err != nil {
		if rmErr := os.Remove(staged); rmErr != nil && !os.IsNotExist(rmErr) {
			return "", rmErr
		}
		return "", fmt.Errorf("stage new binary: %w", err)
	}
	// stale rollback from a previous run (skip directories so Rename fails cleanly)
	if st, lerr := os.Lstat(old); lerr == nil && !st.IsDir() {
		if rmErr := os.Remove(old); rmErr != nil && !os.IsNotExist(rmErr) {
			if cleanErr := os.Remove(staged); cleanErr != nil && !os.IsNotExist(cleanErr) {
				return "", cleanErr
			}
			return "", rmErr
		}
	}
	if err := os.Rename(exe, old); err != nil {
		if rmErr := os.Remove(staged); rmErr != nil && !os.IsNotExist(rmErr) {
			return "", rmErr
		}
		return "", fmt.Errorf("backup current binary: %w", err)
	}
	if err := os.Rename(staged, exe); err != nil {
		if rbErr := os.Rename(old, exe); rbErr != nil {
			return "", fmt.Errorf("install new binary: %w", err)
		}
		if rmErr := os.Remove(staged); rmErr != nil && !os.IsNotExist(rmErr) {
			return "", rmErr
		}
		return "", fmt.Errorf("install new binary: %w", err)
	}
	return "", nil
}

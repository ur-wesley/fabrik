//go:build !windows

package selfupdate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSwapUnixAtomic(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(t *testing.T, exe string) (bin string)
		wantErr string
	}{
		{
			name: "swaps_and_keeps_backup",
			prepare: func(t *testing.T, exe string) string {
				return fakeExe(t, "new-binary")
			},
		},
		{
			name: "backup_failure_leaves_exe_untouched",
			prepare: func(t *testing.T, exe string) string {
				// exe.old as a non-empty directory makes the backup rename fail.
				require.NoError(t, os.MkdirAll(filepath.Join(exe+".old", "keep"), 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(exe+".old", "keep", "f"), []byte("x"), 0o644))
				return fakeExe(t, "new-binary")
			},
			wantErr: "backup current binary",
		},
		{
			name: "missing_source_fails_before_touching_exe",
			prepare: func(t *testing.T, exe string) string {
				return filepath.Join(t.TempDir(), "does-not-exist")
			},
			wantErr: "stage new binary",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exe := fakeExe(t, "old-binary")
			bin := tc.prepare(t, exe)

			_, err := swap(exe, bin)
			assert.NoFileExists(t, exe+".new", "staged file must never be left behind")
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				got, rerr := os.ReadFile(exe)
				require.NoError(t, rerr)
				assert.Equal(t, "old-binary", string(got), "running binary must be untouched on failure")
				return
			}
			require.NoError(t, err)
			got, rerr := os.ReadFile(exe)
			require.NoError(t, rerr)
			assert.Equal(t, "new-binary", string(got))
			rollback, rerr := os.ReadFile(exe + ".old")
			require.NoError(t, rerr)
			assert.Equal(t, "old-binary", string(rollback))
		})
	}
}

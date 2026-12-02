package remoteserver

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLookupDistinguishesUnknownFromUnreadable(t *testing.T) {
	dir := t.TempDir()
	ds, err := OpenDeviceStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := ds.add("Laptop", "dev-l")
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Unix(1_000_000, 0)
	ds.now = func() time.Time { return clock }

	dev, found, err := ds.Lookup(token)
	if err != nil || !found || dev.ID != "dev-l" {
		t.Fatalf("Lookup(valid) = %+v, %v, %v", dev, found, err)
	}
	if _, found, err := ds.Lookup("fbt_unknown"); err != nil || found {
		t.Fatalf("Lookup(unknown) found=%v err=%v, want false, nil", found, err)
	}

	path := filepath.Join(dir, devicesFileName)
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(2 * freshnessInterval) // past the freshness window, so the file is read again
	if _, found, err := ds.Lookup(token); err == nil || found {
		t.Fatalf("Lookup(corrupt) found=%v err=%v, want error", found, err)
	}
	if _, ok := ds.Verify(token); ok {
		t.Fatal("Verify must fail closed on a read error")
	}

	if err := os.WriteFile(path, good, 0o600); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(2 * freshnessInterval)
	if _, found, err := ds.Lookup(token); err != nil || !found {
		t.Fatalf("Lookup after restore found=%v err=%v", found, err)
	}
}

// TestLookupThrottlesFreshnessStat: Lookup stats devices.json at most once per freshnessInterval. LookupFresh
// always stats. In-process changes apply at once, without waiting for the interval.
func TestLookupThrottlesFreshnessStat(t *testing.T) {
	ds, err := OpenDeviceStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := ds.add("Laptop", "dev-throttle")
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Unix(1_000_000, 0)
	ds.now = func() time.Time { return clock }
	stats := 0
	ds.statFile = func(path string) (fileStamp, error) {
		stats++
		return statStamp(path)
	}

	for i := 0; i < 5; i++ {
		if _, found, err := ds.Lookup(token); err != nil || !found {
			t.Fatalf("Lookup %d found=%v err=%v", i, found, err)
		}
	}
	if stats != 1 {
		t.Fatalf("five lookups in one instant stat %d times, want 1", stats)
	}

	clock = clock.Add(freshnessInterval - time.Millisecond)
	if _, _, err := ds.Lookup(token); err != nil || stats != 1 {
		t.Fatalf("lookup inside the interval stat count = %d, want 1 (err %v)", stats, err)
	}
	clock = clock.Add(time.Millisecond)
	if _, _, err := ds.Lookup(token); err != nil || stats != 2 {
		t.Fatalf("lookup after the interval stat count = %d, want 2 (err %v)", stats, err)
	}

	if _, _, err := ds.LookupFresh(token); err != nil || stats != 3 {
		t.Fatalf("LookupFresh stat count = %d, want 3 (err %v)", stats, err)
	}

	// An in-process change applies at once, even inside the interval.
	if _, err := ds.SetPermissions("dev-throttle", mustPreset(t, "view")); err != nil {
		t.Fatal(err)
	}
	dev, found, err := ds.Lookup(token)
	if err != nil || !found || dev.EffectivePermissions().Preset != "view" {
		t.Fatalf("after SetPermissions preset = %q found=%v err=%v, want view", dev.EffectivePermissions().Preset, found, err)
	}
}

func mustPreset(t *testing.T, name string) Permissions {
	t.Helper()
	p, err := PresetPermissions(name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

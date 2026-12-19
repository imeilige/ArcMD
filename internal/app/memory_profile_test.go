package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWriteMemoryProfile(t *testing.T) {
	dir := t.TempDir()
	snapshot := memoryProfileSnapshot{
		Version: Version,
		Time:    time.Date(2026, 12, 3, 14, 0, 0, 123000000, time.FixedZone("CST", 8*60*60)),
		PID:     os.Getpid(),
	}
	heap, summary, err := writeMemoryProfile(dir, snapshot)
	if err != nil {
		t.Fatalf("writeMemoryProfile: %v", err)
	}
	for _, path := range []string{heap, summary} {
		info, statErr := os.Stat(path)
		if statErr != nil {
			t.Fatalf("stat %s: %v", path, statErr)
		}
		if info.Size() == 0 {
			t.Fatalf("profile file %s is empty", path)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("profile file %s mode = %o, want 600", path, mode)
		}
	}
	data, err := os.ReadFile(filepath.Clean(summary))
	if err != nil {
		t.Fatal(err)
	}
	var decoded memoryProfileSnapshot
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	if decoded.PID != snapshot.PID || decoded.Version != Version {
		t.Fatalf("summary identity = pid %d version %q, want pid %d version %q", decoded.PID, decoded.Version, snapshot.PID, Version)
	}
}

func TestMemoryProfileDirectoryIsOptIn(t *testing.T) {
	t.Setenv("ARCMD_MEM_PROFILE_DIR", "")
	a := &App{cfg: Config{ConfigDir: filepath.Join(t.TempDir(), "config")}}
	if got := a.memoryProfileDirectory(); got != "" {
		t.Fatalf("default memory profile directory = %q, want disabled", got)
	}
	custom := filepath.Join(t.TempDir(), "profiles")
	t.Setenv("ARCMD_MEM_PROFILE_DIR", custom)
	if got := a.memoryProfileDirectory(); got != custom {
		t.Fatalf("custom memory profile directory = %q, want %q", got, custom)
	}
	t.Setenv("ARCMD_MEM_PROFILE_DIR", "default")
	want := filepath.Join(a.cfg.ConfigDir, "memory-profiles")
	if got := a.memoryProfileDirectory(); got != want {
		t.Fatalf("default memory profile directory = %q, want %q", got, want)
	}
}

func TestMemoryProfileSnapshot(t *testing.T) {
	a, _ := newTestApp(t)
	a.refreshSearch()
	snapshot := a.memoryProfileSnapshot()
	if snapshot.Version != Version || snapshot.PID != os.Getpid() {
		t.Fatalf("snapshot identity = %+v", snapshot)
	}
	if snapshot.App.Sessions == 0 || snapshot.Search.Documents == 0 {
		t.Fatalf("snapshot did not capture live app state: %+v", snapshot)
	}
}

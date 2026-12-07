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

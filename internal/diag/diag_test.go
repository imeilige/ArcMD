package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOptInAndThreshold(t *testing.T) {
	t.Setenv("ARCMD_DIAG", "")
	if err := Init(filepath.Join(t.TempDir(), "disabled.log")); err != nil || Enabled() {
		t.Fatalf("diagnostics unexpectedly enabled: %v", err)
	}
	t.Setenv("ARCMD_DIAG", "1")
	path := filepath.Join(t.TempDir(), "perf.log")
	if err := Init(path); err != nil {
		t.Fatal(err)
	}
	defer Close()
	Slow("fast", time.Now(), time.Hour, func() string { return "hidden" })
	Slow("slow", time.Now().Add(-time.Second), time.Millisecond, func() string { return "visible" })
	Close()
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "visible") || strings.Contains(string(data), "hidden") {
		t.Fatalf("unexpected log: %q err=%v", data, err)
	}
}

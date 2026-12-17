package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSlowWritesOnlyWhenAboveThreshold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "perf.log")
	if err := Init(path); err != nil {
		t.Fatal(err)
	}
	defer Close()

	Slow("fast", time.Now(), time.Hour, func() string { return "should not appear" })
	Slow("slow", time.Now().Add(-25*time.Millisecond), 10*time.Millisecond, func() string { return "visible" })
	Close()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	log := string(data)
	if strings.Contains(log, "should not appear") {
		t.Fatalf("fast operation was logged: %q", log)
	}
	if !strings.Contains(log, "slow") || !strings.Contains(log, "visible") {
		t.Fatalf("slow operation was not logged: %q", log)
	}
}

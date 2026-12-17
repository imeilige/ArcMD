// Package diag writes opt-in timing diagnostics for interactive performance
// investigations. It is deliberately independent of the UI and domain
// packages so any layer can call it without creating an import cycle.
package diag

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxLogBytes = 8 << 20
	keepBytes   = 2 << 20
)

var (
	enabled atomic.Bool
	mu      sync.Mutex
	out     *os.File
)

// Init opens path for append and enables timing logs. An oversized log is
// rolled to path+".1"; only its tail is kept so recent events survive.
func Init(path string) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogBytes {
		if data, rerr := os.ReadFile(path); rerr == nil {
			start := max(0, len(data)-keepBytes)
			_ = os.WriteFile(path+".1", data[start:], 0o600)
		}
		_ = os.Remove(path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	mu.Lock()
	if out != nil {
		_ = out.Close()
	}
	out = f
	mu.Unlock()
	enabled.Store(true)
	return nil
}

// Close flushes the current log file and disables further writes.
func Close() {
	enabled.Store(false)
	mu.Lock()
	defer mu.Unlock()
	if out != nil {
		_ = out.Sync()
		_ = out.Close()
		out = nil
	}
}

// Enabled reports whether timing logs are being collected.
func Enabled() bool { return enabled.Load() }

// Logf appends one timestamped diagnostic line.
func Logf(kind, format string, args ...any) {
	if !enabled.Load() {
		return
	}
	line := fmt.Sprintf("%s %-18s %s\n", time.Now().Format("15:04:05.000000"), kind, fmt.Sprintf(format, args...))
	mu.Lock()
	if out != nil {
		_, _ = out.WriteString(line)
	}
	mu.Unlock()
}

// Slow logs a completed operation only when it took at least min. detail is
// evaluated after the threshold check, so fast frames do not build log text.
func Slow(kind string, start time.Time, min time.Duration, detail func() string) {
	if !enabled.Load() {
		return
	}
	elapsed := time.Since(start)
	if elapsed < min {
		return
	}
	Logf(kind, "took=%s %s", elapsed.Round(10*time.Microsecond), detail())
}

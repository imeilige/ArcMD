// Package diag writes opt-in timing diagnostics for performance investigations.
package diag

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

const maxLogBytes = 8 << 20

var enabled atomic.Bool
var mu sync.Mutex
var out *os.File

// Init enables logging only when ARCMD_DIAG is explicitly set. An empty path
// leaves diagnostics disabled without returning an error.
func Init(path string) error {
	if os.Getenv("ARCMD_DIAG") == "" || path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogBytes {
		if data, readErr := os.ReadFile(path); readErr == nil {
			start := max(0, len(data)-(2<<20))
			_ = os.WriteFile(path+".1", data[start:], 0o600)
		}
		_ = os.Remove(path)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	mu.Lock()
	if out != nil {
		_ = out.Close()
	}
	out = file
	mu.Unlock()
	enabled.Store(true)
	return nil
}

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

func Enabled() bool { return enabled.Load() }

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

func Slow(kind string, start time.Time, min time.Duration, detail func() string) {
	if !enabled.Load() || time.Since(start) < min {
		return
	}
	Logf(kind, "took=%s %s", time.Since(start).Round(10*time.Microsecond), detail())
}

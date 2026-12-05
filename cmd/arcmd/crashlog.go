package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
)

const maxCrashLogBytes = 1 << 20 // 1 MiB

// installCrashLog configures Go's runtime crash output to append unhandled
// panics and fatal runtime errors to crash.log inside configDir so GUI builds
// without an attached console (such as Windows -H windowsgui) keep stack traces.
func installCrashLog(configDir string) error {
	if configDir == "" {
		return nil
	}
	f, err := openCrashLogFile(filepath.Join(configDir, "crash.log"))
	if err != nil {
		return err
	}
	defer f.Close()
	return debug.SetCrashOutput(f, debug.CrashOptions{})
}

func openCrashLogFile(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if info, err := os.Stat(path); err == nil && info.Size() > maxCrashLogBytes {
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	return os.OpenFile(path, flags, 0o600)
}

// recordFatalError appends a timestamped startup or runtime failure record to
// crash.log inside configDir (falling back to os.TempDir when configDir is
// unavailable) and returns the log path that was written.
func recordFatalError(configDir, phase string, err error) string {
	if err == nil {
		return ""
	}
	if phase == "" {
		phase = "startup"
	}
	candidates := make([]string, 0, 2)
	if configDir != "" {
		candidates = append(candidates, filepath.Join(configDir, "crash.log"))
	}
	candidates = append(candidates, filepath.Join(os.TempDir(), "ArcMD-crash.log"))

	entry := fmt.Sprintf("%s [fatal:%s] %v\n", time.Now().Format(time.RFC3339), phase, err)
	for _, path := range candidates {
		f, oerr := openCrashLogFile(path)
		if oerr != nil {
			continue
		}
		_, werr := f.WriteString(entry)
		cerr := f.Close()
		if werr == nil && cerr == nil {
			return path
		}
	}
	return ""
}

func formatStartupErrorMessage(phase string, err error, logPath string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "ArcMD 无法启动 (%s) / ArcMD failed to start (%s):\n\n%v", phase, phase, err)
	if logPath != "" {
		fmt.Fprintf(&b, "\n\n错误日志已保存至 / Log saved to:\n%s", logPath)
	}
	return b.String()
}

func fatalStartup(configDir, phase string, err error) {
	logPath := recordFatalError(configDir, phase, err)
	fmt.Fprintf(os.Stderr, "ArcMD failed (%s): %v\n", phase, err)
	if logPath != "" {
		fmt.Fprintf(os.Stderr, "Details written to: %s\n", logPath)
	}
	showStartupErrorDialog("ArcMD", formatStartupErrorMessage(phase, err, logPath))
	os.Exit(1)
}

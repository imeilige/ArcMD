package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestInstallCrashLogCreatesAndTruncatesOversizedLog(t *testing.T) {
	dir := t.TempDir()
	// Register after t.TempDir so LIFO cleanup releases the runtime crashFD
	// handle before TempDir removes crash.log on Windows.
	t.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })

	logPath := filepath.Join(dir, "crash.log")
	if err := installCrashLog(dir); err != nil {
		t.Fatalf("installCrashLog: %v", err)
	}
	if _, err := os.Stat(logPath); err != nil {
		t.Fatalf("expected crash.log to exist: %v", err)
	}

	// Oversized logs are truncated on the next launch so disk usage stays bounded.
	big := bytes.Repeat([]byte("x"), maxCrashLogBytes+128)
	if err := os.WriteFile(logPath, big, 0o600); err != nil {
		t.Fatalf("seed big crash.log: %v", err)
	}
	if err := installCrashLog(dir); err != nil {
		t.Fatalf("re-installCrashLog: %v", err)
	}
	info, err := os.Stat(logPath)
	if err != nil {
		t.Fatalf("stat truncated crash.log: %v", err)
	}
	if info.Size() != 0 {
		t.Fatalf("expected oversized crash.log to be truncated, got %d bytes", info.Size())
	}
}

func TestRecordFatalErrorAppendsAlongsideCrashOutputAndFormatsMessage(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })

	if err := installCrashLog(dir); err != nil {
		t.Fatalf("installCrashLog: %v", err)
	}

	wantErr := errors.New("eval symlink failed on junction")
	written := recordFatalError(dir, "startup", wantErr)
	wantPath := filepath.Join(dir, "crash.log")
	if written != wantPath {
		t.Fatalf("recordFatalError path = %q; want %q", written, wantPath)
	}
	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("read crash.log: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "[fatal:startup]") || !strings.Contains(text, wantErr.Error()) {
		t.Fatalf("unexpected crash.log content: %q", text)
	}

	msg := formatStartupErrorMessage("startup", wantErr, written)
	if !strings.Contains(msg, wantErr.Error()) || !strings.Contains(msg, written) {
		t.Fatalf("formatted startup message missing details: %q", msg)
	}
}

func TestRecordFatalErrorFallsBackWhenConfigDirUnavailable(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("TMPDIR", tmp)
	blocker := filepath.Join(tmp, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	written := recordFatalError(filepath.Join(blocker, "config"), "config", errors.New("home lookup failed"))
	want := filepath.Join(tmp, "ArcMD-crash.log")
	if written != want {
		t.Fatalf("fallback crash log = %q; want %q", written, want)
	}
	if _, err := os.Stat(written); err != nil {
		t.Fatalf("fallback crash log missing at %q: %v", written, err)
	}
}

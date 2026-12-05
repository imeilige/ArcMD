package cliinstall

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func createFakeArcMDBinary(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho arcmd\n"), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}
	return p
}

func TestUnixInstallSystemBinAndUninstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix-only test")
	}
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	sysBin := filepath.Join(tmp, "sysbin")
	appDir := filepath.Join(tmp, "app")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sysBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	binV1 := createFakeArcMDBinary(t, appDir, "arcmd")
	binV2 := createFakeArcMDBinary(t, appDir, "arcmd-v2")

	opts := Options{
		HomeDir:      home,
		SystemBinDir: sysBin,
		PathEnv:      sysBin,
		PathEnvSet:   true,
		Shell:        "/bin/zsh",
	}

	// Initially not installed.
	st := Status(opts)
	if st.Installed || st.InPATH {
		t.Fatalf("expected uninstalled initially, got %+v", st)
	}

	// Install prefers writable SystemBinDir and does not touch shell profiles when already in PATH.
	st, err := Install(binV1, opts)
	if err != nil {
		t.Fatalf("Install v1: %v", err)
	}
	wantLink := filepath.Join(sysBin, "arcmd")
	if !st.Installed || !st.InPATH || st.NeedsRestart {
		t.Fatalf("expected installed & in PATH without restart, got %+v", st)
	}
	if st.LinkPath != wantLink {
		t.Fatalf("LinkPath = %q, want %q", st.LinkPath, wantLink)
	}
	if !sameDir(st.TargetPath, binV1, false) {
		t.Fatalf("TargetPath = %q, want %q", st.TargetPath, binV1)
	}
	if len(st.ShellProfiles) != 0 {
		t.Fatalf("expected no shell profiles touched when sysBin in PATH, got %v", st.ShellProfiles)
	}

	// Updating symlink to a newer ArcMD binary succeeds cleanly.
	st, err = Install(binV2, opts)
	if err != nil {
		t.Fatalf("Install v2: %v", err)
	}
	if !sameDir(st.TargetPath, binV2, false) {
		t.Fatalf("TargetPath after update = %q, want %q", st.TargetPath, binV2)
	}

	// Uninstall removes the symlink cleanly.
	st, err = Uninstall(opts)
	if err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if st.Installed || st.InPATH {
		t.Fatalf("expected uninstalled after Uninstall, got %+v", st)
	}
	if _, err := os.Lstat(wantLink); !os.IsNotExist(err) {
		t.Fatalf("expected symlink removed, lstat err = %v", err)
	}

	// Second Uninstall is idempotent.
	st, err = Uninstall(opts)
	if err != nil {
		t.Fatalf("second Uninstall: %v", err)
	}
	if st.Installed {
		t.Fatalf("expected uninstalled, got %+v", st)
	}
}

func TestUnixFallbackLocalBinAndShellProfiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix-only test")
	}
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	appDir := filepath.Join(tmp, "app")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Pre-populate ~/.zshrc to verify existing user config is preserved.
	zshrc := filepath.Join(home, ".zshrc")
	origZshrc := "# my shell config\nexport EDITOR=vim\n"
	if err := os.WriteFile(zshrc, []byte(origZshrc), 0o644); err != nil {
		t.Fatal(err)
	}

	bin := createFakeArcMDBinary(t, appDir, "arcmd")
	// Point SystemBinDir to a non-existent path so Install falls back to ~/.local/bin.
	opts := Options{
		HomeDir:      home,
		SystemBinDir: filepath.Join(tmp, "missing-sysbin"),
		PathEnv:      "/usr/bin:/bin",
		PathEnvSet:   true,
		Shell:        "/bin/zsh",
	}

	st, err := Install(bin, opts)
	if err != nil {
		t.Fatalf("Install fallback: %v", err)
	}
	wantLink := filepath.Join(home, ".local", "bin", "arcmd")
	if !st.Installed || st.InPATH || !st.NeedsRestart {
		t.Fatalf("expected installed, !InPATH, NeedsRestart=true, got %+v", st)
	}
	if st.LinkPath != wantLink {
		t.Fatalf("LinkPath = %q, want %q", st.LinkPath, wantLink)
	}
	if len(st.ShellProfiles) == 0 {
		t.Fatalf("expected ShellProfiles populated, got %+v", st)
	}

	raw, err := os.ReadFile(zshrc)
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	if !strings.Contains(content, "export EDITOR=vim") {
		t.Fatalf("existing zshrc content lost: %q", content)
	}
	if !strings.Contains(content, "# ArcMD CLI") || !strings.Contains(content, `export PATH="$HOME/.local/bin:$PATH"`) || !strings.Contains(content, "# End ArcMD CLI") {
		t.Fatalf("missing marked block in zshrc: %q", content)
	}

	// Re-installing must be idempotent (exactly one marked block).
	if _, err := Install(bin, opts); err != nil {
		t.Fatalf("second Install: %v", err)
	}
	raw2, err := os.ReadFile(zshrc)
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(raw2), "# ArcMD CLI"); count != 1 {
		t.Fatalf("expected 1 marked block after re-install, got %d:\n%s", count, string(raw2))
	}

	// If PATH later includes ~/.local/bin, Status reports InPATH=true and NeedsRestart=false.
	optsWithPath := opts
	optsWithPath.PathEnv = filepath.Join(home, ".local", "bin") + ":/usr/bin:/bin"
	st2 := Status(optsWithPath)
	if !st2.Installed || !st2.InPATH || st2.NeedsRestart {
		t.Fatalf("expected Installed & InPATH & !NeedsRestart once PATH refreshed, got %+v", st2)
	}

	// Uninstall removes both the symlink and the marked block, restoring original zshrc cleanly.
	st3, err := Uninstall(opts)
	if err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if st3.Installed || len(st3.ShellProfiles) != 0 {
		t.Fatalf("expected clean uninstall, got %+v", st3)
	}
	rawAfter, err := os.ReadFile(zshrc)
	if err != nil {
		t.Fatal(err)
	}
	if string(rawAfter) != origZshrc {
		t.Fatalf("zshrc after uninstall = %q, want %q", string(rawAfter), origZshrc)
	}
}

func TestUnixNeverOverwritesUnrelatedRegularFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix-only test")
	}
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	targetDir := filepath.Join(tmp, "bin")
	appDir := filepath.Join(tmp, "app")
	for _, d := range []string{home, targetDir, appDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	unrelated := filepath.Join(targetDir, "arcmd")
	if err := os.WriteFile(unrelated, []byte("unrelated binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	bin := createFakeArcMDBinary(t, appDir, "arcmd")

	opts := Options{
		HomeDir:    home,
		TargetDir:  targetDir,
		PathEnv:    targetDir,
		PathEnvSet: true,
	}

	// Install without Force must refuse.
	if _, err := Install(bin, opts); err == nil {
		t.Fatalf("expected Install to refuse overwriting unrelated non-symlink file")
	}
	got, err := os.ReadFile(unrelated)
	if err != nil || string(got) != "unrelated binary" {
		t.Fatalf("unrelated file was modified: %q, err=%v", string(got), err)
	}

	// Uninstall without Force must not delete the unrelated file.
	if _, err := Uninstall(opts); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("unrelated file should remain untouched: %v", err)
	}

	// Install with Force succeeds and replaces with symlink.
	optsForce := opts
	optsForce.Force = true
	st, err := Install(bin, optsForce)
	if err != nil {
		t.Fatalf("Install with Force: %v", err)
	}
	if !st.Installed || !st.InPATH {
		t.Fatalf("expected installed after Force, got %+v", st)
	}
}

func TestUnixBrokenSymlinkDetectedAndRepaired(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix-only test")
	}
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	targetDir := filepath.Join(tmp, "bin")
	appDir := filepath.Join(tmp, "app")
	for _, d := range []string{home, targetDir, appDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	linkPath := filepath.Join(targetDir, "arcmd")
	if err := os.Symlink(filepath.Join(tmp, "gone", "arcmd"), linkPath); err != nil {
		t.Fatal(err)
	}
	opts := Options{
		HomeDir:    home,
		TargetDir:  targetDir,
		PathEnv:    targetDir,
		PathEnvSet: true,
	}

	st := Status(opts)
	if st.Installed {
		t.Fatalf("expected broken symlink to report Installed=false, got %+v", st)
	}
	if st.LinkPath != linkPath {
		t.Fatalf("expected LinkPath=%q, got %q", linkPath, st.LinkPath)
	}

	bin := createFakeArcMDBinary(t, appDir, "arcmd")
	st, err := Install(bin, opts)
	if err != nil {
		t.Fatalf("Install over broken symlink: %v", err)
	}
	if !st.Installed || !st.InPATH {
		t.Fatalf("expected repaired symlink, got %+v", st)
	}
}

func TestUnixBashProfileUpdateAndClean(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix-only test")
	}
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	appDir := filepath.Join(tmp, "app")
	for _, d := range []string{home, appDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bin := createFakeArcMDBinary(t, appDir, "arcmd")
	opts := Options{
		HomeDir:      home,
		SystemBinDir: filepath.Join(tmp, "no-sysbin"),
		PathEnv:      "/usr/bin",
		PathEnvSet:   true,
		Shell:        "/bin/bash",
	}

	st, err := Install(bin, opts)
	if err != nil {
		t.Fatalf("Install bash: %v", err)
	}
	bashrc := filepath.Join(home, ".bashrc")
	raw, err := os.ReadFile(bashrc)
	if err != nil {
		t.Fatalf("expected .bashrc created: %v", err)
	}
	if !strings.Contains(string(raw), "# ArcMD CLI") {
		t.Fatalf("expected ArcMD CLI block in .bashrc, got %q", string(raw))
	}
	if !st.NeedsRestart {
		t.Fatalf("expected NeedsRestart=true, got %+v", st)
	}
}

func TestInstallRejectsMissingBinaryAndResolvesEmptyBinPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix-only test")
	}
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	targetDir := filepath.Join(tmp, "bin")
	for _, d := range []string{home, targetDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	opts := Options{
		HomeDir:    home,
		TargetDir:  targetDir,
		PathEnv:    targetDir,
		PathEnvSet: true,
	}

	if _, err := Install(filepath.Join(tmp, "does-not-exist"), opts); err == nil {
		t.Fatalf("expected error for missing binary path")
	}

	// Empty binPath resolves the running test executable.
	st, err := Install("", opts)
	if err != nil {
		t.Fatalf("Install with empty binPath: %v", err)
	}
	if !st.Installed || !st.InPATH || st.TargetPath == "" {
		t.Fatalf("expected installed with resolved executable, got %+v", st)
	}
}

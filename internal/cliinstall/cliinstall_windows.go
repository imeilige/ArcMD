//go:build windows

package cliinstall

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/Ciao1019/ArcMD/internal/fsutil"
	"golang.org/x/sys/windows/registry"
)

const (
	winShimName    = "arcmd.cmd"
	winShimMarker  = "REM ArcMD CLI"
	winUserPathKey = `HKCU\Environment\Path`
)

// Injectable hooks so tests never mutate the real Windows user registry.
var (
	winReadUserPathFn = func() (string, error) {
		k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE)
		if err != nil {
			if errors.Is(err, registry.ErrNotExist) {
				return "", nil
			}
			return "", err
		}
		defer k.Close()
		val, _, err := k.GetStringValue("Path")
		if err != nil {
			if errors.Is(err, registry.ErrNotExist) {
				return "", nil
			}
			return "", err
		}
		return val, nil
	}
	winWriteUserPathFn = func(val string) error {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		if err := k.SetExpandStringValue("Path", val); err != nil {
			return err
		}
		broadcastEnvironmentChange()
		return nil
	}
)

func broadcastEnvironmentChange() {
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("SendMessageTimeoutW")
	envPtr, err := syscall.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x001A
		smtoAbortIfHung = 0x0002
	)
	var result uintptr
	_, _, _ = proc.Call(
		uintptr(hwndBroadcast),
		uintptr(wmSettingChange),
		0,
		uintptr(unsafe.Pointer(envPtr)),
		uintptr(smtoAbortIfHung),
		uintptr(1000),
		uintptr(unsafe.Pointer(&result)),
	)
}

func windowsTargetDir(opts Options) (string, error) {
	if d := strings.TrimSpace(opts.TargetDir); d != "" {
		return filepath.Clean(d), nil
	}
	localAppData := strings.TrimSpace(opts.LocalAppData)
	if localAppData == "" && strings.TrimSpace(opts.HomeDir) != "" {
		localAppData = filepath.Join(filepath.Clean(opts.HomeDir), "AppData", "Local")
	}
	if localAppData == "" {
		localAppData = strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	}
	if localAppData == "" {
		return "", fmt.Errorf("cliinstall: LOCALAPPDATA is not set")
	}
	return filepath.Join(localAppData, "ArcMD", "bin"), nil
}

func buildWindowsShim(binPath string) string {
	return "@echo off\r\n" + winShimMarker + "\r\n\"" + binPath + "\" %*\r\n"
}

func parseWindowsShim(content string) (managed bool, target string) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == winShimMarker {
			managed = true
			continue
		}
		if managed && strings.HasPrefix(t, `"`) {
			if idx := strings.Index(t[1:], `"`); idx >= 0 {
				target = t[1 : 1+idx]
				return true, target
			}
		}
	}
	return managed, target
}

func statusPlatform(opts Options) StatusInfo {
	home := effectiveHomeDir(opts)
	pathEnv := effectivePathEnv(opts)

	targetDir, err := windowsTargetDir(opts)
	if err != nil {
		return StatusInfo{
			Installed: false,
			InPATH:    false,
			Message:   err.Error(),
		}
	}
	shimPath := filepath.Join(targetDir, winShimName)

	var profiles []string
	if userPath, err := winReadUserPathFn(); err == nil && pathContainsDir(userPath, targetDir, home, true) {
		profiles = append(profiles, winUserPathKey)
	}

	raw, readErr := os.ReadFile(shimPath)
	if readErr == nil {
		managed, target := parseWindowsShim(string(raw))
		if managed {
			inPath := pathContainsDir(pathEnv, targetDir, home, true)
			targetOK := false
			if target != "" {
				if fi, err := os.Stat(target); err == nil && !fi.IsDir() {
					targetOK = true
				}
			}
			if !targetOK {
				return StatusInfo{
					Installed:     false,
					InPATH:        false,
					LinkPath:      shimPath,
					TargetPath:    target,
					ShellProfiles: profiles,
					Message:       fmt.Sprintf("arcmd CLI shim at %s points to missing binary %s.", shimPath, target),
				}
			}
			needsRestart := !inPath && len(profiles) > 0
			msg := "arcmd CLI is installed and available in PATH."
			if needsRestart {
				msg = "arcmd CLI is installed; open a new terminal to refresh PATH."
			} else if !inPath {
				msg = fmt.Sprintf("arcmd CLI is installed at %s, but its directory is not in PATH.", shimPath)
			}
			return StatusInfo{
				Installed:     true,
				InPATH:        inPath,
				LinkPath:      shimPath,
				TargetPath:    target,
				ShellProfiles: profiles,
				NeedsRestart:  needsRestart,
				Message:       msg,
			}
		}
	}

	return StatusInfo{
		Installed:     false,
		InPATH:        pathContainsDir(pathEnv, targetDir, home, true),
		ShellProfiles: profiles,
		Message:       "arcmd CLI is not registered in PATH.",
	}
}

func installPlatform(binPath string, opts Options) (StatusInfo, error) {
	home := effectiveHomeDir(opts)
	targetDir, err := windowsTargetDir(opts)
	if err != nil {
		return StatusInfo{}, err
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return StatusInfo{}, fmt.Errorf("cliinstall: create bin directory %q: %w", targetDir, err)
	}
	shimPath := filepath.Join(targetDir, winShimName)
	if raw, err := os.ReadFile(shimPath); err == nil {
		managed, _ := parseWindowsShim(string(raw))
		if !managed && !opts.Force {
			return StatusInfo{}, fmt.Errorf("cliinstall: %q already exists and was not created by ArcMD", shimPath)
		}
	}
	if err := fsutil.WriteFileAtomic(shimPath, []byte(buildWindowsShim(binPath)), 0o644); err != nil {
		return StatusInfo{}, fmt.Errorf("cliinstall: write shim %q: %w", shimPath, err)
	}

	userPath, err := winReadUserPathFn()
	if err != nil {
		return StatusInfo{}, fmt.Errorf("cliinstall: read user PATH: %w", err)
	}
	if !pathContainsDir(userPath, targetDir, home, true) {
		next := appendWindowsPath(userPath, targetDir)
		if err := winWriteUserPathFn(next); err != nil {
			return StatusInfo{}, fmt.Errorf("cliinstall: update user PATH: %w", err)
		}
	}
	return statusPlatform(opts), nil
}

func uninstallPlatform(opts Options) (StatusInfo, error) {
	home := effectiveHomeDir(opts)
	targetDir, err := windowsTargetDir(opts)
	if err != nil {
		return StatusInfo{}, err
	}
	shimPath := filepath.Join(targetDir, winShimName)
	if raw, err := os.ReadFile(shimPath); err == nil {
		managed, _ := parseWindowsShim(string(raw))
		if managed || opts.Force {
			if err := os.Remove(shimPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return StatusInfo{}, fmt.Errorf("cliinstall: remove shim %q: %w", shimPath, err)
			}
			_ = os.Remove(targetDir) // best-effort remove if empty
		}
	}

	userPath, err := winReadUserPathFn()
	if err == nil && pathContainsDir(userPath, targetDir, home, true) {
		next := removeWindowsPath(userPath, targetDir, home)
		if err := winWriteUserPathFn(next); err != nil {
			return StatusInfo{}, fmt.Errorf("cliinstall: clean user PATH: %w", err)
		}
	}
	return statusPlatform(opts), nil
}

func appendWindowsPath(current, dir string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(current), ";")
	if trimmed == "" {
		return dir
	}
	return trimmed + ";" + dir
}

func removeWindowsPath(current, dir, home string) string {
	parts := strings.Split(current, ";")
	var kept []string
	for _, p := range parts {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if sameDir(normalizeDir(p, home), normalizeDir(dir, home), true) {
			continue
		}
		kept = append(kept, p)
	}
	return strings.Join(kept, ";")
}

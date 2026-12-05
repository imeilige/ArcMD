//go:build windows

package vault

import (
	"io/fs"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

const (
	winVolumeNameDOS  = 0x0
	winVolumeNameGUID = 0x1
)

// isLinkMode reports whether mode marks a symlink or Windows reparse-point
// entry (such as an NTFS junction reported as ModeIrregular under
// GODEBUG=winsymlink=1).
func isLinkMode(mode fs.FileMode) bool {
	return mode&(fs.ModeSymlink|fs.ModeIrregular) != 0
}

// evalSymlinks resolves symbolic links, NTFS directory junctions, and volume
// mount points via GetFinalPathNameByHandle so vault boundary checks remain
// safe and functional even when GODEBUG=winsymlink=1 is active.
func evalSymlinks(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	p, err := windows.UTF16PtrFromString(addWindowsExtendedPrefix(abs))
	if err != nil {
		return "", err
	}
	// Open without FILE_FLAG_OPEN_REPARSE_POINT so Windows resolves symlinks,
	// NTFS junctions, and volume mount points and fails closed on dangling
	// targets or non-directory ancestors.
	h, err := windows.CreateFile(
		p,
		0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)

	if final, err := finalPathByHandle(h, winVolumeNameDOS); err == nil {
		return stripWindowsExtendedPrefix(final), nil
	}
	// Volume mount points without a DOS drive letter (\\?\Volume{...}\) cannot
	// be formatted with VOLUME_NAME_DOS; VOLUME_NAME_GUID keeps root and target
	// under the same canonical prefix.
	final, err := finalPathByHandle(h, winVolumeNameGUID)
	if err != nil {
		return "", err
	}
	return final, nil
}

func finalPathByHandle(h windows.Handle, flags uint32) (string, error) {
	buf := make([]uint16, 260)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), flags)
		if err != nil {
			return "", err
		}
		if n < uint32(len(buf)) {
			return windows.UTF16ToString(buf[:n]), nil
		}
		buf = make([]uint16, n)
	}
}

func addWindowsExtendedPrefix(abs string) string {
	if len(abs) < 248 || strings.HasPrefix(abs, `\\?\`) {
		return abs
	}
	if strings.HasPrefix(abs, `\\`) {
		return `\\?\UNC\` + abs[2:]
	}
	return `\\?\` + abs
}

func stripWindowsExtendedPrefix(s string) string {
	if !strings.HasPrefix(s, `\\?\`) {
		return s
	}
	rest := s[4:]
	if len(rest) >= 4 && strings.EqualFold(rest[:4], `UNC\`) {
		return `\\` + rest[4:]
	}
	if len(rest) >= 2 && rest[1] == ':' {
		return rest
	}
	return s
}

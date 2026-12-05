//go:build !windows

package vault

import (
	"io/fs"
	"path/filepath"
)

func isLinkMode(mode fs.FileMode) bool {
	return mode&fs.ModeSymlink != 0
}

func evalSymlinks(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}

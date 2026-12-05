//go:build windows

package main

import "golang.org/x/sys/windows"

var procGetConsoleWindow = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow")

// hasConsoleWindow reports whether the process has an attached Windows console.
// Packaged GUI builds (-H windowsgui) do not attach a console, so stderr output
// would vanish silently unless surfaced in a native error dialog.
func hasConsoleWindow() bool {
	hwnd, _, _ := procGetConsoleWindow.Call()
	return hwnd != 0
}

func showStartupErrorDialog(title, message string) {
	if hasConsoleWindow() {
		return
	}
	tPtr, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	mPtr, err := windows.UTF16PtrFromString(message)
	if err != nil {
		return
	}
	_, _ = windows.MessageBox(0, mPtr, tPtr, windows.MB_OK|windows.MB_ICONERROR)
}

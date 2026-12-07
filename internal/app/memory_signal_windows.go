//go:build windows

package app

func (a *App) startMemoryProfileSignal() func() { return func() {} }

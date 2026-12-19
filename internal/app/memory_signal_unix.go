//go:build !windows

package app

import (
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// startMemoryProfileSignal installs SIGUSR1 as an explicitly enabled
// diagnostic trigger. With no configured directory there is no goroutine or
// signal handler. A trigger captures state on the UI thread and writes off it.
func (a *App) startMemoryProfileSignal() func() {
	dir := a.memoryProfileDirectory()
	if dir == "" {
		return func() {}
	}
	sigs := make(chan os.Signal, 1)
	done := make(chan struct{})
	var once sync.Once
	signal.Notify(sigs, syscall.SIGUSR1)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-sigs:
				if a.win == nil {
					continue
				}
				a.win.Update(func() {
					snapshot := a.memoryProfileSnapshot()
					go func() {
						heap, summary, err := writeMemoryProfile(dir, snapshot)
						if err != nil {
							log.Printf("ArcMD memory profile: %v", err)
							return
						}
						log.Printf("ArcMD memory profile: heap=%s summary=%s", heap, summary)
					}()
				})
			}
		}
	}()
	return func() {
		once.Do(func() {
			signal.Stop(sigs)
			close(done)
		})
	}
}

//go:build !windows

package app

import (
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
)

// startMemoryProfileSignal installs SIGUSR1 as a diagnostic trigger. It writes
// only when the signal is received, so normal runs have no profile files and
// no extra heap sampling work.
func (a *App) startMemoryProfileSignal() func() {
	dir := os.Getenv("ARCMD_MEM_PROFILE_DIR")
	if dir == "" && a.cfg.ConfigDir != "" {
		dir = filepath.Join(a.cfg.ConfigDir, "memory-profiles")
	}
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
				// App state is owned by the UI thread. Capture it there, then do
				// the potentially slow profile write off the UI thread.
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

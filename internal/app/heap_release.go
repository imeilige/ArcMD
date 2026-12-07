package app

import (
	"runtime"
	"runtime/debug"
	"time"
)

// releaseIdleHeap returns heap pages that the collector no longer needs to
// the operating system. Go grows its heap for transient work (opening a large
// document, laying out code, searching) and keeps the arenas mapped; without
// this, Activity Monitor keeps showing the peak long after the work is done.
//
// It runs rarely and only when a meaningful amount of heap is idle, so the
// brief stop-the-world pause does not interrupt typing or scrolling.
func releaseIdleHeap() {
	ticker := time.NewTicker(45 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		if mem.HeapIdle < 32<<20 {
			continue
		}
		debug.FreeOSMemory()
	}
}

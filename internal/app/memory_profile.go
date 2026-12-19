package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"time"
)

// memoryProfileSnapshot is captured on the UI thread. The profile write itself
// runs off the UI thread because it stops the world while writing the heap.
type memoryProfileSnapshot struct {
	Version string            `json:"version"`
	Time    time.Time         `json:"time"`
	PID     int               `json:"pid"`
	Runtime runtime.MemStats  `json:"runtimeBeforeGC"`
	AfterGC runtime.MemStats  `json:"runtimeAfterGC"`
	Search  memorySearchStats `json:"search"`
	App     appMemoryStats    `json:"app"`
}

type memorySearchStats struct {
	Documents int `json:"documents"`
}

type appMemoryStats struct {
	OpenDocuments  int `json:"openDocuments"`
	Sessions       int `json:"sessions"`
	ImageResolved  int `json:"resolvedImages"`
	NoteCache      int `json:"noteCache"`
	PDFCache       int `json:"pdfCache"`
	BookCache      int `json:"bookCache"`
	Whiteboards    int `json:"whiteboards"`
	HTMLViews      int `json:"htmlViews"`
	DatabaseThumbs int `json:"databaseThumbs"`
}

func (a *App) memoryProfileSnapshot() memoryProfileSnapshot {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	return memoryProfileSnapshot{
		Version: Version,
		Time:    time.Now(),
		PID:     os.Getpid(),
		Runtime: mem,
		Search:  memorySearchStats{Documents: a.search.index.Len()},
		App: appMemoryStats{
			OpenDocuments:  len(a.openDocs) + boolInt(a.doc != nil),
			Sessions:       len(a.sessions),
			ImageResolved:  len(a.imgResolved),
			NoteCache:      len(a.noteCache),
			PDFCache:       len(a.pdfCache),
			BookCache:      len(a.bookCache),
			Whiteboards:    len(a.wbCache),
			HTMLViews:      len(a.htmlViews),
			DatabaseThumbs: len(a.dbThumbCache),
		},
	}
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// memoryProfileDirectory returns a non-empty directory only after explicit
// opt-in. Setting ARCMD_MEM_PROFILE_DIR enables profiling; setting it to
// "default" selects the per-configuration memory-profiles directory.
func (a *App) memoryProfileDirectory() string {
	dir := os.Getenv("ARCMD_MEM_PROFILE_DIR")
	if dir == "default" && a.cfg.ConfigDir != "" {
		dir = filepath.Join(a.cfg.ConfigDir, "memory-profiles")
	}
	return dir
}

// writeMemoryProfile writes a pprof heap snapshot and a sidecar JSON summary.
// The caller captures the app snapshot on the UI thread before invoking it.
func writeMemoryProfile(dir string, snapshot memoryProfileSnapshot) (string, string, error) {
	if dir == "" {
		return "", "", fmt.Errorf("memory profile directory is empty")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	runtime.GC()
	runtime.ReadMemStats(&snapshot.AfterGC)
	stamp := snapshot.Time.Format("20060102-150405.000000000")
	base := filepath.Join(dir, fmt.Sprintf("memory-%s-%d", stamp, snapshot.PID))
	heapPath, jsonPath := base+".pprof", base+".json"
	heap, err := os.OpenFile(heapPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", "", err
	}
	heapErr := pprof.WriteHeapProfile(heap)
	closeErr := heap.Close()
	if heapErr != nil {
		return "", "", heapErr
	}
	if closeErr != nil {
		return "", "", closeErr
	}
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return "", "", err
	}
	if err := os.WriteFile(jsonPath, append(data, '\n'), 0o600); err != nil {
		return "", "", err
	}
	return heapPath, jsonPath, nil
}

// ArcMD is a Markdown editor in the manner of Arc and Zen, drawn in native
// UI by MyGo.
//
//	go run ./cmd/arcmd
//	go run ./cmd/arcmd ask -space Work "why was the release delayed?"
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/app"
	"github.com/Ciao1019/ArcMD/internal/cli"
	"github.com/Ciao1019/ArcMD/internal/diag"
	"github.com/Ciao1019/ArcMD/internal/sysproxy"
)

func main() {
	if runtime.GOOS == "android" || os.Getenv("ARCMD_PHONE_PREVIEW") == "1" {
		if err := app.RunPhone(); err != nil {
			fatalStartup("", "phone", err)
		}
		return
	}
	sysproxy.Install()
	agent.UserAgent = "ArcMD/" + app.Version
	// ARCMD_HOME keeps a development run's settings and spaces in one
	// folder, away from the user's own.
	cfg, err := cli.ResolveConfig()
	if err != nil {
		fatalStartup("", "config", err)
	}
	if len(os.Args) > 1 {
		if code, handled := cli.DispatchDesktop(os.Args[1:], cfg, os.Stdin, os.Stdout, os.Stderr); handled {
			os.Exit(code)
		}
	}
	if !app.AcquireSingleInstance(cfg) {
		return
	}
	_ = installCrashLog(cfg.ConfigDir)
	if err := diag.Init(filepath.Join(cfg.ConfigDir, "perf.log")); err == nil {
		defer diag.Close()
		diag.Logf("session", "ArcMD %s pid=%d go=%s platform=%s/%s started=%s", app.Version, os.Getpid(), runtime.Version(), runtime.GOOS, runtime.GOARCH, time.Now().Format(time.RFC3339))
	} else {
		fmt.Fprintf(os.Stderr, "ArcMD diagnostics disabled: %v\n", err)
	}
	cfg.StartupGuard = true
	a, err := app.New(cfg)
	if err != nil {
		fatalStartup(cfg.ConfigDir, "startup", err)
	}
	if err := a.Run(); err != nil {
		fatalStartup(cfg.ConfigDir, "run", err)
	}
}

package app

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/cliinstall"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/egoist/mygo/ui"
)

func TestSettingsCLIRegistrationFlow(t *testing.T) {
	a, tt := newTestApp(t)
	t.Cleanup(a.clearCLIState)

	cur := cliinstall.StatusInfo{
		Installed: false,
		InPATH:    false,
	}
	var installCalls, uninstallCalls int
	a.setCLIInstallHooks(&cliInstallHooks{
		status: func(cliinstall.Options) cliinstall.StatusInfo {
			return cur
		},
		install: func(string, cliinstall.Options) (cliinstall.StatusInfo, error) {
			installCalls++
			cur = cliinstall.StatusInfo{
				Installed:  true,
				InPATH:     true,
				LinkPath:   "/usr/local/bin/arcmd",
				TargetPath: "/Applications/ArcMD.app/Contents/MacOS/arcmd",
			}
			return cur, nil
		},
		uninstall: func(cliinstall.Options) (cliinstall.StatusInfo, error) {
			uninstallCalls++
			cur = cliinstall.StatusInfo{
				Installed: false,
				InPATH:    false,
			}
			return cur, nil
		},
	})

	a.openSettings(tabAI)
	scrollSettingsTo(t, tt, "命令行工具 (arcmd)")

	if !tt.HasText("未注册") || !tt.HasText("注册到 PATH") || !tt.HasText("复制命令") {
		t.Fatalf("expected unregistered CLI row, texts=%q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "取消注册"); ok {
		t.Fatalf("expected 取消注册 button hidden when not installed")
	}

	// Click "注册到 PATH" -> switches to installed state.
	if err := tt.Click("注册到 PATH"); err != nil {
		t.Fatalf("click 注册到 PATH: %v", err)
	}
	tt.Frame()
	if installCalls != 1 {
		t.Fatalf("installCalls = %d, want 1", installCalls)
	}
	if !tt.HasText("已注册") || !tt.HasText("重新注册") || !tt.HasText("取消注册") {
		t.Fatalf("expected registered CLI row after install, texts=%q", tt.Texts())
	}
	if !tt.HasText("可在终端直接运行 arcmd（/usr/local/bin/arcmd）") {
		t.Fatalf("expected registered path note, texts=%q", tt.Texts())
	}

	// Click "复制命令" -> copies `arcmd help`.
	if err := tt.Click("复制命令"); err != nil {
		t.Fatalf("click 复制命令: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "arcmd help" {
		t.Fatalf("clipboard = %q, want %q", got, "arcmd help")
	}

	// Click "取消注册" -> reverts to unregistered state.
	if err := tt.Click("取消注册"); err != nil {
		t.Fatalf("click 取消注册: %v", err)
	}
	tt.Frame()
	if uninstallCalls != 1 {
		t.Fatalf("uninstallCalls = %d, want 1", uninstallCalls)
	}
	if !tt.HasText("未注册") || !tt.HasText("注册到 PATH") {
		t.Fatalf("expected unregistered CLI row after uninstall, texts=%q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "取消注册"); ok {
		t.Fatalf("expected 取消注册 button hidden after uninstall")
	}
}

func TestSettingsCLINeedsRestartAndErrorFeedback(t *testing.T) {
	a, tt := newTestApp(t)
	t.Cleanup(a.clearCLIState)

	cur := cliinstall.StatusInfo{}
	failInstall := true
	a.setCLIInstallHooks(&cliInstallHooks{
		status: func(cliinstall.Options) cliinstall.StatusInfo { return cur },
		install: func(string, cliinstall.Options) (cliinstall.StatusInfo, error) {
			if failInstall {
				return cliinstall.StatusInfo{}, errors.New("permission denied")
			}
			cur = cliinstall.StatusInfo{
				Installed:     true,
				InPATH:        false,
				NeedsRestart:  true,
				LinkPath:      "/Users/demo/.local/bin/arcmd",
				ShellProfiles: []string{"/Users/demo/.zshrc"},
			}
			return cur, nil
		},
		uninstall: func(cliinstall.Options) (cliinstall.StatusInfo, error) {
			cur = cliinstall.StatusInfo{}
			return cur, nil
		},
	})

	a.openSettings(tabAI)
	scrollSettingsTo(t, tt, "命令行工具 (arcmd)")

	// Install failure notifies the user and leaves status unregistered.
	if err := tt.Click("注册到 PATH"); err != nil {
		t.Fatalf("click 注册到 PATH: %v", err)
	}
	tt.Frame()
	if !tt.HasText("permission denied") {
		t.Fatalf("expected error toast with permission denied, texts=%q", tt.Texts())
	}
	if !tt.HasText("未注册") {
		t.Fatalf("expected status to remain unregistered on error")
	}

	// Install succeeding with NeedsRestart shows the restart hint pill.
	failInstall = false
	if err := tt.Click("注册到 PATH"); err != nil {
		t.Fatalf("click 注册到 PATH (retry): %v", err)
	}
	tt.Frame()
	if !tt.HasText("需重启终端") || !tt.HasText("重新注册") || !tt.HasText("取消注册") {
		t.Fatalf("expected restart pill & registered controls, texts=%q", tt.Texts())
	}
}

func TestSettingsCLIEnglishLocalization(t *testing.T) {
	a, tt := newTestApp(t)
	t.Cleanup(a.clearCLIState)
	t.Cleanup(func() { i18n.SetLanguage("zh-Hans") })
	i18n.SetLanguage("en")
	tt.SetLocale("en")

	a.setCLIInstallHooks(&cliInstallHooks{
		status: func(cliinstall.Options) cliinstall.StatusInfo {
			return cliinstall.StatusInfo{Installed: false, InPATH: false}
		},
	})

	a.openSettings(tabAI)
	scrollSettingsTo(t, tt, "Command Line Tool (arcmd)")
	if !tt.HasText("Not Registered") || !tt.HasText("Register to PATH") || !tt.HasText("Copy Command") {
		t.Fatalf("expected English CLI row labels, texts=%q", tt.Texts())
	}
}

func TestSettingsCLISnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render the Settings CLI registration row")
	a, tt := newTestApp(t)
	t.Cleanup(a.clearCLIState)

	a.state.ActiveSpace().SetTheme(space.Theme{
		Colors:     []string{"#7FA287"},
		Appearance: space.AppearanceAuto,
		Intensity:  0.6,
	})
	a.setCLIInstallHooks(&cliInstallHooks{
		status: func(cliinstall.Options) cliinstall.StatusInfo {
			return cliinstall.StatusInfo{
				Installed:  true,
				InPATH:     true,
				LinkPath:   "/usr/local/bin/arcmd",
				TargetPath: "/Applications/ArcMD.app/Contents/MacOS/arcmd",
			}
		},
	})
	tt.SetSize(1120, 760)
	settle(tt)
	a.openSettings(tabAI)
	settle(tt)
	scrollSettingsTo(t, tt, "命令行工具 (arcmd)")
	settle(tt)

	outPath := filepath.Join(dir, "settings-cli.png")
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

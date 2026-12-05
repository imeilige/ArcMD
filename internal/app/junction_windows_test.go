//go:build windows

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/vault"
)

// Reproduces issue #130 end-to-end: first-run app.New under a user home rooted
// behind a Windows NTFS junction (such as C:\Users -> D:\Users) must initialize
// the default Personal space, write Welcome.md and Journal/Ideas.md, and open
// files through the junction cleanly.
func TestFirstRunAndOpenThroughWindowsJunction(t *testing.T) {
	base := t.TempDir()
	realUsers := filepath.Join(base, "RealUsers")
	if err := os.MkdirAll(filepath.Join(realUsers, "Alice"), 0o755); err != nil {
		t.Fatal(err)
	}
	usersLink := filepath.Join(base, "UsersLink")
	cmd := exec.Command("cmd", "/c", "mklink", "/J", usersLink, realUsers)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mklink /J failed: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = os.Remove(usersLink) })

	cfg := Config{
		ConfigDir:    filepath.Join(usersLink, "Alice", "AppData", "Roaming", "ArcMD"),
		DocumentsDir: filepath.Join(usersLink, "Alice", ".arcmd", "spaces"),
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatalf("app.New under Windows junction failed: %v", err)
	}
	t.Cleanup(a.closePlugins)

	sp := a.state.ActiveSpace()
	if sp == nil {
		t.Fatal("expected active Personal space after firstRun")
	}
	if _, err := vault.Read(sp.Root, "Welcome.md"); err != nil {
		t.Fatalf("Welcome.md unreadable through junction space: %v", err)
	}
	if _, err := vault.Read(sp.Root, "Journal/Ideas.md"); err != nil {
		t.Fatalf("Journal/Ideas.md unreadable through junction space: %v", err)
	}

	// Opening an external file traversed through the junction also succeeds.
	extPath := filepath.Join(usersLink, "Alice", "ExternalNote.md")
	if err := os.WriteFile(extPath, []byte("# External\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !a.openSystemFile(extPath) {
		t.Fatalf("openSystemFile failed for path through junction: %s", extPath)
	}
}

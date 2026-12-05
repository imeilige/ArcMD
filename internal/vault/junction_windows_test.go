//go:build windows

package vault

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func makeJunction(t *testing.T, link, target string) {
	t.Helper()
	cmd := exec.Command("cmd", "/c", "mklink", "/J", link, target)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mklink /J %s %s failed: %v\n%s", link, target, err, out)
	}
	t.Cleanup(func() { _ = os.Remove(link) })
}

func TestWindowsJunctionAncestorAndRoot(t *testing.T) {
	base := t.TempDir()
	realUsers := filepath.Join(base, "RealUsers")
	if err := os.MkdirAll(filepath.Join(realUsers, "Alice", ".arcmd", "spaces", "Personal"), 0o755); err != nil {
		t.Fatal(err)
	}
	usersLink := filepath.Join(base, "UsersLink")
	makeJunction(t, usersLink, realUsers)

	spaceRoot := filepath.Join(usersLink, "Alice", ".arcmd", "spaces", "Personal")

	// Under the module's default godebug winsymlink=0, stdlib EvalSymlinks itself
	// should also traverse junctions cleanly (skipped when re-invoked with
	// GODEBUG=winsymlink=1 to test vault's defense-in-depth fallback).
	if !strings.Contains(os.Getenv("GODEBUG"), "winsymlink=1") {
		gotEval, err := filepath.EvalSymlinks(spaceRoot)
		if err != nil {
			t.Fatalf("filepath.EvalSymlinks through junction failed (expected godebug winsymlink=0): %v", err)
		}
		wantReal, _ := filepath.EvalSymlinks(filepath.Join(realUsers, "Alice", ".arcmd", "spaces", "Personal"))
		if !strings.EqualFold(gotEval, wantReal) {
			t.Fatalf("filepath.EvalSymlinks = %q; want %q", gotEval, wantReal)
		}
	}

	// Reproduces issue #130: first-run writes Welcome.md and Journal/Ideas.md
	// under a Space whose ancestor (C:\Users) is an NTFS junction.
	if err := Write(spaceRoot, "Welcome.md", "# Welcome\n"); err != nil {
		t.Fatalf("Write Welcome.md through ancestor junction: %v", err)
	}
	if err := Write(spaceRoot, "Journal/Ideas.md", "# Ideas\n"); err != nil {
		t.Fatalf("Write Journal/Ideas.md through ancestor junction: %v", err)
	}
	if got, err := Read(spaceRoot, "Welcome.md"); err != nil || got != "# Welcome\n" {
		t.Fatalf("Read Welcome.md = %q, %v", got, err)
	}
	created, err := CreateFile(spaceRoot, "Journal", "Note", ".md", "# Note\n")
	if err != nil || created != "Journal/Note.md" {
		t.Fatalf("CreateFile = %q, %v", created, err)
	}
	docs, err := List(spaceRoot)
	if err != nil || len(docs) != 3 {
		t.Fatalf("List through ancestor junction = %v, err=%v; want 3 docs", docs, err)
	}
	nodes, err := Tree(spaceRoot)
	if err != nil || Find(nodes, "Journal/Ideas.md") == nil {
		t.Fatalf("Tree through ancestor junction missed Journal/Ideas.md: err=%v", err)
	}
	renamed, err := Rename(spaceRoot, "Journal/Note.md", "Renamed")
	if err != nil || renamed != "Journal/Renamed.md" {
		t.Fatalf("Rename through ancestor junction = %q, %v", renamed, err)
	}
	moved, err := Move(spaceRoot, "Journal/Renamed.md", "")
	if err != nil || moved != "Renamed.md" {
		t.Fatalf("Move through ancestor junction = %q, %v", moved, err)
	}

	// A Space rooted directly at a junction must work identically.
	directLink := filepath.Join(base, "DirectSpace")
	makeJunction(t, directLink, filepath.Join(realUsers, "Alice", ".arcmd", "spaces", "Personal"))
	if err := Write(directLink, "Direct.md", "# Direct\n"); err != nil {
		t.Fatalf("Write into direct junction root: %v", err)
	}
	directDocs, err := List(directLink)
	if err != nil || len(directDocs) != 4 {
		t.Fatalf("List on direct junction root = %v, err=%v; want 4 docs", directDocs, err)
	}
	directNodes, err := Tree(directLink)
	if err != nil || Find(directNodes, "Direct.md") == nil {
		t.Fatalf("Tree on direct junction root missed Direct.md: err=%v", err)
	}
}

func TestWindowsJunctionSecurityBoundaries(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := Write(outside, "victim.md", "outside original"); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, "local.md", "local original"); err != nil {
		t.Fatal(err)
	}

	// 1. Escaping junction inside the Space must be rejected for both existing
	// and not-yet-existing child paths.
	makeJunction(t, filepath.Join(root, "escape"), outside)
	for _, rel := range []string{"escape", "escape/victim.md", "escape/new/deep.md"} {
		if _, err := Resolve(root, rel); !errors.Is(err, ErrOutside) {
			t.Errorf("Resolve(%q) = %v; want ErrOutside", rel, err)
		}
	}
	if err := Write(root, "escape/new.md", "evil"); !errors.Is(err, ErrOutside) {
		t.Errorf("Write through escaping junction = %v; want ErrOutside", err)
	}
	if _, err := CreateFile(root, "escape", "created", ".md", "evil"); !errors.Is(err, ErrOutside) {
		t.Errorf("CreateFile through escaping junction = %v; want ErrOutside", err)
	}
	if _, err := Mkdir(root, "escape", "subdir"); !errors.Is(err, ErrOutside) {
		t.Errorf("Mkdir through escaping junction = %v; want ErrOutside", err)
	}
	if nodes, err := Tree(root); err != nil || Find(nodes, "escape") != nil {
		t.Fatalf("Tree exposed escaping junction: err=%v", err)
	}
	if docs, err := List(root); err != nil || len(docs) != 1 || docs[0].Path != "local.md" {
		t.Fatalf("List exposed escaping junction: docs=%v err=%v", docs, err)
	}
	if got, err := Read(outside, "victim.md"); err != nil || got != "outside original" {
		t.Fatalf("outside file altered: %q, %v", got, err)
	}

	// 2. Dangling junction must fail closed without creating the missing target.
	missingTarget := filepath.Join(t.TempDir(), "missing-dir")
	if err := os.MkdirAll(missingTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	makeJunction(t, filepath.Join(root, "dangling"), missingTarget)
	if err := os.Remove(missingTarget); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, "dangling/new.md", "x"); err == nil {
		t.Fatal("Write through dangling junction succeeded; want error")
	}
	if _, err := os.Stat(missingTarget); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dangling junction target was created: %v", err)
	}

	// 3. Internal junction remains usable and cyclic junction does not loop Tree.
	if err := Write(root, "target/note.md", "original"); err != nil {
		t.Fatal(err)
	}
	makeJunction(t, filepath.Join(root, "alias"), filepath.Join(root, "target"))
	makeJunction(t, filepath.Join(root, "target", "loop"), root)
	if err := Write(root, "alias/note.md", "edited"); err != nil {
		t.Fatalf("Write through internal junction: %v", err)
	}
	if got, err := Read(root, "target/note.md"); err != nil || got != "edited" {
		t.Fatalf("Read target via internal junction = %q, %v", got, err)
	}
	nodes, err := Tree(root)
	if err != nil || Find(nodes, "alias/note.md") == nil || Find(nodes, "alias/loop") != nil {
		t.Fatalf("Tree internal/cyclic junction handling failed: err=%v", err)
	}
}

// Verifies vault's GetFinalPathNameByHandle defense-in-depth keeps junctions
// working and safe even if GODEBUG=winsymlink=1 is explicitly forced.
func TestWindowsJunctionUnderForcedWinSymlink1(t *testing.T) {
	if strings.Contains(os.Getenv("GODEBUG"), "winsymlink=1") {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.v", "-test.run", "^(TestWindowsJunctionAncestorAndRoot|TestWindowsJunctionSecurityBoundaries)$")
	cmd.Env = append(os.Environ(), "GODEBUG=winsymlink=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("junction tests failed under GODEBUG=winsymlink=1: %v\n%s", err, out)
	}
}

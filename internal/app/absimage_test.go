package app

import (
	"bytes"
	"image"
	"image/color"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/mdz"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

func TestParseAbsoluteDisplayImagePathCrossPlatform(t *testing.T) {
	posixAccept := []struct {
		raw  string
		want string
	}{
		{"/Users/alice/图片/测试-图片.png", "/Users/alice/图片/测试-图片.png"},
		{"/Users/alice/图片/测试 - 图片.png", "/Users/alice/图片/测试 - 图片.png"},
		{"/Users/alice/%E5%9B%BE%E7%89%87/%E6%B5%8B%E8%AF%95-%E5%9B%BE%E7%89%87.png", "/Users/alice/图片/测试-图片.png"},
		{"/Users/alice/50%-中文.png", "/Users/alice/50%-中文.png"},
		{"/Users/alice/C#-中文-图片.png", "/Users/alice/C#-中文-图片.png"},
		{"file:///Users/alice/图片/测试-图片.png", "/Users/alice/图片/测试-图片.png"},
		{"file:///Users/alice/%E5%9B%BE%E7%89%87/%E6%B5%8B%E8%AF%95-%E5%9B%BE%E7%89%87.png?v=1#top", "/Users/alice/图片/测试-图片.png"},
		{"file:///Users/alice/50%-中文.png", "/Users/alice/50%-中文.png"},
	}
	for _, tc := range posixAccept {
		got, _, ok := parseAbsoluteDisplayImagePath(tc.raw, false)
		if !ok || got != tc.want {
			t.Errorf("POSIX accept %q = (%q, %v), want (%q, true)", tc.raw, got, ok, tc.want)
		}
	}

	winAccept := []struct {
		raw  string
		want string
	}{
		{`C:\Users\alice\图片\测试-图片.png`, `C:\Users\alice\图片\测试-图片.png`},
		{`c:/Users/alice/图片/测试 - 图片.png`, `C:\Users\alice\图片\测试 - 图片.png`},
		{`C:\Users\alice\50%-中文.png`, `C:\Users\alice\50%-中文.png`},
		{`file:///C:/Users/alice/图片/测试-图片.png`, `C:\Users\alice\图片\测试-图片.png`},
		{`file:///C:/Users/alice/%E6%B5%8B%E8%AF%95-%E5%9B%BE%E7%89%87.png`, `C:\Users\alice\测试-图片.png`},
	}
	for _, tc := range winAccept {
		got, _, ok := parseAbsoluteDisplayImagePath(tc.raw, true)
		if !ok || got != tc.want {
			t.Errorf("Windows accept %q = (%q, %v), want (%q, true)", tc.raw, got, ok, tc.want)
		}
	}

	// Cross-OS mismatches must reject cleanly without mangling.
	for _, raw := range []string{`C:\Users\alice\图.png`, `C:/Users/alice/图.png`, `file:///C:/Users/alice/图.png`} {
		if got, _, ok := parseAbsoluteDisplayImagePath(raw, false); ok {
			t.Errorf("non-Windows unexpectedly accepted %q -> %q", raw, got)
		}
	}
	for _, raw := range []string{"/Users/alice/图.png", "file:///Users/alice/图.png"} {
		if got, _, ok := parseAbsoluteDisplayImagePath(raw, true); ok {
			t.Errorf("Windows unexpectedly accepted %q -> %q", raw, got)
		}
	}

	// Security rejections must fail on BOTH POSIX and Windows.
	rejectBoth := []string{
		"",
		"relative/中文-图片.png",
		"//server/share/中文-图片.png",
		`\\server\share\中文-图片.png`,
		`\\?\C:\Users\alice\中文-图片.png`,
		`\\.\C:\Users\alice\中文-图片.png`,
		"file://evil.host/share/中文-图片.png",
		"file://localhost/Users/alice/中文-图片.png",
		"file:////server/share/中文-图片.png",
		"file:///%2Fserver/share/中文-图片.png",
		"file:///%5C%5Cserver%5Cshare%5C中文-图片.png",
		"/%2Fserver/share/中文-图片.png",
		"%2Ftmp/中文-图片.png",
		"C%3A/中文-图片.png",
		`C:\Users\alice\中文-图片.png:ads`,
		"/etc/passwd",
		"file:///etc/passwd",
		"/Users/alice/.ssh/id_rsa",
		"/tmp/notes.txt",
		"/tmp/doc.pdf",
		"/Users/alice/中文-图片.png\x00",
		"/Users/alice/%00-图片.png",
		"/Users/alice/中文\n-图片.png",
		"https://example.com/中文-图片.png",
	}
	for _, raw := range rejectBoth {
		for _, isWin := range []bool{false, true} {
			if got, _, ok := parseAbsoluteDisplayImagePath(raw, isWin); ok {
				t.Errorf("rejectBoth(%q, win=%v) unexpectedly succeeded -> %q", raw, isWin, got)
			}
		}
	}
}

func TestAbsoluteLocalImageDisplayAndSecurityBoundaries(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX absolute-path integration test")
	}

	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()

	extDir := filepath.Join(t.TempDir(), "外部目录-图片")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pngData := makeBookSnapshotPNG(t, 240, 120, color.RGBA{37, 99, 235, 255}, color.RGBA{239, 246, 255, 255}, color.RGBA{96, 165, 250, 255})
	svgData := []byte(testBadgeSVG)

	hyphenPath := filepath.Join(extDir, "中文-图片.png")
	spacePath := filepath.Join(extDir, "中文 - 空格截图.png")
	percentPath := filepath.Join(extDir, "50%-进度图.png")
	svgPath := filepath.Join(extDir, "徽章-图标.svg")
	secretTxtPath := filepath.Join(extDir, "secret.txt")
	fakePNGPath := filepath.Join(extDir, "伪装-文本.png")
	dirPNGPath := filepath.Join(extDir, "目录-假图.png")
	extNotePath := filepath.Join(extDir, "secret-note.md")

	for p, data := range map[string][]byte{
		hyphenPath:    pngData,
		spacePath:     pngData,
		percentPath:   pngData,
		svgPath:       svgData,
		secretTxtPath: []byte("top-secret-text"),
		fakePNGPath:   []byte("root:x:0:0:not-a-png"),
		extNotePath:   []byte("# Secret Outside Note\n"),
	} {
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(dirPNGPath, 0o755); err != nil {
		t.Fatal(err)
	}
	// Relative bare-% image inside Space should also work.
	if err := os.MkdirAll(filepath.Join(sp.Root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sp.Root, "assets", "50%-相对.png"), pngData, 0o600); err != nil {
		t.Fatal(err)
	}

	encodedPath := strings.ReplaceAll(filepath.ToSlash(hyphenPath), "外部目录-图片", url.PathEscape("外部目录-图片"))
	encodedPath = strings.ReplaceAll(encodedPath, "中文-图片.png", url.PathEscape("中文-图片.png"))
	fileURI := "file://" + filepath.ToSlash(hyphenPath)

	md := strings.Join([]string{
		"# 绝对路径图片测试",
		"",
		"![中文横杠](" + hyphenPath + ")",
		"",
		"![裸空格](" + spacePath + ")",
		"",
		"![百分号](" + percentPath + ")",
		"",
		"![编码](" + encodedPath + ")",
		"",
		"![本地协议](" + fileURI + ")",
		"",
		`行内 <img src="` + svgPath + `" alt="徽章" width="80"> 与 ![相对百分号](assets/50%-相对.png)。`,
		"",
		"![[" + hyphenPath + "]]",
		"",
		"[外部秘密链接](" + secretTxtPath + ")",
	}, "\n") + "\n"

	rel, err := vault.CreateFile(sp.Root, "", "AbsImages", ".md", md)
	if err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open(rel)
	tt.Frame()

	// 1. All valid local absolute images (plus relative bare-%) must decode via display pipeline.
	for _, ref := range []string{hyphenPath, spacePath, percentPath, encodedPath, fileURI, "assets/50%-相对.png"} {
		res := a.imageResourceFor(a.doc, ref)
		if res.Bitmap == nil || !res.Local {
			t.Fatalf("imageResourceFor(%q) failed: %+v", ref, res)
		}
		if w, h := res.Bitmap.Size(); w != 240 || h != 120 {
			t.Fatalf("imageResourceFor(%q) size = %dx%d, want 240x120", ref, w, h)
		}
		thumb := a.doc.thumbImageResource(ref)
		if thumb.Bitmap == nil || !thumb.Local {
			t.Fatalf("thumbImageResource(%q) failed: %+v", ref, thumb)
		}
		if raw := a.pdfRawImage(a.doc, ref); raw == nil {
			t.Fatalf("pdfRawImage(%q) returned nil", ref)
		}
	}
	if svgRes := a.imageResourceFor(a.doc, svgPath); svgRes.SVG == nil || !svgRes.Local {
		t.Fatalf("imageResourceFor(SVG %q) failed: %+v", svgPath, svgRes)
	}

	// 2. Reveal and crop work on absolute image without modifying or deleting the external file.
	var revealed string
	a.revealFile = func(file string) { revealed = file }
	a.revealImage(a.doc, hyphenPath)
	if revealed != hyphenPath {
		t.Fatalf("revealImage(%q) = %q, want %q", hyphenPath, revealed, hyphenPath)
	}
	a.revealImage(a.doc, secretTxtPath)
	if revealed == secretTxtPath {
		t.Fatal("revealImage must reject non-image absolute path")
	}

	// Verify cropImage reads external absolute image safely, writes cropped output
	// into the Space's attachment directory, and leaves the external file untouched.
	firstImg := a.doc.ed.Doc.Blocks[1]
	if firstImg.Kind != "image" || firstImg.URL != hyphenPath {
		t.Fatalf("unexpected first image block: %+v", firstImg)
	}
	a.cropImage(a.doc, firstImg.ID, hyphenPath, image.Rect(10, 10, 110, 70), true)
	croppedURL := a.doc.ed.Doc.Blocks[1].URL
	if croppedURL == hyphenPath || !strings.HasPrefix(croppedURL, "assets/") {
		t.Fatalf("cropImage should write cropped PNG inside Space assets/, got %q", croppedURL)
	}
	if extAfter, err := os.ReadFile(hyphenPath); err != nil || !bytes.Equal(extAfter, pngData) {
		t.Fatalf("cropImage modified or deleted external source file: err=%v", err)
	}
	// Undo crop so remaining blocks keep original absolute path URLs for export/security checks.
	a.doc.ed.Undo()
	if a.doc.ed.Doc.Blocks[1].URL != hyphenPath {
		t.Fatalf("undo crop did not restore %q, got %q", hyphenPath, a.doc.ed.Doc.Blocks[1].URL)
	}

	// 3. PDF export embeds absolute images cleanly and never leaks file:// URIs.
	a.exportPDF()
	finishTestPDF(t, a, tt)
	pdfBytes, err := os.ReadFile(filepath.Join(sp.Root, "AbsImages.pdf"))
	if err != nil {
		t.Fatalf("PDF export missing: %v", err)
	}
	if !strings.Contains(string(pdfBytes), "/Subtype /Image") {
		t.Fatal("PDF export did not embed absolute image")
	}
	if strings.Contains(string(pdfBytes), "file://") {
		t.Fatal("PDF export leaked file:// URI")
	}

	// 4. Security boundaries: resolveSpaceImage / d.localImage MUST reject ALL absolute paths.
	for _, ref := range []string{hyphenPath, spacePath, percentPath, encodedPath, fileURI, "//server/share/a.png", `C:\a.png`, "%2Ftmp/a.png"} {
		if got, err := a.doc.localImage(ref); err == nil {
			t.Fatalf("d.localImage(%q) breached Space-relative boundary -> %q", ref, got)
		}
	}

	// 5. Security: non-image, fake PNG text, directory, and FIFO must NOT load or block.
	if res := a.imageResourceFor(a.doc, secretTxtPath); res.HasVisual() || res.Problem != editor.ImageInvalid || res.Local {
		t.Fatalf("secret.txt should fail with ImageInvalid/Local=false, got %+v", res)
	}
	if res := a.imageResourceFor(a.doc, fakePNGPath); res.HasVisual() || res.Problem != editor.ImageUnsupported {
		t.Fatalf("fake PNG text should fail with ImageUnsupported, got %+v", res)
	}
	if res := a.imageResourceFor(a.doc, dirPNGPath); res.HasVisual() || res.Problem != editor.ImageUnreadable {
		t.Fatalf("directory.png should fail with ImageUnreadable, got %+v", res)
	}
	fifoPath := filepath.Join(extDir, "fifo-阻塞测试.png")
	if err := makeTestFIFO(fifoPath); err == nil {
		done := make(chan editor.ImageResource, 1)
		go func() {
			done <- a.doc.imageResource(fifoPath)
		}()
		select {
		case res := <-done:
			if res.HasVisual() || res.Problem != editor.ImageUnreadable {
				t.Fatalf("FIFO .png should fail with ImageUnreadable, got %+v", res)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("FIFO .png blocked image reader!")
		}
	}
	// Nonexistent bare-% relative reference must still report ImageInvalid/Local=false.
	if res := a.doc.imageResource("bad%zz"); res.HasVisual() || res.Problem != editor.ImageInvalid || res.Local {
		t.Fatalf("bad%%zz = %+v, want ImageInvalid/Local=false", res)
	}

	// 6. Security: .mdz export MUST NOT bundle any external absolute image or external link!
	a.exportMDZ()
	mdzPath := filepath.Join(sp.Root, "AbsImages.mdz")
	arc, err := mdz.Open(mdzPath)
	if err != nil {
		t.Fatalf("mdz.Open failed: %v", err)
	}
	for _, f := range arc.Files() {
		if strings.Contains(f, "中文") || strings.Contains(f, "secret") || strings.Contains(f, "徽章") || strings.Contains(f, "进度") {
			t.Fatalf(".mdz archive leaked external absolute file %q (files=%v)", f, arc.Files())
		}
	}
	_ = arc.Close()

	// 7. Security: image-host migration MUST NOT upload external absolute images!
	s3, srv := newMockImageS3(t)
	a.pluginsUI.httpClient = srv.Client()
	a.pluginsUI.sync = true
	a.trashFile = func(p string) error { return os.RemoveAll(p) }
	installImageHostViaUI(t, a, tt)
	configureImageHostS3(t, a, tt, srv.URL, srv.URL+"/media", false, true, true)
	p := a.findInstalledPlugin(imageHostPluginID)
	a.runPluginCommand(p, "upload-doc-images", nil, false)
	tt.Frame()
	s3.mu.Lock()
	putPaths := append([]string(nil), s3.putReqs...)
	s3.mu.Unlock()
	// Only the Space-relative assets/50%-相对.png may be uploaded; zero external absolute files.
	if len(putPaths) != 1 {
		t.Fatalf("expected only 1 Space-relative upload (zero external absolute files), got %d: %v", len(putPaths), putPaths)
	}
	if _, err := os.Stat(hyphenPath); err != nil {
		t.Fatalf("external absolute image was disturbed: %v", err)
	}

	// 8. Security: followLink in an external Space MUST NOT open arbitrary absolute .md files.
	extMD := filepath.Join(t.TempDir(), "entry.md")
	if err := os.WriteFile(extMD, []byte("# Entry\n\n[jump]("+extNotePath+")\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !a.openSystemFile(extMD) {
		t.Fatal("openSystemFile failed")
	}
	beforeRel := a.doc.rel
	a.followLink(extNotePath)
	if a.doc.rel != beforeRel || filepath.Base(a.doc.fullPath()) == filepath.Base(extNotePath) {
		t.Fatalf("followLink opened external absolute markdown file: %s", a.doc.fullPath())
	}
}

func TestAbsoluteImagesSnapshot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX snapshot test")
	}
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render absolute-path images")
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()

	extDir := filepath.Join(t.TempDir(), "素材-中文目录")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	heroPNG := makeBookSnapshotPNG(t, 480, 180, color.RGBA{37, 99, 235, 255}, color.RGBA{239, 246, 255, 255}, color.RGBA{16, 138, 92, 255})
	secondPNG := makeBookSnapshotPNG(t, 420, 140, color.RGBA{217, 119, 6, 255}, color.RGBA{255, 251, 235, 255}, color.RGBA{245, 158, 11, 255})

	p1 := filepath.Join(extDir, "架构总览-中文.png")
	p2 := filepath.Join(extDir, "数据流 - 50%-截图.png")
	pSVG := filepath.Join(extDir, "版本-徽章.svg")
	for p, data := range map[string][]byte{p1: heroPNG, p2: secondPNG, pSVG: []byte(testBadgeSVG)} {
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	md := strings.Join([]string{
		"# 绝对路径图片渲染验证",
		"",
		"支持本机绝对路径中的中文、`-`、空格与 `%` 字符，同时保持 Space 写入与导出安全边界。",
		"",
		"![中文与横杠绝对路径](" + p1 + ")",
		"",
		`行内原生 SVG 徽章：<img src="` + pSVG + `" alt="徽章" width="112"> 正常内联对齐。`,
		"",
		"![含空格与百分号的绝对路径](" + p2 + ")",
	}, "\n") + "\n"

	rel, err := vault.CreateFile(sp.Root, "", "绝对路径图片", ".md", md)
	if err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open(rel)
	tt.SetSize(1160, 880)
	tt.Advance(time.Second)
	savePNG(t, filepath.Join(dir, "abs-images-light.png"), tt)
}

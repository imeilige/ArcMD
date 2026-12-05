package editor

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBlockImageContextMenuLocalRemoteBrokenAndReadOnly(t *testing.T) {
	bmp := testSolidBitmap(240, 120, color.RGBA{R: 30, G: 100, B: 200, A: 255})
	md := "![LocalPic](assets/pic.png)\n\n![RemotePic](https://cdn.example.com/pic.png)\n\n![MissingPic](assets/missing.png)\n"
	e := New(md)

	var (
		copiedImg   []string
		savedImg    []string
		openedExt   []string
		revealed    []string
		replaced    []string
		uploaded    []string
		downloaded  []string
		reloaded    []string
		trashedFile []string
		transforms  []ImageTransform
		canTrash    = true
	)

	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{
			Width:  w,
			Column: 600,
			Theme:  c.Theme(),
			LoadImage: func(u string) ImageResource {
				switch u {
				case "assets/pic.png":
					return ImageResource{Bitmap: bmp, Width: 240, Height: 120, Local: true}
				case "https://cdn.example.com/pic.png":
					return ImageResource{Bitmap: bmp, Width: 240, Height: 120, Local: false}
				default:
					return ImageResource{Problem: ImageMissing, Local: true}
				}
			},
			ResolveImagePath: func(u string) string {
				if u == "assets/pic.png" {
					return "/space/assets/pic.png"
				}
				return ""
			},
			CopyImage:          func(u string) { copiedImg = append(copiedImg, u) },
			SaveImageAs:        func(u string) { savedImg = append(savedImg, u) },
			OpenImageExternal:  func(u string) { openedExt = append(openedExt, u) },
			RevealImage:        func(u string) { revealed = append(revealed, u) },
			ReplaceImage:       func(id, u string) { replaced = append(replaced, u) },
			TransformImage:     func(id string, at int, u string, op ImageTransform) { transforms = append(transforms, op) },
			ReloadImage:        func(u string) { reloaded = append(reloaded, u) },
			UploadImageToHost:  func(id string, at int, u string) { uploaded = append(uploaded, u) },
			DownloadImageLocal: func(id string, at int, u string) { downloaded = append(downloaded, u) },
			CanTrashImage:      func(u string) bool { return canTrash && u == "assets/pic.png" },
			TrashImageFile:     func(u string) bool { trashedFile = append(trashedFile, u); return true },
		})
	}, 960, 820)
	tt.Frame()

	// 1. Local loaded block image menu.
	localPic, ok := tt.Find("查看图片：pic.png")
	if !ok {
		t.Fatal("missing local picture target")
	}
	tt.RightClickAt(localPic.X+localPic.W/2, localPic.Y+localPic.H/2)
	menu := tt.Menu()
	for _, want := range []string{"放大查看", "大小与对齐", "复制图片", "复制更多", "另存为…", "编辑图片说明…", "旋转与翻转", "重新选择图片…", "在文件夹中显示", "用默认应用打开", "上传到图床", "删除", "删除并移至废纸篓"} {
		if !slices.Contains(menu, want) {
			t.Fatalf("local image menu missing %q; got %v", want, menu)
		}
	}
	if err := tt.ChooseMenuItem("大小与对齐", "左对齐"); err != nil {
		t.Fatalf("choose 左对齐: %v", err)
	}
	tt.Frame()
	if e.Doc.Blocks[0].Align != "left" {
		t.Fatalf("expected align=left, got %q", e.Doc.Blocks[0].Align)
	}

	localPic, _ = tt.Find("查看图片：pic.png")
	tt.RightClickAt(localPic.X+localPic.W/2, localPic.Y+localPic.H/2)
	if err := tt.ChooseMenuItem("大小与对齐", "50%"); err != nil {
		t.Fatalf("choose 50%%: %v", err)
	}
	tt.Frame()
	if e.Doc.Blocks[0].ImageWidth < 280 || e.Doc.Blocks[0].ImageWidth > 320 {
		t.Fatalf("expected ~300 width (50%% of 600), got %v", e.Doc.Blocks[0].ImageWidth)
	}

	localPic, _ = tt.Find("查看图片：pic.png")
	tt.RightClickAt(localPic.X+localPic.W/2, localPic.Y+localPic.H/2)
	if err := tt.ChooseMenuItem("复制更多", "复制绝对路径"); err != nil {
		t.Fatalf("choose 复制绝对路径: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "/space/assets/pic.png" {
		t.Fatalf("clipboard abs path = %q", got)
	}

	localPic, _ = tt.Find("查看图片：pic.png")
	tt.RightClickAt(localPic.X+localPic.W/2, localPic.Y+localPic.H/2)
	if err := tt.ChooseMenuItem("复制更多", "复制 Markdown"); err != nil {
		t.Fatalf("choose 复制 Markdown: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); !strings.Contains(got, `src="assets/pic.png"`) || !strings.Contains(got, `align="left"`) {
		t.Fatalf("clipboard markdown = %q", got)
	}

	localPic, _ = tt.Find("查看图片：pic.png")
	tt.RightClickAt(localPic.X+localPic.W/2, localPic.Y+localPic.H/2)
	if err := tt.ChooseMenuItem("复制图片"); err != nil {
		t.Fatalf("choose 复制图片: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(localPic.X+localPic.W/2, localPic.Y+localPic.H/2)
	if err := tt.ChooseMenuItem("另存为…"); err != nil {
		t.Fatalf("choose 另存为…: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(localPic.X+localPic.W/2, localPic.Y+localPic.H/2)
	if err := tt.ChooseMenuItem("用默认应用打开"); err != nil {
		t.Fatalf("choose 用默认应用打开: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(localPic.X+localPic.W/2, localPic.Y+localPic.H/2)
	if err := tt.ChooseMenuItem("上传到图床"); err != nil {
		t.Fatalf("choose 上传到图床: %v", err)
	}
	tt.Frame()
	for _, item := range []string{"顺时针旋转 90°", "逆时针旋转 90°", "旋转 180°", "水平翻转", "垂直翻转"} {
		localPic, _ = tt.Find("查看图片：pic.png")
		tt.RightClickAt(localPic.X+localPic.W/2, localPic.Y+localPic.H/2)
		if err := tt.ChooseMenuItem("旋转与翻转", item); err != nil {
			t.Fatalf("choose 旋转与翻转 -> %s: %v", item, err)
		}
		tt.Frame()
	}
	wantOps := []ImageTransform{ImageRotateCW, ImageRotateCCW, ImageRotate180, ImageFlipH, ImageFlipV}
	if !slices.Equal(transforms, wantOps) {
		t.Fatalf("block transforms = %v, want %v", transforms, wantOps)
	}
	if len(copiedImg) != 1 || len(savedImg) != 1 || len(openedExt) != 1 || len(uploaded) != 1 {
		t.Fatalf("callbacks mismatch: copy=%v save=%v open=%v upload=%v", copiedImg, savedImg, openedExt, uploaded)
	}

	// 2. Remote loaded block image menu.
	remotePic, ok := tt.Find("查看图片：pic.png")
	// Find the second picture by scanning rows directly.
	_ = remotePic
	r1 := e.rows[1].picture.bounds
	docB, _ := tt.Find("文档")
	rx, ry := docB.X+r1.X+r1.W/2, docB.Y+r1.Y+r1.H/2-e.Scroll.Y
	tt.RightClickAt(rx, ry)
	rmenu := tt.Menu()
	if !slices.Contains(rmenu, "在浏览器中打开") || !slices.Contains(rmenu, "下载到本地附件") || slices.Contains(rmenu, "旋转与翻转") {
		t.Fatalf("remote menu browser/download/rotate mismatch: %v", rmenu)
	}
	if err := tt.ChooseMenuItem("下载到本地附件"); err != nil {
		t.Fatalf("choose 下载到本地附件: %v", err)
	}
	if len(downloaded) != 1 || downloaded[0] != "https://cdn.example.com/pic.png" {
		t.Fatalf("downloaded = %v", downloaded)
	}

	// 3. Broken local image menu has 复制相对路径 & 删除.
	r2 := e.rows[2].picture.bounds
	bx, by := docB.X+r2.X+r2.W/2, docB.Y+r2.Y+r2.H/2-e.Scroll.Y
	tt.RightClickAt(bx, by)
	bmenu := tt.Menu()
	if !slices.Contains(bmenu, "复制相对路径") || !slices.Contains(bmenu, "删除") {
		t.Fatalf("broken menu missing items: %v", bmenu)
	}
	if err := tt.ChooseMenuItem("删除"); err != nil {
		t.Fatalf("delete broken image: %v", err)
	}
	if len(e.Doc.Blocks) != 2 {
		t.Fatalf("expected 2 blocks after delete, got %d", len(e.Doc.Blocks))
	}

	// 4. Delete and move to trash removes block and triggers TrashImageFile.
	tt.RightClickAt(localPic.X+localPic.W/2, localPic.Y+localPic.H/2)
	if err := tt.ChooseMenuItem("删除并移至废纸篓"); err != nil {
		t.Fatalf("choose 删除并移至废纸篓: %v", err)
	}
	if len(trashedFile) != 1 || trashedFile[0] != "assets/pic.png" || len(e.Doc.Blocks) != 1 {
		t.Fatalf("trash failed: trashed=%v blocks=%d", trashedFile, len(e.Doc.Blocks))
	}
	e.Undo()
	tt.Frame()

	// 5. Read-only mode hides edit/delete actions while keeping view/copy/save/open.
	e.ReadOnly = true
	tt.Frame()
	localPic, _ = tt.Find("查看图片：pic.png")
	tt.RightClickAt(localPic.X+localPic.W/2, localPic.Y+localPic.H/2)
	roMenu := tt.Menu()
	for _, hidden := range []string{"大小与对齐", "编辑图片说明…", "旋转与翻转", "重新选择图片…", "上传到图床", "删除", "删除并移至废纸篓"} {
		if slices.Contains(roMenu, hidden) {
			t.Fatalf("readOnly menu leaked %q: %v", hidden, roMenu)
		}
	}
	for _, kept := range []string{"放大查看", "复制图片", "复制更多", "另存为…", "用默认应用打开"} {
		if !slices.Contains(roMenu, kept) {
			t.Fatalf("readOnly menu missing %q: %v", kept, roMenu)
		}
	}
	_ = replaced
	_ = revealed
}

func TestInlineImageContextMenuAndTextSelectionIsolation(t *testing.T) {
	bmp := testSolidBitmap(32, 32, color.RGBA{R: 20, G: 160, B: 90, A: 255})
	md := `Prefix <a href="https://example.com"><img src="assets/badge.png" alt="Badge" width="24"></a> suffix` + "\n"
	e := New(md)

	var (
		copiedImg   []string
		savedImg    []string
		replacedAt  int = -1
		uploadedAt  int = -1
		trashedPath string
		openedLink  string
		inTrans     []ImageTransform
	)
	tt := ui.NewTester(func(c *ui.Context) {
		w, _ := c.Size()
		View(c, e, Options{
			Width: w,
			Theme: c.Theme(),
			LoadImage: func(u string) ImageResource {
				return ImageResource{Bitmap: bmp, Width: 32, Height: 32, Local: true}
			},
			ResolveImagePath:   func(u string) string { return "/space/" + u },
			CopyImage:          func(u string) { copiedImg = append(copiedImg, u) },
			SaveImageAs:        func(u string) { savedImg = append(savedImg, u) },
			ReplaceInlineImage: func(at int, u string) { replacedAt = at },
			TransformImage:     func(id string, at int, u string, op ImageTransform) { inTrans = append(inTrans, op) },
			UploadImageToHost:  func(id string, at int, u string) { uploadedAt = at },
			CanTrashImage:      func(u string) bool { return true },
			TrashImageFile:     func(u string) bool { trashedPath = u; return true },
			OpenLink:           func(u string) { openedLink = u },
		})
	}, 900, 500)
	focus(e, tt)

	docB, _ := tt.Find("文档")
	obj := e.rows[0].layout.objects[0]
	ix := docB.X + e.rows[0].x + obj.rect.X + obj.rect.W/2
	iy := docB.Y + e.rows[0].y + obj.rect.Y + obj.rect.H/2
	tt.Move(ix, iy)
	tt.Frame()

	// Multi-char text selection keeps the standard text context menu.
	e.SetSelection(0, 6)
	tt.Frame()
	tt.RightClickAt(ix, iy)
	textTexts := tt.Texts()
	if !slices.Contains(textTexts, "复制") || slices.Contains(textTexts, "调整大小") {
		t.Fatalf("multi-char selection should show text context menu, got %v", textTexts)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Collapsed caret right-click on inline image opens inline image menu.
	e.SetSelection(0, 0)
	tt.Move(ix, iy)
	tt.Frame()
	tt.RightClickAt(ix, iy)
	imenu := tt.Texts()
	for _, want := range []string{"放大查看", "调整大小", "复制图片", "复制更多", "另存为…", "编辑链接与说明…", "旋转与翻转", "重新选择图片…", "上传到图床", "打开目标链接", "删除", "删除并移至废纸篓"} {
		if !slices.Contains(imenu, want) {
			t.Fatalf("inline image menu missing %q; got %v", want, imenu)
		}
	}
	if err := tt.Click("调整大小"); err != nil {
		t.Fatalf("open 调整大小: %v", err)
	}
	tt.Frame()
	if err := tt.Click("宽 120px"); err != nil {
		t.Fatalf("choose 宽 120px: %v", err)
	}
	tt.Frame()
	if gotW := e.Doc.Blocks[0].Runs[1].Image.Width; gotW != 120 {
		t.Fatalf("expected inline image width 120, got %v", gotW)
	}

	tt.RightClickAt(ix, iy)
	if err := tt.Click("复制图片"); err != nil {
		t.Fatalf("inline 复制图片: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(ix, iy)
	if err := tt.Click("另存为…"); err != nil {
		t.Fatalf("inline 另存为…: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(ix, iy)
	if err := tt.Click("重新选择图片…"); err != nil {
		t.Fatalf("inline 重新选择图片…: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(ix, iy)
	if err := tt.Click("上传到图床"); err != nil {
		t.Fatalf("inline 上传到图床: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(ix, iy)
	if err := tt.Click("打开目标链接"); err != nil {
		t.Fatalf("inline 打开目标链接: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(ix, iy)
	if err := tt.Click("旋转与翻转"); err != nil {
		t.Fatalf("inline open 旋转与翻转: %v", err)
	}
	tt.Frame()
	if err := tt.Click("水平翻转"); err != nil {
		t.Fatalf("inline choose 水平翻转: %v", err)
	}
	tt.Frame()
	if len(inTrans) != 1 || inTrans[0] != ImageFlipH {
		t.Fatalf("inline transforms = %v", inTrans)
	}
	if len(copiedImg) != 1 || len(savedImg) != 1 || replacedAt < 0 || uploadedAt < 0 || openedLink != "https://example.com" {
		t.Fatalf("inline callbacks mismatch: copy=%v save=%v rep=%d up=%d link=%q", copiedImg, savedImg, replacedAt, uploadedAt, openedLink)
	}

	tt.RightClickAt(ix, iy)
	if err := tt.Click("删除并移至废纸篓"); err != nil {
		t.Fatalf("inline 删除并移至废纸篓: %v", err)
	}
	tt.Frame()
	if trashedPath != "assets/badge.png" || strings.Contains(e.Doc.Blocks[0].Text(), "\ufffc") {
		t.Fatalf("inline delete+trash failed: trashed=%q text=%q", trashedPath, e.Doc.Blocks[0].Text())
	}
}

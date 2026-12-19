package app

import (
	_ "embed"
	"sync"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/Ciao1019/ArcMD/internal/update"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/community-qr.jpg
var communityQRBytes []byte

var communityQRBitmap = sync.OnceValue(func() *ui.Bitmap {
	bm, err := ui.DecodeBitmap(communityQRBytes)
	if err != nil {
		panic(err)
	}
	return bm
})

//go:embed assets/sponsor-qr.png
var sponsorQRBytes []byte

var sponsorQRBitmap = sync.OnceValue(func() *ui.Bitmap {
	bm, err := ui.DecodeBitmap(sponsorQRBytes)
	if err != nil {
		panic(err)
	}
	return bm
})

// star fills a four-point star with concave sides, size across.
func star(p *ui.Painter, cx, cy, size float32, c style.Color) {
	r := size / 2
	k := r * 0.1
	path := &ui.Path{}
	path.MoveTo(cx, cy-r)
	path.QuadTo(cx+k, cy-k, cx+r, cy)
	path.QuadTo(cx+k, cy+k, cx, cy+r)
	path.QuadTo(cx-k, cy+k, cx-r, cy)
	path.QuadTo(cx-k, cy-k, cx, cy-r)
	path.Close()
	p.FillPath(path, c)
}

// communityGroupView displays the community group QR code card opened from
// the post-update banner.
func (a *App) communityGroupView() {
	c := ui.Current()
	u := &a.updates
	if !u.communityOpen {
		return
	}
	const qrW, qrH float32 = 244, 311
	a.spaceModal("community-group", &u.communityOpen, func(mt *ui.Theme) {
		ui.Column().Key("community-body").Style(style.Width(qrW), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Row().Key("community-header").Style(style.AlignSelf(style.Stretch), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(26), style.Height(26))
				ui.Text(i18n.T("ArcMD 交流群")).Style(style.Grow(1), style.TextAlign(style.Center), style.FontSize(16), style.FontWeight(600), style.TextColor(mt.Text))
				closeBtn := ui.Box().Key("community-close").Style(style.Width(26), style.Height(26)).Style(style.Radius(7), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Focusable().Role(ui.RoleButton).
					Label(i18n.T("关闭")).Tooltip(i18n.T("关闭 (Esc)"))
				closeBtn.Style(style.Hover(style.Background(hoverFill(mt))))
				closeBtn.Children(func() {
					ui.Icon(iconX).Style(style.FontSize(14), style.TextColor(mt.Text.Alpha(0.65)))
				})
				closeBtn.OnClick(func() {
					u.communityOpen = false
				})
			})

			ui.Box().Key("community-qr").Style(style.Width(qrW), style.Height(qrH)).Style(style.Radius(12), style.Background(white), style.BorderWidth(1), style.BorderColor(mt.Border), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: cardShadow(mt)}), style.Overflow(style.Clip)).
				Children(func() {
					ui.Image(communityQRBitmap()).Style(style.Width(qrW), style.Height(qrH))
				})

			ui.Column().Key("community-note").Style(style.Width(qrW), style.Padding(10, 12), style.Gap(5), style.Radius(10), style.Background(glass(mt)), style.BorderWidth(1), style.BorderColor(mt.Border.Alpha(0.7)), style.Align(style.Center)).
				Children(func() {
					ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
						ui.Text(i18n.T("扫一扫，备注")).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(mt.Text))
						badge := ui.Row().Key("community-remark").Style(style.Padding(2, 7), style.Radius(5), style.Align(style.Center), style.Cursor(style.CursorPointer)).Focusable().Role(ui.RoleButton).
							Label("ArcMD").Tooltip(i18n.T("点击复制备注 ArcMD"))
						badge.Style(style.Background(mt.Accent.Alpha(.14)), style.Hover(style.Background(mt.Accent.Alpha(.22)))).Style(style.BorderWidth(1), style.BorderColor(mt.Accent.Alpha(0.28))).Children(func() {
							ui.Text("ArcMD").Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(mt.Accent))
						})
						badge.OnClick(func() {
							c.WriteClipboard("ArcMD")
							c.Toast(i18n.T("已复制备注「ArcMD」"))
						})
					})
					ui.Text(i18n.T("添加之后拉你进群")).Style(style.FontSize(12), style.TextColor(mt.TextMuted), style.TextAlign(style.Center))
				})
		})
	}, func(panel ui.Element) {
		panel.Style(style.Padding(16, 20, 20, 20))
	})
}

// sponsorView displays the WeChat appreciation QR code card opened from the
// post-update banner or Settings → About.
func (a *App) sponsorView() {
	c := ui.Current()
	u := &a.updates
	if !u.sponsorOpen {
		return
	}

	winW := c.Size().Peek().Width
	narrow := winW < 680
	look := a.look
	sl := sponsorColors(c.Theme(), look)

	a.spaceModal("sponsor-coffee", &u.sponsorOpen, func(mt *ui.Theme) {
		card := ui.Box().Key("sponsor-card").Style(style.Overflow(style.Clip))
		if !narrow {
			card.Style(style.Width(652))
			ui.Row().Key("sponsor-layout").Style(style.Padding(22, 42, 22, 30), style.Gap(26), style.Align(style.Center)).Children(func() {
				ui.Column().Key("sponsor-left").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					sponsorEditorialCopy(sl, false)
				})
				sponsorQRTray(sl, 192)
			})
		} else {
			cardW := min(winW-48, float32(360))
			card.Style(style.Width(cardW))
			ui.Column().Key("sponsor-layout-narrow").Style(style.Width(style.Fill), style.Padding(24, 20, 20, 20), style.Gap(16), style.Align(style.Center)).Children(func() {
				sponsorEditorialCopy(sl, true)
				sponsorQRTray(sl, 172)
			})
		}

		closeBtn := ui.Box().Key("sponsor-close").Style(style.Position(style.Absolute), style.Right(10), style.Top(10), style.Radius(7), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Style(style.Width(24), style.Height(24)).
			Focusable().Role(ui.RoleButton).
			Label(i18n.T("关闭")).Tooltip(i18n.T("关闭 (Esc)"))
		closeBtn.Style(style.Hover(style.Background(sl.closeHover)))
		closeBtn.Children(func() {
			ui.Icon(iconX).Style(style.FontSize(13), style.TextColor(sl.closeInk))
		})
		closeBtn.OnClick(func() {
			u.sponsorOpen = false
		})
	}, func(panel ui.Element) {
		panel.Style(style.Padding(0)).Style(style.Radius(20)).Style(style.BorderWidth(0)).Material(noMaterial{}).Style(style.Overflow(style.Clip)).Draw(func(pt *ui.Painter, r ui.Rect) {
			paintSponsorCardBg(pt, r, look, sl)
		})
	})
}

// whatsNewDocumentView renders the built-in read-only release notes Markdown
// document directly inside the main document card.
func (a *App) whatsNewDocumentView(cardWidth float32) {
	c := ui.Current()
	u := &a.updates
	if !u.whatsNewOpen || u.whatsNewEd == nil {
		return
	}
	u.whatsNewEd.ReadOnly = true
	opts := editor.Options{
		FontSize:        a.prefs.ReadingSize(),
		LineHeight:      a.prefs.ReadingLine(),
		Zoom:            a.pageZoom(),
		OnZoom:          a.setPageZoom,
		FontFamily:      a.prefs.BodyFamily(),
		CodeFontFamily:  a.prefs.CodeFamily(),
		FontRevision:    a.fonts.revision,
		DocTitle:        a.whatsNewTitle(),
		HideFrontmatter: true,
		Column:          a.prefs.Column(),
		FullWidth:       a.prefs.FullWidth(),
		CopyPlainText:   a.prefs.CopyPlainText,
		CodeNoWrap:      a.prefs.CodeNoWrap,
		CodeMaxHeight:   a.prefs.CodeMaxHeight,
		ImageMaxHeight:  a.prefs.ImageMaxHeight,
		Resizing:        a.qa.resizing || a.dockSliding || a.sidebarResize.dragging,
		Width:           cardWidth,
		Theme:           c.Theme(),
		Page:            a.pageStyle(a.paperDark),
		OpenLink:        a.openUpdatePage,
		DirectLinks:     true,
		ReadOnlyNotice:  i18n.T("内置更新日志仅支持阅读，无法编辑"),
		DrawAnnotations: a.prefs.DrawAnnotations,
		Bindings:        a.editorBindings(),
		Outline:         !a.prefs.OutlineClosed,
		SetOutline:      a.setOutline,
		OutlineWidth:    a.prefs.EffectiveOutlineWidth(),
		SetOutlineWidth: a.setOutlineWidth,
		OutlineDensity:  a.prefs.OutlineDensity,
		OutlineRight:    a.prefs.OutlineOnRight(),
		Minimap:         a.prefs.Minimap,
		Reserved:        a.reservedKeys(),
	}
	ui.Column().Key("page").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		editor.View(u.whatsNewEd, opts)
		type whatsNewConfig struct {
			menuAccent style.Color
			options    uint64
			resizing   bool
		}
		ui.Watch(func() whatsNewConfig {
			a.watchModel()
			return whatsNewConfig{accentFill(a.look), a.optionsRevision, a.dockSliding || a.qa.resizing || a.splitResizing || a.sidebarResize.dragging}
		}, func(next, prev whatsNewConfig) {
			if next != prev {
				updated := opts
				updated.FontSize = a.prefs.ReadingSize()
				updated.LineHeight = a.prefs.ReadingLine()
				updated.Zoom = a.pageZoom()
				updated.FontFamily = a.prefs.BodyFamily()
				updated.CodeFontFamily = a.prefs.CodeFamily()
				updated.FontRevision = a.fonts.revision
				updated.Column = a.prefs.Column()
				updated.FullWidth = a.prefs.FullWidth()
				updated.CopyPlainText = a.prefs.CopyPlainText
				updated.CodeNoWrap = a.prefs.CodeNoWrap
				updated.CodeMaxHeight = a.prefs.CodeMaxHeight
				updated.ImageMaxHeight = a.prefs.ImageMaxHeight
				updated.Resizing = next.resizing
				updated.Theme = c.Theme()
				updated.Page = a.pageStyle(a.paperDark)
				updated.DrawAnnotations = a.prefs.DrawAnnotations
				updated.Bindings = a.editorBindings()
				updated.Outline = !a.prefs.OutlineClosed
				updated.OutlineWidth = a.prefs.EffectiveOutlineWidth()
				updated.OutlineDensity = a.prefs.OutlineDensity
				updated.OutlineRight = a.prefs.OutlineOnRight()
				updated.Minimap = a.prefs.Minimap
				updated.Reserved = a.reservedKeys()
				u.whatsNewEd.SetOptions(updated)
			}
		})
	})
}

// whatsNewCorner draws the top-right toolbar controls while viewing the built-in
// read-only release notes document.
func (a *App) whatsNewCorner() {
	c := ui.Current()
	u := &a.updates
	if !u.whatsNewOpen || u.whatsNewEd == nil {
		return
	}
	t := c.Theme()
	ver := u.whatsNewVersion
	if ver == "" {
		ver = Version
	}
	ui.Row().Key("whats-new-corner").Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		if a.pageZoom() != prefs.DefaultPageZoom {
			a.pageZoomButton(nil)
		}
		a.pageWidthButton(nil)
		find := iconButton("whats-new-find", iconSearch, i18n.T("在文档中查找"), i18n.T("在文档中查找")+"  ⌘F", false)
		if _, open := u.whatsNewEd.FindQuery(); open {
			find.Style(style.Background(glass(t)))
		}
		find.OnClick(func() {
			u.whatsNewEd.OpenFind(false)
		})
		ui.Row().Key("whats-new-ro-badge").Style(style.Height(22), style.Padding(0, 7, 0, 7), style.Radius(6), style.Background(style.Palette.Text.Alpha(0.08)), style.Align(style.Center)).Children(func() {
			ui.Text(i18n.T("只读")).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
		})
		ghBtn := ui.ButtonBase().Key("whats-new-github").Style(style.Height(28), style.Padding(0, 10, 0, 10), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Role(ui.RoleLink).Label(i18n.T("在 GitHub 查看")).
			Tooltip(i18n.T("在 GitHub 查看"))
		ghBtn.Style(style.Hover(style.Background(hoverFill(t))))
		if a.split == nil {
			ghBtn.Style(style.Background(glass(t)))
		} else {
			ghBtn.Style(style.Background(style.Palette.Accent.Alpha(.14)))
		}
		ghBtn.Children(func() {
			ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
				ui.Icon(iconExternalLink).Style(style.FontSize(12.5), style.TextColor(style.Palette.Text))
				ui.Text(i18n.T("在 GitHub 查看")).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(style.Palette.Text), style.NoWrap(true))
			})
		})
		ghBtn.OnClick(func() {
			a.openUpdatePage(update.ReleaseURL(ver))
		})
		iconButton("whats-new-close", iconX, i18n.T("关闭更新日志"), i18n.T("关闭更新日志"), false).OnClick(func() {
			a.closeWhatsNew()
		})
	})
}

func sponsorEditorialCopy(sl sponsorLook, centered bool) {
	align := style.Start
	textAlign := style.Start
	if centered {
		align = style.Center
		textAlign = style.Center
	}
	ui.Column().Key("sponsor-copy").Style(style.Width(style.Fill), style.Align(align)).Children(func() {
		ui.Row().Key("sponsor-pill").Style(style.Padding(5, 12), style.Gap(6), style.Radius(99), style.Align(style.Center), style.Background(sl.pillBg), style.BorderWidth(1), style.BorderColor(sl.pillRim)).Children(func() {
			ui.Icon(iconCoffee).Style(style.FontSize(13), style.TextColor(sl.pillInk))
			ui.Text(i18n.T("请我喝杯咖啡")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(sl.pillInk), style.SingleLine(true))
		})

		ui.Text(i18n.T("喜欢 ArcMD 吗？")).Style(style.Margin(14, 0, 0, 0), style.FontSize(22), style.FontWeight(700), style.TextColor(sl.title), style.TextAlign(textAlign))

		ui.Box().Key("sponsor-wave").Style(style.Margin(3, 0, 0, 0)).Style(style.Width(142), style.Height(8)).Draw(func(pt *ui.Painter, r ui.Rect) {
			paintSponsorWave(pt, r, sl.wave)
		})

		ui.Text(i18n.T("ArcMD 由个人用心打磨，永久开源免费。\n如果它让你的写作更顺手，欢迎微信扫码赞赏，\n为下一次 120 Hz 的更新添一点灵感与温暖。")).
			Style(style.Margin(14, 0, 0, 0), style.Width(style.Fill), style.FontSize(13), style.LineHeight(1.7), style.TextColor(sl.body), style.TextAlign(textAlign))

		chips := ui.Row().Key("sponsor-chips").Style(style.Margin(20, 0, 0, 0), style.Gap(10), style.Align(style.Center), style.Wrap(true))
		if centered {
			chips.Style(style.Justify(style.Center))
		}
		chips.Children(func() {
			ui.Row().Key("sponsor-wechat-chip").Style(style.Padding(5, 12, 5, 9), style.Gap(6), style.Radius(99), style.Align(style.Center), style.Background(sl.chipBg), style.BorderWidth(1), style.BorderColor(sl.chipRim)).Children(func() {
				ui.Box().Key("sponsor-wechat-icon").Style(style.Width(16), style.Height(16)).Draw(func(pt *ui.Painter, r ui.Rect) {
					paintWeChatBadge(pt, r, sl.wechatBg)
				})
				ui.Text(i18n.T("微信赞赏码")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(sl.wechatInk), style.SingleLine(true))
			})

			ui.Row().Key("sponsor-author-chip").Style(style.Padding(5, 14), style.Radius(99), style.Align(style.Center), style.Background(sl.chipBg), style.BorderWidth(1), style.BorderColor(sl.chipRim)).Children(func() {
				ui.Text("Cizai_").Style(style.Font("monospace"), style.FontSize(11.5), style.FontWeight(500), style.TextColor(sl.chipInk), style.SingleLine(true))
			})
		})
	})
}

func sponsorQRTray(sl sponsorLook, qrSize float32) {
	trayW := qrSize + 22
	tray := ui.Column().Key("sponsor-tray").Style(style.Width(trayW), style.Padding(10, 10, 12, 10), style.Radius(18), style.Background(white), style.BorderWidth(1), style.BorderColor(sl.trayRim), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: sl.trayShadow}), style.Align(style.Center), style.NoShrink(true))
	tray.Children(func() {
		ui.Box().Key("sponsor-qr-wrap").Style(style.Width(qrSize), style.Height(qrSize)).DrawOver(func(pt *ui.Painter, r ui.Rect) {
			paintQRBrackets(pt, r, sl.bracket)
		}).Children(func() {
			ui.Image(sponsorQRBitmap()).Style(style.Width(qrSize), style.Height(qrSize))
		})
		ui.Text(i18n.T("微信扫一扫 · 赞赏作者")).Style(style.Margin(4, 0, 0, 0), style.FontSize(11.5), style.FontWeight(500), style.TextColor(sl.scanHint), style.SingleLine(true))
	})
}

type noMaterial struct{}

func (noMaterial) PaintMaterial(*ui.Painter, ui.Rect, [4]float32) {}

func paintSponsorCardBg(pt *ui.Painter, r ui.Rect, look spaceLook, sl sponsorLook) {
	const radius float32 = 20
	if len(look.stops) >= 2 {
		look.paint(pt, r, radius, false)
	} else {
		pt.Fill(r, sl.fallbackBg, radius)
	}
	pt.Border(r, sl.border, 1, radius)
}

func paintSponsorWave(pt *ui.Painter, r ui.Rect, c style.Color) {
	path := &ui.Path{}
	path.MoveTo(r.X+1, r.Y+4.5)
	path.QuadTo(r.X+24, r.Y+1.5, r.X+48, r.Y+4.2)
	path.QuadTo(r.X+72, r.Y+6.8, r.X+96, r.Y+3.8)
	path.QuadTo(r.X+118, r.Y+1.5, r.X+140, r.Y+4.6)
	pt.StrokePath(path, 2.2, c)
}

func paintWeChatBadge(pt *ui.Painter, r ui.Rect, bg style.Color) {
	pt.Fill(r, bg, r.W/2)
	path := &ui.Path{}
	path.MoveTo(r.X+4.5, r.Y+8.3)
	path.LineTo(r.X+6.9, r.Y+10.7)
	path.LineTo(r.X+11.6, r.Y+5.7)
	pt.StrokePath(path, 1.6, white)
}

func paintQRBrackets(pt *ui.Painter, r ui.Rect, c style.Color) {
	const inset float32 = 2
	const arm float32 = 10
	const rad float32 = 3
	x0, y0 := r.X+inset, r.Y+inset
	x1, y1 := r.X+r.W-inset, r.Y+r.H-inset

	path := &ui.Path{}
	// Top-left
	path.MoveTo(x0, y0+arm).LineTo(x0, y0+rad).QuadTo(x0, y0, x0+rad, y0).LineTo(x0+arm, y0)
	// Top-right
	path.MoveTo(x1-arm, y0).LineTo(x1-rad, y0).QuadTo(x1, y0, x1, y0+rad).LineTo(x1, y0+arm)
	// Bottom-left
	path.MoveTo(x0, y1-arm).LineTo(x0, y1-rad).QuadTo(x0, y1, x0+rad, y1).LineTo(x0+arm, y1)
	// Bottom-right
	path.MoveTo(x1-arm, y1).LineTo(x1-rad, y1).QuadTo(x1, y1, x1, y1-rad).LineTo(x1, y1-arm)
	pt.StrokePath(path, 1.5, c)
}

// byteSize is a size for people: "1.4 MB".

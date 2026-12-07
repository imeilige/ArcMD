package app

import (
	_ "embed"
	"sync"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/Ciao1019/ArcMD/internal/update"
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

// communityGroupView displays the community group QR code card.
func (a *App) communityGroupView(c *ui.Context) {
	u := &a.updates
	if !u.communityOpen {
		return
	}
	const qrW, qrH float32 = 244, 311
	panel := a.spaceModal(c, "community-group", &u.communityOpen, func(mt *ui.Theme) {
		ui.Column(c.Key("community-body")).Width(qrW).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Row(c.Key("community-header")).AlignSelf(ui.Stretch).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(26, 26)
				ui.Text(c, i18n.T("ArcMD 交流群")).Grow(1).TextAlign(ui.Center).FontSize(16).FontWeight(600).TextColor(mt.Text)
				closeBtn := ui.Box(c.Key("community-close")).Size(26, 26).Radius(7).Center().
					Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).
					Label(i18n.T("关闭")).Tooltip(i18n.T("关闭 (Esc)"))
				if closeBtn.Hovered() {
					closeBtn.Background(hoverFill(mt))
				}
				closeBtn.Children(func() {
					ui.Icon(c, iconX).FontSize(14).TextColor(mt.Text.Alpha(0.65))
				})
				if closeBtn.Clicked() {
					u.communityOpen = false
				}
			})

			ui.Box(c.Key("community-qr")).Size(qrW, qrH).Radius(12).
				Background(white).Border(1, mt.Border).Shadow(0, 4, 14, 0, cardShadow(mt)).Clip().
				Children(func() {
					ui.Image(c, communityQRBitmap()).Size(qrW, qrH)
				})

			ui.Column(c.Key("community-note")).Width(qrW).Padding(10, 12).Gap(5).Radius(10).
				Background(glass(mt)).Border(1, mt.Border.Alpha(0.7)).AlignItems(ui.Center).
				Children(func() {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Text(c, i18n.T("扫一扫，备注")).FontSize(13).FontWeight(500).TextColor(mt.Text)
						badge := ui.Row(c.Key("community-remark")).Padding(2, 7).Radius(5).AlignItems(ui.Center).
							Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).
							Label("ArcMD").Tooltip(i18n.T("点击复制备注 ArcMD"))
						alpha := float32(0.14)
						if badge.Hovered() {
							alpha = 0.22
						}
						badge.Background(mt.Accent.Alpha(alpha)).Border(1, mt.Accent.Alpha(0.28)).Children(func() {
							ui.Text(c, "ArcMD").FontSize(12.5).FontWeight(600).TextColor(mt.Accent)
						})
						if badge.Clicked() {
							c.WriteClipboard("ArcMD")
							c.Toast(i18n.T("已复制备注「ArcMD」"))
						}
					})
					ui.Text(c, i18n.T("添加之后拉你进群")).FontSize(12).TextColor(mt.TextMuted).TextAlign(ui.Center)
				})
		})
	})
	panel.Padding(16, 20, 20, 20)
}

// sponsorView displays the WeChat appreciation QR code card opened from
// Settings → About.
func (a *App) sponsorView(c *ui.Context) {
	u := &a.updates
	if !u.sponsorOpen {
		return
	}
	winW, _ := c.Size()
	narrow := winW < 680
	look := a.look
	sl := sponsorColors(c.Theme(), look)

	panel := a.spaceModal(c, "sponsor-coffee", &u.sponsorOpen, func(mt *ui.Theme) {
		card := ui.Box(c.Key("sponsor-card")).Clip()
		if !narrow {
			card.Width(652)
			ui.Row(c.Key("sponsor-layout")).Padding(22, 42, 22, 30).Gap(26).AlignItems(ui.Center).Children(func() {
				ui.Column(c.Key("sponsor-left")).Grow(1).MinWidth(0).Children(func() {
					sponsorEditorialCopy(c, sl, false)
				})
				sponsorQRTray(c, sl, 192)
			})
		} else {
			cardW := min(winW-48, float32(360))
			card.Width(cardW)
			ui.Column(c.Key("sponsor-layout-narrow")).FillWidth().Padding(24, 20, 20, 20).Gap(16).AlignItems(ui.Center).Children(func() {
				sponsorEditorialCopy(c, sl, true)
				sponsorQRTray(c, sl, 172)
			})
		}

		closeBtn := ui.Box(c.Key("sponsor-close")).Absolute().Right(10).Top(10).Size(24, 24).Radius(7).Center().
			Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).
			Label(i18n.T("关闭")).Tooltip(i18n.T("关闭 (Esc)"))
		if closeBtn.Hovered() {
			closeBtn.Background(sl.closeHover)
		}
		closeBtn.Children(func() {
			ui.Icon(c, iconX).FontSize(13).TextColor(sl.closeInk)
		})
		if closeBtn.Clicked() {
			u.sponsorOpen = false
		}
	})
	panel.Padding(0).Radius(20).BorderWidth(0).Material(noMaterial{}).Clip().Draw(func(pt *ui.Painter, r ui.Rect) {
		paintSponsorCardBg(pt, r, look, sl)
	})
}

// whatsNewDocumentView renders the built-in read-only release notes Markdown
// document directly inside the main document card.
func (a *App) whatsNewDocumentView(c *ui.Context, cardWidth float32) {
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
		DocTitle:        a.whatsNewTitle(),
		HideFrontmatter: true,
		Column:          a.prefs.Column(),
		FullWidth:       a.prefs.FullWidth(),
		CopyPlainText:   a.prefs.CopyPlainText,
		CodeNoWrap:      a.prefs.CodeNoWrap,
		CodeMaxHeight:   a.prefs.CodeMaxHeight,
		ImageMaxHeight:  a.prefs.ImageMaxHeight,
		Resizing:        a.qa.resizing || a.dockSliding,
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
	ui.Column(c.Key("page")).Grow(1).MinHeight(0).Children(func() {
		editor.View(c.Key("whats-new-doc:"+u.whatsNewVersion), u.whatsNewEd, opts)
	})
}

// whatsNewCorner draws the top-right toolbar controls while viewing the built-in
// read-only release notes document.
func (a *App) whatsNewCorner(c *ui.Context) {
	u := &a.updates
	if !u.whatsNewOpen || u.whatsNewEd == nil {
		return
	}
	t := c.Theme()
	ver := u.whatsNewVersion
	if ver == "" {
		ver = Version
	}
	ui.Row(c.Key("whats-new-corner")).Gap(4).AlignItems(ui.Center).Children(func() {
		if a.pageZoom() != prefs.DefaultPageZoom {
			a.pageZoomButton(c, nil)
		}
		a.pageWidthButton(c, nil)
		find := iconButton(c, "whats-new-find", iconSearch, i18n.T("在文档中查找"), i18n.T("在文档中查找")+"  ⌘F", false)
		if _, open := u.whatsNewEd.FindQuery(); open {
			find.Background(glass(t))
		}
		if find.Clicked() {
			u.whatsNewEd.OpenFind(false)
		}
		ui.Row(c.Key("whats-new-ro-badge")).Height(22).PaddingX(7).Radius(6).Background(t.Text.Alpha(0.08)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, i18n.T("只读")).FontSize(10.5).FontWeight(600).TextColor(t.TextMuted).NoWrap()
		})
		ghBtn := ui.ButtonBase(c.Key("whats-new-github")).Height(28).PaddingX(10).Radius(8).Center().
			Cursor(ui.CursorPointer).Role(ui.RoleLink).Label(i18n.T("在 GitHub 查看")).
			Tooltip(i18n.T("在 GitHub 查看"))
		if ghBtn.Hovered() {
			ghBtn.Background(hoverFill(t))
		} else if a.split == nil {
			ghBtn.Background(glass(t))
		} else {
			ghBtn.Background(t.Accent.Alpha(.14))
		}
		ghBtn.Children(func() {
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconExternalLink).FontSize(12.5).TextColor(t.Text)
				ui.Text(c, i18n.T("在 GitHub 查看")).FontSize(12).FontWeight(500).TextColor(t.Text).NoWrap()
			})
		})
		if ghBtn.Clicked() {
			a.openUpdatePage(update.ReleaseURL(ver))
		}
		if iconButton(c, "whats-new-close", iconX, i18n.T("关闭更新日志"), i18n.T("关闭更新日志"), false).Clicked() {
			a.closeWhatsNew()
		}
	})
}

func sponsorEditorialCopy(c *ui.Context, sl sponsorLook, centered bool) {
	align := ui.Start
	textAlign := ui.Start
	if centered {
		align = ui.Center
		textAlign = ui.Center
	}
	ui.Column(c.Key("sponsor-copy")).FillWidth().AlignItems(align).Children(func() {
		ui.Row(c.Key("sponsor-pill")).Padding(5, 12).Gap(6).Radius(99).AlignItems(ui.Center).
			Background(sl.pillBg).Border(1, sl.pillRim).Children(func() {
			ui.Icon(c, iconCoffee).FontSize(13).TextColor(sl.pillInk)
			ui.Text(c, i18n.T("请我喝杯咖啡")).FontSize(12).FontWeight(600).TextColor(sl.pillInk).SingleLine()
		})

		ui.Text(c, i18n.T("喜欢 ArcMD 吗？")).Margin(14, 0, 0, 0).FontSize(22).FontWeight(700).
			TextColor(sl.title).TextAlign(textAlign)

		ui.Box(c.Key("sponsor-wave")).Margin(3, 0, 0, 0).Size(142, 8).Draw(func(pt *ui.Painter, r ui.Rect) {
			paintSponsorWave(pt, r, sl.wave)
		})

		ui.Text(c, i18n.T("ArcMD 由个人用心打磨，永久开源免费。\n如果它让你的写作更顺手，欢迎微信扫码赞赏，\n为下一次 120 Hz 的更新添一点灵感与温暖。")).
			Margin(14, 0, 0, 0).FillWidth().FontSize(13).LineHeight(1.7).
			TextColor(sl.body).TextAlign(textAlign)

		chips := ui.Row(c.Key("sponsor-chips")).Margin(20, 0, 0, 0).Gap(10).AlignItems(ui.Center).Wrap()
		if centered {
			chips.Justify(ui.Center)
		}
		chips.Children(func() {
			ui.Row(c.Key("sponsor-wechat-chip")).Padding(5, 12, 5, 9).Gap(6).Radius(99).AlignItems(ui.Center).
				Background(sl.chipBg).Border(1, sl.chipRim).Children(func() {
				ui.Box(c.Key("sponsor-wechat-icon")).Size(16, 16).Draw(func(pt *ui.Painter, r ui.Rect) {
					paintWeChatBadge(pt, r, sl.wechatBg)
				})
				ui.Text(c, i18n.T("微信赞赏码")).FontSize(12).FontWeight(600).TextColor(sl.wechatInk).SingleLine()
			})

			ui.Row(c.Key("sponsor-author-chip")).Padding(5, 14).Radius(99).AlignItems(ui.Center).
				Background(sl.chipBg).Border(1, sl.chipRim).Children(func() {
				ui.Text(c, "Cizai_").Font("monospace").FontSize(11.5).FontWeight(500).TextColor(sl.chipInk).SingleLine()
			})
		})
	})
}

func sponsorQRTray(c *ui.Context, sl sponsorLook, qrSize float32) {
	trayW := qrSize + 22
	tray := ui.Column(c.Key("sponsor-tray")).Width(trayW).Padding(10, 10, 12, 10).Radius(18).
		Background(white).Border(1, sl.trayRim).Shadow(0, 4, 14, 0, sl.trayShadow).
		AlignItems(ui.Center).Shrink(0)
	tray.Children(func() {
		ui.Box(c.Key("sponsor-qr-wrap")).Size(qrSize, qrSize).DrawOver(func(pt *ui.Painter, r ui.Rect) {
			paintQRBrackets(pt, r, sl.bracket)
		}).Children(func() {
			ui.Image(c, sponsorQRBitmap()).Size(qrSize, qrSize)
		})
		ui.Text(c, i18n.T("微信扫一扫 · 赞赏作者")).Margin(4, 0, 0, 0).FontSize(11.5).FontWeight(500).
			TextColor(sl.scanHint).SingleLine()
	})
}

// star fills a four-point star with concave sides, size across.
func star(p *ui.Painter, cx, cy, size float32, c ui.Color) {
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

type noMaterial struct{}

func (noMaterial) PaintMaterial(*ui.Painter, ui.Rect, [4]float32) {}

func paintSponsorCardBg(pt *ui.Painter, r ui.Rect, look spaceLook, sl sponsorLook) {
	const radius float32 = 20
	if len(look.stops) >= 2 {
		look.paint(pt, r, radius, false)
	} else {
		pt.Fill(r, sl.fallbackBg, radius)
	}
	pt.Stroke(r, sl.border, radius, 1)
}

func paintSponsorWave(pt *ui.Painter, r ui.Rect, c ui.Color) {
	path := &ui.Path{}
	path.MoveTo(r.X+1, r.Y+4.5)
	path.QuadTo(r.X+24, r.Y+1.5, r.X+48, r.Y+4.2)
	path.QuadTo(r.X+72, r.Y+6.8, r.X+96, r.Y+3.8)
	path.QuadTo(r.X+118, r.Y+1.5, r.X+140, r.Y+4.6)
	pt.StrokePath(path, 2.2, c)
}

func paintWeChatBadge(pt *ui.Painter, r ui.Rect, bg ui.Color) {
	pt.Fill(r, bg, r.W/2)
	path := &ui.Path{}
	path.MoveTo(r.X+4.5, r.Y+8.3)
	path.LineTo(r.X+6.9, r.Y+10.7)
	path.LineTo(r.X+11.6, r.Y+5.7)
	pt.StrokePath(path, 1.6, white)
}

func paintQRBrackets(pt *ui.Painter, r ui.Rect, c ui.Color) {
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

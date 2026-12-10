package ui

import (
	"context"
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"local-reminder/internal/holiday"
	"local-reminder/internal/store"
)

type appUI struct {
	st           *store.Store
	win          fyne.Window
	page         string
	holidayLabel *widget.Label
}

// Run 启动桌面界面（Fyne），阻塞直到窗口关闭
func Run(st *store.Store) {
	a := app.New()
	a.Settings().SetTheme(newMacTheme())

	win := a.NewWindow("本地定时提醒")
	win.Resize(fyne.NewSize(1180, 780))
	win.SetMaster()

	u := &appUI{st: st, win: win, page: "list"}
	u.holidayLabel = widget.NewLabel(holidaySummary(st))
	u.render()
	win.CenterOnScreen()
	win.ShowAndRun()
}

// render 按当前页面重建窗口内容
func (u *appUI) render() {
	var page fyne.CanvasObject
	switch u.page {
	case "create":
		page = newAddPage(u)
	case "preview":
		page = newPreviewPage(u)
	default:
		page = newListPage(u)
	}

	main := container.NewBorder(
		container.NewVBox(u.toolbar(), vgap(16)),
		nil, nil, nil,
		page,
	)
	u.win.SetContent(container.NewBorder(
		nil, nil,
		u.sidebar(), nil,
		container.NewPadded(main),
	))
}

func (u *appUI) goPage(page string) {
	u.page = page
	u.render()
}

// sidebar 左侧导航栏
func (u *appUI) sidebar() fyne.CanvasObject {
	brand := container.NewVBox(
		macText("◷  本地定时提醒", 14, fyne.TextStyle{Bold: true}, macLabel),
		macText("支持节假日与 Webhook 通知", 11, fyne.TextStyle{}, macSecondary),
	)

	min := canvas.NewRectangle(color.Transparent)
	min.SetMinSize(fyne.NewSize(180, 1))

	nav := container.NewVBox(
		brand,
		vgap(10),
		widget.NewSeparator(),
		vgap(8),
		u.navButton("☷  提醒列表", "list"),
		u.navButton("＋  新增提醒", "create"),
		u.navButton("⊞  触发预览", "preview"),
		vgap(8),
		widget.NewSeparator(),
		min,
	)

	background := canvas.NewRectangle(macSidebar)
	return container.NewStack(background, container.NewPadded(nav))
}

func (u *appUI) navButton(text, page string) fyne.CanvasObject {
	btn := widget.NewButton(text, func() { u.goPage(page) })
	btn.Alignment = widget.ButtonAlignLeading
	if u.page == page {
		btn.Importance = widget.HighImportance
	} else {
		btn.Importance = widget.LowImportance
	}
	return btn
}

// toolbar 页面顶部的标题与节假日操作区
func (u *appUI) toolbar() fyne.CanvasObject {
	titles := map[string]string{
		"list":    "提醒列表",
		"create":  "新增提醒",
		"preview": "触发预览",
	}

	syncBtn := widget.NewButtonWithIcon("同步节假日", theme.ViewRefreshIcon(), u.syncHolidays)

	return container.NewBorder(
		nil, widget.NewSeparator(), nil,
		container.NewHBox(u.holidayLabel, hgap(8), syncBtn),
		container.NewPadded(macText(titles[u.page], 17, fyne.TextStyle{Bold: true}, macLabel)),
	)
}

func (u *appUI) syncHolidays() {
	cal, err := holiday.Download(context.Background(), holiday.DefaultURL)
	if err != nil {
		dialog.ShowError(err, u.win)
		return
	}
	if err := u.st.WriteHolidays(cal); err != nil {
		dialog.ShowError(err, u.win)
		return
	}
	u.holidayLabel.SetText(holidaySummary(u.st))
	dialog.ShowInformation("同步完成", fmt.Sprintf("已同步 %d 条法定节假日", cal.Count()), u.win)
}

// macOS 浅色系统配色
var (
	macBackground     = color.NRGBA{R: 0xF5, G: 0xF5, B: 0xF7, A: 0xFF}
	macSidebar        = color.NRGBA{R: 0xEF, G: 0xEF, B: 0xF3, A: 0xFF}
	macSurface        = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	macLabel          = color.NRGBA{R: 0x1D, G: 0x1D, B: 0x1F, A: 0xFF}
	macSecondary      = color.NRGBA{R: 0x6E, G: 0x6E, B: 0x73, A: 0xFF}
	macTertiary       = color.NRGBA{R: 0x86, G: 0x86, B: 0x8B, A: 0xFF}
	macAccent         = color.NRGBA{R: 0x00, G: 0x7A, B: 0xFF, A: 0xFF}
	macSelection      = color.NRGBA{R: 0xD7, G: 0xE7, B: 0xFF, A: 0xFF}
	macWhite          = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	macHover          = color.NRGBA{R: 0xE6, G: 0xE6, B: 0xEB, A: 0xFF}
	macPressed        = color.NRGBA{R: 0xDC, G: 0xDC, B: 0xE3, A: 0xFF}
	macSeparator      = color.NRGBA{R: 0xD8, G: 0xD8, B: 0xDC, A: 0xFF}
	macInputBorder    = color.NRGBA{R: 0xD2, G: 0xD2, B: 0xD7, A: 0xFF}
	macButton         = color.NRGBA{R: 0xEB, G: 0xEB, B: 0xF0, A: 0xFF}
	macDisabled       = color.NRGBA{R: 0x8E, G: 0x8E, B: 0x93, A: 0xFF}
	macDisabledButton = color.NRGBA{R: 0xF2, G: 0xF2, B: 0xF4, A: 0xFF}
	macRed            = color.NRGBA{R: 0xFF, G: 0x3B, B: 0x30, A: 0xFF}
	macOrange         = color.NRGBA{R: 0xFF, G: 0x95, B: 0x00, A: 0xFF}
	macGreen          = color.NRGBA{R: 0x34, G: 0xC7, B: 0x59, A: 0xFF}
	macScrollBar      = color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x33}
	macShadow         = color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x12}
)

// macTheme 在 Fyne 浅色主题基础上覆盖为 macOS 风格的配色、圆角与字号
type macTheme struct {
	fyne.Theme
}

func (t *macTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameBackground:
		return macBackground
	case theme.ColorNameButton:
		return macButton
	case theme.ColorNameDisabledButton:
		return macDisabledButton
	case theme.ColorNameInputBackground, theme.ColorNameOverlayBackground,
		theme.ColorNameMenuBackground, theme.ColorNameHeaderBackground:
		return macSurface
	case theme.ColorNameForeground:
		return macLabel
	case theme.ColorNameForegroundOnPrimary, theme.ColorNameForegroundOnError,
		theme.ColorNameForegroundOnSuccess, theme.ColorNameForegroundOnWarning:
		return macWhite
	case theme.ColorNameDisabled:
		return macDisabled
	case theme.ColorNamePlaceHolder:
		return macTertiary
	case theme.ColorNamePrimary, theme.ColorNameHyperlink, theme.ColorNameFocus:
		return macAccent
	case theme.ColorNameSelection:
		return macSelection
	case theme.ColorNameHover:
		return macHover
	case theme.ColorNamePressed:
		return macPressed
	case theme.ColorNameSeparator, theme.ColorNameInnerWindowBorder,
		theme.ColorNameInnerWindowBorderInactive:
		return macSeparator
	case theme.ColorNameInputBorder:
		return macInputBorder
	case theme.ColorNameShadow:
		return macShadow
	case theme.ColorNameError:
		return macRed
	case theme.ColorNameSuccess:
		return macGreen
	case theme.ColorNameWarning:
		return macOrange
	case theme.ColorNameScrollBar:
		return macScrollBar
	case theme.ColorNameScrollBarBackground:
		return color.Transparent
	}
	return t.Theme.Color(name, variant)
}

func (t *macTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameText:
		return 13
	case theme.SizeNameHeadingText:
		return 15
	case theme.SizeNameSubHeadingText:
		return 13
	case theme.SizeNameCaptionText:
		return 11
	case theme.SizeNamePadding:
		return 10
	case theme.SizeNameInnerPadding:
		return 6
	case theme.SizeNameInputBorder:
		return 1
	case theme.SizeNameInputRadius:
		return 6
	case theme.SizeNameButtonRadius:
		return 6
	case theme.SizeNameCardRadius:
		return 10
	case theme.SizeNameDialogRadius:
		return 12
	case theme.SizeNamePopupRadius:
		return 10
	case theme.SizeNameMenuRadius:
		return 8
	case theme.SizeNameSelectionRadius:
		return 6
	case theme.SizeNameSeparatorThickness:
		return 1
	case theme.SizeNameLineSpacing:
		return 4
	case theme.SizeNameScrollBar:
		return 8
	case theme.SizeNameScrollBarSmall:
		return 6
	case theme.SizeNameScrollBarRadius:
		return 4
	case theme.SizeNameInlineIcon:
		return 16
	}
	return t.Theme.Size(name)
}

func newMacTheme() fyne.Theme {
	return &macTheme{Theme: theme.LightTheme()}
}

// macText 生成指定字号、字重与颜色的文本
func macText(text string, size float32, style fyne.TextStyle, col color.Color) *canvas.Text {
	t := canvas.NewText(text, col)
	t.TextSize = size
	t.TextStyle = style
	return t
}

// mutedParagraph 生成可换行的次要说明文字
func mutedParagraph(text string) *widget.RichText {
	rt := widget.NewRichText(&widget.TextSegment{
		Style: widget.RichTextStyle{
			ColorName: theme.ColorNamePlaceHolder,
			SizeName:  theme.SizeNameCaptionText,
		},
		Text: text,
	})
	rt.Wrapping = fyne.TextWrapWord
	return rt
}

// macCard 生成 macOS 风格的白色圆角卡片，accessory 显示在标题右侧
func macCard(title string, accessory fyne.CanvasObject, content fyne.CanvasObject) fyne.CanvasObject {
	bg := canvas.NewRectangle(macSurface)
	bg.CornerRadius = 10
	bg.StrokeColor = macSeparator
	bg.StrokeWidth = 1
	bg.Shadow = canvas.Shadow{
		Color:      macShadow,
		BlurRadius: 10,
		Offset:     fyne.NewPos(0, 2),
		Variant:    canvas.DropShadow,
	}

	head := container.NewHBox(
		macText(title, 14, fyne.TextStyle{Bold: true}, macLabel),
		layout.NewSpacer(),
	)
	if accessory != nil {
		head.Add(accessory)
	}

	inner := container.NewVBox(head)
	if content != nil {
		inner.Add(vgap(8))
		inner.Add(content)
	}
	return container.NewStack(bg, container.NewPadded(inner))
}

// statusTag 生成状态圆点 + 文字的标签
func statusTag(text string, col color.Color) fyne.CanvasObject {
	dot := canvas.NewCircle(col)
	return container.NewHBox(
		container.NewGridWrap(fyne.NewSize(7, 7), dot),
		hgap(5),
		macText(text, 11, fyne.TextStyle{Bold: true}, col),
	)
}

// vgap 生成指定高度的透明间隔
func vgap(h float32) fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(1, h))
	return r
}

// hgap 生成指定宽度的透明间隔
func hgap(w float32) fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(w, 1))
	return r
}

func holidaySummary(st *store.Store) string {
	cal, err := st.ReadHolidays()
	if err != nil || cal == nil || cal.Count() == 0 {
		return "法定节假日：未同步"
	}
	return fmt.Sprintf("法定节假日：%d 条（更新于 %s）", cal.Count(), cal.UpdatedAt.Format("01-02 15:04"))
}

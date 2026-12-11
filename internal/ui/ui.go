package ui

import (
	"context"
	_ "embed"
	"fmt"
	"image/color"
	"os"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"local-reminder/internal/holiday"
	"local-reminder/internal/store"
)

//go:embed trayicon.png
var trayIconData []byte

var trayIcon = fyne.NewStaticResource("trayicon.png", trayIconData)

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

	win := a.NewWindow(" ")
	win.Resize(fyne.NewSize(1180, 780))
	win.SetMaster()

	u := &appUI{st: st, win: win, page: "list"}
	if s := st.ReadSettings(); s.Language != "" {
		lang = s.Language
	}
	u.holidayLabel = widget.NewLabel(holidaySummary(st))
	u.render()
	win.CenterOnScreen()

	// 桌面端：点击关闭按钮时隐藏到系统托盘，而不是退出程序
	if d, ok := a.(desktop.App); ok {
		win.SetCloseIntercept(func() { win.Hide() })
		d.SetSystemTrayMenu(fyne.NewMenu("",
			fyne.NewMenuItem(T("打开主窗口", "Open window"), func() {
				win.Show()
				win.RequestFocus()
			}),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem(T("退出", "Quit"), func() { a.Quit() }),
		))
		d.SetSystemTrayIcon(trayIcon)
		d.SetSystemTrayWindow(win)
	}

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
	case "webhooks":
		page = newWebhookListPage(u)
	case "webhook-add":
		page = newWebhookAddPage(u)
	case "settings":
		page = newSettingsPage(u)
	default:
		page = newListPage(u)
	}

	content := container.NewBorder(
		u.toolbar(),
		nil, nil, nil,
		page,
	)

	sidePanel := macFlatBox(macSidebar, 12, u.sidebar())

	// 侧边栏与内容区之间只保留较窄的间距
	side := inset(10, 10, 0, 10, sidePanel)
	main := inset(10, 10, 10, 10, content)

	u.win.SetContent(container.NewBorder(nil, nil, side, nil, main))
}

func (u *appUI) goPage(page string) {
	u.page = page
	u.render()
}

// sidebar 左侧导航栏
func (u *appUI) sidebar() fyne.CanvasObject {
	top := tightVBox(2,
		u.navButton(theme.ListIcon(), T("提醒列表", "Reminders"), "list"),
		vgap(2),
		u.navButton(theme.MediaPlayIcon(), T("预览", "Preview"), "preview"),
		vgap(2),
		u.navButton(theme.MailSendIcon(), T("Webhook 列表", "Webhooks"), "webhooks"),
	)
	bottom := tightVBox(0, u.navButton(theme.SettingsIcon(), T("设置", "Settings"), "settings"))

	// 固定最小宽度，避免侧边栏随内容收缩
	minWidth := canvas.NewRectangle(color.Transparent)
	minWidth.SetMinSize(fyne.NewSize(180, 1))
	return container.NewStack(minWidth, container.NewBorder(nil, bottom, nil, nil, top))
}

func (u *appUI) navButton(icon fyne.Resource, text, page string) fyne.CanvasObject {
	btn := widget.NewButton("", func() { u.goPage(page) })
	btn.Importance = widget.LowImportance

	col := macLabel
	active := u.navActive(page)
	var iconObj fyne.CanvasObject
	if active {
		col = macAccent
		iconObj = widget.NewIcon(theme.NewPrimaryThemedResource(icon))
	} else {
		iconObj = widget.NewIcon(icon)
	}
	tall := canvas.NewRectangle(color.Transparent)
	tall.SetMinSize(fyne.NewSize(1, 50))
	row := container.NewStack(tall, container.NewPadded(container.NewVBox(
		layout.NewSpacer(),
		container.NewHBox(
			hgap(8),
			iconObj,
			hgap(8),
			macText(text, 15, fyne.TextStyle{}, col),
		),
		layout.NewSpacer(),
	)))

	if active {
		bg := canvas.NewRectangle(macSelection)
		bg.CornerRadius = 8
		return container.NewStack(btn, bg, row)
	}
	return container.NewStack(btn, row)
}

// navActive 判断导航项是否高亮（子页面归属到对应列表）
func (u *appUI) navActive(page string) bool {
	switch page {
	case "list":
		return u.page == "list" || u.page == "create"
	case "preview":
		return u.page == "preview"
	case "webhooks":
		return u.page == "webhooks" || u.page == "webhook-add"
	}
	return u.page == page
}

// toolbar 页面顶部的标题、说明与节假日操作区
func (u *appUI) toolbar() fyne.CanvasObject {
	titles := map[string]string{
		"list":        T("提醒列表", "Reminders"),
		"create":      T("新增提醒", "New Reminder"),
		"preview":     T("预览", "Preview"),
		"webhooks":    T("Webhook 列表", "Webhooks"),
		"webhook-add": T("新增 Webhook", "New Webhook"),
		"settings":    T("设置", "Settings"),
	}
	subtitles := map[string]string{
		"list":        T("管理您的定时提醒任务", "Manage your scheduled reminders"),
		"create":      T("创建一个新的定时提醒任务", "Create a new scheduled reminder"),
		"preview":     T("查看未来的触发日期", "See upcoming trigger dates"),
		"webhooks":    T("集中管理 Webhook 通知地址", "Manage webhook endpoints"),
		"webhook-add": T("添加一个可复用的 Webhook", "Add a reusable webhook"),
		"settings":    T("调整语言与节假日", "Language and holidays"),
	}

	titleBox := tightVBox(1,
		macText(titles[u.page], 20, fyne.TextStyle{Bold: true}, macLabel),
		macText(subtitles[u.page], 13, fyne.TextStyle{}, macSecondary),
	)

	// 标题相对卡片再缩进一点，并收紧标题与下方内容的间距
	return inset(6, 6, 0, 16, titleBox)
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
	dialog.ShowInformation(T("同步完成", "Sync complete"),
		T(fmt.Sprintf("已同步 %d 条法定节假日", cal.Count()), fmt.Sprintf("Synced %d holidays", cal.Count())), u.win)
}

// macOS 浅色系统配色
var (
	macBackground = color.NRGBA{R: 0xEE, G: 0xF0, B: 0xF8, A: 0xFF}
	macSidebar    = color.NRGBA{R: 0xE9, G: 0xEC, B: 0xF6, A: 0xFF}
	macSurface    = color.NRGBA{R: 0xFD, G: 0xFD, B: 0xFE, A: 0xFF}

	macLabel     = color.NRGBA{R: 0x1D, G: 0x1D, B: 0x1F, A: 0xFF}
	macSecondary = color.NRGBA{R: 0x6E, G: 0x6E, B: 0x73, A: 0xFF}
	macTertiary  = color.NRGBA{R: 0x86, G: 0x86, B: 0x8B, A: 0xFF}

	macAccent         = color.NRGBA{R: 0x00, G: 0x7A, B: 0xFF, A: 0xFF}
	macSelection      = color.NRGBA{R: 0xD5, G: 0xE2, B: 0xFE, A: 0xFF}
	macWhite          = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	macPressed        = color.NRGBA{R: 0xDC, G: 0xDC, B: 0xE3, A: 0xFF}
	macSeparator      = color.NRGBA{R: 0xEC, G: 0xEC, B: 0xF0, A: 0xFF}
	macField          = color.NRGBA{R: 0xF4, G: 0xF5, B: 0xF8, A: 0xFF}
	macButton         = color.NRGBA{R: 0xEB, G: 0xEB, B: 0xF0, A: 0xFF}
	macDisabled       = color.NRGBA{R: 0x8E, G: 0x8E, B: 0x93, A: 0xFF}
	macDisabledButton = color.NRGBA{R: 0xF2, G: 0xF2, B: 0xF4, A: 0xFF}
	macRed            = color.NRGBA{R: 0xFF, G: 0x3B, B: 0x30, A: 0xFF}
	macOrange         = color.NRGBA{R: 0xFF, G: 0x95, B: 0x00, A: 0xFF}
	macGreen          = color.NRGBA{R: 0x34, G: 0xC7, B: 0x59, A: 0xFF}
	macGreenText      = color.NRGBA{R: 0x24, G: 0x8A, B: 0x3D, A: 0xFF}
	macGreenBg        = color.NRGBA{R: 0xEA, G: 0xF8, B: 0xEF, A: 0xFF}
	macOrangeText     = color.NRGBA{R: 0xB2, G: 0x50, B: 0x00, A: 0xFF}
	macOrangeBg       = color.NRGBA{R: 0xFF, G: 0xF4, B: 0xE5, A: 0xFF}
	macGrayBg         = color.NRGBA{R: 0xF2, G: 0xF2, B: 0xF4, A: 0xFF}
	macScrollBar      = color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x33}
	macShadow         = color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x14}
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
	case theme.ColorNameInputBackground:
		return macField
	case theme.ColorNameOverlayBackground, theme.ColorNameMenuBackground, theme.ColorNameHeaderBackground:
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
	case theme.ColorNamePrimary, theme.ColorNameHyperlink:
		return macAccent
	case theme.ColorNameFocus:
		return macField
	case theme.ColorNameSelection:
		return macSelection
	case theme.ColorNameHover:
		return color.Transparent
	case theme.ColorNamePressed:
		return macPressed
	case theme.ColorNameSeparator:
		return macSeparator
	case theme.ColorNameInnerWindowBorder, theme.ColorNameInnerWindowBorderInactive:
		return color.Transparent
	case theme.ColorNameInputBorder:
		return color.Transparent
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
		return 15
	case theme.SizeNameHeadingText:
		return 17
	case theme.SizeNameSubHeadingText:
		return 15
	case theme.SizeNameCaptionText:
		return 13
	case theme.SizeNamePadding:
		return 1
	case theme.SizeNameInnerPadding:
		return 10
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
		return 2
	case theme.SizeNameScrollBar:
		return 8
	case theme.SizeNameScrollBarSmall:
		return 6
	case theme.SizeNameScrollBarRadius:
		return 4
	case theme.SizeNameInlineIcon:
		return 22
	}
	return t.Theme.Size(name)
}

func newMacTheme() fyne.Theme {
	return &macTheme{Theme: theme.LightTheme()}
}

var (
	macFontOnce       sync.Once
	macFontRegular    fyne.Resource
	macFontItalic     fyne.Resource
	macFontBold       fyne.Resource
	macFontBoldItalic fyne.Resource
)

// macSystemFont 加载 macOS 系统字体（Arial 字族），保证常规、粗体、斜体都来自系统
func macSystemFont(style fyne.TextStyle) fyne.Resource {
	macFontOnce.Do(func() {
		macFontRegular = readFontResource("/System/Library/Fonts/Supplemental/Arial.ttf", "Arial.ttf")
		macFontItalic = readFontResource("/System/Library/Fonts/Supplemental/Arial Italic.ttf", "ArialItalic.ttf")
		macFontBold = readFontResource("/System/Library/Fonts/Supplemental/Arial Bold.ttf", "ArialBold.ttf")
		macFontBoldItalic = readFontResource("/System/Library/Fonts/Supplemental/Arial Bold Italic.ttf", "ArialBoldItalic.ttf")
	})
	switch {
	case style.Bold && style.Italic:
		return macFontBoldItalic
	case style.Bold:
		return macFontBold
	case style.Italic:
		return macFontItalic
	}
	return macFontRegular
}

func readFontResource(path, name string) fyne.Resource {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return fyne.NewStaticResource(name, b)
}

// Font 所有文本样式统一使用系统自带字体；文件缺失时回退到内置字体
func (t *macTheme) Font(style fyne.TextStyle) fyne.Resource {
	if !style.Monospace && !style.Symbol {
		if f := macSystemFont(style); f != nil {
			return f
		}
	}
	return t.Theme.Font(style)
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

// macBox 生成内容卡片
func macBox(content fyne.CanvasObject) fyne.CanvasObject {
	return macBoxWithPadding(content, 10, 20)
}

// macBoxWithPadding 生成内容卡片，可分别指定水平与垂直内边距
func macBoxWithPadding(content fyne.CanvasObject, hpad, vpad float32) fyne.CanvasObject {
	bg := canvas.NewRectangle(macSurface)
	bg.CornerRadius = 10
	bg.Shadow = canvas.Shadow{
		Color:      macShadow,
		BlurRadius: 16,
		Offset:     fyne.NewPos(0, 2),
		Variant:    canvas.DropShadow,
	}
	return container.NewStack(bg, inset(hpad, vpad, hpad, vpad, content))
}

// macFlatBox 生成无描边、无边框的平面面板
func macFlatBox(bgColor color.Color, radius float32, content fyne.CanvasObject) fyne.CanvasObject {
	bg := canvas.NewRectangle(bgColor)
	bg.CornerRadius = radius
	bg.Shadow = canvas.Shadow{
		Color:      macShadow,
		BlurRadius: 16,
		Offset:     fyne.NewPos(0, 2),
		Variant:    canvas.DropShadow,
	}
	return container.NewStack(bg, container.NewPadded(content))
}

// macCard 生成带蓝色圆点的分组卡片，accessory 显示在标题右侧
func macCard(title string, accessory fyne.CanvasObject, content fyne.CanvasObject) fyne.CanvasObject {
	dot := container.New(insetLayout{top: 2},
		container.NewCenter(container.NewGridWrap(fyne.NewSize(10, 10), canvas.NewCircle(macAccent))))

	head := container.NewHBox(
		dot,
		hgap(1), // 原点和标题直接的距离
		macText(title, 15, fyne.TextStyle{Bold: true}, macLabel),
		layout.NewSpacer(),
	)
	if accessory != nil {
		head.Add(accessory)
	}

	if content == nil {
		return macBoxWithPadding(head, 14, 16)
	}
	return macBoxWithPadding(tightVBox(26, head, content), 14, 16)
}

// iconTile 生成圆角图标块
func iconTile(symbol string, bg color.Color, size float32) fyne.CanvasObject {
	rect := canvas.NewRectangle(bg)
	rect.CornerRadius = size * 0.28
	rect.SetMinSize(fyne.NewSize(size, size))
	icon := macText(symbol, size*0.5, fyne.TextStyle{Bold: true}, macWhite)
	return container.NewGridWrap(fyne.NewSize(size, size),
		container.NewStack(rect, container.NewCenter(icon)))
}

// statusPill 生成圆角状态标签
func statusPill(text string, fg, bg color.Color) fyne.CanvasObject {
	dot := container.NewGridWrap(fyne.NewSize(6, 6), canvas.NewCircle(fg))
	row := container.NewHBox(dot, hgap(5), macText(text, 13, fyne.TextStyle{Bold: true}, fg))

	min := row.MinSize()
	rect := canvas.NewRectangle(bg)
	rect.CornerRadius = 9
	rect.SetMinSize(fyne.NewSize(min.Width+20, 24))
	return container.NewStack(rect, container.NewCenter(row))
}

var tilePalette = []color.NRGBA{
	{R: 0x5B, G: 0x8D, B: 0xEF, A: 0xFF},
	{R: 0x8E, G: 0x7C, B: 0xF0, A: 0xFF},
	{R: 0x4C, G: 0xC3, B: 0x8A, A: 0xFF},
	{R: 0xF5, G: 0xA6, B: 0x23, A: 0xFF},
	{R: 0x4C, G: 0xB8, B: 0xF5, A: 0xFF},
	{R: 0xF0, G: 0x6B, B: 0x8A, A: 0xFF},
}

func tileColor(i int) color.Color {
	return tilePalette[i%len(tilePalette)]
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

// gapLayout 以固定间距纵向排列的布局，避免 VBox 默认的大间距
type gapLayout struct {
	gap float32
}

func (l gapLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	w, h := float32(0), float32(0)
	for i, o := range objs {
		m := o.MinSize()
		if m.Width > w {
			w = m.Width
		}
		h += m.Height
		if i > 0 {
			h += l.gap
		}
	}
	return fyne.NewSize(w, h)
}

func (l gapLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	y := float32(0)
	for i, o := range objs {
		if i > 0 {
			y += l.gap
		}
		h := o.MinSize().Height
		o.Move(fyne.NewPos(0, y))
		o.Resize(fyne.NewSize(size.Width, h))
		y += h
	}
}

// tightVBox 以固定间距纵向排列对象
func tightVBox(gap float32, objs ...fyne.CanvasObject) *fyne.Container {
	return container.New(gapLayout{gap}, objs...)
}

// insetLayout 按指定像素设置四周边距，避免 Border/VBox 默认间距叠加
type insetLayout struct {
	left, top, right, bottom float32
}

func (l insetLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	w, h := float32(0), float32(0)
	for _, o := range objs {
		m := o.MinSize()
		if m.Width > w {
			w = m.Width
		}
		if m.Height > h {
			h = m.Height
		}
	}
	return fyne.NewSize(w+l.left+l.right, h+l.top+l.bottom)
}

func (l insetLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	w := size.Width - l.left - l.right
	h := size.Height - l.top - l.bottom
	for _, o := range objs {
		o.Move(fyne.NewPos(l.left, l.top))
		o.Resize(fyne.NewSize(w, h))
	}
}

// inset 生成带固定四周边距的容器
func inset(left, top, right, bottom float32, obj fyne.CanvasObject) *fyne.Container {
	return container.New(insetLayout{left: left, top: top, right: right, bottom: bottom}, obj)
}

// leftCenterLayout 左对齐、垂直居中，用于固定宽度的表单标签
type leftCenterLayout struct{}

func (leftCenterLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	if len(objs) == 0 {
		return fyne.Size{}
	}
	return objs[0].MinSize()
}

func (leftCenterLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objs {
		m := o.MinSize()
		o.Move(fyne.NewPos(0, (size.Height-m.Height)/2))
		o.Resize(m)
	}
}

func holidaySummary(st *store.Store) string {
	cal, err := st.ReadHolidays()
	if err != nil || cal == nil || cal.Count() == 0 {
		return T("法定节假日：未同步", "Holidays: not synced")
	}
	return T(
		fmt.Sprintf("法定节假日：%d 条（更新于 %s）", cal.Count(), cal.UpdatedAt.Format("01-02 15:04")),
		fmt.Sprintf("Holidays: %d (updated %s)", cal.Count(), cal.UpdatedAt.Format("01-02 15:04")),
	)
}

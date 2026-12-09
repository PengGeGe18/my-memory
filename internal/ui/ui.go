package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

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
	st             *store.Store
	win            fyne.Window
	refreshList    func()
	refreshPreview func()
	holidayLabel   *widget.Label
}

// Run 启动桌面界面（Fyne），阻塞直到窗口关闭
func Run(st *store.Store) {
	a := app.New()
	a.Settings().SetTheme(newAppTheme())

	win := a.NewWindow("本地定时提醒")
	win.Resize(fyne.NewSize(1120, 780))

	u := &appUI{st: st, win: win}
	listPage, refreshList := newListPage(u)
	previewPage, refreshPreview := newPreviewPage(u)
	addPage := newAddPage(u)
	u.refreshList = refreshList
	u.refreshPreview = refreshPreview

	u.holidayLabel = widget.NewLabel(holidaySummary(st))
	syncBtn := widget.NewButton("同步节假日", func() {
		cal, err := holiday.Download(context.Background(), holiday.DefaultURL)
		if err != nil {
			dialog.ShowError(err, win)
			return
		}
		if err := st.WriteHolidays(cal); err != nil {
			dialog.ShowError(err, win)
			return
		}
		u.holidayLabel.SetText(holidaySummary(st))
		dialog.ShowInformation("同步完成", fmt.Sprintf("已同步 %d 条法定节假日", cal.Count()), win)
		u.refreshList()
		u.refreshPreview()
	})

	title := heading("本地定时提醒", 20)
	header := container.NewHBox(title, layout.NewSpacer(), u.holidayLabel, syncBtn)

	tabs := container.NewAppTabs(
		container.NewTabItem("提醒列表", listPage),
		container.NewTabItem("新增提醒", addPage),
		container.NewTabItem("触发预览", previewPage),
	)
	tabs.OnSelected = func(item *container.TabItem) {
		switch item.Text {
		case "提醒列表":
			u.refreshList()
		case "触发预览":
			u.refreshPreview()
		}
	}

	win.SetContent(container.NewBorder(
		container.NewPadded(header),
		widget.NewSeparator(),
		nil, nil,
		tabs,
	))
	win.CenterOnScreen()
	win.ShowAndRun()
}

// heading 生成指定字号的加粗标题
func heading(text string, size float32) fyne.CanvasObject {
	t := canvas.NewText(text, theme.Color(theme.ColorNameForeground))
	t.TextSize = size
	t.TextStyle = fyne.TextStyle{Bold: true}
	return t
}

func holidaySummary(st *store.Store) string {
	cal, err := st.ReadHolidays()
	if err != nil || cal == nil || cal.Count() == 0 {
		return "法定节假日：未同步"
	}
	return fmt.Sprintf("法定节假日：%d 条（更新于 %s）", cal.Count(), cal.UpdatedAt.Format("01-02 15:04"))
}

// 主题：浅色主题 + 系统中文字体，保证中文正常显示
type appTheme struct {
	fyne.Theme
	font fyne.Resource
}

func (t *appTheme) Font(style fyne.TextStyle) fyne.Resource {
	if t.font != nil {
		return t.font
	}
	return t.Theme.Font(style)
}

func newAppTheme() fyne.Theme {
	base := theme.LightTheme()
	if font := findCJKFont(); font != nil {
		return &appTheme{Theme: base, font: font}
	}
	return base
}

func findCJKFont() fyne.Resource {
	paths := []string{
		// Windows
		`C:\Windows\Fonts\simhei.ttf`,
		`C:\Windows\Fonts\simkai.ttf`,
		`C:\Windows\Fonts\simfang.ttf`,
		`C:\Windows\Fonts\msyh.ttc`,
		`C:\Windows\Fonts\simsun.ttc`,
		// macOS
		"/Library/Fonts/Arial Unicode.ttf",
		"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
		"/System/Library/Fonts/PingFang.ttc",
		"/System/Library/Fonts/STHeiti Light.ttc",
		// Linux
		"/usr/share/fonts/truetype/arphic/uming.ttf",
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err == nil && len(b) > 0 {
			return fyne.NewStaticResource(filepath.Base(p), b)
		}
	}
	return nil
}

package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"local-reminder/internal/model"
)

// newSettingsPage 设置页：语言切换与节假日同步
func newSettingsPage(u *appUI) fyne.CanvasObject {
	opts := []string{"中文", "English"}
	sel := widget.NewSelect(opts, nil)
	if isEn() {
		sel.SetSelected("English")
	} else {
		sel.SetSelected("中文")
	}

	langGroup := macCard(T("界面语言", "Language"), nil,
		labeled(T("语言", "Language"), sel))
	langHint := mutedParagraph(T(
		"保存后界面会立即切换语言，并写入本地设置，下次启动自动生效。",
		"The interface switches immediately after saving and the choice is stored for next launch.",
	))

	syncBtn := widget.NewButtonWithIcon(T("同步节假日", "Sync holidays"), theme.ViewRefreshIcon(), u.syncHolidays)
	holidayRow := container.NewHBox(u.holidayLabel, layout.NewSpacer(), syncBtn)
	holidayGroup := macCard(T("节假日", "Holidays"), nil, tightVBox(8,
		holidayRow,
		mutedParagraph(T(
			"从苹果 iCloud 同步法定节假日，用于工作日、单休与大小周的日期判断；数据缓存在本地，断网仍可用。",
			"Sync legal holidays from Apple iCloud for workday-based cycles. Data is cached locally and works offline.",
		)),
	))

	save := widget.NewButton(T("保存", "Save"), func() {
		next := "zh"
		if sel.Selected == "English" {
			next = "en"
		}
		if err := u.st.WriteSettings(model.Settings{Language: next}); err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		lang = next
		u.holidayLabel.SetText(holidaySummary(u.st))
		u.render()
	})
	save.Importance = widget.HighImportance

	footer := container.NewPadded(container.NewHBox(layout.NewSpacer(), save))
	body := tightVBox(10, langGroup, langHint, holidayGroup, vgap(12))
	return container.NewBorder(
		nil,
		container.NewVBox(widget.NewSeparator(), footer),
		nil, nil,
		container.NewVScroll(body),
	)
}

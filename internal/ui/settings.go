package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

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

	pathBox := macFlatBox(macField, 6, macText(u.st.Dir(), 12, fyne.TextStyle{}, macSecondary))
	pathGroup := macCard(T("数据位置", "Data location"), nil, tightVBox(8,
		labeled(T("保存路径", "Save path"), pathBox),
		mutedParagraph(T(
			"提醒、Webhook、通知记录与节假日缓存都保存在该目录，路径固定不可修改。",
			"Reminders, webhooks, notification logs and holiday cache are stored here. The path is read-only.",
		)),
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

	exportBtn := widget.NewButtonWithIcon(T("导出数据", "Export"), theme.DownloadIcon(), func() {
		db, _, err := u.st.Read()
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		path, err := pickSaveFile(T("导出数据", "Export data"), "my-memory-backup.json")
		if err != nil {
			if !errors.Is(err, errDialogCancelled) {
				dialog.ShowError(err, u.win)
			}
			return
		}
		f, err := os.Create(path)
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		defer f.Close()
		if err := writeBackup(f, db); err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		dialog.ShowInformation(T("导出成功", "Exported"), T("已导出到 ", "Saved to ")+path, u.win)
	})

	importBtn := widget.NewButtonWithIcon(T("导入数据", "Import"), theme.UploadIcon(), func() {
		path, err := pickOpenFile(T("导入数据", "Import data"))
		if err != nil {
			if !errors.Is(err, errDialogCancelled) {
				dialog.ShowError(err, u.win)
			}
			return
		}
		f, err := os.Open(path)
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		defer f.Close()
		incoming, err := readBackup(f)
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		msg := fmt.Sprintf(T(
			"将用备份中的 %d 条提醒和 %d 个 Webhook 覆盖当前数据，确定继续？",
			"Replace current data with %d reminders and %d webhooks from the backup?"),
			len(incoming.Plans), len(incoming.Webhooks))
		dialog.ShowConfirm(T("导入数据", "Import data"), msg, func(ok bool) {
			if !ok {
				return
			}
			if _, err := u.st.Mutate(func(db *model.DB) bool {
				db.Plans = incoming.Plans
				db.Webhooks = incoming.Webhooks
				return true
			}); err != nil {
				dialog.ShowError(err, u.win)
				return
			}
			dialog.ShowInformation(T("导入成功", "Imported"), T("提醒与 Webhook 已更新", "Reminders and webhooks updated"), u.win)
			u.render()
		}, u.win)
	})

	backupGroup := macCard(T("数据备份", "Backup"), nil, tightVBox(10,
		container.NewHBox(exportBtn, hgap(8), importBtn),
		mutedParagraph(T(
			"导出会将全部提醒与 Webhook 配置写成一个 JSON 文件；导入会用备份内容覆盖当前数据。",
			"Export writes all reminders and webhooks into one JSON file. Import overwrites current data.",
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
	body := tightVBox(10, langGroup, langHint, pathGroup, holidayGroup, backupGroup, vgap(12))
	return container.NewBorder(
		nil,
		container.NewVBox(widget.NewSeparator(), footer),
		nil, nil,
		container.NewVScroll(body),
	)
}

// backupFile 导出的备份文件结构
type backupFile struct {
	Version    int              `json:"version"`
	ExportedAt time.Time        `json:"exportedAt"`
	Plans      []*model.Plan    `json:"plans"`
	Webhooks   []*model.Webhook `json:"webhooks"`
}

// writeBackup 将提醒与 Webhook 配置写入备份文件
func writeBackup(w io.Writer, db *model.DB) error {
	b := backupFile{Version: 1, ExportedAt: time.Now(), Plans: db.Plans, Webhooks: db.Webhooks}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(&b)
}

// readBackup 解析备份文件
func readBackup(r io.Reader) (*model.DB, error) {
	var b backupFile
	if err := json.NewDecoder(r).Decode(&b); err != nil {
		return nil, fmt.Errorf(T("解析备份文件失败: %w", "Failed to parse backup file: %w"), err)
	}
	if b.Plans == nil {
		b.Plans = []*model.Plan{}
	}
	if b.Webhooks == nil {
		b.Webhooks = []*model.Webhook{}
	}
	return &model.DB{Plans: b.Plans, Webhooks: b.Webhooks}, nil
}

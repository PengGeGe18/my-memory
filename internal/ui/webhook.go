package ui

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"local-reminder/internal/model"
	"local-reminder/internal/webhook"
)

// newWebhookListPage Webhook 列表页
func newWebhookListPage(u *appUI) fyne.CanvasObject {
	box := tightVBox(10)

	var refresh func()
	refresh = func() {
		box.RemoveAll()
		db, _, err := u.st.Read()
		if err != nil {
			box.Add(widget.NewLabel(T("读取 Webhook 失败: ", "Failed to load webhooks: ") + err.Error()))
			box.Refresh()
			return
		}
		if len(db.Webhooks) == 0 {
			box.Add(vgap(38))
			box.Add(container.NewCenter(macText(T("暂无 Webhook", "No webhooks yet"), 15, fyne.TextStyle{Bold: true}, macSecondary)))
			box.Add(container.NewCenter(macText(T("点击右下角「新增 Webhook」添加可复用的通知地址", "Click \"New Webhook\" at the bottom right to add one"), 12, fyne.TextStyle{}, macTertiary)))
			box.Refresh()
			return
		}
		for i, w := range db.Webhooks {
			used := 0
			for _, p := range db.Plans {
				if p.WebhookID == w.ID {
					used++
				}
			}
			box.Add(webhookCard(u, w, used, refresh, i))
		}
		box.Refresh()
	}
	refresh()

	refreshBtn := widget.NewButtonWithIcon(T("刷新", "Refresh"), theme.ViewRefreshIcon(), refresh)
	refreshBtn.Importance = widget.LowImportance
	addBtn := widget.NewButtonWithIcon(T("新增 Webhook", "New Webhook"), theme.ContentAddIcon(), func() {
		u.goPage("webhook-add")
	})
	addBtn.Importance = widget.HighImportance

	footer := container.NewHBox(refreshBtn, layout.NewSpacer(), addBtn)
	return container.NewBorder(
		nil,
		container.NewPadded(footer),
		nil, nil,
		container.NewVScroll(box),
	)
}

func webhookCard(u *appUI, w *model.Webhook, used int, refresh func(), index int) fyne.CanvasObject {
	info := tightVBox(3,
		macText(w.Name, 17, fyne.TextStyle{Bold: true}, macLabel),
		vgap(2),
		macText(shortText(w.URL, 56), 13, fyne.TextStyle{}, macSecondary),
		macText(fmt.Sprintf(T("类型  %s    ·    被 %d 个提醒使用", "Type  %s    ·    Used by %d reminders"),
			webhookTypeLabel(w.Type), used), 13, fyne.TextStyle{}, macTertiary),
	)

	testBtn := widget.NewButtonWithIcon(T("测试", "Test"), theme.MediaPlayIcon(), func() {
		err := webhook.Send(w.URL, w.Type, webhook.Message{
			Title:   T("测试提醒", "Test reminder"),
			Content: T("这是一条 Webhook 测试消息", "This is a test webhook message"),
			Time:    time.Now(),
		})
		if err != nil {
			dialog.ShowError(fmt.Errorf(T("发送失败: %w", "Send failed: %w"), err), u.win)
			return
		}
		dialog.ShowInformation(T("发送成功", "Sent"), T("Webhook 测试消息已发送", "Test webhook message sent"), u.win)
	})

	delBtn := widget.NewButtonWithIcon(T("删除", "Delete"), theme.DeleteIcon(), func() {
		dialog.ShowConfirm(T("删除 Webhook", "Delete webhook"),
			T("确定删除「"+w.Name+"」？使用它的提醒将保留原地址。", "Delete \""+w.Name+"\"? Reminders using it keep the URL."), func(ok bool) {
				if !ok {
					return
				}
				_, err := u.st.Mutate(func(db *model.DB) bool {
					out := make([]*model.Webhook, 0, len(db.Webhooks))
					for _, x := range db.Webhooks {
						if x.ID != w.ID {
							out = append(out, x)
						}
					}
					db.Webhooks = out
					for _, p := range db.Plans {
						if p.WebhookID == w.ID {
							p.WebhookID = ""
						}
					}
					return true
				})
				if err != nil {
					dialog.ShowError(err, u.win)
					return
				}
				refresh()
			}, u.win)
	})

	actions := container.NewHBox(testBtn, hgap(6), delBtn)
	left := container.NewHBox(iconTile("✉", tileColor(index), 44), hgap(12))
	top := container.NewBorder(nil, nil, left, container.NewCenter(actions), info)
	return macBox(top)
}

// newWebhookAddPage 新增 Webhook 页
func newWebhookAddPage(u *appUI) fyne.CanvasObject {
	name := widget.NewEntry()
	url := widget.NewEntry()
	types := webhookTypeChoices()
	typeSel := widget.NewSelect(optionTitles(types), nil)

	name.SetPlaceHolder(T("例如：团队群通知", "e.g. Team alerts"))
	url.SetPlaceHolder("https://oapi.dingtalk.com/robot/send?access_token=...")
	typeSel.SetSelected(labelOf(types, webhook.TypeAuto))

	form := container.NewGridWithColumns(2,
		labeled(T("名称 *", "Name *"), name),
		labeled(T("类型", "Type"), typeSel),
	)
	content := tightVBox(10, form, labeled(T("Webhook 地址 *", "Webhook URL *"), url))

	group := macCard(T("Webhook 信息", "Webhook info"), nil, content)
	hint := mutedParagraph(T(
		"支持钉钉、企业微信、飞书及通用 JSON 地址；类型选「自动识别」时会根据地址自动判断。",
		"Supports DingTalk, WeCom, Feishu and generic JSON endpoints; \"Auto detect\" infers the type from the URL.",
	))

	save := widget.NewButtonWithIcon(T("保存", "Save"), theme.DocumentSaveIcon(), func() {
		n := strings.TrimSpace(name.Text)
		link := strings.TrimSpace(url.Text)
		if n == "" {
			dialog.ShowError(fmt.Errorf(T("名称不能为空", "Name is required")), u.win)
			return
		}
		if !strings.HasPrefix(link, "http://") && !strings.HasPrefix(link, "https://") {
			dialog.ShowError(fmt.Errorf(T("Webhook 需以 http:// 或 https:// 开头", "Webhook must start with http:// or https://")), u.win)
			return
		}
		typ := optionKey(types, typeSel.Selected)
		if typ == "" {
			typ = webhook.TypeAuto
		}
		db, _, err := u.st.Read()
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		for _, x := range db.Webhooks {
			if x.Name == n {
				dialog.ShowError(fmt.Errorf(T("名称「"+n+"」已存在", "Name \""+n+"\" already exists")), u.win)
				return
			}
		}
		now := time.Now()
		w := &model.Webhook{
			ID:        newID(),
			Name:      n,
			URL:       link,
			Type:      typ,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if _, err := u.st.Mutate(func(db *model.DB) bool {
			db.Webhooks = append(db.Webhooks, w)
			return true
		}); err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		dialog.ShowInformation(T("保存成功", "Saved"),
			T("Webhook「"+n+"」已添加", "Webhook \""+n+"\" added"), u.win)
		u.goPage("webhooks")
	})
	save.Importance = widget.HighImportance

	cancel := widget.NewButton(T("取消", "Cancel"), func() { u.goPage("webhooks") })
	footer := container.NewPadded(container.NewHBox(layout.NewSpacer(), cancel, hgap(8), save))

	body := tightVBox(8, group, hint, vgap(12))
	return container.NewBorder(
		nil,
		container.NewVBox(widget.NewSeparator(), footer),
		nil, nil,
		container.NewVScroll(body),
	)
}

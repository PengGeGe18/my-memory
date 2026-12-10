package ui

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"local-reminder/internal/model"
	"local-reminder/internal/schedule"
	"local-reminder/internal/webhook"
)

// newListPage 提醒列表页
func newListPage(u *appUI) fyne.CanvasObject {
	box := tightVBox(10)

	var refresh func()
	refresh = func() {
		box.RemoveAll()
		db, _, err := u.st.Read()
		if err != nil {
			box.Add(widget.NewLabel(T("读取提醒失败: ", "Failed to load reminders: ") + err.Error()))
			box.Refresh()
			return
		}
		if len(db.Plans) == 0 {
			box.Add(vgap(38))
			box.Add(container.NewCenter(macText(T("暂无提醒计划", "No reminders yet"), 15, fyne.TextStyle{Bold: true}, macSecondary)))
			box.Add(container.NewCenter(macText(T("点击右下角「新增提醒」创建第一条提醒", "Click \"New Reminder\" at the bottom right to create one"), 12, fyne.TextStyle{}, macTertiary)))
			box.Refresh()
			return
		}
		for i, p := range db.Plans {
			box.Add(planCard(u, p, refresh, i))
		}
		box.Refresh()
	}
	refresh()

	refreshBtn := widget.NewButtonWithIcon(T("刷新", "Refresh"), theme.ViewRefreshIcon(), refresh)
	refreshBtn.Importance = widget.LowImportance
	addBtn := widget.NewButtonWithIcon(T("新增提醒", "New Reminder"), theme.ContentAddIcon(), func() {
		u.goPage("create")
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

func planCard(u *appUI, p *model.Plan, refresh func(), index int) fyne.CanvasObject {
	state := T("启用中", "Active")
	statusFg, statusBg := macGreenText, macGreenBg
	switch {
	case p.Finished:
		state, statusFg, statusBg = T("已结束", "Finished"), macOrangeText, macOrangeBg
	case !p.Enabled:
		state, statusFg, statusBg = T("已停用", "Disabled"), macTertiary, macGrayBg
	}

	next := "—"
	if !p.Finished && !p.MainTime.IsZero() {
		next = formatTimeCn(schedule.Occurrence(p))
	}
	extra := T("额外提醒 无", "No extra reminders")
	if p.RepeatNum > 0 {
		extra = fmt.Sprintf(T("额外提醒 %d 次 / %s", "Extra %d × %s"), p.RepeatNum, cycleTitle(p.RepeatType))
	}
	cycleName := cycleTitle(p.Cycle)
	if p.CycleNum > 1 {
		cycleName = fmt.Sprintf("%s × %d", cycleName, p.CycleNum)
	}
	cycleLine := fmt.Sprintf(T("周期  %s    ·    %s", "Cycle  %s    ·    %s"), cycleName, extra)
	if p.Webhook != "" {
		cycleLine += "    ·    " + T("Webhook 已配置", "Webhook configured")
	}

	info := tightVBox(3,
		macText(p.Title, 17, fyne.TextStyle{Bold: true}, macLabel),
		vgap(2),
		macText(T("下次提醒  ", "Next  ")+next, 14, fyne.TextStyle{}, macSecondary),
		macText(cycleLine, 13, fyne.TextStyle{Bold: true}, macTertiary),
	)

	toggleText := T("停用", "Pause")
	toggleIcon := theme.MediaPauseIcon()
	if !p.Enabled {
		toggleText = T("启用", "Resume")
		toggleIcon = theme.MediaPlayIcon()
	}
	if p.Finished {
		toggleText = T("重新启用", "Restart")
		toggleIcon = theme.MediaPlayIcon()
	}

	toggleBtn := widget.NewButtonWithIcon(toggleText, toggleIcon, func() {
		enabled := !p.Enabled
		calNow, _ := u.st.ReadHolidays()
		_, err := u.st.Mutate(func(db *model.DB) bool {
			for _, x := range db.Plans {
				if x.ID != p.ID {
					continue
				}
				x.Enabled = enabled
				if enabled {
					x.Finished = false
					if !x.MainTime.IsZero() {
						_, _ = schedule.FastForward(x, time.Now().Add(-time.Minute), calNow)
					}
				}
				x.UpdatedAt = time.Now()
				return true
			}
			return false
		})
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		refresh()
	})

	testBtn := widget.NewButtonWithIcon(T("测试", "Test"), theme.MediaPlayIcon(), func() {
		if p.Webhook == "" {
			dialog.ShowInformation(T("未配置", "Not configured"), T("该提醒没有配置 Webhook", "This reminder has no webhook"), u.win)
			return
		}
		err := webhook.Send(p.Webhook, p.WebhookType, webhook.Message{
			PlanID:  p.ID,
			Title:   p.Title,
			Content: p.Content,
			Time:    time.Now(),
		})
		if err != nil {
			dialog.ShowError(fmt.Errorf(T("发送失败: %w", "Send failed: %w"), err), u.win)
			return
		}
		dialog.ShowInformation(T("发送成功", "Sent"), T("Webhook 测试消息已发送", "Test webhook message sent"), u.win)
	})

	delBtn := widget.NewButtonWithIcon(T("删除", "Delete"), theme.DeleteIcon(), func() {
		dialog.ShowConfirm(T("删除提醒", "Delete reminder"),
			T("确定删除「"+p.Title+"」？", "Delete \""+p.Title+"\"?"), func(ok bool) {
				if !ok {
					return
				}
				_, err := u.st.Mutate(func(db *model.DB) bool {
					out := make([]*model.Plan, 0, len(db.Plans))
					for _, x := range db.Plans {
						if x.ID == p.ID {
							continue
						}
						out = append(out, x)
					}
					db.Plans = out
					return true
				})
				if err != nil {
					dialog.ShowError(err, u.win)
					return
				}
				refresh()
			}, u.win)
	})

	actions := container.NewHBox(
		statusPill(state, statusFg, statusBg),
		hgap(8),
		testBtn, hgap(6),
		toggleBtn, hgap(6),
		delBtn,
	)

	left := container.NewHBox(iconTile("◷", tileColor(index), 44), hgap(12))
	top := container.NewBorder(nil, nil, left, container.NewCenter(actions), info)
	return macBox(top)
}

func shortText(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

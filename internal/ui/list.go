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
	box := container.NewVBox()

	var refresh func()
	refresh = func() {
		box.RemoveAll()
		db, _, err := u.st.Read()
		if err != nil {
			box.Add(widget.NewLabel("读取提醒失败: " + err.Error()))
			box.Refresh()
			return
		}
		if len(db.Plans) == 0 {
			box.Add(vgap(48))
			box.Add(container.NewCenter(macText("暂无提醒计划", 15, fyne.TextStyle{Bold: true}, macSecondary)))
			box.Add(vgap(6))
			box.Add(container.NewCenter(macText("切换到「新增提醒」创建第一条提醒", 12, fyne.TextStyle{}, macTertiary)))
			box.Refresh()
			return
		}
		for i, p := range db.Plans {
			if i > 0 {
				box.Add(vgap(10))
			}
			box.Add(planCard(u, p, refresh, i))
		}
		box.Refresh()
	}
	refresh()

	refreshBtn := widget.NewButtonWithIcon("刷新", theme.ViewRefreshIcon(), refresh)
	refreshBtn.Importance = widget.LowImportance
	addBtn := widget.NewButtonWithIcon("新增提醒", theme.ContentAddIcon(), func() {
		u.goPage("create")
	})
	addBtn.Importance = widget.HighImportance

	footer := container.NewHBox(refreshBtn, layout.NewSpacer(), addBtn)

	return container.NewBorder(
		nil,
		container.NewPadded(footer),
		nil, nil,
		container.NewVScroll(container.NewPadded(box)),
	)
}

func planCard(u *appUI, p *model.Plan, refresh func(), index int) fyne.CanvasObject {
	state := "启用中"
	statusFg, statusBg := macGreenText, macGreenBg
	switch {
	case p.Finished:
		state, statusFg, statusBg = "已结束", macOrangeText, macOrangeBg
	case !p.Enabled:
		state, statusFg, statusBg = "已停用", macTertiary, macGrayBg
	}

	next := "—"
	if !p.Finished && !p.MainTime.IsZero() {
		next = formatTimeCn(schedule.Occurrence(p))
	}
	extra := "额外提醒 无"
	if p.RepeatNum > 0 {
		extra = fmt.Sprintf("额外提醒 %d 次 / %s", p.RepeatNum, model.CycleTitle(p.RepeatType))
	}

	details := []fyne.CanvasObject{
		macText("下次提醒  "+next, 13, fyne.TextStyle{}, macSecondary),
		vgap(4),
		macText(fmt.Sprintf("周期  %s    ·    %s", model.CycleTitle(p.Cycle), extra),
			13, fyne.TextStyle{}, macSecondary),
	}
	if p.Webhook != "" {
		details = append(details, vgap(4),
			macText("Webhook  "+shortText(p.Webhook, 48), 12, fyne.TextStyle{}, macTertiary))
	}

	infoRows := append([]fyne.CanvasObject{
		macText(p.Title, 16, fyne.TextStyle{Bold: true}, macLabel),
		vgap(8),
	}, details...)
	info := container.NewVBox(infoRows...)

	toggleText := "停用"
	toggleIcon := theme.MediaPauseIcon()
	if !p.Enabled {
		toggleText = "启用"
		toggleIcon = theme.MediaPlayIcon()
	}
	if p.Finished {
		toggleText = "重新启用"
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

	testBtn := widget.NewButtonWithIcon("测试 Webhook", theme.MediaPlayIcon(), func() {
		if p.Webhook == "" {
			dialog.ShowInformation("未配置", "该提醒没有配置 Webhook", u.win)
			return
		}
		err := webhook.Send(p.Webhook, p.WebhookType, webhook.Message{
			PlanID:  p.ID,
			Title:   p.Title,
			Content: p.Content,
			Time:    time.Now(),
		})
		if err != nil {
			dialog.ShowError(fmt.Errorf("发送失败: %w", err), u.win)
			return
		}
		dialog.ShowInformation("发送成功", "Webhook 测试消息已发送", u.win)
	})

	delBtn := widget.NewButtonWithIcon("删除", theme.DeleteIcon(), func() {
		dialog.ShowConfirm("删除提醒", "确定删除「"+p.Title+"」？", func(ok bool) {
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

	actions := container.NewHBox(testBtn, hgap(6), toggleBtn, hgap(6), delBtn)
	right := container.NewVBox(
		container.NewHBox(layout.NewSpacer(), statusPill(state, statusFg, statusBg)),
		vgap(10),
		actions,
	)
	left := container.NewHBox(iconTile("◷", tileColor(index), 46), hgap(14))

	return macBox(container.NewBorder(nil, nil, left, right, info))
}

func shortText(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

func formatTimeCn(t time.Time) string {
	names := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	return t.Format("2006-01-02 15:04") + " " + names[int(t.Weekday())]
}

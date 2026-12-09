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

	"local-reminder/internal/holiday"
	"local-reminder/internal/model"
	"local-reminder/internal/schedule"
	"local-reminder/internal/webhook"
)

// newListPage 提醒列表页，返回页面对象与刷新函数
func newListPage(u *appUI) (fyne.CanvasObject, func()) {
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
		cal, _ := u.st.ReadHolidays()
		for i, p := range db.Plans {
			if i > 0 {
				box.Add(vgap(12))
			}
			box.Add(planCard(u, p, cal, refresh))
		}
		box.Refresh()
	}
	refresh()

	top := container.NewHBox(
		heading("提醒列表", 18),
		layout.NewSpacer(),
		widget.NewButtonWithIcon("刷新", theme.ViewRefreshIcon(), refresh),
	)

	return container.NewBorder(
		container.NewPadded(top),
		nil, nil, nil,
		container.NewVScroll(container.NewPadded(box)),
	), refresh
}

func planCard(u *appUI, p *model.Plan, cal *holiday.Calendar, refresh func()) fyne.CanvasObject {
	state := "启用中"
	statusColor := macGreen
	switch {
	case p.Finished:
		state = "已结束"
		statusColor = macOrange
	case !p.Enabled:
		state = "已停用"
		statusColor = macTertiary
	}

	next := "—"
	if !p.Finished && !p.MainTime.IsZero() {
		next = formatTimeCn(schedule.Occurrence(p))
	}
	extra := "无"
	if p.RepeatNum > 0 {
		extra = fmt.Sprintf("%d 次 / %s", p.RepeatNum, model.CycleTitle(p.RepeatType))
	}

	rows := []fyne.CanvasObject{
		macText("下次提醒  "+next, 13, fyne.TextStyle{}, macLabel),
		macText(fmt.Sprintf("周期  %s      额外提醒  %s", model.CycleTitle(p.Cycle), extra),
			12, fyne.TextStyle{}, macSecondary),
	}
	if p.Webhook != "" {
		rows = append(rows, macText("Webhook  "+shortText(p.Webhook, 56), 12, fyne.TextStyle{}, macTertiary))
	}

	toggleText := "停用"
	if !p.Enabled {
		toggleText = "启用"
	}
	if p.Finished {
		toggleText = "重新启用"
	}

	toggleBtn := widget.NewButton(toggleText, func() {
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
		u.refreshPreview()
	})
	toggleBtn.Importance = widget.LowImportance

	testBtn := widget.NewButton("测试 Webhook", func() {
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
	testBtn.Importance = widget.LowImportance

	delBtn := widget.NewButton("删除", func() {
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
			u.refreshPreview()
		}, u.win)
	})
	delBtn.Importance = widget.LowImportance

	rows = append(rows, vgap(2), container.NewHBox(toggleBtn, hgap(4), testBtn, hgap(4), delBtn))
	return macCard(p.Title, statusTag(state, statusColor), container.NewVBox(rows...))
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

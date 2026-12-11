package ui

import (
	"fmt"
	"sort"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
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
	// 记录每个提醒的通知记录是否已展开
	expanded := map[string]bool{}

	var refresh func()
	// movePlan 调整提醒顺序并持久化
	movePlan := func(id string, steps int) {
		if steps == 0 {
			return
		}
		_, err := u.st.Mutate(func(db *model.DB) bool {
			from := -1
			for i, x := range db.Plans {
				if x.ID == id {
					from = i
					break
				}
			}
			if from < 0 {
				return false
			}
			to := from + steps
			if to < 0 {
				to = 0
			}
			if to >= len(db.Plans) {
				to = len(db.Plans) - 1
			}
			if to == from {
				return false
			}
			moved := db.Plans[from]
			rest := make([]*model.Plan, 0, len(db.Plans)-1)
			rest = append(rest, db.Plans[:from]...)
			rest = append(rest, db.Plans[from+1:]...)
			tail := append([]*model.Plan{moved}, rest[to:]...)
			db.Plans = append(rest[:to], tail...)
			return true
		})
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		refresh()
	}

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
		logs, _ := u.st.TailLogs(0)
		byPlan := groupLogsByPlan(logs)
		for i, p := range db.Plans {
			box.Add(planCard(u, p, refresh, i, byPlan[p.ID], expanded, func(steps int) {
				movePlan(p.ID, steps)
			}))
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

func planCard(u *appUI, p *model.Plan, refresh func(), index int, logs []model.LogEntry, expanded map[string]bool, onMove func(int)) fyne.CanvasObject {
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
	// 与新增提醒保持一致：工作日/单休/大小周固定无周期倍数；其余周期始终显示倍数
	cycleName := cycleTitle(p.Cycle)
	if !schedule.IsWeekdayCycle(p.Cycle) {
		num := p.CycleNum
		if num < 1 {
			num = 1
		}
		cycleName = fmt.Sprintf("%s × %d", cycleName, num)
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

	left := container.NewHBox(
		macText("≡", 16, fyne.TextStyle{Bold: true}, macTertiary),
		hgap(8),
		iconTile("◷", tileColor(index), 44),
		hgap(12),
	)
	top := container.NewBorder(nil, nil, left, container.NewCenter(actions), info)
	content := container.NewVBox(top)
	content.Add(vgap(10))
	content.Add(widget.NewSeparator())
	content.Add(vgap(8))
	content.Add(planLogSection(logs, expanded[p.ID], func() {
		expanded[p.ID] = !expanded[p.ID]
		refresh()
	}))
	return newDraggableCard(macBox(content), onMove)
}

// draggableCard 可上下拖动排序的卡片，拖动结束按拖动距离换算移动的位数
type draggableCard struct {
	widget.BaseWidget
	content fyne.CanvasObject
	step    float32
	dy      float32
	onMove  func(int)
}

func newDraggableCard(content fyne.CanvasObject, onMove func(int)) *draggableCard {
	d := &draggableCard{content: content, step: 80, onMove: onMove}
	d.ExtendBaseWidget(d)
	return d
}

func (d *draggableCard) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(d.content)
}

func (d *draggableCard) Dragged(e *fyne.DragEvent) {
	d.dy += e.Dragged.DY
}

func (d *draggableCard) DragEnd() {
	steps := int(d.dy / d.step)
	d.dy = 0
	if steps != 0 && d.onMove != nil {
		d.onMove(steps)
	}
}

// groupLogsByPlan 按提醒分组通知记录，组内按时间从新到旧排列
func groupLogsByPlan(logs []model.LogEntry) map[string][]model.LogEntry {
	out := make(map[string][]model.LogEntry)
	for i := len(logs) - 1; i >= 0; i-- {
		e := logs[i]
		out[e.PlanID] = append(out[e.PlanID], e)
	}
	for _, list := range out {
		sort.SliceStable(list, func(i, j int) bool {
			return list[i].OccurTime.After(list[j].OccurTime)
		})
	}
	return out
}

// planLogSection 通知记录区域：默认展示最新 5 条，可展开查看全部
func planLogSection(logs []model.LogEntry, expanded bool, onToggle func()) fyne.CanvasObject {
	limit := 5
	if expanded || len(logs) < limit {
		limit = len(logs)
	}
	rows := container.NewVBox()
	if len(logs) == 0 {
		rows.Add(macText(T("暂无通知记录，提醒触发后会显示在这里", "No notifications yet. They appear here once triggered."), 12, fyne.TextStyle{}, macTertiary))
	}
	for _, e := range logs[:limit] {
		rows.Add(logRow(e))
	}

	header := container.NewHBox(
		macText(fmt.Sprintf(T("通知记录 %d 条", "%d notifications"), len(logs)), 12, fyne.TextStyle{Bold: true}, macSecondary),
		layout.NewSpacer(),
	)
	if len(logs) > 5 {
		label := fmt.Sprintf(T("展开全部 (%d)", "Show all (%d)"), len(logs))
		if expanded {
			label = T("收起", "Collapse")
		}
		link := widget.NewHyperlink(label, nil)
		link.OnTapped = onToggle
		header.Add(link)
	}
	return container.NewVBox(header, vgap(6), rows)
}

// logRow 单条通知记录：状态、触发时间、渠道与错误信息
func logRow(e model.LogEntry) fyne.CanvasObject {
	status, col := T("成功", "OK"), macGreenText
	switch {
	case e.Missed:
		status, col = T("已跳过", "Skipped"), macTertiary
	case !e.OK:
		status, col = T("失败", "Failed"), macRed
	}
	channel := T("控制台", "Console")
	switch e.Channel {
	case "webhook":
		channel = "Webhook"
	case "system":
		channel = T("系统通知", "System")
	}

	row := container.NewHBox(
		container.NewCenter(container.NewGridWrap(fyne.NewSize(6, 6), canvas.NewCircle(col))),
		hgap(6),
		macText(status, 12, fyne.TextStyle{Bold: true}, col),
		hgap(10),
		macText(e.OccurTime.Format("01-02 15:04"), 12, fyne.TextStyle{}, macSecondary),
		hgap(8),
		macText(channel, 12, fyne.TextStyle{}, macTertiary),
	)
	if e.Error != "" {
		row.Add(hgap(8))
		row.Add(macText(shortText(e.Error, 40), 12, fyne.TextStyle{}, macRed))
	}
	return row
}

func shortText(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

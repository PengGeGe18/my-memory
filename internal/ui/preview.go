package ui

import (
	"fmt"
	"image/color"
	"sort"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"local-reminder/internal/holiday"
	"local-reminder/internal/schedule"
)

var (
	colorEvent     = macAccent
	colorRest      = macRed
	colorWork      = macOrange
	colorMuted     = macTertiary
	colorText      = macLabel
	colorCell      = macSurface
	colorCellMuted = macBackground
	colorRestBg    = color.NRGBA{R: 0xFF, G: 0xF0, B: 0xF0, A: 0xFF}
	colorWorkBg    = color.NRGBA{R: 0xFF, G: 0xF6, B: 0xE8, A: 0xFF}
)

type previewEv struct {
	planID string
	time   string
	title  string
	count  int
}

type previewPage struct {
	u      *appUI
	box    *fyne.Container
	scroll *container.Scroll
	days   int
}

// newPreviewPage 触发预览页（1 周 / 1 月 / 3 月 / 6 月日历）
func newPreviewPage(u *appUI) fyne.CanvasObject {
	p := &previewPage{u: u, days: 30, box: container.NewVBox()}

	seg := container.NewHBox()
	var buttons []*widget.Button
	for _, opt := range []struct {
		label string
		days  int
	}{
		{T("未来 1 周", "Next 7 days"), 7},
		{T("未来 1 月", "Next 30 days"), 30},
		{T("未来 3 月", "Next 90 days"), 90},
		{T("未来 6 月", "Next 6 months"), 180},
	} {
		opt := opt
		btn := widget.NewButton(opt.label, func() {
			p.days = opt.days
			for _, b := range buttons {
				if b.Text == opt.label {
					b.Importance = widget.HighImportance
				} else {
					b.Importance = widget.MediumImportance
				}
				b.Refresh()
			}
			p.render()
			if p.scroll != nil {
				p.scroll.ScrollToTop()
			}
		})
		if opt.days == p.days {
			btn.Importance = widget.HighImportance
		} else {
			btn.Importance = widget.MediumImportance
		}
		buttons = append(buttons, btn)
		seg.Add(btn)
	}

	refresh := widget.NewButtonWithIcon(T("刷新", "Refresh"), theme.ViewRefreshIcon(), p.render)
	top := container.NewHBox(legend(), layout.NewSpacer(), seg, hgap(8), refresh)

	p.render()
	scroll := container.NewVScroll(container.NewVBox(vgap(14), p.box))
	p.scroll = scroll
	return container.NewBorder(
		container.NewPadded(top),
		nil, nil, nil,
		scroll,
	)
}

func (p *previewPage) render() {
	p.box.RemoveAll()

	db, _, err := p.u.st.Read()
	if err != nil {
		p.box.Add(widget.NewLabel(T("读取提醒失败: ", "Failed to load reminders: ") + err.Error()))
		p.box.Refresh()
		return
	}
	cal, _ := p.u.st.ReadHolidays()

	now := time.Now()
	to := now.AddDate(0, 0, p.days)

	// 同一天同一计划的多次提醒合并为一条，避免高频计划铺满日历
	// 每个计划限制遍历次数，避免「每分钟」这类周期在长区间内拖慢界面
	const maxPreviewSteps = 200000
	raw := make(map[string]map[string]*previewEv)
	total := 0
	for _, plan := range db.Plans {
		if !plan.Enabled || plan.Finished {
			continue
		}
		schedule.Iterate(plan, now, to, cal, maxPreviewSteps, func(t time.Time) bool {
			key := t.Format("2006-01-02")
			if raw[key] == nil {
				raw[key] = make(map[string]*previewEv)
			}
			ev, ok := raw[key][plan.ID]
			if ok {
				ev.count++
			} else {
				raw[key][plan.ID] = &previewEv{
					planID: plan.ID,
					time:   t.Format("15:04"),
					title:  plan.Title,
					count:  1,
				}
			}
			total++
			return true
		})
	}
	events := make(map[string][]previewEv, len(raw))
	for key, byPlan := range raw {
		list := make([]previewEv, 0, len(byPlan))
		for _, ev := range byPlan {
			list = append(list, *ev)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].time < list[j].time })
		events[key] = list
	}

	if total == 0 {
		p.box.Add(widget.NewLabel(T("所选范围内没有已启用的提醒。", "No active reminders in this range.")))
		p.box.Add(vgap(8))
	}

	if p.days <= 7 {
		p.box.Add(p.weekView(now, events, cal))
	} else {
		month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
		for i := 0; !month.After(to); i++ {
			if i > 0 {
				p.box.Add(vgap(14))
			}
			p.box.Add(p.monthView(month, now, to, events, cal))
			month = month.AddDate(0, 1, 0)
		}
	}
	p.box.Refresh()
}

func legend() fyne.CanvasObject {
	return container.NewHBox(
		legendItem(T("提醒", "Reminder"), colorEvent),
		hgap(12),
		legendItem(T("法定休息（休）", "Holiday (Rest)"), colorRest),
		hgap(12),
		legendItem(T("调休上班（班）", "Adjusted workday"), colorWork),
	)
}

func legendItem(text string, col color.Color) fyne.CanvasObject {
	dot := canvas.NewCircle(col)
	return container.NewHBox(
		container.NewCenter(container.NewGridWrap(fyne.NewSize(7, 7), dot)),
		hgap(5),
		macText(text, 12, fyne.TextStyle{}, macSecondary),
	)
}

func smallColorText(text string, col color.Color) fyne.CanvasObject {
	t := canvas.NewText(text, col)
	t.TextSize = 12
	return t
}

// weekView 未来 1 周：7 列展示每天的提醒
func (p *previewPage) weekView(from time.Time, events map[string][]previewEv, cal *holiday.Calendar) fyne.CanvasObject {
	grid := container.NewGridWithColumns(7)
	names := calendarWeekdays()
	start := dateOnly(from)
	for i := 0; i < 7; i++ {
		day := start.AddDate(0, 0, i)
		head := container.NewCenter(
			macText(names[i]+" "+day.Format("01-02"), 12, fyne.TextStyle{Bold: true}, macSecondary),
		)
		grid.Add(container.NewVBox(head, vgap(4), p.dayDetail(day, events, cal)))
	}
	return macBoxWithPadding(container.NewVBox(
		macText(T("未来 1 周", "Next 7 days"), 15, fyne.TextStyle{Bold: true}, macLabel),
		vgap(8),
		grid,
	), 16, 16)
}

func (p *previewPage) dayDetail(day time.Time, events map[string][]previewEv, cal *holiday.Calendar) fyne.CanvasObject {
	key := day.Format("2006-01-02")
	body := container.NewVBox()

	if cal != nil {
		if kind := cal.Get(day); kind != "" {
			body.Add(smallColorText(holidayKindText(kind), kindColor(kind)))
		}
	}
	for _, e := range events[key] {
		text := e.time + " " + shortText(e.title, 8)
		if e.count > 1 {
			text += fmt.Sprintf(" ×%d", e.count)
		}
		body.Add(smallColorText(text, colorEvent))
	}
	if len(events[key]) == 0 {
		body.Add(smallColorText(T("无提醒", "No reminders"), colorMuted))
	}

	cellColor := colorCell
	switch {
	case isWorkAdjust(day, cal):
		cellColor = colorWorkBg
	case isRestDay(day, cal):
		cellColor = colorRestBg
	}

	rect := canvas.NewRectangle(cellColor)
	rect.CornerRadius = 8
	rect.SetMinSize(fyne.NewSize(120, 96))
	return container.NewStack(rect, container.NewPadded(body))
}

// monthView 渲染一个月的日历
func (p *previewPage) monthView(month time.Time, from, to time.Time, events map[string][]previewEv, cal *holiday.Calendar) fyne.CanvasObject {
	title := macText(monthTitle(month), 16, fyne.TextStyle{Bold: true}, macLabel)

	weekHead := container.NewGridWithColumns(7)
	for _, name := range calendarWeekdays() {
		weekHead.Add(container.NewCenter(macText(name, 12, fyne.TextStyle{Bold: true}, macSecondary)))
	}

	grid := container.NewGridWithColumns(7)
	firstWeekday := int(month.Weekday())
	if firstWeekday == 0 {
		firstWeekday = 7
	}
	for i := 1; i < firstWeekday; i++ {
		grid.Add(widget.NewLabel(""))
	}

	daysInMonth := month.AddDate(0, 1, -1).Day()
	startDay := dateOnly(from)
	endDay := dateOnly(to)
	today := dateOnly(time.Now())
	for d := 1; d <= daysInMonth; d++ {
		day := time.Date(month.Year(), month.Month(), d, 0, 0, 0, 0, time.Local)
		inRange := !day.Before(startDay) && !day.After(endDay)
		grid.Add(p.dayCell(day, inRange, today, events, cal))
	}

	return macBoxWithPadding(container.NewVBox(
		title,
		vgap(10),
		weekHead,
		vgap(12),
		grid,
	), 16, 16)
}

func (p *previewPage) dayCell(day time.Time, inRange bool, today time.Time, events map[string][]previewEv, cal *holiday.Calendar) fyne.CanvasObject {
	head := container.NewHBox(dayNumber(day, today, inRange, cal))

	if cal != nil {
		if kind := cal.Get(day); kind != "" {
			head.Add(hgap(4))
			head.Add(smallColorText(holidayKindShort(kind), kindColor(kind)))
		}
	}

	body := container.NewVBox(head)
	key := day.Format("2006-01-02")
	if inRange {
		for _, e := range events[key] {
			text := e.time + " " + shortText(e.title, 6)
			if e.count > 1 {
				text += fmt.Sprintf(" ×%d", e.count)
			}
			body.Add(smallColorText(text, colorEvent))
		}
	}

	cellColor := colorCell
	switch {
	case !inRange:
		cellColor = colorCellMuted
	case isWorkAdjust(day, cal):
		cellColor = colorWorkBg
	case isRestDay(day, cal):
		cellColor = colorRestBg
	}
	rect := canvas.NewRectangle(cellColor)
	rect.CornerRadius = 8
	rect.SetMinSize(fyne.NewSize(100, 76))
	return container.NewStack(rect, container.NewPadded(body))
}

// dayNumber 渲染日期数字，今天用蓝色圆点高亮
func dayNumber(day, today time.Time, inRange bool, cal *holiday.Calendar) fyne.CanvasObject {
	if day.Equal(today) {
		bg := canvas.NewRectangle(macAccent)
		bg.CornerRadius = 9
		num := macText(strconv.Itoa(day.Day()), 12, fyne.TextStyle{Bold: true}, macWhite)
		return container.NewGridWrap(fyne.NewSize(20, 20),
			container.NewStack(bg, container.NewCenter(num)))
	}

	col := colorText
	switch {
	case !inRange:
		col = colorMuted
	case isWorkAdjust(day, cal):
		col = macOrangeText
	case isRestDay(day, cal):
		col = macRed
	}
	return macText(strconv.Itoa(day.Day()), 14, fyne.TextStyle{}, col)
}

// isWorkAdjust 是否为调休上班日
func isWorkAdjust(day time.Time, cal *holiday.Calendar) bool {
	return cal != nil && cal.Get(day) == holiday.KindWork
}

// isRestDay 是否为法定休息日或周末（调休上班除外）
func isRestDay(day time.Time, cal *holiday.Calendar) bool {
	if cal != nil {
		switch cal.Get(day) {
		case holiday.KindWork:
			return false
		case holiday.KindRest:
			return true
		}
	}
	return day.Weekday() == time.Saturday || day.Weekday() == time.Sunday
}

func kindColor(kind string) color.Color {
	if kind == holiday.KindWork {
		return colorWork
	}
	return colorRest
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

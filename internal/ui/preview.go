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
	"fyne.io/fyne/v2/widget"

	"local-reminder/internal/holiday"
	"local-reminder/internal/schedule"
)

var (
	colorEvent = color.NRGBA{R: 0x1d, G: 0x4e, B: 0xd8, A: 0xff}
	colorRest  = color.NRGBA{R: 0xb9, G: 0x1c, B: 0x1c, A: 0xff}
	colorWork  = color.NRGBA{R: 0xb4, G: 0x53, B: 0x09, A: 0xff}
	colorMuted = color.NRGBA{R: 0x6b, G: 0x72, B: 0x80, A: 0xff}
	colorText  = color.NRGBA{R: 0x1f, G: 0x29, B: 0x37, A: 0xff}
	colorCell  = color.NRGBA{R: 0xf3, G: 0xf5, B: 0xf9, A: 0xff}
)

type previewEv struct {
	planID string
	time   string
	title  string
	count  int
}

type previewPage struct {
	u    *appUI
	box  *fyne.Container
	days int
}

// newPreviewPage 触发预览页（1 周 / 1 月 / 3 月日历）
func newPreviewPage(u *appUI) (fyne.CanvasObject, func()) {
	p := &previewPage{u: u, days: 30, box: container.NewVBox()}

	radios := widget.NewRadioGroup([]string{"未来 1 周", "未来 1 月", "未来 3 月"}, func(selected string) {
		switch selected {
		case "未来 1 周":
			p.days = 7
		case "未来 1 月":
			p.days = 30
		case "未来 3 月":
			p.days = 90
		}
		p.render()
	})
	radios.Horizontal = true
	radios.SetSelected("未来 1 月")

	head := heading("触发预览", 18)
	top := container.NewHBox(head, layout.NewSpacer(), radios, widget.NewButton("刷新", p.render))

	return container.NewBorder(container.NewPadded(top), nil, nil, nil, container.NewVScroll(p.box)), p.render
}

func (p *previewPage) render() {
	p.box.RemoveAll()

	db, _, err := p.u.st.Read()
	if err != nil {
		p.box.Add(widget.NewLabel("读取提醒失败: " + err.Error()))
		p.box.Refresh()
		return
	}
	cal, _ := p.u.st.ReadHolidays()

	now := time.Now()
	to := now.AddDate(0, 0, p.days)

	// 同一天同一计划的多次提醒合并为一条，避免高频计划铺满日历
	raw := make(map[string]map[string]*previewEv)
	total := 0
loop:
	for _, plan := range db.Plans {
		if !plan.Enabled || plan.Finished {
			continue
		}
		for _, t := range schedule.Range(plan, now, to, cal, 300) {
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
			if total >= 3000 {
				break loop
			}
		}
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

	p.box.Add(legend())
	if total == 0 {
		p.box.Add(widget.NewLabel("所选范围内没有已启用的提醒。"))
	}

	if p.days <= 7 {
		p.box.Add(p.weekView(now, events, cal))
	} else {
		month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
		for !month.After(to) {
			p.box.Add(p.monthView(month, now, to, events, cal))
			month = month.AddDate(0, 1, 0)
		}
	}
	p.box.Refresh()
}

func legend() fyne.CanvasObject {
	items := []fyne.CanvasObject{
		smallColorText("● 提醒", colorEvent),
		smallColorText("● 法定休息（休）", colorRest),
		smallColorText("● 调休上班（班）", colorWork),
	}
	return container.NewHBox(items...)
}

func smallColorText(text string, col color.Color) fyne.CanvasObject {
	t := canvas.NewText(text, col)
	t.TextSize = 12
	return t
}

// weekView 未来 1 周：7 列展示每天的提醒
func (p *previewPage) weekView(from time.Time, events map[string][]previewEv, cal *holiday.Calendar) fyne.CanvasObject {
	grid := container.NewGridWithColumns(7)
	names := []string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}
	start := dateOnly(from)
	for i := 0; i < 7; i++ {
		day := start.AddDate(0, 0, i)
		head := widget.NewLabelWithStyle(names[i]+" "+day.Format("01-02"), fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
		grid.Add(container.NewVBox(head, p.dayDetail(day, events, cal)))
	}
	return container.NewVBox(
		widget.NewLabelWithStyle("未来 1 周", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		grid,
	)
}

func (p *previewPage) dayDetail(day time.Time, events map[string][]previewEv, cal *holiday.Calendar) fyne.CanvasObject {
	key := day.Format("2006-01-02")
	body := container.NewVBox()

	if cal != nil {
		if kind := cal.Get(day); kind != "" {
			body.Add(smallColorText(kindText(kind), kindColor(kind)))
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
		body.Add(smallColorText("无提醒", colorMuted))
	}

	rect := canvas.NewRectangle(colorCell)
	rect.CornerRadius = 6
	rect.SetMinSize(fyne.NewSize(120, 110))
	return container.NewStack(rect, container.NewPadded(body))
}

// monthView 渲染一个月的日历
func (p *previewPage) monthView(month time.Time, from, to time.Time, events map[string][]previewEv, cal *holiday.Calendar) fyne.CanvasObject {
	title := widget.NewLabelWithStyle(month.Format("2006 年 01 月"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})

	grid := container.NewGridWithColumns(7)
	for _, name := range []string{"一", "二", "三", "四", "五", "六", "日"} {
		grid.Add(widget.NewLabelWithStyle(name, fyne.TextAlignCenter, fyne.TextStyle{Bold: true}))
	}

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

	return container.NewVBox(title, grid, widget.NewSeparator())
}

func (p *previewPage) dayCell(day time.Time, inRange bool, today time.Time, events map[string][]previewEv, cal *holiday.Calendar) fyne.CanvasObject {
	head := container.NewHBox()

	numColor := colorText
	if !inRange {
		numColor = colorMuted
	}
	num := canvas.NewText(strconv.Itoa(day.Day()), numColor)
	num.TextSize = 14
	num.TextStyle = fyne.TextStyle{Bold: day.Equal(today)}
	head.Add(num)

	if cal != nil {
		if kind := cal.Get(day); kind != "" {
			head.Add(smallColorText(kindText(kind), kindColor(kind)))
		}
	}

	body := container.NewVBox(head)
	key := day.Format("2006-01-02")
	shown := 0
	if inRange {
		for _, e := range events[key] {
			if shown >= 2 {
				break
			}
			text := e.time + " " + shortText(e.title, 6)
			if e.count > 1 {
				text += fmt.Sprintf(" ×%d", e.count)
			}
			body.Add(smallColorText(text, colorEvent))
			shown++
		}
		if len(events[key]) > shown {
			body.Add(smallColorText(fmt.Sprintf("+%d 更多", len(events[key])-shown), colorMuted))
		}
	}

	rect := canvas.NewRectangle(colorCell)
	rect.CornerRadius = 6
	rect.SetMinSize(fyne.NewSize(100, 84))
	return container.NewStack(rect, container.NewPadded(body))
}

func kindColor(kind string) color.Color {
	if kind == holiday.KindWork {
		return colorWork
	}
	return colorRest
}

func kindText(kind string) string {
	if kind == holiday.KindWork {
		return "班（调休上班）"
	}
	return "休（法定休息）"
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

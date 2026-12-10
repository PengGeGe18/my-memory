package ui

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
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

type addForm struct {
	title      *widget.Entry
	cycle      *widget.Select
	num        *widget.Entry
	numCell    fyne.CanvasObject
	cycleGrid  *fyne.Container
	start      *dateTimeField
	repeatNum  *widget.Entry
	repeatType *widget.Select
	webhook    *widget.Select
	hooks      []*model.Webhook
}

// dateTimeField 日期 + 时分选择器，精确到分钟
type dateTimeField struct {
	u      *appUI
	date   *widget.Entry
	hour   *widget.Select
	minute *widget.Select
}

func newDateTimeField(u *appUI, t time.Time) *dateTimeField {
	hours := make([]string, 24)
	for i := range hours {
		hours[i] = fmt.Sprintf("%02d", i)
	}
	minutes := make([]string, 60)
	for i := range minutes {
		minutes[i] = fmt.Sprintf("%02d", i)
	}

	d := &dateTimeField{
		u:      u,
		date:   widget.NewEntry(),
		hour:   widget.NewSelect(hours, nil),
		minute: widget.NewSelect(minutes, nil),
	}
	d.date.SetPlaceHolder("2026-10-01")
	d.Reset(t)
	return d
}

func (d *dateTimeField) control() fyne.CanvasObject {
	calBtn := widget.NewButtonWithIcon("", theme.CalendarIcon(), d.openPicker)
	calBtn.Importance = widget.LowImportance
	timeRow := container.NewHBox(
		calBtn,
		d.hour,
		macText(":", 14, fyne.TextStyle{Bold: true}, macSecondary),
		d.minute,
	)
	return container.NewBorder(nil, nil, nil, timeRow, d.date)
}

func (d *dateTimeField) Reset(t time.Time) {
	d.date.SetText(t.Format("2006-01-02"))
	d.hour.SetSelected(fmt.Sprintf("%02d", t.Hour()))
	d.minute.SetSelected(fmt.Sprintf("%02d", t.Minute()))
}

func (d *dateTimeField) Value() (time.Time, error) {
	day, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(d.date.Text), time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf(T("开始日期格式应为 2026-10-01", "Start date should look like 2026-10-01"))
	}
	hh, _ := strconv.Atoi(d.hour.Selected)
	mm, _ := strconv.Atoi(d.minute.Selected)
	return time.Date(day.Year(), day.Month(), day.Day(), hh, mm, 0, 0, time.Local), nil
}

// openPicker 打开日期选择弹窗，月份以“12月”形式显示
func (d *dateTimeField) openPicker() {
	selected := d.current()
	month := time.Date(selected.Year(), selected.Month(), 1, 0, 0, 0, 0, time.Local)

	var dlg dialog.Dialog
	title := widget.NewLabel("")
	grid := container.NewGridWithColumns(7)

	render := func() {
		title.SetText(pickerMonthTitle(month))
		grid.RemoveAll()
		first := int(month.Weekday())
		if first == 0 {
			first = 7
		}
		for i := 1; i < first; i++ {
			grid.Add(widget.NewLabel(""))
		}
		dayCount := month.AddDate(0, 1, -1).Day()
		for day := 1; day <= dayCount; day++ {
			day := day
			date := time.Date(month.Year(), month.Month(), day, 0, 0, 0, 0, time.Local)
			btn := widget.NewButton(strconv.Itoa(day), func() {
				d.date.SetText(date.Format("2006-01-02"))
				if dlg != nil {
					dlg.Hide()
				}
			})
			if date.Equal(selected) {
				btn.Importance = widget.HighImportance
			}
			grid.Add(btn)
		}
		grid.Refresh()
	}

	prev := widget.NewButtonWithIcon("", theme.NavigateBackIcon(), func() {
		month = month.AddDate(0, -1, 0)
		render()
	})
	next := widget.NewButtonWithIcon("", theme.NavigateNextIcon(), func() {
		month = month.AddDate(0, 1, 0)
		render()
	})
	head := container.NewBorder(nil, nil, prev, next, container.NewCenter(title))

	week := container.NewGridWithColumns(7)
	for _, name := range calendarWeekdays() {
		week.Add(container.NewCenter(macText(name, 12, fyne.TextStyle{Bold: true}, macSecondary)))
	}

	render()
	content := container.NewVBox(head, week, grid)
	dlg = dialog.NewCustom(T("选择日期", "Select date"), T("取消", "Cancel"), content, d.u.win)
	dlg.Show()
}

func (d *dateTimeField) current() time.Time {
	if t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(d.date.Text), time.Local); err == nil {
		return t
	}
	return time.Now()
}

// pickerMonthTitle 日期选择弹窗的月份标题
func pickerMonthTitle(t time.Time) string {
	if isEn() {
		return t.Format("January 2006")
	}
	return fmt.Sprintf("%d年%d月", t.Year(), int(t.Month()))
}

// newAddPage 新增提醒页
func newAddPage(u *appUI) fyne.CanvasObject {
	db, _, _ := u.st.Read()
	hooks := []*model.Webhook{}
	if db != nil {
		hooks = db.Webhooks
	}

	noHook := T("不使用", "None")
	hookNames := []string{noHook}
	for _, w := range hooks {
		hookNames = append(hookNames, w.Name)
	}

	f := &addForm{
		title:      widget.NewEntry(),
		cycle:      widget.NewSelect(optionTitles(cycleChoices()), nil),
		num:        widget.NewEntry(),
		start:      newDateTimeField(u, time.Now().Add(time.Minute)),
		repeatNum:  widget.NewEntry(),
		repeatType: widget.NewSelect(optionTitles(repeatChoices()), nil),
		webhook:    widget.NewSelect(hookNames, nil),
		hooks:      hooks,
	}
	// 周期倍数可按周期类型动态隐藏，单独持有引用
	f.numCell = labeled(T("周期倍数", "Cycle count"), f.num)

	f.title.SetPlaceHolder(T("例如：喝水提醒", "e.g. Drink water"))
	f.cycle.PlaceHolder = T("请选择", "Select")
	f.repeatType.PlaceHolder = T("请选择", "Select")
	f.num.SetText("1")
	f.repeatNum.SetText("0")

	// 分组一：提醒周期（周期 + 周期倍数）与开始时间
	f.cycleGrid = container.NewGridWithColumns(2,
		labeled(T("周期 *", "Cycle *"), f.cycle),
		f.numCell,
	)
	scheduleBox := tightVBox(10,
		f.cycleGrid,
		labeled(T("开始时间 *", "Start *"), f.start.control()),
	)
	cycleGroup := macCard(T("提醒周期", "Schedule"), nil, scheduleBox)

	// 分组二：额外提醒（次数 + 间隔）
	extraGrid := container.NewGridWithColumns(2,
		labeled(T("额外提醒次数", "Extra reminders"), f.repeatNum),
		labeled(T("额外提醒间隔", "Extra interval"), f.repeatType),
	)
	extraGroup := macCard(T("额外提醒", "Extra reminders"), nil, extraGrid)

	// 分组三：Webhook 通知（从 Webhook 列表中选择）
	hookGroup := macCard(T("Webhook 通知", "Webhook"),
		nil, labeled(T("选择 Webhook", "Webhook"), f.webhook))

	f.cycle.OnChanged = func(string) { f.applyCycle() }
	f.cycle.SetSelected(labelOf(cycleChoices(), model.CycleWorkday))
	f.repeatType.SetSelected(labelOf(repeatChoices(), model.CycleMinute))
	f.webhook.SetSelected(noHook)
	f.applyCycle()

	hint := mutedParagraph(T(
		"周期倍数为 2 表示每 2 个周期；工作日/单休/大小周会按法定节假日自动跳过（此时不显示周期倍数）。可在「Webhook 列表」中预先添加通知地址。",
		"A cycle count of 2 means every 2 cycles; workday-based cycles skip legal holidays (cycle count is hidden). Manage endpoints in Webhooks.",
	))

	submit := widget.NewButtonWithIcon(T("创建提醒", "Create"), theme.ContentAddIcon(), func() {
		cal, _ := u.st.ReadHolidays()
		p, err := f.build(cal)
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		if _, err := u.st.Mutate(func(db *model.DB) bool {
			db.Plans = append(db.Plans, p)
			return true
		}); err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		u.goPage("list")
	})
	submit.Importance = widget.HighImportance

	titleGroup := macCard(T("基本信息", "Basic info"), nil, labeled(T("标题 *", "Title *"), f.title))

	body := tightVBox(12,
		titleGroup,
		cycleGroup,
		extraGroup,
		hookGroup,
		hint,
		vgap(12),
	)

	cancel := widget.NewButton(T("取消", "Cancel"), func() { u.goPage("list") })
	footer := container.NewPadded(container.NewHBox(layout.NewSpacer(), cancel, hgap(8), submit))
	return container.NewBorder(
		nil,
		container.NewVBox(widget.NewSeparator(), footer),
		nil, nil,
		container.NewVScroll(body),
	)
}

func (f *addForm) applyCycle() {
	cycle := optionKey(cycleChoices(), f.cycle.Selected)
	if schedule.IsWeekdayCycle(cycle) {
		// 工作日/单休/大小周：周期倍数固定为 1，隐藏输入框
		f.num.SetText("1")
		f.numCell.Hide()
	} else {
		f.numCell.Show()
	}
	if f.cycleGrid != nil {
		f.cycleGrid.Refresh()
	}
}

func (f *addForm) reset() {
	f.title.SetText("")
	f.repeatNum.SetText("0")
	f.start.Reset(time.Now().Add(time.Minute))
}

func (f *addForm) build(cal *holiday.Calendar) (*model.Plan, error) {
	title := strings.TrimSpace(f.title.Text)
	if title == "" {
		return nil, fmt.Errorf(T("标题不能为空", "Title is required"))
	}
	cycle := optionKey(cycleChoices(), f.cycle.Selected)
	if cycle == "" {
		return nil, fmt.Errorf(T("请选择周期", "Please select a cycle"))
	}
	num := 1
	if !schedule.IsWeekdayCycle(cycle) {
		n, err := strconv.Atoi(strings.TrimSpace(f.num.Text))
		if err != nil || n < 1 {
			return nil, fmt.Errorf(T("周期倍数必须为正整数", "Cycle count must be a positive integer"))
		}
		num = n
	}
	start, err := f.start.Value()
	if err != nil {
		return nil, fmt.Errorf(T("开始时间: %w", "Start time: %w"), err)
	}
	repeatNum := 0
	if s := strings.TrimSpace(f.repeatNum.Text); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 100 {
			return nil, fmt.Errorf(T("额外提醒次数需为 0-100", "Extra reminder count must be 0-100"))
		}
		repeatNum = n
	}
	repeatType := ""
	if repeatNum > 0 {
		repeatType = optionKey(repeatChoices(), f.repeatType.Selected)
		if repeatType == "" {
			return nil, fmt.Errorf(T("请选择额外提醒间隔", "Please select an extra reminder interval"))
		}
	}

	var hook *model.Webhook
	sel := f.webhook.Selected
	if sel != "" && sel != T("不使用", "None") {
		for _, w := range f.hooks {
			if w.Name == sel {
				hook = w
				break
			}
		}
	}

	now := time.Now()
	p := &model.Plan{
		ID:          newID(),
		Title:       title,
		Enabled:     true,
		Cycle:       cycle,
		CycleNum:    num,
		RepeatNum:   repeatNum,
		RepeatType:  repeatType,
		StartTime:   start,
		WebhookType: webhook.TypeAuto,
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if hook != nil {
		p.WebhookID = hook.ID
		p.Webhook = hook.URL
		p.WebhookType = hook.Type
	}
	p.MainTime = schedule.FirstMain(p, cal)
	if _, err := schedule.FastForward(p, now.Add(-time.Minute), cal); err != nil {
		return nil, err
	}
	return p, nil
}

// labeled 生成「标签 + 输入控件」同一行的表单项
func labeled(text string, obj fyne.CanvasObject) fyne.CanvasObject {
	label := container.NewGridWrap(fyne.NewSize(120, 24),
		container.New(leftCenterLayout{}, macText(text, 14, fyne.TextStyle{Bold: true}, macSecondary)))
	return container.NewBorder(nil, nil, label, nil, obj)
}

func optionTitles(opts []model.Option) []string {
	out := make([]string, len(opts))
	for i, o := range opts {
		out[i] = o.Title
	}
	return out
}

func optionKey(opts []model.Option, title string) string {
	for _, o := range opts {
		if o.Title == title {
			return o.Key
		}
	}
	return ""
}

func newID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%08x", time.Now().UnixNano()&0xffffffff)
	}
	return hex.EncodeToString(b)
}

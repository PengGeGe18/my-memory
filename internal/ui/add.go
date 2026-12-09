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
	title       *widget.Entry
	cycle       *widget.Select
	num         *widget.Entry
	numCell     fyne.CanvasObject
	cycleGrid   *fyne.Container
	start       *widget.Entry
	stop        *widget.Entry
	repeatNum   *widget.Entry
	repeatType  *widget.Select
	webhookURL  *widget.Entry
	webhookType *widget.Select
}

// newAddPage 新增提醒页
func newAddPage(u *appUI) fyne.CanvasObject {
	f := &addForm{
		title:       widget.NewEntry(),
		cycle:       widget.NewSelect(optionTitles(model.Cycles), nil),
		num:         widget.NewEntry(),
		start:       widget.NewEntry(),
		stop:        widget.NewEntry(),
		repeatNum:   widget.NewEntry(),
		repeatType:  widget.NewSelect(optionTitles(model.RepeatTypes), nil),
		webhookURL:  widget.NewEntry(),
		webhookType: widget.NewSelect([]string{webhook.TypeAuto, webhook.TypeGeneric, webhook.TypeDingTalk, webhook.TypeWeCom, webhook.TypeFeishu}, nil),
	}
	// 周期倍数可按周期类型动态隐藏，单独持有引用
	f.numCell = labeled("周期倍数", f.num)

	f.title.SetPlaceHolder("例如：喝水提醒")
	f.cycle.PlaceHolder = "请选择"
	f.repeatType.PlaceHolder = "请选择"
	f.webhookType.PlaceHolder = "请选择"
	f.num.SetText("1")
	f.start.SetText(defaultStart())
	f.stop.SetPlaceHolder("可留空")
	f.repeatNum.SetText("0")
	f.webhookURL.SetPlaceHolder("https://oapi.dingtalk.com/robot/send?access_token=...")

	// 分组一：提醒周期（周期 + 周期倍数 + 起止时间）
	f.cycleGrid = container.NewGridWithColumns(2,
		labeled("周期 *", f.cycle),
		f.numCell,
		labeled("开始时间 *", f.start),
		labeled("停止时间（可选）", f.stop),
	)
	cycleGroup := macCard("提醒周期", nil, f.cycleGrid)

	// 分组二：额外提醒（次数 + 间隔）
	extraGrid := container.NewGridWithColumns(2,
		labeled("额外提醒次数", f.repeatNum),
		labeled("额外提醒间隔", f.repeatType),
	)
	extraGroup := macCard("额外提醒", nil, extraGrid)

	// 分组三：Webhook 通知（类型 + 地址）
	hookGrid := container.NewGridWithColumns(2,
		labeled("Webhook 类型", f.webhookType),
		labeled("Webhook 地址（可选）", f.webhookURL),
	)
	hookGroup := macCard("Webhook 通知", nil, hookGrid)

	f.cycle.OnChanged = func(string) { f.applyCycle() }
	f.cycle.SetSelected(model.CycleTitle(model.CycleDay))
	f.repeatType.SetSelected(repeatTitle(model.CycleMinute))
	f.webhookType.SetSelected(webhook.TypeAuto)
	f.applyCycle()

	hint := mutedParagraph("时间格式：2026-12-10 09:00。周期倍数为 2 表示每 2 个周期；工作日/单休/大小周会按法定节假日自动跳过（此时不显示周期倍数）。")

	submit := widget.NewButtonWithIcon("创建提醒", theme.ContentAddIcon(), func() {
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
		dialog.ShowInformation("创建成功",
			fmt.Sprintf("提醒「%s」已创建\n下次提醒：%s", p.Title, formatTimeCn(schedule.Occurrence(p))), u.win)
		f.reset()
		u.refreshList()
		u.refreshPreview()
	})
	submit.Importance = widget.HighImportance

	head := heading("新增提醒", 18)
	titleGroup := macCard("基本信息", nil, labeled("标题 *", f.title))

	body := container.NewVBox(
		head,
		vgap(12),
		titleGroup,
		vgap(12),
		cycleGroup,
		vgap(12),
		extraGroup,
		vgap(12),
		hookGroup,
		vgap(10),
		hint,
	)

	footer := container.NewPadded(container.NewHBox(layout.NewSpacer(), submit))
	return container.NewBorder(
		nil,
		container.NewVBox(widget.NewSeparator(), footer),
		nil, nil,
		container.NewVScroll(container.NewPadded(body)),
	)
}

func (f *addForm) applyCycle() {
	cycle := optionKey(model.Cycles, f.cycle.Selected)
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
	f.stop.SetText("")
	f.repeatNum.SetText("0")
	f.webhookURL.SetText("")
	f.start.SetText(defaultStart())
}

func (f *addForm) build(cal *holiday.Calendar) (*model.Plan, error) {
	title := strings.TrimSpace(f.title.Text)
	if title == "" {
		return nil, fmt.Errorf("标题不能为空")
	}
	cycle := optionKey(model.Cycles, f.cycle.Selected)
	if cycle == "" {
		return nil, fmt.Errorf("请选择周期")
	}
	num := 1
	if !schedule.IsWeekdayCycle(cycle) {
		n, err := strconv.Atoi(strings.TrimSpace(f.num.Text))
		if err != nil || n < 1 {
			return nil, fmt.Errorf("周期倍数必须为正整数")
		}
		num = n
	}
	start, err := parseUIDate(f.start.Text)
	if err != nil {
		return nil, fmt.Errorf("开始时间: %w", err)
	}
	var stop *time.Time
	if strings.TrimSpace(f.stop.Text) != "" {
		t, err := parseUIDate(f.stop.Text)
		if err != nil {
			return nil, fmt.Errorf("停止时间: %w", err)
		}
		if !t.After(start) {
			return nil, fmt.Errorf("停止时间必须晚于开始时间")
		}
		stop = &t
	}
	repeatNum := 0
	if s := strings.TrimSpace(f.repeatNum.Text); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 100 {
			return nil, fmt.Errorf("额外提醒次数需为 0-100")
		}
		repeatNum = n
	}
	repeatType := ""
	if repeatNum > 0 {
		repeatType = optionKey(model.RepeatTypes, f.repeatType.Selected)
		if repeatType == "" {
			return nil, fmt.Errorf("请选择额外提醒间隔")
		}
	}
	webhookURL := strings.TrimSpace(f.webhookURL.Text)
	if webhookURL != "" && !strings.HasPrefix(webhookURL, "http://") && !strings.HasPrefix(webhookURL, "https://") {
		return nil, fmt.Errorf("Webhook 需以 http:// 或 https:// 开头")
	}
	hookType := f.webhookType.Selected
	if hookType == "" {
		hookType = webhook.TypeAuto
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
		StopTime:    stop,
		Webhook:     webhookURL,
		WebhookType: hookType,
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	p.MainTime = schedule.FirstMain(p, cal)
	if _, err := schedule.FastForward(p, now.Add(-time.Minute), cal); err != nil {
		return nil, err
	}
	return p, nil
}

func labeled(text string, obj fyne.CanvasObject) fyne.CanvasObject {
	return container.NewVBox(
		macText(text, 12, fyne.TextStyle{Bold: true}, macSecondary),
		vgap(4),
		obj,
	)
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

// repeatTitle 取额外提醒间隔的中文名
func repeatTitle(key string) string {
	for _, o := range model.RepeatTypes {
		if o.Key == key {
			return o.Title
		}
	}
	return key
}

func defaultStart() string {
	return time.Now().Add(time.Minute).Format("2006-01-02 15:04")
}

func parseUIDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("不能为空")
	}
	layouts := []string{
		"2006-01-02 15:04",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析 %q，请使用 2026-12-10 09:04 格式", s)
}

func newID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%08x", time.Now().UnixNano()&0xffffffff)
	}
	return hex.EncodeToString(b)
}

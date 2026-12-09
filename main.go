package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"local-reminder/internal/engine"
	"local-reminder/internal/holiday"
	"local-reminder/internal/model"
	"local-reminder/internal/schedule"
	"local-reminder/internal/store"
	"local-reminder/internal/ui"
	"local-reminder/internal/webhook"
)

var timeLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006/01/02 15:04:05",
	"2006/01/02 15:04",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
}

func main() {
	// 不带参数（例如双击 exe）时，默认启动桌面界面
	args := os.Args[1:]
	cmd := "ui"
	if len(args) > 0 {
		cmd = args[0]
		args = args[1:]
	}
	var err error
	switch cmd {
	case "add":
		err = cmdAdd(args)
	case "list":
		err = cmdList(args)
	case "remove":
		err = cmdRemove(args)
	case "enable":
		err = cmdToggle(args, true)
	case "disable":
		err = cmdToggle(args, false)
	case "run":
		err = cmdRun(args)
	case "preview":
		err = cmdPreview(args)
	case "log":
		err = cmdLog(args)
	case "test":
		err = cmdTest(args)
	case "cycles":
		printCycles()
	case "holiday":
		err = cmdHoliday(args)
	case "ui":
		err = cmdUI(args)
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", cmd)
		printUsage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`本地定时提醒系统

用法:
  reminder add       创建提醒计划
  reminder list      列出全部计划
  reminder remove ID 删除计划
  reminder enable ID 启用计划
  reminder disable ID 停用计划
  reminder run       启动提醒服务（后台常驻）
  reminder preview   预览接下来若干次提醒时间（不保存）
  reminder log       查看最近提醒日志
  reminder test ID   立即测试某个计划的 Webhook
  reminder cycles    查看支持的周期类型
  reminder holiday   法定节假日管理（sync 同步 / show 查看）
  reminder ui        启动桌面界面（列表 / 新增 / 日历预览）

工作日/单休/大小周会读取苹果 iCloud 法定节假日（cn_zh.ics）：
（休）视为休息日，（班）视为调休上班日；数据缓存于本地，断网仍可用。

通用参数:
  -data DIR          数据目录（默认 ` + defaultDataDir() + `，也可用环境变量 REMINDER_DATA_DIR）

add 参数:
  -title        标题（必填）
  -content      内容
  -cycle        周期类型（默认 day），见 cycles 命令
  -num          周期倍数，如 2 表示每 2 个周期（默认 1）
  -start        首次提醒时间，如 "2026-12-10 09:00"（必填）
  -stop         停止时间（可选）
  -repeat       本次提醒的额外提醒次数（默认 0）
  -repeat-type  额外提醒间隔：hour/min30/min10/min5/minute
  -webhook      Webhook 地址
  -webhook-type Webhook 类型：auto/generic/dingtalk/wecom/feishu（默认 auto）

ui 参数:
  -engine       是否同时在本进程运行提醒调度（默认 true），关闭后需另行运行 run

示例:
  reminder add -title "喝水" -cycle workday -start "2026-12-10 10:00"
  reminder add -title "周报" -cycle week -start "2026-12-11 17:00" -repeat 2 -repeat-type minute
  reminder add -title "值班" -cycle small_week -start "2026-12-10 09:00" -webhook "https://oapi.dingtalk.com/robot/send?access_token=xxx"
  reminder run
`)
}

func defaultDataDir() string {
	if v := os.Getenv("REMINDER_DATA_DIR"); v != "" {
		return v
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "local-reminder")
	}
	return "local-reminder-data"
}

func newFlags(name string) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	data := fs.String("data", defaultDataDir(), "数据目录")
	return fs, data
}

func cmdAdd(args []string) error {
	fs, data := newFlags("add")
	title := fs.String("title", "", "提醒标题")
	content := fs.String("content", "", "提醒内容")
	cycle := fs.String("cycle", model.CycleDay, "周期类型")
	num := fs.Int("num", 1, "周期倍数")
	startStr := fs.String("start", "", "首次提醒时间")
	stopStr := fs.String("stop", "", "停止时间")
	repeatNum := fs.Int("repeat", 0, "额外提醒次数")
	repeatType := fs.String("repeat-type", "", "额外提醒间隔类型")
	hook := fs.String("webhook", "", "Webhook 地址")
	hookType := fs.String("webhook-type", webhook.TypeAuto, "Webhook 类型")
	_ = fs.Parse(args)

	if strings.TrimSpace(*title) == "" {
		return fmt.Errorf("必须指定 -title")
	}
	if !model.IsCycle(*cycle) {
		return fmt.Errorf("不支持的周期 %q，可用值: %s", *cycle, cycleKeys())
	}
	if schedule.IsWeekdayCycle(*cycle) {
		*num = 1
	} else if *num < 1 {
		return fmt.Errorf("-num 必须大于 0")
	}
	if *startStr == "" {
		return fmt.Errorf("必须指定 -start")
	}
	startTime, err := parseTime(*startStr)
	if err != nil {
		return err
	}
	var stopTime *time.Time
	if *stopStr != "" {
		t, err := parseTime(*stopStr)
		if err != nil {
			return err
		}
		if !t.After(startTime) {
			return fmt.Errorf("-stop 必须晚于 -start")
		}
		stopTime = &t
	}
	if *repeatNum < 0 || *repeatNum > 100 {
		return fmt.Errorf("-repeat 取值范围为 0-100")
	}
	if *repeatNum > 0 && !model.IsRepeatType(*repeatType) {
		return fmt.Errorf("-repeat 大于 0 时必须指定 -repeat-type，可用值: month/week/day/hour/minute")
	}
	if *hook != "" && !strings.HasPrefix(*hook, "http://") && !strings.HasPrefix(*hook, "https://") {
		return fmt.Errorf("-webhook 必须是 http/https 地址")
	}
	if *hookType != "" && !webhook.ValidType(*hookType) {
		return fmt.Errorf("-webhook-type 取值: auto/generic/dingtalk/wecom/feishu")
	}

	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	cal := loadCalendar(st)

	now := time.Now()
	p := &model.Plan{
		ID:          newID(),
		Title:       *title,
		Content:     *content,
		Enabled:     true,
		Cycle:       *cycle,
		CycleNum:    *num,
		RepeatNum:   *repeatNum,
		RepeatType:  *repeatType,
		StartTime:   startTime,
		StopTime:    stopTime,
		Webhook:     *hook,
		WebhookType: *hookType,
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	// 首个主提醒时间，并跳过已经过期的历史提醒（保留 1 分钟宽限）
	p.MainTime = schedule.FirstMain(p, cal)
	skipped, err := schedule.FastForward(p, now.Add(-time.Minute), cal)
	if err != nil {
		return err
	}

	_, err = st.Mutate(func(db *model.DB) bool {
		for _, exist := range db.Plans {
			if exist.ID == p.ID {
				p.ID = newID()
			}
		}
		db.Plans = append(db.Plans, p)
		return true
	})
	if err != nil {
		return err
	}

	fmt.Printf("已创建提醒 %s\n", p.ID)
	fmt.Printf("  标题: %s\n", p.Title)
	fmt.Printf("  周期: %s\n", model.CycleTitle(p.Cycle))
	if p.RepeatNum > 0 {
		fmt.Printf("  额外提醒: %d 次，间隔 %s\n", p.RepeatNum, model.CycleTitle(p.RepeatType))
	}
	if skipped > 0 {
		fmt.Printf("  起始时间已过，已跳过 %d 次历史提醒\n", skipped)
	}
	times, err := schedule.Preview(p, 5, cal)
	if err == nil && len(times) > 0 {
		fmt.Printf("  下次提醒: %s\n", formatTime(times[0]))
		fmt.Println("  最近 5 次:")
		for i, t := range times {
			fmt.Printf("    %d. %s\n", i+1, formatTime(t))
		}
	}
	return nil
}

func cmdList(args []string) error {
	fs, data := newFlags("list")
	_ = fs.Parse(args)

	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	db, _, err := st.Read()
	if err != nil {
		return err
	}
	if len(db.Plans) == 0 {
		fmt.Println("暂无提醒计划。使用 add 命令创建。")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\t状态\t标题\t周期\t下次提醒\t额外提醒\tWebhook")
	for _, p := range db.Plans {
		state := "启用"
		if p.Finished {
			state = "已结束"
		} else if !p.Enabled {
			state = "已停用"
		}
		next := "-"
		if !p.Finished && !p.MainTime.IsZero() {
			next = formatTime(schedule.Occurrence(p))
			if p.VersionCount > 0 {
				next += fmt.Sprintf("（第%d次）", p.VersionCount)
			}
		}
		extra := "-"
		if p.RepeatNum > 0 {
			extra = fmt.Sprintf("%d 次/%s", p.RepeatNum, model.CycleTitle(p.RepeatType))
		}
		hook := "-"
		if p.Webhook != "" {
			hook = short(p.Webhook, 36)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			p.ID, state, p.Title, model.CycleTitle(p.Cycle), next, extra, hook)
	}
	return w.Flush()
}

func cmdRemove(args []string) error {
	fs, data := newFlags("remove")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("用法: reminder remove ID")
	}
	id := fs.Arg(0)
	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	found := false
	_, err = st.Mutate(func(db *model.DB) bool {
		plans := make([]*model.Plan, 0, len(db.Plans))
		for _, p := range db.Plans {
			if p.ID == id {
				found = true
				continue
			}
			plans = append(plans, p)
		}
		db.Plans = plans
		return found
	})
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("未找到计划 %s", id)
	}
	fmt.Printf("已删除提醒 %s\n", id)
	return nil
}

func cmdToggle(args []string, enabled bool) error {
	name := "enable"
	if !enabled {
		name = "disable"
	}
	fs, data := newFlags(name)
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("用法: reminder %s ID", name)
	}
	id := fs.Arg(0)
	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	var cal *holiday.Calendar
	if enabled {
		cal = loadCalendar(st)
	}
	found := false
	skipped := 0
	_, err = st.Mutate(func(db *model.DB) bool {
		for _, p := range db.Plans {
			if p.ID == id {
				p.Enabled = enabled
				if enabled {
					p.Finished = false
					// 重新启用时跳过已过期的历史提醒，避免集中补发
					if !p.MainTime.IsZero() {
						if n, ferr := schedule.FastForward(p, time.Now().Add(-time.Minute), cal); ferr == nil {
							skipped = n
						}
					}
				}
				p.UpdatedAt = time.Now()
				found = true
				return true
			}
		}
		return false
	})
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("未找到计划 %s", id)
	}
	if enabled {
		fmt.Printf("已启用提醒 %s\n", id)
		if skipped > 0 {
			fmt.Printf("已跳过 %d 次历史提醒\n", skipped)
		}
	} else {
		fmt.Printf("已停用提醒 %s\n", id)
	}
	return nil
}

func cmdRun(args []string) error {
	fs, data := newFlags("run")
	_ = fs.Parse(args)

	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	fmt.Printf("本地提醒服务已启动，数据目录: %s（Ctrl+C 退出）\n", st.Dir())

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return engine.New(st).Run(ctx)
}

// cmdUI 启动 Fyne 桌面界面
func cmdUI(args []string) error {
	fs, data := newFlags("ui")
	withEngine := fs.Bool("engine", true, "同时在当前进程运行提醒调度")
	_ = fs.Parse(args)

	st, err := store.Open(*data)
	if err != nil {
		return err
	}

	if *withEngine {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		go func() {
			if err := engine.New(st).Run(ctx); err != nil {
				fmt.Fprintln(os.Stderr, "提醒调度退出:", err)
			}
		}()
	}

	ui.Run(st)
	return nil
}

func cmdPreview(args []string) error {
	fs := flag.NewFlagSet("preview", flag.ExitOnError)
	data := fs.String("data", defaultDataDir(), "数据目录（用于读取节假日缓存）")
	cycle := fs.String("cycle", model.CycleDay, "周期类型")
	num := fs.Int("num", 1, "周期倍数")
	startStr := fs.String("start", "", "起始时间")
	stopStr := fs.String("stop", "", "停止时间")
	repeatNum := fs.Int("repeat", 0, "额外提醒次数")
	repeatType := fs.String("repeat-type", "", "额外提醒间隔类型")
	count := fs.Int("count", 10, "预览次数")
	_ = fs.Parse(args)

	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	cal := loadCalendar(st)

	if !model.IsCycle(*cycle) {
		return fmt.Errorf("不支持的周期 %q，可用值: %s", *cycle, cycleKeys())
	}
	if schedule.IsWeekdayCycle(*cycle) {
		*num = 1
	}
	if *startStr == "" {
		return fmt.Errorf("必须指定 -start")
	}
	startTime, err := parseTime(*startStr)
	if err != nil {
		return err
	}
	p := &model.Plan{
		Cycle:      *cycle,
		CycleNum:   *num,
		RepeatNum:  *repeatNum,
		RepeatType: *repeatType,
		StartTime:  startTime,
		Version:    1,
	}
	if *stopStr != "" {
		t, err := parseTime(*stopStr)
		if err != nil {
			return err
		}
		p.StopTime = &t
	}
	p.MainTime = schedule.FirstMain(p, cal)

	times, err := schedule.Preview(p, *count, cal)
	if err != nil {
		return err
	}
	fmt.Printf("周期: %s，起始: %s\n", model.CycleTitle(p.Cycle), formatTime(startTime))
	for i, t := range times {
		fmt.Printf("%3d. %s\n", i+1, formatTime(t))
	}
	return nil
}

func cmdLog(args []string) error {
	fs, data := newFlags("log")
	n := fs.Int("n", 20, "显示最近多少条")
	_ = fs.Parse(args)

	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	logs, err := st.TailLogs(*n)
	if err != nil {
		return err
	}
	if len(logs) == 0 {
		fmt.Println("暂无提醒日志。")
		return nil
	}
	for _, e := range logs {
		status := "成功"
		if e.Missed {
			status = "已跳过"
		} else if !e.OK {
			status = "失败"
		}
		line := fmt.Sprintf("%s  %s  %s  [%s]", e.OccurTime.Format("2006-01-02 15:04:05"), e.PlanID, e.Title, status)
		if e.Error != "" {
			line += "  " + e.Error
		}
		fmt.Println(line)
	}
	return nil
}

func cmdTest(args []string) error {
	fs, data := newFlags("test")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("用法: reminder test ID")
	}
	id := fs.Arg(0)
	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	db, _, err := st.Read()
	if err != nil {
		return err
	}
	for _, p := range db.Plans {
		if p.ID != id {
			continue
		}
		if p.Webhook == "" {
			return fmt.Errorf("提醒 %s 未配置 Webhook", id)
		}
		err := webhook.Send(p.Webhook, p.WebhookType, webhook.Message{
			PlanID:  p.ID,
			Title:   p.Title,
			Content: p.Content,
			Time:    time.Now(),
		})
		if err != nil {
			return fmt.Errorf("Webhook 测试失败: %w", err)
		}
		fmt.Println("Webhook 测试发送成功")
		return nil
	}
	return fmt.Errorf("未找到计划 %s", id)
}

// loadCalendar 读取本地节假日缓存；缓存为空时尝试在线同步一次
func loadCalendar(st *store.Store) *holiday.Calendar {
	cal, err := st.ReadHolidays()
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取节假日缓存失败:", err)
	}
	if cal != nil && cal.Count() > 0 {
		return cal
	}

	fmt.Println("本地暂无节假日缓存，正在从苹果 iCloud 同步...")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cal, err = holiday.Download(ctx, holiday.DefaultURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "节假日同步失败，工作日判断将仅按周一至周五:", err)
		return nil
	}
	if err := st.WriteHolidays(cal); err != nil {
		fmt.Fprintln(os.Stderr, "保存节假日缓存失败:", err)
	}
	fmt.Printf("已同步法定节假日 %d 条\n", cal.Count())
	return cal
}

func cmdHoliday(args []string) error {
	if len(args) == 0 {
		fmt.Println(`用法:
  reminder holiday sync [-url ICS地址]  从苹果 iCloud 同步法定节假日
  reminder holiday show [-n 30]         查看本地缓存的节假日`)
		return nil
	}
	switch args[0] {
	case "sync":
		fs, data := newFlags("holiday sync")
		url := fs.String("url", holiday.DefaultURL, "节假日 ICS 地址")
		_ = fs.Parse(args[1:])

		st, err := store.Open(*data)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cal, err := holiday.Download(ctx, *url)
		if err != nil {
			return err
		}
		if err := st.WriteHolidays(cal); err != nil {
			return err
		}
		fmt.Printf("已同步法定节假日 %d 条（更新于 %s）\n",
			cal.Count(), cal.UpdatedAt.Format("2006-01-02 15:04:05"))
		fmt.Println("缓存文件:", filepath.Join(st.Dir(), "holidays.json"))
		return nil

	case "show":
		fs, data := newFlags("holiday show")
		n := fs.Int("n", 30, "显示最近多少条")
		_ = fs.Parse(args[1:])

		st, err := store.Open(*data)
		if err != nil {
			return err
		}
		cal, err := st.ReadHolidays()
		if err != nil {
			return err
		}
		if cal == nil || cal.Count() == 0 {
			fmt.Println("暂无节假日缓存，请执行 reminder holiday sync")
			return nil
		}
		fmt.Printf("来源: %s\n更新于: %s\n条目数: %d\n\n",
			cal.Source, cal.UpdatedAt.Format("2006-01-02 15:04:05"), cal.Count())
		for _, e := range cal.Upcoming(time.Now(), *n) {
			line := fmt.Sprintf("  %s  %s", e.Date, e.Kind)
			if t, err := time.Parse("20060102", e.Date); err == nil {
				line = fmt.Sprintf("  %s  %s", formatDate(t), e.Kind)
			}
			fmt.Println(line)
		}
		return nil

	default:
		return fmt.Errorf("未知的 holiday 子命令: %s（可用: sync/show）", args[0])
	}
}

func printCycles() {
	fmt.Println("周期类型（-cycle）:")
	for _, c := range model.Cycles {
		fmt.Printf("  %-12s %s\n", c.Key, c.Title)
	}
	fmt.Println("\n额外提醒间隔（-repeat-type）:")
	for _, c := range model.RepeatTypes {
		fmt.Printf("  %-12s %s\n", c.Key, c.Title)
	}
}

func parseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range timeLayouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("无法解析时间 %q，请使用如 \"2026-12-10 09:00\" 的格式", s)
}

func formatTime(t time.Time) string {
	return t.Format("2006-01-02 15:04:05") + " " + weekdayName(t)
}

func formatDate(t time.Time) string {
	return t.Format("2006-01-02") + " " + weekdayName(t)
}

func weekdayName(t time.Time) string {
	weekdays := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	return weekdays[int(t.Weekday())]
}

func cycleKeys() string {
	keys := make([]string, 0, len(model.Cycles))
	for _, c := range model.Cycles {
		keys = append(keys, c.Key)
	}
	return strings.Join(keys, "/")
}

func newID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%08x", time.Now().UnixNano()&0xffffffff)
	}
	return hex.EncodeToString(b)
}

func short(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "..."
}

package engine

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"local-reminder/internal/holiday"
	"local-reminder/internal/model"
	"local-reminder/internal/notify"
	"local-reminder/internal/schedule"
	"local-reminder/internal/store"
	"local-reminder/internal/webhook"
)

// 引擎启动时，早于 now-grace 的提醒视为错过并跳过，避免停机后集中补发
const missGrace = 60 * time.Second

// 法定节假日缓存的同步间隔
const holidaySyncInterval = 12 * time.Hour

// Engine 本地提醒调度引擎
type Engine struct {
	store           *store.Store
	db              *model.DB
	hash            string
	calendar        atomic.Pointer[holiday.Calendar]
	holidaysUpdated atomic.Bool
}

// New 创建引擎
func New(st *store.Store) *Engine {
	return &Engine{store: st, db: &model.DB{Plans: []*model.Plan{}}}
}

// cal 当前生效的法定节假日日历
func (e *Engine) cal() *holiday.Calendar {
	return e.calendar.Load()
}

// Run 启动调度循环，直到 ctx 结束
func (e *Engine) Run(ctx context.Context) error {
	if err := e.reload(); err != nil {
		return err
	}
	e.loadHolidayCache()
	go e.holidayLoop(ctx)
	e.catchUp(time.Now())

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			fmt.Println("提醒服务已退出")
			return nil
		case <-ticker.C:
			if err := e.reload(); err != nil {
				fmt.Fprintln(os.Stderr, "读取计划文件失败:", err)
			}
			e.tick(time.Now())
		}
	}
}

// loadHolidayCache 启动时优先加载本地缓存，保证断网也可用
func (e *Engine) loadHolidayCache() {
	cal, err := e.store.ReadHolidays()
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取节假日缓存失败:", err)
		return
	}
	if cal == nil || cal.Count() == 0 {
		return
	}
	e.calendar.Store(cal)
	fmt.Printf("已加载法定节假日缓存 %d 条（更新于 %s）\n", cal.Count(), cal.UpdatedAt.Format("2006-01-02 15:04:05"))
}

// holidayLoop 启动时同步一次，之后按固定间隔刷新
func (e *Engine) holidayLoop(ctx context.Context) {
	e.syncHolidays(ctx)

	ticker := time.NewTicker(holidaySyncInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.syncHolidays(ctx)
		}
	}
}

// syncHolidays 从苹果 iCloud 同步法定节假日并写入本地缓存
func (e *Engine) syncHolidays(ctx context.Context) {
	cal, err := holiday.Download(ctx, holiday.DefaultURL)
	if err != nil {
		if e.cal() == nil {
			fmt.Fprintln(os.Stderr, "同步法定节假日失败，工作日将仅按周一至周五判断:", err)
		} else {
			fmt.Fprintln(os.Stderr, "同步法定节假日失败，继续使用本地缓存:", err)
		}
		return
	}
	if err := e.store.WriteHolidays(cal); err != nil {
		fmt.Fprintln(os.Stderr, "保存节假日缓存失败:", err)
	}
	e.calendar.Store(cal)
	e.holidaysUpdated.Store(true)
	fmt.Printf("已同步法定节假日 %d 条\n", cal.Count())
}

// reload 文件内容变化时重新加载，支持运行中新增/修改/删除计划
func (e *Engine) reload() error {
	db, hash, err := e.store.Read()
	if err != nil {
		return err
	}
	if hash == e.hash {
		return nil
	}
	e.db = db
	e.hash = hash
	return nil
}

// catchUp 启动时跳过已经过期的提醒
func (e *Engine) catchUp(now time.Time) {
	states := make(map[string]model.PlanState)
	var missed []*model.LogEntry
	for _, p := range e.db.Plans {
		if !p.Enabled || p.Finished || p.MainTime.IsZero() {
			continue
		}
		skipped := 0
		for !p.Finished && skipped < 100000 {
			occ := schedule.Occurrence(p)
			if !occ.Before(now.Add(-missGrace)) {
				break
			}
			missed = append(missed, &model.LogEntry{
				Time:         time.Now(),
				PlanID:       p.ID,
				Title:        p.Title,
				Version:      p.Version,
				VersionCount: p.VersionCount,
				OccurTime:    occ,
				Channel:      "missed",
				Missed:       true,
			})
			if err := schedule.AdvanceOne(p, e.cal()); err != nil {
				fmt.Fprintf(os.Stderr, "计划 %s 计算下一次提醒失败: %v\n", p.ID, err)
				break
			}
			skipped++
		}
		if skipped > 0 {
			fmt.Printf("[跳过] 计划「%s」有 %d 次历史提醒已过期，已跳到下一次提醒\n", p.Title, skipped)
			states[p.ID] = p.State()
		}
	}
	if len(missed) > 0 {
		if err := e.store.AppendLogs(missed); err != nil {
			fmt.Fprintln(os.Stderr, "写入日志失败:", err)
		}
	}
	e.saveStates(states)
}

// tick 检查并触发到期的提醒
func (e *Engine) tick(now time.Time) {
	if e.holidaysUpdated.Swap(false) {
		e.rescheduleAll()
	}

	states := make(map[string]model.PlanState)
	for _, p := range e.db.Plans {
		if !p.Enabled || p.Finished || p.MainTime.IsZero() {
			continue
		}
		fired := 0
		for !p.Finished && fired < 1000 {
			occ := schedule.Occurrence(p)
			if occ.After(now) {
				break
			}
			e.dispatch(p, occ)
			if err := schedule.AdvanceOne(p, e.cal()); err != nil {
				fmt.Fprintf(os.Stderr, "计划 %s 计算下一次提醒失败: %v\n", p.ID, err)
				p.Finished = true
				break
			}
			states[p.ID] = p.State()
			fired++
		}
	}
	e.saveStates(states)
}

// rescheduleAll 节假日数据更新后，修正所有工作日类计划的未来主提醒
func (e *Engine) rescheduleAll() {
	states := make(map[string]model.PlanState)
	for _, p := range e.db.Plans {
		if !p.Enabled || p.Finished || p.MainTime.IsZero() {
			continue
		}
		before := p.MainTime
		schedule.Reschedule(p, e.cal())
		if !p.MainTime.Equal(before) {
			fmt.Printf("[调整] 计划「%s」因节假日变更，主提醒由 %s 顺延到 %s\n",
				p.Title, before.Format("2006-01-02 15:04"), p.MainTime.Format("2006-01-02 15:04"))
			states[p.ID] = p.State()
		}
	}
	e.saveStates(states)
}

// dispatch 输出提醒：优先发送 Webhook，未配置时优先使用系统通知，失败再退回控制台
func (e *Engine) dispatch(p *model.Plan, occ time.Time) {
	suffix := ""
	if p.VersionCount > 0 {
		suffix = fmt.Sprintf("（第 %d 次重复）", p.VersionCount)
	}

	entry := &model.LogEntry{
		Time:         time.Now(),
		PlanID:       p.ID,
		Title:        p.Title,
		Version:      p.Version,
		VersionCount: p.VersionCount,
		OccurTime:    occ,
		Channel:      "console",
		OK:           true,
	}

	if p.Webhook != "" {
		printReminder(occ, p, suffix)
		entry.Channel = "webhook"
		err := webhook.Send(p.Webhook, p.WebhookType, webhook.Message{
			PlanID:       p.ID,
			Title:        p.Title,
			Content:      p.Content,
			Time:         occ,
			Version:      p.Version,
			VersionCount: p.VersionCount,
		})
		if err != nil {
			entry.OK = false
			entry.Error = err.Error()
			fmt.Fprintln(os.Stderr, "        Webhook 发送失败:", err)
		}
	} else if err := notify.Send(p.Title+suffix, p.Content); err != nil {
		// 系统通知不可用时退回控制台输出
		entry.Channel = "console"
		printReminder(occ, p, suffix)
		fmt.Fprintln(os.Stderr, "        系统通知发送失败，已退回控制台:", err)
	} else {
		entry.Channel = "system"
	}

	if err := e.store.AppendLog(entry); err != nil {
		fmt.Fprintln(os.Stderr, "        写入日志失败:", err)
	}
}

// printReminder 在控制台输出提醒内容
func printReminder(occ time.Time, p *model.Plan, suffix string) {
	fmt.Printf("[%s] 【提醒】%s%s\n", occ.Format("2006-01-02 15:04:05"), p.Title, suffix)
	if p.Content != "" {
		fmt.Println("        " + p.Content)
	}
}

// saveStates 将调度状态回写到本地文件（重新读取后按 ID 合并，避免覆盖其他修改）
func (e *Engine) saveStates(states map[string]model.PlanState) {
	if len(states) == 0 {
		return
	}
	hash, err := e.store.Mutate(func(db *model.DB) bool {
		changed := false
		for _, p := range db.Plans {
			if s, ok := states[p.ID]; ok {
				p.ApplyState(s)
				changed = true
			}
		}
		return changed
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "保存提醒状态失败:", err)
		return
	}
	if hash != "" {
		e.hash = hash
	}
}

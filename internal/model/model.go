package model

import "time"

// 周期类型
const (
	CycleWorkday   = "workday"    // 工作日：周一至周五
	CycleSixDay    = "sixday"     // 单休：周一至周六
	CycleSmallWeek = "small_week" // 大小周：本周为小周（本周周一至周六，下周周一至周五）
	CycleBigWeek   = "big_week"   // 大小周：本周为大周（本周周一至周五，下周周一至周六）
	CycleYear      = "year"       // 每年
	CycleMonth     = "month"      // 每月
	CycleMonth2    = "month2"     // 每 2 月
	CycleWeek      = "week"       // 每周
	CycleWeek2     = "week2"      // 每 2 周
	CycleDay       = "day"        // 每日
	CycleDay2      = "day2"       // 每 2 日
	CycleHour      = "hour"       // 每小时
	CycleMinute    = "minute"     // 每分钟

	// 额外提醒的分钟级间隔（RepeatType 专用，与主周期解耦）
	RepeatMin30 = "min30" // 每 30 分钟
	RepeatMin10 = "min10" // 每 10 分钟
	RepeatMin5  = "min5"  // 每 5 分钟
)

// Option 选项
type Option struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

// Cycles 主周期（提醒频率）；2月/2周/2日 已由“周期倍数=2”替代
var Cycles = []Option{
	{CycleWorkday, "工作日"},
	{CycleSixDay, "单休（周一至周六）"},
	{CycleSmallWeek, "大小周（本周小周：本周周一至周六）"},
	{CycleBigWeek, "大小周（本周大周：本周周一至周五）"},
	{CycleYear, "年"},
	{CycleMonth, "月"},
	{CycleWeek, "周"},
	{CycleDay, "日"},
	{CycleHour, "小时"},
	{CycleMinute, "分钟"},
}

// RepeatTypes 同一次提醒内的额外提醒间隔
var RepeatTypes = []Option{
	{CycleHour, "小时"},
	{RepeatMin30, "30分钟"},
	{RepeatMin10, "10分钟"},
	{RepeatMin5, "5分钟"},
	{CycleMinute, "1分钟"},
}

// Webhook 独立的通知配置，可被多个提醒复用
type Webhook struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Settings 用户偏好设置
type Settings struct {
	Language string `json:"language"` // zh / en
}

// Plan 提醒计划
type Plan struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Content     string     `json:"content,omitempty"`
	Enabled     bool       `json:"enabled"`
	Finished    bool       `json:"finished"`
	Cycle       string     `json:"cycle"`
	CycleNum    int        `json:"cycleNum"`
	RepeatNum   int        `json:"repeatNum"`
	RepeatType  string     `json:"repeatType,omitempty"`
	StartTime   time.Time  `json:"startTime"`
	StopTime    *time.Time `json:"stopTime,omitempty"`
	WebhookID   string     `json:"webhookId,omitempty"`
	Webhook     string     `json:"webhook,omitempty"`
	WebhookType string     `json:"webhookType,omitempty"`
	// MainTime 当前版本（主提醒）的触发时间
	MainTime time.Time `json:"mainTime"`
	// Version 主提醒版本号
	Version int `json:"version"`
	// VersionCount 当前版本已额外提醒的次数
	VersionCount int       `json:"versionCount"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// Clone 复制一份计划
func (p *Plan) Clone() *Plan {
	cp := *p
	return &cp
}

// PlanState 计划的可变调度状态，用于并发安全地回写文件
type PlanState struct {
	MainTime     time.Time `json:"mainTime"`
	Version      int       `json:"version"`
	VersionCount int       `json:"versionCount"`
	Finished     bool      `json:"finished"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// State 获取当前调度状态
func (p *Plan) State() PlanState {
	return PlanState{
		MainTime:     p.MainTime,
		Version:      p.Version,
		VersionCount: p.VersionCount,
		Finished:     p.Finished,
		UpdatedAt:    time.Now(),
	}
}

// ApplyState 应用调度状态
func (p *Plan) ApplyState(s PlanState) {
	p.MainTime = s.MainTime
	p.Version = s.Version
	p.VersionCount = s.VersionCount
	p.Finished = s.Finished
	p.UpdatedAt = s.UpdatedAt
}

// DB 本地数据文件结构
type DB struct {
	Plans    []*Plan    `json:"plans"`
	Webhooks []*Webhook `json:"webhooks,omitempty"`
}

// LogEntry 提醒日志
type LogEntry struct {
	Time         time.Time `json:"time"`
	PlanID       string    `json:"planId"`
	Title        string    `json:"title"`
	Version      int       `json:"version"`
	VersionCount int       `json:"versionCount"`
	OccurTime    time.Time `json:"occurTime"`
	Channel      string    `json:"channel"`
	OK           bool      `json:"ok"`
	Error        string    `json:"error,omitempty"`
	Missed       bool      `json:"missed,omitempty"`
}

// IsCycle 是否为合法的周期类型
func IsCycle(key string) bool {
	for _, c := range Cycles {
		if c.Key == key {
			return true
		}
	}
	return false
}

// IsRepeatType 是否为合法的额外提醒间隔类型（兼容历史数据中的旧间隔值）
func IsRepeatType(key string) bool {
	for _, c := range RepeatTypes {
		if c.Key == key {
			return true
		}
	}
	switch key {
	case CycleYear, CycleMonth, CycleWeek, CycleDay, CycleMonth2, CycleWeek2, CycleDay2:
		return true
	}
	return false
}

// CycleTitle 周期中文名称
func CycleTitle(key string) string {
	for _, c := range Cycles {
		if c.Key == key {
			return c.Title
		}
	}
	for _, c := range RepeatTypes {
		if c.Key == key {
			return c.Title
		}
	}
	return key
}

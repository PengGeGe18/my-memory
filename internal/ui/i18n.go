package ui

import (
	"time"

	"local-reminder/internal/holiday"
	"local-reminder/internal/model"
	"local-reminder/internal/webhook"
)

// lang 当前界面语言，zh 或 en
var lang = "zh"

// T 按当前语言返回文案
func T(zh, en string) string {
	if lang == "en" {
		return en
	}
	return zh
}

func isEn() bool { return lang == "en" }

// cycleChoices 主周期的展示选项（随语言变化）
func cycleChoices() []model.Option {
	if isEn() {
		return []model.Option{
			{model.CycleWorkday, "Workday"},
			{model.CycleSixDay, "6-day week"},
			{model.CycleSmallWeek, "Biweekly (small week)"},
			{model.CycleBigWeek, "Biweekly (big week)"},
			{model.CycleYear, "Year"},
			{model.CycleMonth, "Month"},
			{model.CycleWeek, "Week"},
			{model.CycleDay, "Day"},
			{model.CycleHour, "Hour"},
			{model.CycleMinute, "Minute"},
		}
	}
	return model.Cycles
}

// repeatChoices 额外提醒间隔的展示选项（随语言变化）
func repeatChoices() []model.Option {
	if isEn() {
		return []model.Option{
			{model.CycleHour, "Hour"},
			{model.RepeatMin30, "30 min"},
			{model.RepeatMin10, "10 min"},
			{model.RepeatMin5, "5 min"},
			{model.CycleMinute, "1 min"},
		}
	}
	return model.RepeatTypes
}

// cycleTitle 取周期或额外提醒间隔的展示名称
func cycleTitle(key string) string {
	for _, o := range cycleChoices() {
		if o.Key == key {
			return o.Title
		}
	}
	for _, o := range repeatChoices() {
		if o.Key == key {
			return o.Title
		}
	}
	return key
}

// labelOf 在选项列表中按 key 取名称
func labelOf(opts []model.Option, key string) string {
	for _, o := range opts {
		if o.Key == key {
			return o.Title
		}
	}
	return key
}

// webhookTypeChoices Webhook 类型选项
func webhookTypeChoices() []model.Option {
	if isEn() {
		return []model.Option{
			{webhook.TypeAuto, "Auto detect"},
			{webhook.TypeGeneric, "Generic"},
			{webhook.TypeDingTalk, "DingTalk"},
			{webhook.TypeWeCom, "WeCom"},
			{webhook.TypeFeishu, "Feishu"},
		}
	}
	return []model.Option{
		{webhook.TypeAuto, "自动识别"},
		{webhook.TypeGeneric, "通用"},
		{webhook.TypeDingTalk, "钉钉"},
		{webhook.TypeWeCom, "企业微信"},
		{webhook.TypeFeishu, "飞书"},
	}
}

// webhookTypeLabel Webhook 类型的展示名称
func webhookTypeLabel(key string) string {
	return labelOf(webhookTypeChoices(), key)
}

// 星期名称
var (
	weekdaysZh = []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	weekdaysEn = []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
)

// weekdayName 星期名称
func weekdayName(t time.Time) string {
	if isEn() {
		return weekdaysEn[int(t.Weekday())]
	}
	return weekdaysZh[int(t.Weekday())]
}

// calendarWeekdays 日历表头（周一开头）
func calendarWeekdays() []string {
	if isEn() {
		return []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	}
	return []string{"一", "二", "三", "四", "五", "六", "日"}
}

// monthTitle 日历月份标题
func monthTitle(t time.Time) string {
	if isEn() {
		return t.Format("January 2006")
	}
	return t.Format("2006 年 01 月")
}

// formatTimeCn 列表与预览中使用的日期时间格式
func formatTimeCn(t time.Time) string {
	return t.Format("2006-01-02 15:04") + " " + weekdayName(t)
}

// holidayKindText 节假日类型说明
func holidayKindText(kind string) string {
	if kind == holiday.KindWork {
		return T("班（调休上班）", "Work (adjusted)")
	}
	return T("休（法定休息）", "Rest (holiday)")
}

// holidayKindShort 节假日类型简写
func holidayKindShort(kind string) string {
	if kind == holiday.KindWork {
		return T("班", "W")
	}
	return T("休", "R")
}

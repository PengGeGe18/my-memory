package schedule

import (
	"errors"
	"fmt"
	"time"

	"local-reminder/internal/holiday"
	"local-reminder/internal/model"
)

// 一周最多 7 天，按天推进的上限
const maxDaySteps = 4000

// IsWeekdayCycle 是否为按工作日规则推进的周期
func IsWeekdayCycle(cycle string) bool {
	switch cycle {
	case model.CycleWorkday, model.CycleSixDay, model.CycleSmallWeek, model.CycleBigWeek:
		return true
	}
	return false
}

// FirstMain 计算首个主提醒时间（不早于 StartTime，且符合法定节假日与工作日规则）
func FirstMain(p *model.Plan, cal *holiday.Calendar) time.Time {
	cur := p.StartTime
	if IsWeekdayCycle(p.Cycle) {
		for i := 0; i < maxDaySteps && !isWorkDay(p, cur, cal); i++ {
			cur = cur.AddDate(0, 0, 1)
		}
	}
	return cur
}

// Occurrence 当前待触发的一次提醒时间（主提醒 + 已额外提醒次数 * 重复间隔）
func Occurrence(p *model.Plan) time.Time {
	t := p.MainTime
	n := p.VersionCount
	if n < 0 {
		n = 0
	}
	for i := 0; i < n; i++ {
		t = AddCycle(t, p.RepeatType, 1)
	}
	return t
}

// AddCycle 按周期推进时间
func AddCycle(t time.Time, cycle string, num int) time.Time {
	if num <= 0 {
		num = 1
	}
	switch cycle {
	case model.CycleYear:
		return t.AddDate(num, 0, 0)
	case model.CycleMonth:
		return t.AddDate(0, num, 0)
	case model.CycleMonth2:
		return t.AddDate(0, num*2, 0)
	case model.CycleWeek:
		return t.AddDate(0, 0, num*7)
	case model.CycleWeek2:
		return t.AddDate(0, 0, num*14)
	case model.CycleDay:
		return t.AddDate(0, 0, num)
	case model.CycleDay2:
		return t.AddDate(0, 0, num*2)
	case model.CycleHour:
		return t.Add(time.Duration(num) * time.Hour)
	case model.CycleMinute:
		return t.Add(time.Duration(num) * time.Minute)
	case model.RepeatMin30:
		return t.Add(time.Duration(num) * 30 * time.Minute)
	case model.RepeatMin10:
		return t.Add(time.Duration(num) * 10 * time.Minute)
	case model.RepeatMin5:
		return t.Add(time.Duration(num) * 5 * time.Minute)
	}
	return t
}

// NextMain 计算严格晚于 after 的下一个主提醒时间
func NextMain(p *model.Plan, after time.Time, cal *holiday.Calendar) (time.Time, error) {
	if p.MainTime.IsZero() {
		return time.Time{}, errors.New("计划缺少主提醒时间")
	}
	cur := p.MainTime

	if IsWeekdayCycle(p.Cycle) {
		for i := 0; i < maxDaySteps; i++ {
			cur = cur.AddDate(0, 0, 1)
			if isWorkDay(p, cur, cal) && cur.After(after) {
				return cur, nil
			}
		}
		return time.Time{}, fmt.Errorf("计算下一次提醒时间失败（%s）", model.CycleTitle(p.Cycle))
	}

	// 时分周期用固定步长快速跳过，避免长时间停机后大量循环
	if step, ok := fixedStep(p.Cycle, p.CycleNum); ok {
		if after.After(cur) {
			steps := int64(after.Sub(cur)/step) + 1
			cur = cur.Add(time.Duration(steps) * step)
		} else {
			cur = cur.Add(step)
		}
		return cur, nil
	}

	for i := 0; i < 200000; i++ {
		cur = AddCycle(cur, p.Cycle, p.CycleNum)
		if cur.After(after) {
			return cur, nil
		}
	}
	return time.Time{}, errors.New("计算下一次提醒时间失败")
}

// AdvanceOne 推进一步：先补足额外提醒，再进入下一个主提醒版本
func AdvanceOne(p *model.Plan, cal *holiday.Calendar) error {
	if p.Finished {
		return nil
	}
	if p.VersionCount < p.RepeatNum {
		p.VersionCount++
		return nil
	}

	// 下一个主提醒必须晚于刚触发的这一次提醒，避免与额外提醒时间重合
	last := Occurrence(p)
	p.Version++
	p.VersionCount = 0

	next, err := NextMain(p, last, cal)
	if err != nil {
		return err
	}
	p.MainTime = next
	if p.StopTime != nil && next.After(*p.StopTime) {
		p.Finished = true
	}
	return nil
}

// FastForward 跳过早于 after 的历史提醒，返回跳过次数
func FastForward(p *model.Plan, after time.Time, cal *holiday.Calendar) (int, error) {
	n := 0
	for !p.Finished && n < 1000000 {
		if !Occurrence(p).Before(after) {
			return n, nil
		}
		if err := AdvanceOne(p, cal); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// Preview 预览从当前时间起的 count 次提醒时间
func Preview(p *model.Plan, count int, cal *holiday.Calendar) ([]time.Time, error) {
	c := p.Clone()
	now := time.Now()
	for i := 0; i < 1000000 && !c.Finished && !Occurrence(c).After(now); i++ {
		if err := AdvanceOne(c, cal); err != nil {
			return nil, err
		}
	}
	out := make([]time.Time, 0, count)
	for len(out) < count && !c.Finished {
		out = append(out, Occurrence(c))
		if err := AdvanceOne(c, cal); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Iterate 遍历 [from, to] 区间内的提醒时间，最多推进 maxSteps 次；fn 返回 false 时提前结束
func Iterate(p *model.Plan, from, to time.Time, cal *holiday.Calendar, maxSteps int, fn func(time.Time) bool) {
	c := p.Clone()
	if c.Finished || c.MainTime.IsZero() || to.Before(from) {
		return
	}
	if maxSteps <= 0 {
		maxSteps = 1000000
	}
	for i := 0; i < maxSteps && !c.Finished; i++ {
		occ := Occurrence(c)
		if occ.After(to) {
			return
		}
		if !occ.Before(from) && !fn(occ) {
			return
		}
		if err := AdvanceOne(c, cal); err != nil {
			return
		}
	}
}

// Range 返回 [from, to] 区间内的提醒时间，limit<=0 表示不限制
func Range(p *model.Plan, from, to time.Time, cal *holiday.Calendar, limit int) []time.Time {
	out := make([]time.Time, 0, 32)
	Iterate(p, from, to, cal, 1000000, func(t time.Time) bool {
		out = append(out, t)
		return limit <= 0 || len(out) < limit
	})
	return out
}

// Reschedule 节假日数据更新后，把落在休息日的主提醒顺延到下一个工作日
func Reschedule(p *model.Plan, cal *holiday.Calendar) {
	if !IsWeekdayCycle(p.Cycle) || p.Finished || p.MainTime.IsZero() {
		return
	}
	for i := 0; i < maxDaySteps && !isWorkDay(p, p.MainTime, cal); i++ {
		p.MainTime = p.MainTime.AddDate(0, 0, 1)
	}
	if p.StopTime != nil && p.MainTime.After(*p.StopTime) {
		p.Finished = true
	}
}

// isWorkDay 判断某天是否属于该计划的工作日；法定节假日优先（休=休息，班=上班）
func isWorkDay(p *model.Plan, day time.Time, cal *holiday.Calendar) bool {
	if cal != nil {
		if cal.IsRest(day) {
			return false
		}
		if cal.IsWork(day) {
			return true
		}
	}
	wd := day.Weekday()
	switch p.Cycle {
	case model.CycleWorkday:
		return wd >= time.Monday && wd <= time.Friday
	case model.CycleSixDay:
		return wd >= time.Monday && wd <= time.Saturday
	case model.CycleSmallWeek, model.CycleBigWeek:
		if wd == time.Sunday {
			return false
		}
		if wd != time.Saturday {
			return true
		}
		// 周六是否上班由“距离起始周相差几周”的奇偶决定
		weeks := (dayNumber(startOfWeek(day)) - dayNumber(startOfWeek(p.StartTime))) / 7
		even := weeks%2 == 0
		if p.Cycle == model.CycleSmallWeek {
			// 起始周为小周：当周及每隔 2 周的周六上班
			return even
		}
		// 起始周为大周：隔 1 周的周六上班
		return !even
	}
	return false
}

// startOfWeek 返回所在周的周一 00:00
func startOfWeek(t time.Time) time.Time {
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	return t.AddDate(0, 0, -(wd - 1))
}

// dayNumber 以 UTC 日期计算天数序号，避免时区/夏令时影响
func dayNumber(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

func fixedStep(cycle string, num int) (time.Duration, bool) {
	if num <= 0 {
		num = 1
	}
	switch cycle {
	case model.CycleHour:
		return time.Duration(num) * time.Hour, true
	case model.CycleMinute:
		return time.Duration(num) * time.Minute, true
	}
	return 0, false
}

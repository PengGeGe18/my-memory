package schedule

import (
	"testing"
	"time"

	"local-reminder/internal/holiday"
	"local-reminder/internal/model"
)

func at(y int, m time.Month, d, hh, mm int) time.Time {
	return time.Date(y, m, d, hh, mm, 0, 0, time.Local)
}

func newPlan(cycle string, start time.Time) *model.Plan {
	return newPlanWithCal(cycle, start, nil)
}

func newPlanWithCal(cycle string, start time.Time, cal *holiday.Calendar) *model.Plan {
	p := &model.Plan{Cycle: cycle, CycleNum: 1, StartTime: start, Version: 1}
	p.MainTime = FirstMain(p, cal)
	return p
}

func TestWorkdayNextIsMonday(t *testing.T) {
	// 2026-12-11 是周五
	p := newPlan(model.CycleWorkday, at(2026, 12, 11, 9, 0))
	next, err := NextMain(p, p.MainTime, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := at(2026, 12, 14, 9, 0) // 下周一
	if !next.Equal(want) {
		t.Fatalf("工作日下一次提醒 = %v, 期望 %v", next, want)
	}
}

func TestSixDaySaturdayWorks(t *testing.T) {
	// 2026-12-12 是周六
	p := newPlan(model.CycleSixDay, at(2026, 12, 12, 9, 0))
	if !p.MainTime.Equal(at(2026, 12, 12, 9, 0)) {
		t.Fatalf("单休周六应可提醒, 实际 %v", p.MainTime)
	}
	next, err := NextMain(p, p.MainTime, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 周日跳过，下周一提醒
	if !next.Equal(at(2026, 12, 14, 9, 0)) {
		t.Fatalf("单休下一次提醒 = %v", next)
	}
}

func TestSmallWeekSaturdayPattern(t *testing.T) {
	// 起始周（2026-12-07 起）为小周：本周六上班，下周六休息
	p := newPlan(model.CycleSmallWeek, at(2026, 12, 7, 9, 0))
	if !isWorkDay(p, at(2026, 12, 12, 9, 0), nil) {
		t.Fatal("小周当周周六应上班")
	}
	if isWorkDay(p, at(2026, 12, 19, 9, 0), nil) {
		t.Fatal("小周次周周六应休息")
	}
	next, err := NextMain(p, at(2026, 12, 18, 9, 0), nil) // 周五
	if err != nil {
		t.Fatal(err)
	}
	if !next.Equal(at(2026, 12, 21, 9, 0)) { // 周六日跳过，周一
		t.Fatalf("小周下一次提醒 = %v", next)
	}
}

func TestBigWeekSaturdayPattern(t *testing.T) {
	// 起始周为大周：本周周六休息，下周六上班
	p := newPlan(model.CycleBigWeek, at(2026, 12, 7, 9, 0))
	if isWorkDay(p, at(2026, 12, 12, 9, 0), nil) {
		t.Fatal("大周当周周六应休息")
	}
	if !isWorkDay(p, at(2026, 12, 19, 9, 0), nil) {
		t.Fatal("大周次周周六应上班")
	}
	start := newPlan(model.CycleBigWeek, at(2026, 12, 12, 9, 0))
	if !start.MainTime.Equal(at(2026, 12, 14, 9, 0)) {
		t.Fatalf("大周周六起始应顺延到周一, 实际 %v", start.MainTime)
	}
}

func TestMonth2AndDay2(t *testing.T) {
	p := newPlan(model.CycleMonth2, at(2026, 12, 10, 9, 0))
	next, err := NextMain(p, p.MainTime, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !next.Equal(at(2027, 2, 10, 9, 0)) {
		t.Fatalf("每2月下一次 = %v", next)
	}

	d := newPlan(model.CycleDay2, at(2026, 12, 10, 9, 0))
	nd, err := NextMain(d, d.MainTime, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !nd.Equal(at(2026, 12, 12, 9, 0)) {
		t.Fatalf("每2日下一次 = %v", nd)
	}
}

func TestMultipleReminders(t *testing.T) {
	p := newPlan(model.CycleDay, at(2026, 12, 10, 9, 0))
	p.RepeatNum = 2
	p.RepeatType = model.CycleMinute

	want := []time.Time{
		at(2026, 12, 10, 9, 0),
		at(2026, 12, 10, 9, 1),
		at(2026, 12, 10, 9, 2),
		at(2026, 12, 11, 9, 0),
	}
	for i, w := range want {
		got := Occurrence(p)
		if !got.Equal(w) {
			t.Fatalf("第 %d 次提醒 = %v, 期望 %v", i+1, got, w)
		}
		if err := AdvanceOne(p, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRepeatEqualsCycleNoDuplicate(t *testing.T) {
	// 每分钟提醒 + 额外提醒间隔 1 分钟，时间不应重复
	p := newPlan(model.CycleMinute, at(2026, 12, 10, 9, 0))
	p.RepeatNum = 1
	p.RepeatType = model.CycleMinute
	for i := 0; i < 4; i++ {
		want := at(2026, 12, 10, 9, i)
		if got := Occurrence(p); !got.Equal(want) {
			t.Fatalf("第 %d 次提醒 = %v, 期望 %v", i+1, got, want)
		}
		if err := AdvanceOne(p, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFastForwardSkipsPast(t *testing.T) {
	p := newPlan(model.CycleMinute, at(2026, 1, 1, 0, 0))
	now := at(2026, 1, 2, 0, 0)
	skipped, err := FastForward(p, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if skipped != 1440 {
		t.Fatalf("应跳过 1440 次, 实际 %d", skipped)
	}
	if scheduleOcc := Occurrence(p); scheduleOcc.Before(now) {
		t.Fatalf("快进后提醒时间仍早于 now: %v", scheduleOcc)
	}
}

func TestStopTimeFinishes(t *testing.T) {
	// 提醒时间可等于停止时间，超过后计划结束
	stop := at(2026, 12, 10, 9, 0)
	p := newPlan(model.CycleDay, at(2026, 12, 10, 9, 0))
	p.StopTime = &stop
	if err := AdvanceOne(p, nil); err != nil {
		t.Fatal(err)
	}
	if !p.Finished {
		t.Fatal("超过停止时间的计划应标记结束")
	}
}

func restCalendar(days ...string) *holiday.Calendar {
	entries := make(map[string]string, len(days))
	for _, d := range days {
		entries[d] = holiday.KindRest
	}
	return &holiday.Calendar{Entries: entries}
}

func TestWorkdaySkipsStatutoryHoliday(t *testing.T) {
	// 2026-12-10 周四被标记为休
	cal := restCalendar("20261210")
	p := newPlanWithCal(model.CycleWorkday, at(2026, 12, 9, 9, 0), cal)
	next, err := NextMain(p, p.MainTime, cal)
	if err != nil {
		t.Fatal(err)
	}
	if !next.Equal(at(2026, 12, 11, 9, 0)) {
		t.Fatalf("法定休息日应跳过, 下一次 = %v", next)
	}
}

func TestStatutoryWorkdayOnSaturday(t *testing.T) {
	// 2026-12-12 周六为调休上班日
	cal := &holiday.Calendar{Entries: map[string]string{"20261212": holiday.KindWork}}
	p := newPlanWithCal(model.CycleWorkday, at(2026, 12, 11, 9, 0), cal)
	next, err := NextMain(p, p.MainTime, cal)
	if err != nil {
		t.Fatal(err)
	}
	if !next.Equal(at(2026, 12, 12, 9, 0)) {
		t.Fatalf("调休上班日应提醒, 下一次 = %v", next)
	}
}

func TestRange(t *testing.T) {
	p := newPlan(model.CycleDay, at(2026, 12, 10, 9, 0))
	got := Range(p, at(2026, 12, 10, 8, 0), at(2026, 12, 13, 23, 0), nil, 0)
	if len(got) != 4 {
		t.Fatalf("区间内应有 4 次提醒, 实际 %d: %v", len(got), got)
	}
	if !got[0].Equal(at(2026, 12, 10, 9, 0)) || !got[3].Equal(at(2026, 12, 13, 9, 0)) {
		t.Fatalf("区间提醒时间不正确: %v", got)
	}
	if limited := Range(p, at(2026, 12, 10, 8, 0), at(2026, 12, 13, 23, 0), nil, 2); len(limited) != 2 {
		t.Fatalf("limit 不生效, 实际 %d", len(limited))
	}
}

func TestRescheduleAfterHolidayUpdate(t *testing.T) {
	// 节假日数据更新后，已排定的主提醒落在休息日应顺延
	p := newPlan(model.CycleWorkday, at(2026, 12, 10, 9, 0))
	Reschedule(p, restCalendar("20261210"))
	if !p.MainTime.Equal(at(2026, 12, 11, 9, 0)) {
		t.Fatalf("应顺延到 12-11, 实际 %v", p.MainTime)
	}
}

func TestHolidayOverridesSaturdayRules(t *testing.T) {
	// 单休计划遇到法定休息的周六应跳过
	cal := restCalendar("20261212")
	p := newPlanWithCal(model.CycleSixDay, at(2026, 12, 11, 9, 0), cal)
	next, err := NextMain(p, p.MainTime, cal)
	if err != nil {
		t.Fatal(err)
	}
	if !next.Equal(at(2026, 12, 14, 9, 0)) {
		t.Fatalf("法定休息的周六应跳过, 下一次 = %v", next)
	}

	// 小周当周周六法定休息，也应跳过
	small := newPlanWithCal(model.CycleSmallWeek, at(2026, 12, 7, 9, 0), cal)
	next, err = NextMain(small, at(2026, 12, 11, 9, 0), cal)
	if err != nil {
		t.Fatal(err)
	}
	if !next.Equal(at(2026, 12, 14, 9, 0)) {
		t.Fatalf("小周法定休息的周六应跳过, 下一次 = %v", next)
	}
}

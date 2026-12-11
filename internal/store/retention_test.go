package store

import (
	"fmt"
	"testing"
	"time"

	"local-reminder/internal/model"
)

func TestRetentionPerPlan(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 60; i++ {
		if err := s.AppendLog(&model.LogEntry{
			PlanID:    "p1",
			Time:      time.Now(),
			OccurTime: time.Now(),
			Title:     fmt.Sprintf("t%d", i),
		}); err != nil {
			t.Fatal(err)
		}
	}
	logs, err := s.TailLogs(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != MaxLogsPerPlan {
		t.Fatalf("p1 保留 %d 条，期望 %d", len(logs), MaxLogsPerPlan)
	}
	if logs[0].Title != "t10" || logs[len(logs)-1].Title != "t59" {
		t.Fatalf("保留区间错误: %s ~ %s", logs[0].Title, logs[len(logs)-1].Title)
	}

	var batch []*model.LogEntry
	for i := 0; i < 120; i++ {
		batch = append(batch, &model.LogEntry{PlanID: "p2", Time: time.Now(), OccurTime: time.Now()})
	}
	if err := s.AppendLogs(batch); err != nil {
		t.Fatal(err)
	}
	logs, _ = s.TailLogs(0)
	if len(logs) != MaxLogsPerPlan*2 {
		t.Fatalf("总计 %d 条，期望 %d", len(logs), MaxLogsPerPlan*2)
	}
}

package ui

import (
	"fmt"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"local-reminder/internal/model"
	"local-reminder/internal/store"
)

func TestMetrics(t *testing.T) {
	test.NewApp()
	txt := macText("喝水提醒", 16, fyne.TextStyle{Bold: true}, macLabel)
	fmt.Println("title", txt.MinSize())
	st, _ := store.Open(t.TempDir())
	u := &appUI{st: st, page: "list"}
	p := &model.Plan{ID: "a", Title: "喝水提醒", Enabled: true, Cycle: model.CycleWorkday,
		CycleNum: 1, MainTime: time.Now().Add(time.Hour), Version: 1}
	c := planCard(u, p, func() {}, 0, nil, nil, nil)
	fmt.Println("card", c.MinSize())
	sp := statusPill("启用中", macGreenText, macGreenBg)
	fmt.Println("pill", sp.MinSize())
}

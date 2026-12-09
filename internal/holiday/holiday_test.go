package holiday

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const sampleICS = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Apple Inc.//iOS 17.0//EN
BEGIN:VEVENT
UID:holiday-1
DTSTAMP:20260901T000000Z
DTSTART;VALUE=DATE:20261001
DTEND;VALUE=DATE:20261008
SUMMARY:国庆节（
 休）
END:VEVENT
BEGIN:VEVENT
UID:holiday-2
DTSTART;VALUE=DATE:20261010
DTEND;VALUE=DATE:20261011
SUMMARY:国庆节调休（班）
END:VEVENT
BEGIN:VEVENT
UID:other
DTSTART;VALUE=DATE:20261011
SUMMARY:普通事件
END:VEVENT
END:VCALENDAR
`

func TestParse(t *testing.T) {
	entries, err := Parse(strings.NewReader(sampleICS))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 8 {
		t.Fatalf("应解析 8 天, 实际 %d: %v", len(entries), entries)
	}
	for d := 1; d <= 7; d++ {
		key := time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC).Format(dateLayout)
		if entries[key] != KindRest {
			t.Fatalf("%s 应为休, 实际 %q", key, entries[key])
		}
	}
	if entries["20261010"] != KindWork {
		t.Fatalf("20261010 应为班, 实际 %q", entries["20261010"])
	}
	if _, ok := entries["20261011"]; ok {
		t.Fatal("无关事件不应被解析")
	}
}

func TestCalendarQueries(t *testing.T) {
	entries, err := Parse(strings.NewReader(sampleICS))
	if err != nil {
		t.Fatal(err)
	}
	cal := &Calendar{Entries: entries}
	if !cal.IsRest(time.Date(2026, 10, 1, 9, 0, 0, 0, time.Local)) {
		t.Fatal("2026-10-01 应为休息日")
	}
	if !cal.IsWork(time.Date(2026, 10, 10, 9, 0, 0, 0, time.Local)) {
		t.Fatal("2026-10-10 应为调休上班日")
	}
	if cal.Get(time.Date(2026, 10, 11, 0, 0, 0, 0, time.Local)) != "" {
		t.Fatal("2026-10-11 应无标记")
	}
	if len(cal.Upcoming(time.Date(2026, 10, 2, 0, 0, 0, 0, time.Local), 3)) != 3 {
		t.Fatal("Upcoming 限制条数不生效")
	}
}

func TestDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sampleICS))
	}))
	defer srv.Close()

	cal, err := Download(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if cal.Count() != 8 || cal.Source != srv.URL {
		t.Fatalf("下载结果不正确: %+v", cal)
	}
}

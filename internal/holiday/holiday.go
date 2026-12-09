package holiday

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// DefaultURL 苹果 iCloud 中国法定节假日日历
const DefaultURL = "https://calendars.icloud.com/holiday/cn_zh.ics"

// 节假日类型
const (
	KindRest = "休"
	KindWork = "班"
)

const dateLayout = "20060102"

// Calendar 法定节假日日历，key 为 yyyymmdd
type Calendar struct {
	Source    string            `json:"source"`
	UpdatedAt time.Time         `json:"updatedAt"`
	Entries   map[string]string `json:"entries"`
}

// Entry 单条节假日
type Entry struct {
	Date string
	Kind string
}

// Count 条目数量
func (c *Calendar) Count() int {
	if c == nil {
		return 0
	}
	return len(c.Entries)
}

// Get 获取某天的类型（"休"/"班"/空）
func (c *Calendar) Get(day time.Time) string {
	if c == nil || c.Entries == nil {
		return ""
	}
	return c.Entries[day.Format(dateLayout)]
}

// IsRest 是否法定休息日
func (c *Calendar) IsRest(day time.Time) bool { return c.Get(day) == KindRest }

// IsWork 是否法定调休上班日
func (c *Calendar) IsWork(day time.Time) bool { return c.Get(day) == KindWork }

// Upcoming 返回 from 起（含当天）之后按日期排序的节假日，limit<=0 表示不限制
func (c *Calendar) Upcoming(from time.Time, limit int) []Entry {
	if c == nil || len(c.Entries) == 0 {
		return nil
	}
	start := from.Format(dateLayout)
	keys := make([]string, 0, len(c.Entries))
	for k := range c.Entries {
		if k >= start {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if limit > 0 && len(keys) > limit {
		keys = keys[:limit]
	}
	out := make([]Entry, 0, len(keys))
	for _, k := range keys {
		out = append(out, Entry{Date: k, Kind: c.Entries[k]})
	}
	return out
}

// Download 拉取并解析节假日日历
func Download(ctx context.Context, url string) (*Calendar, error) {
	if url == "" {
		url = DefaultURL
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; local-reminder/1.0)")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求节假日数据失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("节假日数据返回 HTTP %d", resp.StatusCode)
	}

	entries, err := Parse(resp.Body)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("节假日数据为空")
	}
	return &Calendar{Source: url, UpdatedAt: time.Now(), Entries: entries}, nil
}

// Parse 解析 ICS 日历中带（休）/（班）的事件
func Parse(r io.Reader) (map[string]string, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	// 先做行折叠还原：以空格或制表符开头的行是上一行的续行
	var lines []string
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		if (line[0] == ' ' || line[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += strings.TrimLeft(line, " \t")
			continue
		}
		lines = append(lines, line)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	entries := make(map[string]string)
	inEvent := false
	var summary, start, end string

	flush := func() {
		if summary == "" || start == "" {
			return
		}
		kind := ""
		switch {
		case strings.Contains(summary, "（休）"):
			kind = KindRest
		case strings.Contains(summary, "（班）"):
			kind = KindWork
		}
		if kind == "" {
			return
		}
		s, ok := parseDate(start)
		if !ok {
			return
		}
		entries[s.Format(dateLayout)] = kind
		// DTEND 为结束日（不含），逐天标记区间内的日期
		e, ok := parseDate(end)
		if !ok {
			return
		}
		for d := s.AddDate(0, 0, 1); d.Before(e); d = d.AddDate(0, 0, 1) {
			entries[d.Format(dateLayout)] = kind
		}
	}

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		upper := strings.ToUpper(line)
		switch {
		case upper == "BEGIN:VEVENT":
			inEvent = true
			summary, start, end = "", "", ""
		case upper == "END:VEVENT":
			flush()
			inEvent = false
		case inEvent:
			name, value, ok := splitProperty(line)
			if !ok {
				continue
			}
			switch strings.ToUpper(name) {
			case "SUMMARY":
				summary = unescape(value)
			case "DTSTART":
				start = value
			case "DTEND":
				end = value
			}
		}
	}
	return entries, nil
}

// splitProperty 拆分 "NAME;PARAM=VALUE:VALUE"
func splitProperty(line string) (name, value string, ok bool) {
	idx := strings.Index(line, ":")
	if idx < 0 {
		return "", "", false
	}
	head := line[:idx]
	value = line[idx+1:]
	if i := strings.Index(head, ";"); i >= 0 {
		head = head[:i]
	}
	return strings.TrimSpace(head), strings.TrimSpace(value), true
}

// parseDate 解析 DTSTART/DTEND 中的日期，兼容 20260101 与 20260101T000000Z
func parseDate(v string) (time.Time, bool) {
	v = strings.TrimSpace(v)
	if len(v) < 8 {
		return time.Time{}, false
	}
	t, err := time.Parse(dateLayout, v[:8])
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func unescape(s string) string {
	return strings.NewReplacer(`\,`, ",", `\;`, ";", `\n`, " ", `\N`, " ").Replace(s)
}

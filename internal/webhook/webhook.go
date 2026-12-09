package webhook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// 通知类型
const (
	TypeAuto     = "auto"
	TypeGeneric  = "generic"
	TypeDingTalk = "dingtalk"
	TypeWeCom    = "wecom"
	TypeFeishu   = "feishu"
)

// Message 提醒消息
type Message struct {
	PlanID       string
	Title        string
	Content      string
	Time         time.Time
	Version      int
	VersionCount int
}

// ValidType 是否为合法的 Webhook 类型
func ValidType(t string) bool {
	switch t {
	case TypeAuto, TypeGeneric, TypeDingTalk, TypeWeCom, TypeFeishu:
		return true
	}
	return false
}

// Detect 根据地址自动识别 Webhook 类型
func Detect(url string) string {
	lower := strings.ToLower(url)
	switch {
	case strings.Contains(lower, "dingtalk"):
		return TypeDingTalk
	case strings.Contains(lower, "qyapi.weixin.qq.com"), strings.Contains(lower, "wecom"):
		return TypeWeCom
	case strings.Contains(lower, "feishu"), strings.Contains(lower, "larksuite"):
		return TypeFeishu
	}
	return TypeGeneric
}

// Send 发送 Webhook 通知
func Send(url, typ string, msg Message) error {
	if typ == "" || typ == TypeAuto {
		typ = Detect(url)
	}
	payload, err := buildPayload(typ, msg)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, snippet(body))
	}

	// 钉钉/企业微信/飞书成功时返回 errcode/code = 0，非 0 视为失败
	var probe struct {
		ErrCode *int `json:"errcode"`
		Code    *int `json:"code"`
	}
	if json.Unmarshal(body, &probe) == nil {
		if probe.ErrCode != nil && *probe.ErrCode != 0 {
			return fmt.Errorf("Webhook 返回错误: %s", snippet(body))
		}
		if probe.Code != nil && *probe.Code != 0 {
			return fmt.Errorf("Webhook 返回错误: %s", snippet(body))
		}
	}
	return nil
}

func buildPayload(typ string, m Message) ([]byte, error) {
	text := buildText(m)
	switch typ {
	case TypeDingTalk, TypeWeCom:
		return json.Marshal(map[string]any{
			"msgtype": "text",
			"text":    map[string]string{"content": text},
		})
	case TypeFeishu:
		return json.Marshal(map[string]any{
			"msg_type": "text",
			"content":  map[string]string{"text": text},
		})
	default:
		return json.Marshal(map[string]any{
			"title":        m.Title,
			"content":      m.Content,
			"text":         text,
			"planId":       m.PlanID,
			"time":         m.Time.Format(time.RFC3339),
			"version":      m.Version,
			"versionCount": m.VersionCount,
		})
	}
}

func buildText(m Message) string {
	lines := []string{m.Title}
	if m.Content != "" {
		lines = append(lines, m.Content)
	}
	lines = append(lines, "提醒时间: "+m.Time.Format("2006-01-02 15:04:05"))
	if m.VersionCount > 0 {
		lines = append(lines, fmt.Sprintf("第 %d 次重复提醒", m.VersionCount))
	}
	return strings.Join(lines, "\n")
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	r := []rune(s)
	if len(r) > 200 {
		return string(r[:200]) + "..."
	}
	return s
}

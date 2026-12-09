package webhook

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func sampleMessage() Message {
	return Message{
		PlanID:  "abcd1234",
		Title:   "测试提醒",
		Content: "请喝水",
		Time:    time.Date(2026, 12, 10, 9, 0, 0, 0, time.Local),
	}
}

func TestDetect(t *testing.T) {
	cases := map[string]string{
		"https://oapi.dingtalk.com/robot/send?access_token=x":    TypeDingTalk,
		"https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=x": TypeWeCom,
		"https://open.feishu.cn/open-apis/bot/v2/hook/x":         TypeFeishu,
		"https://example.com/hook":                               TypeGeneric,
	}
	for url, want := range cases {
		if got := Detect(url); got != want {
			t.Fatalf("Detect(%q) = %s, 期望 %s", url, got, want)
		}
	}
}

func TestSendGenericPayload(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	if err := Send(srv.URL, TypeAuto, sampleMessage()); err != nil {
		t.Fatal(err)
	}
	if body["title"] != "测试提醒" || body["planId"] != "abcd1234" {
		t.Fatalf("通用 Webhook 载荷不正确: %v", body)
	}
	if !strings.Contains(body["text"].(string), "请喝水") {
		t.Fatalf("通用 Webhook 文本不正确: %v", body["text"])
	}
}

func TestSendDingTalkPayload(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer srv.Close()

	if err := Send(srv.URL, TypeDingTalk, sampleMessage()); err != nil {
		t.Fatal(err)
	}
	if body["msgtype"] != "text" {
		t.Fatalf("钉钉载荷不正确: %v", body)
	}
}

func TestSendErrCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":310000,"errmsg":"invalid token"}`))
	}))
	defer srv.Close()

	if err := Send(srv.URL, TypeDingTalk, sampleMessage()); err == nil {
		t.Fatal("errcode 非 0 时应返回错误")
	}
}

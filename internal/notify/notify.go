package notify

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// Send 发送系统通知；返回错误表示当前环境无法弹出系统通知，调用方应退回控制台输出
func Send(title, body string) error {
	switch runtime.GOOS {
	case "darwin":
		return sendDarwin(title, body)
	case "linux":
		return sendLinux(title, body)
	default:
		return fmt.Errorf("当前系统不支持系统通知: %s", runtime.GOOS)
	}
}

// sendDarwin 通过 osascript 调用 macOS 通知中心
func sendDarwin(title, body string) error {
	script := fmt.Sprintf("display notification %s with title %s", appleScriptString(body), appleScriptString(title))
	cmd := exec.Command("osascript", "-")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("osascript 发送通知失败: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// sendLinux 通过 notify-send（libnotify）发送桌面通知
func sendLinux(title, body string) error {
	if _, err := exec.LookPath("notify-send"); err != nil {
		return fmt.Errorf("未安装 notify-send: %w", err)
	}
	if out, err := exec.Command("notify-send", title, body).CombinedOutput(); err != nil {
		return fmt.Errorf("notify-send 发送通知失败: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// appleScriptString 将文本转成 AppleScript 字符串字面量
func appleScriptString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

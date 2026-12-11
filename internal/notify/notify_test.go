package notify

import "testing"

func TestAppleScriptString(t *testing.T) {
	cases := map[string]string{
		`喝水提醒`:       `"喝水提醒"`,
		`说 "你好"`:     `"说 \"你好\""`,
		`C:\path\to`: `"C:\\path\\to"`,
	}
	for in, want := range cases {
		if got := appleScriptString(in); got != want {
			t.Errorf("appleScriptString(%q) = %s, 期望 %s", in, got, want)
		}
	}
}

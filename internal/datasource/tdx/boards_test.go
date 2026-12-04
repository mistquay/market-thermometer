package tdx

import "testing"

// T1：成分股代码统一六位纯数字，去前缀、丢弃伪代码（外部文本按纯文本处理）。
func TestNormalizeMemberCode(t *testing.T) {
	cases := map[string]string{
		"600000":   "600000",
		" 000001 ": "000001",
		"SH600519": "600519",
		"sz300750": "300750",
		"BJ920319": "920319",
		"880301":   "880301", // 六位数字原样保留（是否板块伪代码由同步侧口径决定）
		"60000":    "",
		"6000000":  "",
		"60000A":   "",
		"":         "",
		"SH60000":  "",
	}
	for raw, want := range cases {
		if got := normalizeMemberCode(raw); got != want {
			t.Fatalf("normalizeMemberCode(%q)=%q，want %q", raw, got, want)
		}
	}
}

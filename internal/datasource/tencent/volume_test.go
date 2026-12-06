package tencent

import "testing"

func TestVolumeToShares(t *testing.T) {
	cases := []struct {
		code string
		in   float64
		want float64
	}{
		{"688981", 58225089, 58225089}, // 科创板：腾讯返回股
		{"sh689009", 1200, 1200},       // 科创板 CDR 带前缀
		{"600519", 57515, 5751500},     // 主板：手 → 股
		{"300750", 10, 1000},           // 创业板
		{"588000", 10, 1000},           // 科创板 ETF 仍是手
		{"000688", 10, 1000},           // 科创50 指数代码不是科创板个股
		{"sz000001", 3, 300},
	}
	for _, c := range cases {
		if got := VolumeToShares(c.code, c.in); got != c.want {
			t.Errorf("VolumeToShares(%q,%v)=%v want %v", c.code, c.in, got, c.want)
		}
	}
}

package main

import "testing"

func TestParseProbeSec(t *testing.T) {
	cases := []struct {
		in     string
		market uint8
		code   string
	}{
		{"600519", 1, "600519"},
		{"000001", 0, "000001"},
		{"sh000001", 1, "000001"},
		{"SZ399006", 0, "399006"},
		{"300750", 0, "300750"},
		{"688981", 1, "688981"},
		{"510300", 1, "510300"},
		{"159915", 0, "159915"},
		{"920005", 2, "920005"},
		{"bj899050", 2, "899050"},
		{"430047", 2, "430047"},
	}
	for _, c := range cases {
		got, err := parseProbeSec(c.in)
		if err != nil || got.Market != c.market || got.Code != c.code {
			t.Errorf("%s 应解析为 %d:%s，得到 %+v %v", c.in, c.market, c.code, got, err)
		}
	}
	for _, bad := range []string{"", "60051", "sh60051x", "abcdef"} {
		if _, err := parseProbeSec(bad); err == nil {
			t.Errorf("%q 应报错", bad)
		}
	}
}

func TestCmdProbeUsage(t *testing.T) {
	if err := cmdProbe(nil); err == nil {
		t.Fatal("缺少子命令应返回用法错误")
	}
	if err := cmdProbe([]string{"realtime", "-rounds", "0"}); err == nil {
		t.Fatal("参数超出范围应报错，且不发起任何请求")
	}
}

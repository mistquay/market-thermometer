package csindex

import (
	"os"
	"slices"
	"testing"
)

// v4 P4：中证官网成分文件（2026-12-11 下载的 000300cons.xls 原样夹具）能解析出 300 只成分。
func TestParseConstituentsFixture(t *testing.T) {
	body, err := os.ReadFile("testdata/000300cons.xls")
	if err != nil {
		t.Fatal(err)
	}
	codes, err := ParseConstituents(body, "000300")
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 300 {
		t.Fatalf("成分只数=%d，want 300", len(codes))
	}
	for _, c := range []string{"000001", "600519", "688981"} {
		if !slices.Contains(codes, c) {
			t.Errorf("缺少 %s", c)
		}
	}
	for _, c := range codes {
		if padCode(c) != c {
			t.Fatalf("代码不规整：%q", c)
		}
	}
	// 拿错文件（指数代码不符）要报错，不能把别的指数当成沪深300。
	if _, err := ParseConstituents(body, "000510"); err == nil {
		t.Fatal("指数代码不符应报错")
	}
}

func TestReadXLSRejectsGarbage(t *testing.T) {
	for _, body := range [][]byte{nil, []byte("not an excel file"), make([]byte, 1024)} {
		if _, err := ReadXLSFirstSheet(body); err == nil {
			t.Fatalf("非 xls 输入应报错：%q", body[:min(len(body), 16)])
		}
	}
	// 合法头部 + 截断的内容：不能越界崩溃。
	body, err := os.ReadFile("testdata/000300cons.xls")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{512, 4096, len(body) / 2} {
		_, _ = ReadXLSFirstSheet(body[:n])
	}
}

func TestPadCode(t *testing.T) {
	cases := map[string]string{"1": "000001", "600519": "600519", " 300750 ": "300750", "60051A": "", "": "", "1234567": ""}
	for in, want := range cases {
		if got := padCode(in); got != want {
			t.Errorf("padCode(%q)=%q want %q", in, got, want)
		}
	}
}

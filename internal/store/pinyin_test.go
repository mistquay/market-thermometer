package store

import (
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func initialsOf(name string) string {
	out := ""
	for _, c := range nameInitials(name) {
		if c == "" {
			c = "?"
		}
		out += "[" + c + "]"
	}
	return out
}

func TestNameInitialsFromGB2312AndSupplements(t *testing.T) {
	cases := map[string]string{
		"贵州茅台":     "[g][z][m][t]",
		"宁德时代":     "[n][d][s][d]",
		"比亚迪":      "[b][y][d]",
		"招商银行":     "[z][s][y][hx]", // 多音字给出全部读音
		"长江电力":     "[cz][j][d][l]",
		"重庆啤酒":     "[zc][q][p][j]",
		"*ST康美":    "[s][t][k][m]", // 标点跳过、字母原样
		"沪深300ETF": "[h][s][3][0][0][e][t][f]",
		"鑫科材料":     "[x][k][c][l]", // 二级字走补充表
		"晟楠科技":     "[s][n][k][j]",
		"瓴":        "[?]", // 查不到的二级字视为通配
		"座":        "[z]", // 一级字库最后一个字
		"睿创微纳":     "[r][c][w][n]",
	}
	for name, want := range cases {
		if got := initialsOf(name); got != want {
			t.Errorf("%s: got %s want %s", name, got, want)
		}
	}
}

func TestMatchInitials(t *testing.T) {
	gzmt := nameInitials("贵州茅台")
	if matchInitials(gzmt, "gzmt") != 0 || matchInitials(gzmt, "gz") != 0 {
		t.Fatal("prefix should match at 0")
	}
	if matchInitials(gzmt, "mt") != 2 {
		t.Fatal("infix should match at its position")
	}
	if matchInitials(gzmt, "gzmtx") != -1 || matchInitials(gzmt, "zg") != -1 || matchInitials(gzmt, "") != -1 {
		t.Fatal("non matches")
	}
	zsyh := nameInitials("招商银行")
	if matchInitials(zsyh, "zsyh") != 0 || matchInitials(zsyh, "zsyx") != 0 {
		t.Fatal("polyphone 行 accepts both h and x")
	}
	wild := nameInitials("瓴瓴")
	if matchInitials(wild, "ab") != -1 {
		t.Fatal("a query must not match only through unknown characters")
	}
	mixed := nameInitials("瓴达")
	if matchInitials(mixed, "xd") != 0 {
		t.Fatal("unknown characters act as wildcards next to known ones")
	}
}

func TestIsPinyinQuery(t *testing.T) {
	for q, want := range map[string]bool{"gzmt": true, " GZMT ": true, "g": false, "600519": false, "gz1": false, "贵州": false, "abcdefghijklm": false} {
		if got := IsPinyinQuery(q); got != want {
			t.Errorf("%q: got %v", q, got)
		}
	}
}

func TestSearchSecuritiesByPinyinInitials(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	now := time.Now()
	if err := s.UpsertStockList(ctx, []ds.Stock{{Code: "600519", Kind: "stock"}, {Code: "600036", Kind: "stock"}, {Code: "000001", Kind: "stock"}, {Code: "300750", Kind: "stock"}}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveNames(ctx, map[string]string{"600519": "贵州茅台", "600036": "招商银行", "000001": "平安银行", "300750": "宁德时代"}, now); err != nil {
		t.Fatal(err)
	}
	codes := func(q string) []string {
		list, err := s.SearchSecurities(ctx, q, 30)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, x := range list {
			out = append(out, x.Code)
		}
		return out
	}
	if got := codes("gzmt"); len(got) != 1 || got[0] != "600519" {
		t.Fatalf("gzmt: %v", got)
	}
	if got := codes("GZMT"); len(got) != 1 || got[0] != "600519" {
		t.Fatalf("upper case: %v", got)
	}
	// 中间命中也算（招商银行、平安银行的“银行”）。
	if got := codes("yh"); len(got) != 2 {
		t.Fatalf("yh: %v", got)
	}
	if got := codes("zsyh"); len(got) != 1 || got[0] != "600036" {
		t.Fatalf("zsyh: %v", got)
	}
	if got := codes("ndsd"); len(got) != 1 || got[0] != "300750" {
		t.Fatalf("ndsd: %v", got)
	}
	// 数字和中文仍走代码与名称匹配，不触发拼音。
	if got := codes("600519"); len(got) != 1 || got[0] != "600519" {
		t.Fatalf("code: %v", got)
	}
	if got := codes("茅台"); len(got) != 1 || got[0] != "600519" {
		t.Fatalf("name: %v", got)
	}
	// 改名后索引随名称缓存失效。
	if err := s.SaveNames(ctx, map[string]string{"600519": "茅台集团"}, now); err != nil {
		t.Fatal(err)
	}
	if got := codes("gzmt"); len(got) != 0 {
		t.Fatalf("renamed: %v", got)
	}
	if got := codes("mtjt"); len(got) != 1 || got[0] != "600519" {
		t.Fatalf("new name: %v", got)
	}
}

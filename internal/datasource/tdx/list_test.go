package tdx

import (
	"context"
	"errors"
	"fmt"
	"testing"

	ds "market-thermometer/internal/datasource"
)

// fakePager 按市场返回固定行，每页 pageRows 条，翻完后返回空页；记录每个市场被请求的页数。
type fakePager struct {
	rows     map[uint8][]securityRow
	pageRows int
	calls    map[uint8]int
	failAt   map[uint8]uint32
}

func (f *fakePager) page(m uint8, start uint32) ([]securityRow, error) {
	if f.calls == nil {
		f.calls = map[uint8]int{}
	}
	f.calls[m]++
	if at, ok := f.failAt[m]; ok && start >= at {
		return nil, errors.New("boom")
	}
	all := f.rows[m]
	if int(start) >= len(all) {
		return nil, nil
	}
	end := min(int(start)+f.pageRows, len(all))
	return all[start:end], nil
}

func TestListMarketsThreeMarkets(t *testing.T) {
	f := &fakePager{pageRows: 2, rows: map[uint8][]securityRow{
		listMarketSZ: {
			{"000001", "平安银行\x00\x00"}, {"399001", "深证成指"}, {"159915", "创业板ETF"},
			{"600000", "错市场的沪市代码"}, {"300750", " 宁德时代 "}, {"128001", "可转债"},
		},
		listMarketSH: {
			{"000001", "上证指数"}, {"600519", "贵州茅台"}, {"510300", "沪深300ETF"}, {"880991", "TDX 建设"},
		},
		listMarketBJ: {
			{"899050", "北证50"}, {"920000", "安徽凤凰"}, {"430047", "诺思兰德"}, {"810001", "其他品种"},
		},
	}}
	stocks, names, err := listMarkets(context.Background(), f.page, []uint8{listMarketSZ, listMarketSH, listMarketBJ})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"000001": "平安银行", "159915": "创业板ETF", "300750": "宁德时代",
		"600519": "贵州茅台", "510300": "沪深300ETF",
		"920000": "安徽凤凰", "430047": "诺思兰德",
	}
	if fmt.Sprint(names) != fmt.Sprint(want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	kinds := map[string]string{}
	for _, s := range stocks {
		kinds[s.Code] = s.Kind
	}
	if kinds["920000"] != ds.KindStock || kinds["510300"] != ds.KindFund || kinds["000001"] != ds.KindStock || len(kinds) != len(want) {
		t.Fatalf("kinds = %v", kinds)
	}
	// 翻到空页才结束：深市 6 行 / 每页 2 → 3 页 + 1 次空页
	if f.calls[listMarketSZ] != 4 || f.calls[listMarketBJ] != 3 {
		t.Fatalf("calls = %v", f.calls)
	}
}

func TestListMarketsShortPageDoesNotStop(t *testing.T) {
	// 服务器单页上限比请求的小（返回短页）时也要继续翻
	f := &fakePager{pageRows: 1, rows: map[uint8][]securityRow{
		listMarketSH: {{"600000", "浦发银行"}, {"600519", "贵州茅台"}, {"601398", "工商银行"}},
	}}
	_, names, err := listMarkets(context.Background(), f.page, []uint8{listMarketSH})
	if err != nil || len(names) != 3 {
		t.Fatalf("names = %v, err = %v", names, err)
	}
}

func TestListMarketsError(t *testing.T) {
	f := &fakePager{pageRows: 1, failAt: map[uint8]uint32{listMarketBJ: 1}, rows: map[uint8][]securityRow{
		listMarketBJ: {{"920000", "安徽凤凰"}, {"920001", "纬达光电"}},
	}}
	if _, _, err := listMarkets(context.Background(), f.page, []uint8{listMarketBJ}); err == nil {
		t.Fatal("want error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := listMarkets(ctx, f.page, []uint8{listMarketSH}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestListedKind(t *testing.T) {
	cases := []struct {
		m    uint8
		code string
		want string
	}{
		{listMarketSH, "000001", ""}, {listMarketSZ, "000001", ds.KindStock},
		{listMarketSZ, "600000", ""}, {listMarketSH, "600000", ds.KindStock},
		{listMarketBJ, "920118", ds.KindStock}, {listMarketBJ, "899050", ""},
		{listMarketSZ, "920118", ""}, {listMarketSH, "588000", ds.KindFund},
	}
	for _, c := range cases {
		if got := listedKind(c.m, c.code); got != c.want {
			t.Errorf("listedKind(%d,%s) = %q, want %q", c.m, c.code, got, c.want)
		}
	}
}

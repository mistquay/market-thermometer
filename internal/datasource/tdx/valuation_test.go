package tdx

import (
	"testing"
	"time"

	"github.com/bensema/gotdx/proto"
)

// 除权除息表（倒序返回）→ 股本记录（股，升序）：股本类别取变动后总股本 / 流通股本（万股 ×1e4），
// 除权除息里的送转 + 配股作为比例、派现折成每股；扩缩股等没有股本的类别不产生记录。
func TestShareChanges(t *testing.T) {
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	items := []proto.XDXRItem{
		{Date: day("2015-07-20"), Category: 2, PostFloatShares: p32(125619.78), PostTotalShares: p32(125619.78)},
		{Date: day("2015-07-17"), Category: 1, Fenhong: p32(43.74), Songzhuangu: p32(1), Peigu: p32(0)},
		{Date: day("2014-06-25"), Category: 1, Fenhong: p32(43.74), Songzhuangu: p32(0), Peigu: p32(0)},
		{Date: day("2001-08-27"), Category: 5, PreTotalShares: p32(0), PostFloatShares: p32(7150), PostTotalShares: p32(25000)},
		{Date: day("2010-01-01"), Category: 11, Suogu: p32(1.1)},
	}
	got := shareChanges(items)
	if len(got) != 4 {
		t.Fatalf("records: %+v", got)
	}
	if got[0].Date != "2001-08-27" || got[0].Total != 25000*1e4 || got[0].Float != 7150*1e4 {
		t.Fatalf("listing: %+v", got[0])
	}
	if got[1].Date != "2014-06-25" || got[1].Bonus != 0 || got[1].Cash != 4.374 {
		t.Fatalf("cash only: %+v", got[1])
	}
	if got[2].Date != "2015-07-17" || got[2].Bonus != 0.1 || got[2].Cash != 4.374 || got[2].Total != 0 {
		t.Fatalf("bonus: %+v", got[2])
	}
	if got[3].Date != "2015-07-20" || got[3].Total < 1256197000 || got[3].Total > 1256198500 {
		t.Fatalf("listed bonus shares: %+v", got[3])
	}
}

package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/valuation"
)

func vf(v float64) *float64 { return &v }

// 估值只写扩展行的四列：不动开高低与成交，空值写成 NULL（转亏后 PE 清空）；没有扩展行的日子插入只有估值的行，
// 读取时高价为 0（按“没有 OHLC”处理）。
func TestValuationStoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	bars := map[string][]ds.StockBar{
		"600519": {{Date: "2024-04-02", Close: 10, Mult: 1}, {Date: "2024-04-03", Close: 11, Mult: 1}, {Date: "2024-04-08", Close: 12, Mult: 1}},
		"510300": {{Date: "2024-04-03", Close: 4, Mult: 1}},
	}
	if err := st.SaveStockBars(ctx, "tdx", bars); err != nil {
		t.Fatal(err)
	}
	ext := map[string][]ds.StockExt{"600519": {
		{Date: "2024-04-02", Open: 9, High: 10.5, Low: 8.8, Volume: 100, Amount: 1000},
		{Date: "2024-04-03", Open: 10, High: 11.5, Low: 9.9, Volume: 200, Amount: 2000, PETTM: vf(99)},
	}}
	if err := st.SaveStockExt(ctx, ext); err != nil {
		t.Fatal(err)
	}

	shares := map[string][]ds.ShareChange{"600519": {{Date: "2001-08-27", Total: 100, Float: 80}, {Date: "2015-07-17", Bonus: 0.1}}}
	if err := st.SaveShareChanges(ctx, shares); err != nil {
		t.Fatal(err)
	}
	// 再存一次整体替换（不重复、不残留）
	shares["600519"] = append(shares["600519"], ds.ShareChange{Date: "2015-07-20", Total: 110, Float: 88})
	if err := st.SaveShareChanges(ctx, shares); err != nil {
		t.Fatal(err)
	}
	f := ds.FinFile{Name: "gpcw20231231.zip", Period: "2023-12-31", Hash: "abc"}
	reports := []ds.FinReport{{Code: "600519", Period: "2023-12-31", Published: "2024-04-03", NetProfitParent: vf(5), EquityParent: vf(100)}}
	if err := st.SaveFinFile(ctx, f, reports, time.Now()); err != nil {
		t.Fatal(err)
	}
	if files, err := st.FinFiles(ctx); err != nil || files[f.Name].Hash != "abc" || time.Since(files[f.Name].SyncedAt) > time.Minute {
		t.Fatalf("fin files: %v %v", files, err)
	}
	if codes, err := st.ShareCodes(ctx); err != nil || !codes["600519"] || len(codes) != 1 {
		t.Fatalf("share codes: %v %v", codes, err)
	}

	targets, err := st.ValuationTargets(ctx, "2024-01-01")
	if err != nil || len(targets) != 1 || targets[0].Code != "600519" || targets[0].LastBar != 20240408 || targets[0].LastVal != 0 {
		t.Fatalf("targets (stocks only): %+v %v", targets, err)
	}
	in, err := st.LoadValuationInputs(ctx, []string{"600519"}, map[string]int{"600519": 20240403})
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Bars["600519"]) != 2 || len(in.Shares["600519"]) != 3 || in.Shares["600519"][1].Bonus != 0.1 || len(in.Reports["600519"]) != 1 {
		t.Fatalf("inputs: %+v", in)
	}
	rows := valuation.Compute(in.Bars["600519"], in.Shares["600519"], in.Reports["600519"])
	n, err := st.SaveValuation(ctx, map[string][]valuation.Row{"600519": rows})
	if err != nil || n != 2 { // 04-03 更新、04-08 没有扩展行则插入
		t.Fatalf("saved %d %v", n, err)
	}
	got, err := st.StockExt(ctx, "600519")
	if err != nil || len(got) != 3 {
		t.Fatalf("ext: %+v %v", got, err)
	}
	if v := got[2]; v.Open != 0 || v.High != 0 || v.Volume != 0 || v.TotalMV == nil || *v.TotalMV != 1320 || v.PETTM == nil || *v.PETTM != 264 || *v.PB != 13.2 {
		t.Fatalf("valuation-only row: %+v", v)
	}
	e := got[1]
	// 04-03 是公告日当天，年报还不可用：PE、PB 为空（原来的 99 被清掉），市值 = 11 × 110
	if e.PETTM != nil || e.PB != nil || e.TotalMV == nil || *e.TotalMV != 1210 || *e.FloatMV != 968 || e.Open != 10 || e.Volume != 200 {
		t.Fatalf("04-03: %+v", e)
	}
	if got[0].TotalMV != nil || got[0].Open != 9 {
		t.Fatalf("04-02 untouched: %+v", got[0])
	}
	cov, err := st.ValuationCoverageAt(ctx, "2024-04-03")
	if err != nil || cov.Stocks != 1 || cov.MV != 1 || cov.PB != 0 || cov.Latest != "2024-04-08" || cov.FinCodes != 1 || cov.FinLatest != "2023-12-31" || cov.ShareCodes != 1 {
		t.Fatalf("coverage: %+v %v", cov, err)
	}
	if targets, _ := st.ValuationTargets(ctx, "2024-01-01"); targets[0].LastVal != 20240408 {
		t.Fatalf("progress: %+v", targets)
	}
	// 数据源撤掉的记录在下次保存时删除（upsert 后删旧行，不在同一事务里删后重插同一主键）
	if err := st.SaveShareChanges(ctx, map[string][]ds.ShareChange{"600519": {{Date: "2001-08-27", Total: 100, Float: 80}}}); err != nil {
		t.Fatal(err)
	}
	if in, err := st.LoadValuationInputs(ctx, []string{"600519"}, map[string]int{"600519": 20240403}); err != nil || len(in.Shares["600519"]) != 1 {
		t.Fatalf("stale shares: %+v %v", in, err)
	}
}

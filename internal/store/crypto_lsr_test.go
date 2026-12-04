package store

import (
	"context"
	"path/filepath"
	"testing"

	ds "market-thermometer/internal/datasource"
)

// X4：crypto_lsr 随 duckSchema 幂等建表，重复 Open 不报错、数据保留；long_pct/short_pct 可空。
func TestCryptoLSRTableIdempotent(t *testing.T) {
	ctx := context.Background()
	metaPath := filepath.Join(t.TempDir(), "mt.db")
	st, err := Open(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveLongShort(ctx, "okx", "BTCUSDT", "1H", []ds.LongShort{{T: 1000, Ratio: 3.9}}); err != nil {
		t.Fatal(err)
	}
	st.Close()
	st, err = Open(metaPath)
	if err != nil {
		t.Fatalf("第二次 Open 应幂等：%v", err)
	}
	defer st.Close()
	pts, err := st.LongShorts(ctx, "okx", "BTCUSDT", "1H", 0, 0)
	if err != nil || len(pts) != 1 || pts[0].Ratio != 3.9 || pts[0].LongPct != nil || pts[0].ShortPct != nil {
		t.Fatalf("pts=%+v err=%v", pts, err)
	}
}

// X4：多空比按 (venue,symbol,period,t) 覆盖更新，读取升序、venue/period 过滤、[from,to) 窗口；占比可空。
func TestLongShortStorage(t *testing.T) {
	ctx := context.Background()
	st := openPerpStore(t)
	long, short := 0.8078, 0.1922
	pts := []ds.LongShort{
		{T: 3000, Ratio: 4.2, LongPct: &long, ShortPct: &short},
		{T: 1000, Ratio: 3.9},
		{T: 2000, Ratio: 4.0, LongPct: &long, ShortPct: &short},
		{T: 1000, Ratio: 3.95},
	}
	if err := st.SaveLongShort(ctx, "binance", "BTCUSDT", "1H", pts); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveLongShort(ctx, "okx", "BTCUSDT", "1H", []ds.LongShort{{T: 1000, Ratio: 3.78}}); err != nil {
		t.Fatal(err)
	}
	all, err := st.LongShorts(ctx, "", "BTCUSDT", "", 0, 0)
	if err != nil || len(all) != 4 || all[0].T != 1000 || all[3].T != 3000 {
		t.Fatalf("all=%+v err=%v", all, err)
	}
	bin, err := st.LongShorts(ctx, "binance", "BTCUSDT", "1H", 0, 0)
	if err != nil || len(bin) != 3 || bin[0].Ratio != 3.95 || bin[0].LongPct != nil {
		t.Fatalf("覆盖更新与占比 bin=%+v err=%v", bin, err)
	}
	if bin[2].LongPct == nil || *bin[2].LongPct != long || bin[2].ShortPct == nil || *bin[2].ShortPct != short {
		t.Fatalf("占比 bin[2]=%+v", bin[2])
	}
	win, err := st.LongShorts(ctx, "binance", "BTCUSDT", "1H", 1500, 3000)
	if err != nil || len(win) != 1 || win[0].T != 2000 {
		t.Fatalf("窗口过滤 win=%+v err=%v", win, err)
	}
	none, err := st.LongShorts(ctx, "", "BTCUSDT", "1D", 0, 0)
	if err != nil || len(none) != 0 {
		t.Fatalf("period 过滤 none=%+v err=%v", none, err)
	}
	if last, err := st.LastLongShortT(ctx, "binance", "BTCUSDT", "1H"); err != nil || last != 3000 {
		t.Fatalf("LastLongShortT=%d err=%v", last, err)
	}
	if last, err := st.LastLongShortT(ctx, "okx", "ETHUSDT", "1H"); err != nil || last != 0 {
		t.Fatalf("无数据 LastLongShortT=%d err=%v", last, err)
	}
}

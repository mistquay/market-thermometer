package web

import (
	"testing"
	"time"
)

// 夹具取自 2026-12-05 本机单次探活（已截断字段、仅保留公开行情数值）。
const qtFixture688 = `v_sh688981="1~中芯国际~688981~129.25~130.00~132.50~58225089~29058108~29166981~129.24~49~129.23~5~129.22~5~129.21~220~129.20~28~129.25~172~129.26~166~129.27~35~129.28~637~129.29~2~~20261204161457~-0.75~-0.58~132.51~127.01~129.25/58225089/7517558702~58225089~751756~1.46";`
const qtFixture600 = `v_sh600519="1~贵州茅台~600519~1513.00~1485.00~1489.88~57515~34819~22696~1513.00~5~1512.44~2~1512.28~1~1512.25~2~1512.12~1~1513.66~1~1513.96~1~1514.70~4~1514.77~1~1514.88~1~~20261204161423~28.00~1.89~1519.00~1485.00~1513.00/57515/8658151399~57515~865815~0.46";`

func TestParseTencentQuoteVolumeUnitP10(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	q, err := parseTencentQuote("stock", "688981", qtFixture688, now)
	if err != nil {
		t.Fatal(err)
	}
	if q.Volume != 58225089 {
		t.Fatalf("科创板成交量应原样为股，got %v", q.Volume)
	}
	if avg := q.Amount / q.Volume; avg < 127 || avg > 133 {
		t.Fatalf("成交额/成交量应落在当日价格区间，got %v", avg)
	}
	q, err = parseTencentQuote("stock", "600519", qtFixture600, now)
	if err != nil {
		t.Fatal(err)
	}
	if q.Volume != 5751500 {
		t.Fatalf("主板成交量应由手换算为股，got %v", q.Volume)
	}
	if avg := q.Amount / q.Volume; avg < 1485 || avg > 1519 {
		t.Fatalf("成交额/成交量应落在当日价格区间，got %v", avg)
	}
}

func TestParseTencentMinuteVolumeUnitP10(t *testing.T) {
	body688 := []byte(`{"code":0,"msg":"","data":{"sh688981":{"m5":[["202612041455","128.94","129.78","129.89","128.82","2814647.00",{},"14.07"],["202612041500","129.78","129.25","129.87","129.25","1409922.00",{},"7.05"]]}}}`)
	bars, err := parseTencentMinute(body688, "sh688981", "m5")
	if err != nil || len(bars) != 2 {
		t.Fatalf("bars=%v err=%v", bars, err)
	}
	if bars[0].V != 2814647 || bars[1].V != 1409922 {
		t.Fatalf("科创板分钟量应原样为股，got %v %v", bars[0].V, bars[1].V)
	}
	body600 := []byte(`{"code":0,"msg":"","data":{"sh600519":{"m5":[["202612041500","1512.00","1513.00","1513.50","1511.80","1520.00",{},"0.01"]]}}}`)
	bars, err = parseTencentMinute(body600, "sh600519", "m5")
	if err != nil || len(bars) != 1 {
		t.Fatalf("bars=%v err=%v", bars, err)
	}
	if bars[0].V != 152000 {
		t.Fatalf("主板分钟量应由手换算为股，got %v", bars[0].V)
	}
	if got, err := parseTencentMinute(body600, "sh600519", "m1"); err != nil || len(got) != 0 {
		t.Fatalf("缺少周期键应返回空，got %v %v", got, err)
	}
}

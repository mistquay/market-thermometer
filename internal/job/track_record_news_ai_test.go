package job

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

func newsAIRec(subject, payload string) store.SignalRecord {
	return store.SignalRecord{Kind: store.SignalNewsAI, Subject: subject, EmittedAt: shAt("2026-11-04", "17:00"), Payload: json.RawMessage(payload)}
}

// P10：news_ai 的评估方式按 payload 的对象类型区分；通达信行业板块代码同样是六位数字，不能被当成个股。
func TestNewsAISpecByTargetType(t *testing.T) {
	stock, ok := specOf(newsAIRec("600000", `{"dir":-1,"targetType":"stock","bench":"881155"}`))
	if !ok || len(stock.codes) != 1 || stock.codes[0] != "600000" || stock.exposure != -1 || !stock.hitOnExcess || !stock.excess || stock.benchBoard != "881155" || stock.board != "" || stock.lenient {
		t.Fatalf("stock spec = %+v", stock)
	}
	industry, ok := specOf(newsAIRec("881155", `{"dir":1,"targetType":"industry"}`))
	if !ok || len(industry.codes) != 0 || industry.board != "881155" || !industry.lenient || industry.benchBoard != "" || !industry.hitOnExcess {
		t.Fatalf("industry spec = %+v", industry)
	}
	for _, bad := range []store.SignalRecord{
		newsAIRec("600000", `{"dir":0,"targetType":"stock"}`),
		newsAIRec("881155", `{"dir":1}`),
		newsAIRec("BTC", `{"dir":1,"targetType":"stock"}`),
	} {
		if spec, ok := specOf(bad); ok {
			t.Fatalf("%s %s should be rejected: %+v", bad.Subject, bad.Payload, spec)
		}
	}
}

// P10：个股的超额按所属行业等权成分算；命中按“方向 × 超额 > 0”判，而不是看个股自己涨没涨。
func TestEvaluateNewsAIStockVersusIndustry(t *testing.T) {
	in := trackInput{cal: trackCal, bench: benchSeries(100, 100, 100, 100, 100, 100, 100), stocks: map[string]trackSeries{
		"600000": {dates: trackCal, px: []float64{10, 10, 10, 10.3, 10.3, 10.3, 10.3}},
		"600036": {dates: trackCal, px: []float64{20, 20, 20, 21, 21, 21, 21}},
		"601398": {dates: trackCal, px: []float64{5, 5, 5, 5.25, 5.25, 5.25, 5.25}},
	}}
	rec := newsAIRec("600000", `{"dir":1,"targetType":"stock","bench":"881155"}`)
	spec, _ := specOf(rec)
	spec.benchCodes = []string{"600036", "601398"}
	got := evaluateSignal(rec, spec, in, []int{2}, nil)
	if len(got) != 1 {
		t.Fatalf("outcomes = %+v", got)
	}
	o := got[0]
	// 入场 11-05，期末 11-09：个股 +3%，行业等权 +5%，沪深300 持平 → 利好判断跑输行业 2%，算“方向不对”
	if !near(o.Ret, 0.03) || o.Excess == nil || !near(*o.Excess, -0.02) || o.Hit == nil || *o.Hit {
		t.Fatalf("stock vs industry = %+v excess=%v hit=%v", o, o.Excess, o.Hit)
	}
	// 行业基准成分的期末行情还没到：等待，不退回沪深300
	in.stocks["600036"] = trackSeries{dates: trackCal[:3], px: []float64{20, 20, 20}}
	in.stocks["601398"] = trackSeries{dates: trackCal[:3], px: []float64{5, 5, 5}}
	if got := evaluateSignal(rec, spec, in, []int{2}, nil); len(got) != 0 {
		t.Fatalf("bench not ready should wait: %+v", got)
	}
}

// P10：行业对象是成分等权篮子（宽松：个别成分没行情跳过），基准是沪深300；有效成分太少时等待。
func TestEvaluateNewsAIIndustryBasket(t *testing.T) {
	stocks := map[string]trackSeries{}
	codes := []string{"600001", "600002", "600003", "600004", "600005", "600006"}
	for _, c := range codes {
		stocks[c] = trackSeries{dates: trackCal, px: []float64{10, 10, 10, 9, 9, 9, 9}}
	}
	stocks["600006"] = trackSeries{dates: trackCal[:2], px: []float64{10, 10}} // 停牌：期末没有行情
	in := trackInput{cal: trackCal, bench: benchSeries(100, 100, 100, 101, 101, 101, 101), stocks: stocks}
	rec := newsAIRec("881155", `{"dir":-1,"targetType":"industry"}`)
	spec, _ := specOf(rec)
	spec.codes = codes
	got := evaluateSignal(rec, spec, in, []int{2}, nil)
	if len(got) != 1 {
		t.Fatalf("outcomes = %+v", got)
	}
	o := got[0]
	// 利空：行业 −10%，沪深300 +1% → 超额 = −1 ×(−0.10 − 0.01) = +0.11，方向对了
	if !near(o.Ret, 0.1) || !near(*o.Excess, 0.11) || o.Hit == nil || !*o.Hit {
		t.Fatalf("industry = %+v excess=%v", o, *o.Excess)
	}
	for _, c := range codes[2:] {
		stocks[c] = trackSeries{dates: trackCal[:2], px: []float64{10, 10}}
	}
	if got := evaluateSignal(rec, spec, in, []int{2}, nil); len(got) != 0 {
		t.Fatalf("too few members should wait: %+v", got)
	}
}

func TestSampleBasketIsDeterministicAndSpread(t *testing.T) {
	var codes []string
	for i := 0; i < 200; i++ {
		codes = append(codes, fmt.Sprintf("%06d", 600000+i))
	}
	got := sampleBasket(append(codes, "BK0001"), 60)
	if len(got) != 60 || got[0] != "600000" || got[59] != "600196" {
		t.Fatalf("sample = %v", got)
	}
	if again := sampleBasket(codes, 60); again[30] != got[30] {
		t.Fatalf("not deterministic: %v vs %v", again[30], got[30])
	}
	if small := sampleBasket([]string{"600000", "x"}, 60); len(small) != 1 {
		t.Fatalf("small = %v", small)
	}
}

// P10：端到端——行业成分从板块表读、个股基准不含它自己；结果写入后能按 news_ai 汇总。
func TestEvaluateNewsAIEndToEnd(t *testing.T) {
	st := openTrackStore(t)
	ctx := context.Background()
	fetched := shAt("2026-11-20", "18:00")
	members := []string{"600000", "600036", "601398", "601939", "601288", "000001"}
	if err := st.ReplaceBoardSync(ctx, store.BoardSyncResult{
		Boards:       []store.Board{{Code: "881155", Name: "银行", Kind: store.BoardIndustry}},
		Members:      map[string][]string{"881155": members},
		SyncedBoards: []string{"881155"}, UpdatedAt: fetched.UnixMilli(),
	}); err != nil {
		t.Fatal(err)
	}
	var pts []ds.Point
	bars := map[string][]ds.StockBar{}
	for i, d := range trackCal {
		pts = append(pts, ds.Point{Date: d, Value: 100})
		for j, c := range members {
			px := 10.0
			if c == "600000" {
				px = 10 + float64(i) // 个股一路涨
			} else if j%2 == 0 {
				px = 10 + 0.1*float64(i)
			}
			bars[c] = append(bars[c], ds.StockBar{Date: d, Close: px, Mult: 1})
		}
	}
	if _, err := st.UpsertPoints(ctx, ds.CNHS300Close, "tencent", pts, fetched); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveStockBars(ctx, "fixture", bars); err != nil {
		t.Fatal(err)
	}
	item := ds.NewsItem{ID: "n1", ClusterID: "c1", Importance: 3}
	digest := store.NewsAIDigest{Summary: "测试", Direction: store.NewsDirUp, Targets: []store.NewsAITarget{
		{Type: store.NewsTargetStock, Code: "600000", Name: "浦发银行"}, {Type: store.NewsTargetIndustry, Code: "881155", Name: "银行"}}}
	if n := RecordNewsAISignals(ctx, st, item, digest, shAt("2026-11-04", "10:00")); n != 2 {
		t.Fatalf("recorded = %d", n)
	}
	if _, err := EvaluateTrackRecord(ctx, st, nil, fetched); err != nil {
		t.Fatal(err)
	}
	live, _, err := LiveTrackRecord(ctx, st, store.SignalNewsAI, "600000", "", 1)
	if err != nil || live.Count != 1 || live.N != 1 {
		t.Fatalf("stock live = %+v err=%v", live, err)
	}
	stats, err := st.SignalStats(ctx, store.SignalNewsAI, "", "", 1)
	if err != nil || stats.Count != 2 || stats.N != 2 || stats.HitN != 2 || stats.HitRate == nil || *stats.HitRate != 1 {
		t.Fatalf("stats = %+v err=%v", stats, err)
	}
	// 旧的 6 类信号口径不变：资讯（news）仍按持有、相对沪深300、不计命中
	if spec, ok := specOf(store.SignalRecord{Kind: store.SignalNews, Subject: "600000", Payload: json.RawMessage(`{}`)}); !ok || spec.hitOnExcess || spec.directional || spec.benchBoard != "" || spec.lenient {
		t.Fatalf("news spec changed: %+v", spec)
	}
}

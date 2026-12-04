//go:build spike

// T2 温和实测 spike（不入常规构建/测试）：对真实 TDX 主站各接口温和调用一次，
// 把字段样例与状态写入 data/scratch/p8/t2/，结论再誊到 docs/tdx-capabilities.md。
// 单连接串行、接口间隔 ≥350ms；遇到连接被拒/异常立即停止该接口，不重试。
package tdx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

type t2SpikeResult struct {
	Name       string `json:"name"`
	OK         bool   `json:"ok"`
	DurationMS int64  `json:"durationMs"`
	Count      int    `json:"count,omitempty"`
	Sample     any    `json:"sample,omitempty"`
	Error      string `json:"error,omitempty"`
}

func TestT2MonitorSpike(t *testing.T) {
	outDir := filepath.FromSlash("../../../data/scratch/p8/t2")
	_ = os.MkdirAll(outDir, 0o755)
	results := []t2SpikeResult{}
	meta := map[string]any{
		"at":             time.Now().In(ds.Shanghai).Format("2006-01-02 15:04:05"),
		"tradingSession": ds.InCNTradingSession(time.Now()),
	}
	client, err := NewMonitorClient()
	if err != nil {
		t.Fatalf("构造客户端失败：%v", err)
	}
	defer client.Close()
	call := func(name string, fn func() (any, int, error)) {
		started := time.Now()
		v, count, e := fn()
		r := t2SpikeResult{Name: name, OK: e == nil, DurationMS: time.Since(started).Milliseconds(), Count: count, Sample: v}
		if e != nil {
			r.Error = e.Error()
		}
		results = append(results, r)
		t.Logf("%s ok=%v count=%d duration=%dms err=%v", name, r.OK, count, r.DurationMS, e)
		time.Sleep(350 * time.Millisecond)
	}
	// 资金流（MAC 主站）：600519 一次。
	call("MACCapitalFlow.600519", func() (any, int, error) {
		v, e := client.CapitalFlow("600519")
		return v, 1, e
	})
	// 异动（普通主站）：深市、沪市各一次（limit 20）。
	call("StockUnusual.SZ.20", func() (any, int, error) {
		v, e := client.Unusual(MarketSZ, 0, 20)
		return v, len(v), e
	})
	call("StockUnusual.SH.20", func() (any, int, error) {
		v, e := client.Unusual(MarketSH, 0, 20)
		return v, len(v), e
	})
	// 涨跌排行（普通主站）：一次调用返回九榜（含涨幅/跌幅）。
	call("StockTopBoard.A.20", func() (any, int, error) {
		v, e := client.TopBoard(20)
		return v, len(v.Increase), e
	})
	payload := map[string]any{"meta": meta, "results": results}
	buf, _ := json.MarshalIndent(payload, "", "  ")
	if e := os.WriteFile(filepath.Join(outDir, "t2-monitor-spike.json"), buf, 0o644); e != nil {
		t.Fatalf("写入结果失败：%v", e)
	}
}

//go:build spike

package tdx

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bensema/gotdx"
	"github.com/bensema/gotdx/types"
)

type spikeResult struct {
	Name       string `json:"name"`
	DurationMS int64  `json:"durationMs"`
	OK         bool   `json:"ok"`
	Count      int    `json:"count,omitempty"`
	Sample     any    `json:"sample,omitempty"`
	Error      string `json:"error,omitempty"`
}

func TestGotdxExtendedCapabilitySpike(t *testing.T) {
	outDir := filepath.FromSlash("data/scratch/p8/s2")
	_ = os.MkdirAll(outDir, 0o755)
	host := gotdx.MainHostAddresses()[0]
	client := gotdx.New(gotdx.WithTCPAddress(host), gotdx.WithTCPAddressPool(gotdx.MainHostAddresses()[1:]...), gotdx.WithTimeoutSec(8))
	defer client.Disconnect()
	results := make([]spikeResult, 0, 20)
	call := func(name string, fn func() (any, int, error)) {
		started := time.Now()
		value, count, err := fn()
		result := spikeResult{Name: name, DurationMS: time.Since(started).Milliseconds(), Count: count, Sample: value, OK: err == nil}
		if err != nil {
			result.Error = err.Error()
		}
		results = append(results, result)
		t.Logf("%s ok=%v count=%d duration=%dms err=%v", name, result.OK, count, result.DurationMS, err)
		time.Sleep(350 * time.Millisecond)
	}
	if _, err := client.Connect(); err != nil {
		results = append(results, spikeResult{Name: "connect", Error: err.Error()})
		writeSpikeResults(t, outDir, results)
		return
	}
	call("MACBoardList.industry", func() (any, int, error) { v, e := client.MACBoardList(types.BoardTypeHY, 3); return v, len(v), e })
	boards, _ := client.MACBoardList(types.BoardTypeHY, 3)
	board := ""
	if len(boards) > 0 {
		board = strings.TrimSpace(boards[0].Code)
	}
	if board != "" {
		call("MACBoardMembers.industry", func() (any, int, error) { v, e := client.MACBoardMembers(board, 5); return v, len(v), e })
	}
	call("MACSymbolBelongBoard.600000", func() (any, int, error) {
		v, e := client.MACSymbolBelongBoard("600000", types.MarketSH.Uint8())
		return v, len(v), e
	})
	call("MACCapitalFlow.600000", func() (any, int, error) {
		v, e := client.MACCapitalFlow(types.MarketSH.Uint8(), "600000")
		return v, 1, e
	})
	call("StockUnusual.SZ", func() (any, int, error) {
		v, e := client.StockUnusual(types.MarketSZ.Uint8(), 0, 5)
		return v, len(v), e
	})
	call("StockTopBoard.A", func() (any, int, error) {
		v, e := client.StockTopBoard(types.CategoryA, 5)
		if v == nil {
			return v, 0, e
		}
		return v, len(v.Increase), e
	})
	call("StockAuction.000001", func() (any, int, error) {
		v, e := client.StockAuction(types.MarketSZ.Uint8(), "000001", 0, 10)
		return v, len(v), e
	})
	call("StockF10.600000", func() (any, int, error) {
		v, e := client.StockF10(types.MarketSH.Uint8(), "600000")
		if v == nil {
			return v, 0, e
		}
		return map[string]any{"sections": len(v.Sections), "xdxr": len(v.XDXR), "finance": v.Finance != nil}, len(v.Sections), e
	})
	cats, catErr := client.ExCategoryList()
	call("ExCategoryList", func() (any, int, error) { return cats, len(cats), catErr })
	items, listErr := client.ExList(0, 300)
	call("ExList.sample", func() (any, int, error) { return items[:minInt(len(items), 5)], len(items), listErr })
	probes := []struct {
		name     string
		category uint8
		code     string
	}{
		{"ExKLine.HK.09988", types.ExCategoryHKStock, "09988"},
		{"ExKLine.US.TSLA", types.ExCategoryUSStock, "TSLA"},
		{"ExKLine.COMEX.GC", types.ExCategoryCOMEXFutures, "GC"},
		{"ExKLine.CFFEX.IF", types.ExCategoryCFFEXFutures, "IF"},
		{"ExKLine.GZ.T", types.ExCategoryGZFutures, "T"},
	}
	for _, p := range probes {
		p := p
		call(p.name, func() (any, int, error) {
			v, e := client.ExKLine(p.category, p.code, types.KLINE_TYPE_DAILY, 0, 20, 1)
			return v, len(v), e
		})
	}
	call("GetCompanyCategories.600000", func() (any, int, error) {
		v, e := client.GetCompanyCategories(types.MarketSH.Uint8(), "600000")
		if v == nil {
			return v, 0, e
		}
		return v, len(v.Categories), e
	})
	writeSpikeResults(t, outDir, results)
}

func writeSpikeResults(t *testing.T, dir string, results []spikeResult) {
	raw, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		t.Log(err)
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "gotdx-extended.json"), raw, 0o644); err != nil {
		t.Log(err)
	}
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var _ = context.Background
var _ = fmt.Sprint

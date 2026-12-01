package web

import (
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestERPHistoryAlignsLocalDataAndReportsReferenceBands(t *testing.T) {
	h, st := newTestServerStore(t)
	ctx := t.Context()
	now := time.Now()
	for _, group := range []struct {
		metric ds.MetricID
		source string
		values []ds.Point
	}{
		{ds.CNHS300Close, "csindex", []ds.Point{{Date: "2010-12-31", Value: 2800}, {Date: "2012-01-04", Value: 3000}, {Date: "2024-12-03", Value: 4000}}},
		{ds.CNHS300Close, "tencent", []ds.Point{{Date: "2024-12-04", Value: 4010}, {Date: "2024-12-20", Value: 4020}}},
		{ds.CNHS300PE, "csindex", []ds.Point{{Date: "2012-01-04", Value: 20}, {Date: "2024-12-03", Value: 10}, {Date: "2024-12-04", Value: 10}, {Date: "2024-12-20", Value: 12}}},
		{ds.CNHS300PE, ds.HS300PEFallbackSource, []ds.Point{{Date: "2024-12-03", Value: 15}}},
		{ds.CNBondY10, "eastmoney", []ds.Point{{Date: "2012-01-04", Value: 2}, {Date: "2024-12-03", Value: 3}}},
		{radarMetric("000905", "pe"), "csindex", []ds.Point{{Date: "2024-12-03", Value: 20}}},
	} {
		if _, err := st.UpsertPoints(ctx, group.metric, group.source, group.values, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.UpsertIndexBars(ctx, "000905", "tencent", []ds.IndexDailyBar{{Date: "2024-12-03", Close: 5500}}, now); err != nil {
		t.Fatal(err)
	}
	if w := do(h, http.MethodGet, "/api/erp/history", "", nil, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("unexpected unauthenticated status: %d", w.Code)
	}
	cookies := do(h, http.MethodPost, "/api/auth/login", `{"password":"correct-horse"}`, nil, "").Result().Cookies()
	read := func(path string) erpHistoryResponse {
		t.Helper()
		w := do(h, http.MethodGet, path, "", cookies, "")
		var out erpHistoryResponse
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s (%v)", path, w.Code, w.Body, err)
		}
		return out
	}
	out := read("/api/erp/history")
	check := func(p *float64, want float64) {
		t.Helper()
		if p == nil || math.Abs(*p-want) > 1e-8 {
			t.Fatalf("got %v, want %v (response %+v)", p, want, out)
		}
	}
	// 2024-12-04 延迟 1 日沿用前值国债收益率 3%，2024-12-20 超过 14 个自然日不再前值填充。
	if !slices.Equal(out.Dates, []string{"2012-01-04", "2024-12-03", "2024-12-04", "2024-12-20"}) || out.LatestDate != "2024-12-04" || out.ERP[3] != nil {
		t.Fatalf("unexpected date alignment: %+v", out)
	}
	check(out.PE[1], 10)
	check(out.BondY10[1], 3)
	check(out.BondY10[2], 3)
	check(out.Close[2], 4010)
	check(out.ERP[0], 3)
	check(out.ERP[2], 7)
	check(out.Latest, 7)
	check(out.Mean, (3.0+7.0+7.0)/3.0)
	check(out.Percentiles["all"], 100*(1+0.5*2)/3)
	for _, key := range []string{"3y", "5y", "10y"} {
		check(out.Percentiles[key], 50)
	}
	other := read("/api/erp/history?code=000905")
	check(other.Close[0], 5500)
	check(other.ERP[0], 2)
	empty := read("/api/erp/history?code=000688")
	if empty.Dates == nil || len(empty.Dates) > 0 || empty.Mean != nil {
		t.Fatalf("unexpected response for missing data: %+v", empty)
	}
	if w := do(h, http.MethodGet, "/api/erp/history?code=H00300", "", cookies, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("unexpected status for unsupported index: %d", w.Code)
	}
}

package web

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestMarketPhaseFollowsTradingSessions(t *testing.T) {
	at := func(hm string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", "2026-12-10 "+hm, ds.Shanghai)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := []struct {
		hm, phase, label string
		live             bool
		next             string
	}{
		{"08:00", "pre", "盘前", false, "2026-12-10T09:15:00+08:00"},
		{"09:15", "auction", "集合竞价", false, "2026-12-10T09:25:00+08:00"},
		{"09:29", "preopen", "即将开盘", false, "2026-12-10T09:30:00+08:00"},
		{"09:30", "open", "交易中", true, "2026-12-10T11:30:00+08:00"},
		{"11:29", "open", "交易中", true, "2026-12-10T11:30:00+08:00"},
		{"11:30", "lunch", "午间休市", false, "2026-12-10T13:00:00+08:00"},
		{"13:00", "open", "交易中", true, "2026-12-10T14:57:00+08:00"},
		{"14:58", "closing", "收盘竞价", true, "2026-12-10T15:00:00+08:00"},
		{"15:00", "closed", "已收盘", false, "2026-12-11T00:00:00+08:00"},
		{"23:59", "closed", "已收盘", false, "2026-12-11T00:00:00+08:00"},
	}
	for _, c := range cases {
		got := marketPhase(at(c.hm), true)
		if got.Phase != c.phase || got.Label != c.label || got.Live != c.live || got.NextChange != c.next || !got.TradingDay || got.Date != "2026-12-10" {
			t.Fatalf("%s: %+v", c.hm, got)
		}
	}
	// 服务端时区不是北京时间时也按北京时间判断。
	utc := at("10:00").UTC()
	if got := marketPhase(utc, true); got.Phase != "open" || got.Now != "2026-12-10T10:00:00+08:00" {
		t.Fatalf("utc input: %+v", got)
	}
	if got := marketPhase(at("10:00"), false); got.Phase != "holiday" || got.Label != "休市" || got.Live || got.NextChange != "2026-12-11T00:00:00+08:00" {
		t.Fatalf("holiday: %+v", got)
	}
}

func TestMarketStatusEndpoint(t *testing.T) {
	h := newTestServer(t)
	if w := do(h, http.MethodGet, "/api/market/status", "", nil, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated: %d", w.Code)
	}
	w := do(h, http.MethodGet, "/api/market/status", "", testAdminCookies(t, h), "")
	var got marketStatusView
	if err := json.Unmarshal(w.Body.Bytes(), &got); w.Code != http.StatusOK || err != nil {
		t.Fatalf("status: %d %s (%v)", w.Code, w.Body, err)
	}
	if got.Phase == "" || got.Label == "" || got.NextChange == "" || got.Date == "" {
		t.Fatalf("incomplete: %+v", got)
	}
	if _, err := time.Parse(time.RFC3339, got.Now); err != nil {
		t.Fatalf("now: %v", err)
	}
	if !got.TradingDay && got.Phase != "holiday" {
		t.Fatalf("non trading day must be holiday: %+v", got)
	}
}

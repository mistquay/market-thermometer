package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/csindex"
	"market-thermometer/internal/store"
)

func TestRadar403PreservesLastSuccessfulSnapshot(t *testing.T) {
	_, st := newTestServerStore(t)
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	s := &Server{store: st, now: func() time.Time { return now }}
	var calls atomic.Int32
	blocked := false
	primary := func(ctx context.Context, code string, from, to time.Time) ([]csindex.Row, error) {
		calls.Add(1)
		if blocked {
			return nil, &ds.HTTPError{Status: 403}
		}
		return []csindex.Row{{Date: to.Format(time.DateOnly), Close: new(100.0), PE: new(12.0)}}, nil
	}
	noFallback := func(context.Context, string, time.Time, time.Time) (string, []ds.IndexDailyBar, error) {
		return "", nil, errors.New("offline")
	}
	first := requestRadar(t, s, primary, noFallback, true)
	if first.Stale || countRadarItems(first) != len(radarIndices) {
		t.Fatalf("first response: %+v", first)
	}
	blocked = true
	now = now.Add(time.Minute)
	old := requestRadar(t, s, primary, noFallback, true)
	if !old.Stale || !old.AsOf.Equal(first.AsOf) || countRadarItems(old) != len(radarIndices) {
		t.Fatalf("cached response during 403: %+v", old)
	}
	requestRadar(t, s, primary, noFallback, true)
	if got := calls.Load(); got != 2*int32(len(radarIndices)) {
		t.Fatalf("force refresh exceeded failure cooldown: %d requests", got)
	}
	now = now.Add(2 * time.Minute)
	blocked = false
	if got := requestRadar(t, s, primary, noFallback, true); got.Stale || !got.AsOf.Equal(now) {
		t.Fatalf("recovered response: %+v", got)
	}
}

func TestRadarPriceFallbackAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	s := &Server{store: st, now: func() time.Time { return now }}
	const peDate = "2026-11-27"
	if _, err := st.UpsertPoints(t.Context(), radarMetric("000905", "pe"), "csindex", []ds.Point{{Date: peDate, Value: 15}}, now); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	denied := func(context.Context, string, time.Time, time.Time) ([]csindex.Row, error) {
		calls.Add(1)
		return nil, &ds.HTTPError{Status: 403}
	}
	fallback := func(_ context.Context, code string, _, to time.Time) (string, []ds.IndexDailyBar, error) {
		if code != "000905" {
			return "", nil, fmt.Errorf("offline: %s", code)
		}
		var bars []ds.IndexDailyBar
		for i := range 252 {
			bars = append(bars, ds.IndexDailyBar{Date: to.AddDate(0, 0, i-251).Format(time.DateOnly), Close: 100 + float64(i)})
		}
		return "tencent", bars, nil
	}
	resp := requestRadar(t, s, denied, fallback, true)
	item := resp.Items[2]
	if !resp.Stale || countRadarItems(resp) != 1 || item.Close != 351 || item.MA200Dist == nil || item.Ret250D == nil || item.PE == nil || *item.PE != 15 || item.PEDate != peDate {
		t.Fatalf("price-only fallback with local PE: %+v", item)
	}
	if !s.radarState.expires.Equal(now.Add(5 * time.Minute)) {
		t.Fatalf("degraded TTL: %v", s.radarState.expires.Sub(now))
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s = &Server{store: st, now: func() time.Time { return now }}
	resp = requestRadar(t, s, denied, fallback, false)
	if got := resp.Items[2]; !resp.Stale || got.Close != item.Close || got.PEDate != peDate || calls.Load() != int32(len(radarIndices)) {
		t.Fatalf("persisted response: %+v, %d upstream requests", got, calls.Load())
	}
}

func TestRadarDoesNotCacheEmptySnapshot(t *testing.T) {
	_, st := newTestServerStore(t)
	s := &Server{store: st, now: time.Now}
	primary := func(context.Context, string, time.Time, time.Time) ([]csindex.Row, error) {
		return nil, &ds.HTTPError{Status: 403}
	}
	fallback := func(context.Context, string, time.Time, time.Time) (string, []ds.IndexDailyBar, error) {
		return "", nil, errors.New("offline")
	}
	resp := requestRadar(t, s, primary, fallback, true)
	if !resp.Stale || countRadarItems(resp) != 0 || s.radarState.snapshot != nil {
		t.Fatalf("empty response was cached: %+v", resp)
	}
}

func requestRadar(t *testing.T, s *Server, primary radarPerfFetcher, fallback radarPriceFetcher, force bool) radarResp {
	t.Helper()
	path := "/api/radar"
	if force {
		path += "?refresh=1"
	}
	w := httptest.NewRecorder()
	s.serveRadar(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil), primary, fallback)
	var resp radarResp
	if err := json.Unmarshal(w.Body.Bytes(), &resp); w.Code != http.StatusOK || err != nil {
		t.Fatalf("radar: %d %s (%v)", w.Code, w.Body.String(), err)
	}
	return resp
}

package datasource

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestFetchHS300PEFallbackUsesDatedConstituentValuations(t *testing.T) {
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	stamp := now.Add(-2 * time.Hour).Unix()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("pn"))
		rows := make([]map[string]any, 0, 100)
		for i := range 100 {
			var pe any = float64(10)
			if i == 1 {
				pe = -10.0
			}
			if i == 2 {
				pe = "-"
			}
			rows = append(rows, map[string]any{"f12": fmt.Sprintf("%06d", page*100+i), "f21": 1000, "f115": pe, "f124": stamp})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"rc": 0, "data": map[string]any{"total": 300, "diff": rows}})
	}))
	defer server.Close()
	pts, err := fetchHS300PEFallback(t.Context(), server.Client(), server.URL+"?pn=%d", now.AddDate(0, 0, -10), now, now, 0)
	if err != nil || len(pts) != 1 || pts[0].Date != "2026-11-30" || pts[0].Value != 990.0/97.0 {
		t.Fatalf("fallback PE: %v %v", pts, err)
	}
}

func TestFetchHS300PEFallbackAcceptsConstituentCountDrift(t *testing.T) {
	for _, total := range []int{299, 301} {
		t.Run(strconv.Itoa(total), func(t *testing.T) {
			now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				page, _ := strconv.Atoi(r.URL.Query().Get("pn"))
				var rows []map[string]any
				for i := (page - 1) * 100; i < min(page*100, total); i++ {
					pe := 10
					if i == 300 {
						pe = 5
					}
					rows = append(rows, map[string]any{"f12": fmt.Sprintf("%06d", i), "f21": 1000, "f115": pe, "f124": now.Unix()})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"rc": 0, "data": map[string]any{"total": total, "diff": rows}})
			}))
			defer server.Close()
			pts, err := fetchHS300PEFallback(t.Context(), server.Client(), server.URL+"?pn=%d", now, now, now, 0)
			want := 10.0
			if total == 301 {
				want = 3010.0 / 302.0
			}
			if err != nil || len(pts) != 1 || pts[0].Value != want || calls.Load() != int32((total+99)/100) {
				t.Fatalf("fallback PE: %v, error %v, requests %d", pts, err, calls.Load())
			}
		})
	}
}

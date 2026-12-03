package web

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/okx"
)

const cryptoFundingTTL = 5 * time.Minute

type cryptoFundingRate struct {
	Source string   `json:"source"`
	Rate   float64  `json:"rate"`
	Annual *float64 `json:"annual"`
	Hours  float64  `json:"hours"`
}

type fundingEntry struct {
	done    chan struct{}
	expires time.Time
	value   *cryptoFundingRate
}

type fundingMonitor struct {
	mu      sync.Mutex
	proxy   string
	venues  []string
	client  *http.Client
	entries map[string]*fundingEntry
	gate    ds.VenueGate
}

func (m *fundingMonitor) configure(sources []string, proxy string) {
	var venues []string
	for _, source := range sources {
		if (source == "okx" || source == "binance") && !slices.Contains(venues, source) {
			venues = append(venues, source)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proxy == proxy && slices.Equal(m.venues, venues) {
		return
	}
	if m.client != nil {
		m.client.CloseIdleConnections()
	}
	m.proxy, m.venues = proxy, venues
	m.client = nil
	m.entries = make(map[string]*fundingEntry)
	if len(venues) == 0 {
		return
	}
	transport := &http.Transport{}
	if proxy != "" {
		u, err := url.Parse(proxy)
		if err != nil || u.Host == "" || u.Scheme == "" {
			return
		}
		transport.Proxy = http.ProxyURL(u)
	}
	m.client = &http.Client{Transport: transport, Timeout: 3 * time.Second}
}

func (m *fundingMonitor) rate(ctx context.Context, symbol string, now time.Time) *cryptoFundingRate {
	m.mu.Lock()
	if len(m.venues) == 0 || m.client == nil {
		m.mu.Unlock()
		return nil
	}
	if entry := m.entries[symbol]; entry != nil && now.Before(entry.expires) {
		m.mu.Unlock()
		select {
		case <-entry.done:
			return entry.value
		case <-ctx.Done():
			return nil
		}
	}
	client, venues := m.client, m.venues
	entry := &fundingEntry{done: make(chan struct{}), expires: now.Add(cryptoFundingTTL)}
	m.entries[symbol] = entry
	m.mu.Unlock()

	value := fetchCryptoFunding(ctx, client, venues, symbol, &m.gate)
	m.mu.Lock()
	if m.entries[symbol] == entry {
		if ctx.Err() != nil {
			delete(m.entries, symbol)
		} else {
			entry.value = value
		}
	}
	close(entry.done)
	m.mu.Unlock()
	return entry.value
}

func fetchCryptoFunding(ctx context.Context, client *http.Client, venues []string, symbol string, gate *ds.VenueGate) *cryptoFundingRate {
	for _, venue := range venues {
		request, cancel := context.WithTimeout(ctx, 3*time.Second)
		value := fetchVenueFunding(request, client, venue, symbol, gate)
		cancel()
		if value != nil {
			return value
		}
	}
	return nil
}

func fetchVenueFunding(ctx context.Context, client *http.Client, source, symbol string, gate *ds.VenueGate) *cryptoFundingRate {
	var raw string
	var hours float64
	switch source {
	case "okx":
		var out struct {
			Code string `json:"code"`
			Data []struct {
				Rate string `json:"fundingRate"`
				From string `json:"fundingTime"`
				To   string `json:"nextFundingTime"`
			} `json:"data"`
		}
		ok, _ := fundingJSON(ctx, client, "https://www.okx.com/api/v5/public/funding-rate?instId="+url.QueryEscape(okx.InstID(symbol)+"-SWAP"), &out)
		if !ok || out.Code != "0" || len(out.Data) == 0 {
			return nil
		}
		row := out.Data[0]
		raw = row.Rate
		from, _ := strconv.ParseInt(row.From, 10, 64)
		to, _ := strconv.ParseInt(row.To, 10, 64)
		if from > 0 && to > from {
			hours = float64(to-from) / float64(time.Hour.Milliseconds())
		}
	case "binance":
		const fapiBase = "https://fapi.binance.com"
		if gate.Blocked(fapiBase, time.Now()) {
			return nil
		}
		var out struct {
			Rate string `json:"lastFundingRate"`
		}
		ok, status := fundingJSON(ctx, client, fapiBase+"/fapi/v1/premiumIndex?symbol="+url.QueryEscape(symbol), &out)
		if !ok {
			if status == http.StatusUnavailableForLegalReasons || status == http.StatusForbidden {
				gate.Block(fapiBase, time.Now())
			}
			return nil
		}
		raw = out.Rate
		var overrides []struct {
			Symbol string  `json:"symbol"`
			Hours  float64 `json:"fundingIntervalHours"`
		}
		ok, status = fundingJSON(ctx, client, fapiBase+"/fapi/v1/fundingInfo", &overrides)
		if !ok && (status == http.StatusUnavailableForLegalReasons || status == http.StatusForbidden) {
			gate.Block(fapiBase, time.Now())
		}
		if ok {
			hours = 8 // 交易所只在该接口返回调整过的合约。
			for _, item := range overrides {
				if item.Symbol == symbol {
					hours = item.Hours
					break
				}
			}
		}
	}
	rate, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return nil
	}
	out := &cryptoFundingRate{Source: source, Rate: rate, Hours: hours}
	if hours > 0 && hours <= 24 {
		out.Annual = new(rate * 365 * 24 / hours)
	}
	return out
}

// fundingJSON 请求并解析，返回 HTTP 状态码供调用方对 451/403 短路；源健康在此统一记录。
func fundingJSON(ctx context.Context, client *http.Client, endpoint string, target any) (bool, int) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false, 0
	}
	started := time.Now()
	res, err := client.Do(req)
	if err != nil {
		ds.RecordSourceHealth(endpoint, 0, time.Since(started), true)
		return false, 0
	}
	defer res.Body.Close()
	ds.RecordSourceHealth(endpoint, res.StatusCode, time.Since(started), res.StatusCode != http.StatusOK)
	if res.StatusCode != http.StatusOK {
		return false, res.StatusCode
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(target) == nil, res.StatusCode
}

func (s *Server) cryptoFunding(w http.ResponseWriter, r *http.Request) {
	symbol := r.URL.Query().Get("symbol")
	if !s.cryptoSymbol(w, symbol) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"funding": s.funding.rate(r.Context(), symbol, s.now())})
}

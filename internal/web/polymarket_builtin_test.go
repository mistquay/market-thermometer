package web

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"market-thermometer/internal/config"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/plugin"
)

// v4 P15：插件市场为空时，Polymarket 也能直接用内置数据源（与 notify_builtin 同一做法）。
func TestBuiltinPolymarketSourceIsLinked(t *testing.T) {
	mf, ok := plugin.Get(plugin.KindPrediction, pmBuiltinSource)
	if !ok || !mf.Builtin {
		t.Fatalf("内置 Polymarket 数据源没有以内置插件登记（插件市场按内置优先处理同名插件），实际 %+v %v", mf, ok)
	}
	src, err := ds.BuildPrediction(pmBuiltinSource, ds.Env{HTTP: &http.Client{Timeout: time.Second}, Now: time.Now})
	if err != nil || src == nil || src.Name() != pmBuiltinSource {
		t.Fatalf("内置 Polymarket 数据源构建失败：%v %v", src, err)
	}
	if !pmSourceAvailable(pmBuiltinSource) || pmSourceAvailable("") || pmSourceAvailable("no-such-source") {
		t.Fatal("pmSourceAvailable 判定不对")
	}
}

func TestPMSetupStateReasons(t *testing.T) {
	withPM := func(source string, proxy bool, httpProxy string) *config.Config {
		c := config.Default()
		c.Polymarket.Source, c.Polymarket.Proxy, c.HTTPProxy = source, proxy, httpProxy
		return c
	}
	for name, c := range map[string]struct {
		cfg      *config.Config
		reason   string
		proxySet bool
	}{
		"没有配置":      {nil, "off", false},
		"source 为空": {withPM("", false, ""), "off", false},
		"数据源名写错":    {withPM("polymarket-old", false, ""), "source", false},
		"代理地址无效":    {withPM(pmBuiltinSource, true, "::bad"), "proxy", true},
		"刚写入还在重建":   {withPM(pmBuiltinSource, false, ""), "pending", false},
	} {
		got := pmSetupState(c.cfg)
		if got["configured"] != false || got["available"] != true || got["builtin"] != pmBuiltinSource {
			t.Errorf("%s：基本字段不对 %+v", name, got)
		}
		if got["reason"] != c.reason || got["proxySet"] != c.proxySet {
			t.Errorf("%s：reason=%v proxySet=%v，期望 %s %v", name, got["reason"], got["proxySet"], c.reason, c.proxySet)
		}
		series, _ := got["defaultSeries"].([]string)
		if len(series) == 0 || !slices.Equal(series, config.Default().Polymarket.Series) {
			t.Errorf("%s：默认系列不对 %v", name, series)
		}
	}
}

// 未配置时 GET /api/pm 说清缺什么、能否一键启用；只给“代理是否已填”，不给代理地址。
func TestPMStateUnconfiguredExplainsSetup(t *testing.T) {
	h, st := newTestServerStore(t)
	cfg := config.Default()
	cfg.Polymarket.Source = ""
	cfg.HTTPProxy = "http://user:secret@203.0.113.9:7890"
	if err := st.SaveAppConfig(t.Context(), cfg, "db", time.Now()); err != nil {
		t.Fatal(err)
	}
	w := do(h, http.MethodGet, "/api/pm", "", testAdminCookies(t, h), "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/pm: %d %s", w.Code, w.Body)
	}
	if body := w.Body.String(); strings.Contains(body, "secret") || strings.Contains(body, "203.0.113.9") {
		t.Fatalf("响应里不能出现代理地址：%s", body)
	}
	var got struct {
		Configured    bool     `json:"configured"`
		Available     bool     `json:"available"`
		Reason        string   `json:"reason"`
		Builtin       string   `json:"builtin"`
		DefaultSeries []string `json:"defaultSeries"`
		ProxySet      bool     `json:"proxySet"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Configured || !got.Available || got.Reason != "off" || got.Builtin != pmBuiltinSource || len(got.DefaultSeries) == 0 || !got.ProxySet {
		t.Fatalf("未配置说明不对：%+v", got)
	}
}

package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/plugin"
	"market-thermometer/internal/plugin/ext"
	pmarket "market-thermometer/internal/plugin/market"
	"market-thermometer/internal/store"
)

// 插件与功能模块中心：支持插件市场浏览、官方/第三方插件源管理、安装、升级、配置、测试、卸载，以及可选侧栏模块开关。

func (s *Server) plugins(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	modules, err := s.store.UIModules(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.opt.PluginManager != nil {
		items, srcs, err := s.opt.PluginManager.Catalog(ctx)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if items == nil {
			items = []pmarket.MarketItem{}
		}
		if srcs == nil {
			srcs = []store.PluginSourceRecord{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":   items,
			"sources": srcs,
			"modules": modules,
		})
		return
	}

	// 单测或极简模式下无 PluginManager 时的回退列表
	items := []pmarket.MarketItem{}
	for _, m := range plugin.All() {
		if m.Builtin {
			continue
		}
		it := pmarket.MarketItem{
			ID:           m.ID(),
			Name:         m.Name,
			Kind:         m.Kind,
			KindLabel:    plugin.KindLabel[m.Kind],
			Label:        m.Label,
			Description:  m.Description,
			Runtime:      m.Runtime,
			Installed:    true,
			Version:      m.Version,
			Enabled:      true,
			State:        "已就绪",
			Editable:     true,
			Metrics:      m.Metrics,
			Capabilities: m.Capabilities,
			Config:       m.Config,
			Values:       map[string]string{},
		}
		if p := ext.Get(m.ID()); p != nil {
			st := p.Status()
			it.Process = &st
			it.Enabled = !st.Disabled
			it.Values = plugin.Mask(m.Config, p.Config())
			if st.Disabled {
				it.State = "已停用"
			} else if st.Running {
				it.State = "运行中"
			}
		}
		it.Testable = it.Enabled && (m.Kind == plugin.KindMetric || m.Kind == plugin.KindStock || m.Kind == plugin.KindFund || m.Kind == plugin.KindCrypto || m.Kind == plugin.KindPrediction)
		items = append(items, it)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":   items,
		"sources": []store.PluginSourceRecord{},
		"modules": modules,
	})
}

func (s *Server) installPlugin(w http.ResponseWriter, r *http.Request) {
	if s.opt.PluginManager == nil {
		writeErr(w, http.StatusServiceUnavailable, "插件市场管理器未启用")
		return
	}
	var req struct {
		SourceID string `json:"sourceId"`
		ID       string `json:"id"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.ID) == "" {
		writeErr(w, http.StatusBadRequest, "请指定要安装的插件 ID")
		return
	}
	if req.Password == "" {
		writeErr(w, http.StatusBadRequest, "请重新输入管理员口令")
		return
	}
	ip, now := clientIP(r, s.opt.TrustProxy), s.now()
	if blocked, left := s.limiter.Blocked(ip, now); blocked {
		w.Header().Set("Retry-After", strconv.Itoa(int(left.Seconds())+1))
		writeErr(w, http.StatusTooManyRequests, "口令尝试次数过多，请稍后再试")
		return
	}
	hash, err := s.passwordHash(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "无法读取管理员口令配置")
		return
	}
	if hash == "" || bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		s.limiter.Fail(ip, now)
		writeErr(w, http.StatusForbidden, "管理员口令错误")
		return
	}
	s.limiter.Reset(ip)
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	rec, err := s.opt.PluginManager.Install(ctx, req.SourceID, req.ID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.audit(r.Context(), "plugin.install", rec.ID, map[string]any{"sourceId": rec.SourceID, "version": rec.Version})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "installed": rec})
}

func (s *Server) uninstallPlugin(w http.ResponseWriter, r *http.Request) {
	if s.opt.PluginManager == nil {
		writeErr(w, http.StatusServiceUnavailable, "插件市场管理器未启用")
		return
	}
	id := r.PathValue("kind") + "/" + r.PathValue("name")
	if err := s.opt.PluginManager.Uninstall(r.Context(), id); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.audit(r.Context(), "plugin.uninstall", id, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) savePlugin(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("kind") + "/" + r.PathValue("name")
	var req struct {
		Enabled bool              `json:"enabled"`
		Config  map[string]string `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	if s.opt.PluginManager != nil {
		if err := s.opt.PluginManager.UpdateConfig(r.Context(), id, req.Enabled, req.Config); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		s.audit(r.Context(), "plugin.config", id, map[string]any{"enabled": req.Enabled})
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}

	m, ok := plugin.Get(plugin.Kind(r.PathValue("kind")), r.PathValue("name"))
	if !ok {
		writeErr(w, http.StatusNotFound, "插件不存在")
		return
	}
	p := ext.Get(m.ID())
	if p == nil {
		writeErr(w, http.StatusBadRequest, "插件尚未安装或挂载")
		return
	}
	cfg := plugin.Merge(m.Config, p.Config(), req.Config)
	if req.Enabled {
		if err := plugin.ValidateConfig(m.Config, cfg); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if err := s.store.SavePluginConfig(r.Context(), m.ID(), store.PluginConfig{Enabled: req.Enabled, Config: cfg}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	p.SetConfig(cfg)
	p.SetEnabled(req.Enabled)
	if s.opt.OnReload != nil {
		_ = s.opt.OnReload(r.Context())
	}
	s.audit(r.Context(), "plugin.config", m.ID(), map[string]any{"enabled": req.Enabled})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) addPluginSource(w http.ResponseWriter, r *http.Request) {
	if s.opt.PluginManager == nil {
		writeErr(w, http.StatusServiceUnavailable, "插件市场管理器未启用")
		return
	}
	var req struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.URL) == "" {
		writeErr(w, http.StatusBadRequest, "请填写插件源地址（Git 仓库地址或 registry.json 地址）")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	src, err := s.opt.PluginManager.AddSource(ctx, req.Name, req.URL)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.audit(r.Context(), "plugin.source.add", src.ID, map[string]any{"name": src.Name, "url": src.URL})
	writeJSON(w, http.StatusOK, src)
}

func (s *Server) refreshPluginSources(w http.ResponseWriter, r *http.Request) {
	if s.opt.PluginManager == nil {
		writeErr(w, http.StatusServiceUnavailable, "插件市场管理器未启用")
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	var err error
	if req.ID != "" {
		_, err = s.opt.PluginManager.RefreshSource(ctx, req.ID)
	} else {
		err = s.opt.PluginManager.RefreshAllSources(ctx)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) removePluginSource(w http.ResponseWriter, r *http.Request) {
	if s.opt.PluginManager == nil {
		writeErr(w, http.StatusServiceUnavailable, "插件市场管理器未启用")
		return
	}
	id := r.PathValue("id")
	if err := s.opt.PluginManager.RemoveSource(r.Context(), id); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.audit(r.Context(), "plugin.source.remove", id, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) uiModulesGet(w http.ResponseWriter, r *http.Request) {
	mods, err := s.store.UIModules(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, mods)
}

func (s *Server) uiModulesSave(w http.ResponseWriter, r *http.Request) {
	var req map[string]bool
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	if err := s.store.SaveUIModules(r.Context(), req); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	mods, _ := s.store.UIModules(r.Context())
	s.audit(r.Context(), "ui.modules", "sidebar", map[string]any{"modules": req})
	writeJSON(w, http.StatusOK, mods)
}

// testPlugin 对各类已安装插件做一次真实连通性验证调用。
func (s *Server) testPlugin(w http.ResponseWriter, r *http.Request) {
	m, ok := plugin.Get(plugin.Kind(r.PathValue("kind")), r.PathValue("name"))
	if !ok {
		writeErr(w, http.StatusNotFound, "插件不存在")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	to := s.now()
	from := to.AddDate(0, 0, -30)
	began := time.Now()
	res := map[string]any{}
	var err error
	env := ds.Env{HTTP: &http.Client{Timeout: 45 * time.Second}, Now: s.now}

	switch m.Kind {
	case plugin.KindMetric:
		hub := s.getHub()
		metrics := hub.Provides(m.Name)
		if len(metrics) > 0 {
			var pts []ds.Point
			pts, err = hub.FetchFrom(ctx, m.Name, metrics[0], from, to)
			res["target"], res["count"] = string(metrics[0]), len(pts)
			if n := len(pts); n > 0 {
				res["last"] = pts[n-1]
			}
		} else {
			src, berr := ds.BuildSource(m.Name, env)
			if berr != nil {
				err = berr
				break
			}
			prov := src.Provides()
			if len(prov) == 0 {
				err = fmt.Errorf("插件未声明任何指标")
				break
			}
			pts, ferr := src.Fetch(ctx, prov[0], from, to)
			err = ferr
			res["target"], res["count"] = string(prov[0]), len(pts)
			if n := len(pts); n > 0 {
				res["last"] = pts[n-1]
			}
		}
	case plugin.KindStock:
		var bars []ds.StockBar
		bars, err = s.runner.TestStockSource(ctx, m.Name, "600000", from.Format("2006-01-02"))
		res["target"], res["count"] = "600000", len(bars)
		if n := len(bars); n > 0 {
			res["last"] = bars[n-1]
		}
	case plugin.KindFund:
		src, berr := ds.BuildFund(m.Name, env)
		if berr != nil {
			err = berr
			break
		}
		navs, nerr := src.NAV(ctx, "110011", from.Format("2006-01-02"))
		err = nerr
		res["target"], res["count"] = "110011", len(navs)
		if n := len(navs); n > 0 {
			res["last"] = navs[n-1]
		}
	case plugin.KindCrypto:
		src, berr := ds.BuildKline(m.Name, env)
		if berr != nil {
			err = berr
			break
		}
		price, perr := src.Price(ctx, "BTCUSDT")
		err = perr
		res["target"], res["count"] = "BTCUSDT", 1
		if err == nil {
			res["last"] = map[string]any{"symbol": "BTCUSDT", "price": price}
		}
	case plugin.KindPrediction:
		src, berr := ds.BuildPrediction(m.Name, env)
		if berr != nil {
			err = berr
			break
		}
		evs, eerr := src.Search(ctx, "bitcoin", 3)
		err = eerr
		res["target"], res["count"] = "bitcoin", len(evs)
		if len(evs) > 0 {
			res["last"] = map[string]any{"slug": evs[0].Slug, "title": evs[0].Title}
		}
	default:
		err = fmt.Errorf("%s 请在对应业务页面测试", plugin.KindLabel[m.Kind])
	}
	res["elapsedMs"] = time.Since(began).Milliseconds()
	if err != nil {
		res["error"] = err.Error()
	}
	writeJSON(w, http.StatusOK, res)
}

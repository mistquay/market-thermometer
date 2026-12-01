// Package web 提供 HTTP API 与内嵌前端。
package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"market-thermometer/internal/config"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
	"market-thermometer/internal/notify"
	"market-thermometer/internal/plugin"
	pmarket "market-thermometer/internal/plugin/market"
	"market-thermometer/internal/pmtrade"
	"market-thermometer/internal/store"
)

type Options struct {
	StockSource   string // 个股数据源名称（展示用）
	PasswordHash  string
	TrustProxy    bool        // 是否信任反向代理传入的 X-Real-IP（用于登录限速）
	Static        fs.FS       // 前端构建产物；为 nil 时不托管静态文件
	Pusher        *job.Pusher // 推送；为 nil 时用直连、无代理的默认配置
	PluginOptions map[string]map[string]any
	PluginManager *pmarket.Manager            // 插件市场与独立进程挂载管理器
	OnReload      func(context.Context) error // 配置或插件变更后的运行时热重载钩子
	Crypto        *job.CryptoSyncer           // 加密行情同步器；为 nil 时加密页显示未配置
	CryptoSources []string                    // 已配置的加密行情插件名
	PM            *job.PMSyncer               // Polymarket 同步器；为 nil 时预测市场页显示未配置
	PMSim         *pmtrade.Sim                // Web、人工审批和自动策略共用的模拟撮合实例
	PMBook        *job.PMBookCollector        // 盘口采集器；为 nil 时不采集
	PMShadow      *job.PMShadow               // 策略影子模式；为 nil 时未启用
	PMArb         *job.PMArbMonitor           // 后台套利扫描器；为 nil 时按需创建
	Config        *config.Config              // 启动时生效的完整配置（只读回退）
	ConfigSource  string                      // 配置来源：db | default | imported
}

type Server struct {
	mu           sync.RWMutex
	authMu       sync.RWMutex
	opt          Options
	store        *store.Store
	hub          *ds.Hub
	runner       *job.Runner
	pusher       *job.Pusher
	limiter      *loginLimiter
	startedAt    time.Time
	allowedHosts map[string]bool

	pmSim                *pmtrade.Sim // 预测市场模拟盘；未配置预测市场时为 nil
	stockSource          string       // 个股数据源名称，仅用于展示
	screenerCache        screenerCache
	marketBreadth        marketBreadthCache
	radarState           radarState
	liveQuotes           *job.LiveQuoteHub
	funding              fundingMonitor
	priceAlerts          *job.AlertEngine
	indexWarmup          *job.IndexWarmup
	intraday             *tdxIntradayPool
	indexHistoryMu       sync.Mutex
	indexRetryAt         map[string]time.Time
	modelHealthMu        sync.Mutex
	modelHealthCache     modelHealthResponse
	modelHealthCacheAt   time.Time
	modelHealthComputing bool
	now                  func() time.Time
	autoBriefMu          sync.Mutex
	lastAutoBrief        string
}

func New(opt Options, st *store.Store, hub *ds.Hub, runner *job.Runner) *Server {
	pusher := opt.Pusher
	if pusher == nil {
		c := &http.Client{Timeout: 30 * time.Second}
		pusher = job.NewPusher(st, notify.Env{HTTP: c, Proxy: c}, market.CN)
	}
	srv := &Server{opt: opt, stockSource: opt.StockSource, store: st, hub: hub, runner: runner, pusher: pusher, limiter: newLoginLimiter(), startedAt: time.Now(), now: time.Now}
	srv.allowedHosts = allowedHosts(opt.Config)
	srv.intraday = newTDXIntradayPool()
	srv.liveQuotes = job.NewLiveQuoteHub(opt.Crypto, func(ctx context.Context, kind, code string) (any, error) {
		return srv.loadSecurityQuote(ctx, kind, code)
	}, func() bool { return isCNTradingSession(srv.now()) })
	srv.priceAlerts = job.NewAlertEngine(st, srv.liveQuotes, pusher, func() time.Time { return srv.now() })
	if runner != nil {
		srv.indexWarmup = job.NewIndexWarmup(runner, srv.warmRadar)
		runner.OnStocksUpdated(srv.invalidateScreenerCache)
		runner.OnStocksUpdated(srv.invalidateMarketBreadth)
		runner.OnDailySync(srv.priceAlerts.QueueDaily)
		runner.OnDailySync(srv.indexWarmup.QueueDaily)
		runner.OnFastSync(srv.indexWarmup.QueueRadar)
	}
	srv.pmSim = opt.PMSim
	// 在服务启动后后台构建一次当前选股与广度快照，首屏直接读取内存结果。
	if opt.Static != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if _, _, _, err := srv.loadScreener(ctx, false); err != nil {
				log.Printf("选股快照预热失败：%v", err)
			}
			if _, err := srv.loadMarketBreadth(ctx); err != nil {
				log.Printf("市场广度预热失败：%v", err)
			}
		}()
	}
	return srv
}

func (s *Server) RunPriceAlerts(ctx context.Context) { s.priceAlerts.Run(ctx) }

func (s *Server) RunIndexWarmup(ctx context.Context) {
	if s.indexWarmup != nil {
		s.indexWarmup.Run(ctx)
	}
}

func (s *Server) ConfigureLiveCrypto(sources []string, proxy string) {
	s.liveQuotes.ConfigureCrypto(sources, s.opt.Crypto.Symbols(), proxy)
	s.funding.configure(sources, proxy)
}

// Close 停止行情推流并回收盘中行情连接。
func (s *Server) Close() {
	s.liveQuotes.Close()
	s.funding.configure(nil, "")
	s.intraday.close()
}

func (s *Server) getHub() *ds.Hub {
	return s.hub
}

// UpdateRuntimeState 在运行时热重载后同步 Server 内的展示元数据。
func (s *Server) UpdateRuntimeState(stockSource string, cryptoSources []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stockSource = stockSource
	s.opt.CryptoSources = cryptoSources
}

func (s *Server) Handler() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/auth/status", s.authStatus)
	api.HandleFunc("POST /api/auth/setup", s.authSetup)
	api.HandleFunc("POST /api/auth/login", s.login)
	api.HandleFunc("POST /api/auth/logout", s.auth(s.logout))
	api.HandleFunc("POST /api/auth/password", s.auth(s.authChangePassword))
	api.HandleFunc("GET /api/auth/me", s.auth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	api.HandleFunc("GET /api/config", s.auth(s.configGet))
	api.HandleFunc("GET /api/workspace/export", s.auth(s.exportWorkspace))
	api.HandleFunc("POST /api/workspace/import", s.auth(s.importWorkspace))
	api.HandleFunc("PUT /api/config", s.auth(s.configSave))
	api.HandleFunc("POST /api/config/reset", s.auth(s.configReset))
	api.HandleFunc("POST /api/config/test-proxy", s.auth(s.configTestProxy))
	api.HandleFunc("GET /api/metrics", s.auth(s.metrics))
	api.HandleFunc("PUT /api/metrics/route", s.auth(s.saveMetricRoute))
	api.HandleFunc("GET /api/series", s.auth(s.series))
	api.HandleFunc("GET /api/overview", s.auth(s.overview))
	api.HandleFunc("GET /api/model/health", s.auth(s.modelHealth))
	api.HandleFunc("GET /api/radar", s.auth(s.radar))
	api.HandleFunc("GET /api/erp/history", s.auth(s.erpHistory))
	api.HandleFunc("GET /api/scores", s.auth(s.scores))
	api.HandleFunc("GET /api/indices/history", s.auth(s.indicesHistory))
	api.HandleFunc("GET /api/market/breadth-detail", s.auth(s.marketBreadthDetail))
	api.HandleFunc("GET /api/market/style-compass", s.auth(s.styleCompass))
	api.HandleFunc("GET /api/data/freshness", s.auth(s.dataFreshness))
	api.HandleFunc("PUT /api/data/freshness/settings", s.auth(s.saveFreshnessSettings))
	api.HandleFunc("POST /api/data/freshness/{scope}/sync", s.auth(s.startIndexWarmup))
	api.HandleFunc("GET /api/markets/history", s.auth(s.globalMarketHistory))
	api.HandleFunc("GET /api/signals", s.auth(s.signals))
	api.HandleFunc("GET /api/params", s.auth(s.params))
	api.HandleFunc("POST /api/params", s.auth(s.saveParams))
	api.HandleFunc("DELETE /api/params/{version}", s.auth(s.deleteParams))
	api.HandleFunc("POST /api/backtest", s.auth(s.runBacktest))
	api.HandleFunc("POST /api/backtest/robust", s.auth(s.runRobust))
	api.HandleFunc("POST /api/backtest/ablation", s.auth(s.runAblation))
	api.HandleFunc("POST /api/backtest/custom", s.auth(s.runCustomBacktest))
	api.HandleFunc("POST /api/backtest/custom/scan", s.auth(s.scanCustomBacktest))
	api.HandleFunc("POST /api/backtest/custom/diagnostics", s.auth(s.runStrategyDiagnostics))
	api.HandleFunc("POST /api/ai/strategy-draft", s.auth(s.strategyDraft))
	api.HandleFunc("POST /api/ai/research-brief", s.auth(s.researchBrief))
	api.HandleFunc("GET /api/ai/research-briefs", s.auth(s.researchBriefs))
	api.HandleFunc("POST /api/backtest/rotation", s.auth(s.runRotationBacktest))
	api.HandleFunc("POST /api/backtest/combo", s.auth(s.runComboBacktest))
	api.HandleFunc("GET /api/custom-strategies", s.auth(s.listCustomStrategies))
	api.HandleFunc("POST /api/custom-strategies", s.auth(s.saveCustomStrategy))
	api.HandleFunc("PUT /api/custom-strategies/{id}", s.auth(s.saveCustomStrategy))
	api.HandleFunc("DELETE /api/custom-strategies/{id}", s.auth(s.deleteCustomStrategy))
	api.HandleFunc("PATCH /api/custom-strategies/{id}/watch", s.auth(s.setCustomStrategyWatch))
	api.HandleFunc("POST /api/jobs/sync", s.auth(s.startSync))
	api.HandleFunc("POST /api/jobs/breadth", s.auth(s.startBreadth))
	api.HandleFunc("GET /api/stocks/stats", s.auth(s.stockStats))
	api.HandleFunc("GET /api/funds", s.auth(s.funds))
	api.HandleFunc("GET /api/funds/search", s.auth(s.searchFunds))
	api.HandleFunc("POST /api/funds/watch", s.auth(s.watchFund))
	api.HandleFunc("DELETE /api/funds/watch/{code}", s.auth(s.unwatchFund))
	api.HandleFunc("GET /api/funds/{code}/nav", s.auth(s.fundNAV))
	api.HandleFunc("POST /api/jobs/funds", s.auth(s.startFunds))
	api.HandleFunc("GET /api/quality", s.auth(s.quality))
	api.HandleFunc("POST /api/jobs/crosscheck", s.auth(s.startCrossCheck))
	api.HandleFunc("POST /api/jobs/gapfill", s.auth(s.startGapFill))
	api.HandleFunc("POST /api/jobs/ext-backfill", s.auth(s.startExtBackfill))
	api.HandleFunc("GET /api/securities/search", s.auth(s.searchSecurities))
	api.HandleFunc("GET /api/securities/{kind}/{code}/series", s.auth(s.securitySeries))
	api.HandleFunc("GET /api/securities/{kind}/{code}/quote", s.auth(s.securityQuote))
	api.HandleFunc("GET /api/securities/{kind}/{code}/intraday", s.auth(s.securityIntraday))
	api.HandleFunc("GET /api/securities/{kind}/{code}/fills", s.auth(s.securityFills))
	api.HandleFunc("GET /api/stream", s.auth(s.stream))
	api.HandleFunc("GET /api/alerts", s.auth(s.listPriceAlerts))
	api.HandleFunc("POST /api/alerts", s.auth(s.savePriceAlert))
	api.HandleFunc("PUT /api/alerts/{id}", s.auth(s.savePriceAlert))
	api.HandleFunc("DELETE /api/alerts/{id}", s.auth(s.deletePriceAlert))
	api.HandleFunc("GET /api/alerts/logs", s.auth(s.listPriceAlertLogs))
	api.HandleFunc("POST /api/jobs/names", s.auth(s.startNames))
	api.HandleFunc("GET /api/portfolios", s.auth(s.portfolios))
	api.HandleFunc("POST /api/portfolios", s.auth(s.savePortfolio))
	api.HandleFunc("PUT /api/portfolios/{id}", s.auth(s.savePortfolio))
	api.HandleFunc("DELETE /api/portfolios/{id}", s.auth(s.deletePortfolio))
	api.HandleFunc("GET /api/portfolios/{id}/analysis", s.auth(s.analyzePortfolio))
	api.HandleFunc("POST /api/portfolios/{id}/analysis", s.auth(s.analyzePortfolio))
	api.HandleFunc("GET /api/portfolios/{id}/advanced", s.auth(s.advancedPortfolio))
	api.HandleFunc("GET /api/sim/accounts", s.auth(s.simAccounts))
	api.HandleFunc("POST /api/sim/accounts", s.auth(s.createSimAccount))
	api.HandleFunc("GET /api/sim/accounts/{id}", s.auth(s.simAccount))
	api.HandleFunc("DELETE /api/sim/accounts/{id}", s.auth(s.deleteSimAccount))
	api.HandleFunc("POST /api/sim/accounts/{id}/orders", s.auth(s.placeSimOrders))
	api.HandleFunc("PUT /api/sim/accounts/{id}/follow", s.auth(s.setSimFollow))
	api.HandleFunc("GET /api/sim/accounts/{id}/proposals", s.auth(s.simProposals))
	api.HandleFunc("POST /api/sim/accounts/{id}/proposals/{proposal}/approve", s.auth(s.approveSimProposal))
	api.HandleFunc("POST /api/sim/accounts/{id}/proposals/{proposal}/dismiss", s.auth(s.dismissSimProposal))
	api.HandleFunc("GET /api/sim/accounts/{id}/attribution", s.auth(s.simAttribution))
	api.HandleFunc("GET /api/sim/accounts/{id}/journal-stats", s.auth(s.simJournalStats))
	api.HandleFunc("PATCH /api/sim/accounts/{id}/orders/{oid}/review", s.auth(s.updateSimOrderReview))
	api.HandleFunc("POST /api/sim/accounts/{id}/orders/{oid}/cancel", s.auth(s.cancelSimOrder))
	api.HandleFunc("POST /api/sim/accounts/{id}/rebalance", s.auth(s.planSimRebalance))
	api.HandleFunc("POST /api/sim/accounts/{id}/from-strategy", s.auth(s.simFromStrategy))
	api.HandleFunc("GET /api/plugins", s.auth(s.plugins))
	api.HandleFunc("POST /api/plugins/install", s.auth(s.installPlugin))
	api.HandleFunc("PUT /api/plugins/{kind}/{name}", s.auth(s.savePlugin))
	api.HandleFunc("DELETE /api/plugins/{kind}/{name}", s.auth(s.uninstallPlugin))
	api.HandleFunc("POST /api/plugins/{kind}/{name}/test", s.auth(s.testPlugin))
	api.HandleFunc("POST /api/plugins/sources", s.auth(s.addPluginSource))
	api.HandleFunc("POST /api/plugins/sources/refresh", s.auth(s.refreshPluginSources))
	api.HandleFunc("DELETE /api/plugins/sources/{id}", s.auth(s.removePluginSource))
	api.HandleFunc("GET /api/modules", s.auth(s.uiModulesGet))
	api.HandleFunc("PUT /api/modules", s.auth(s.uiModulesSave))
	api.HandleFunc("GET /api/notify", s.auth(s.notifyState))
	api.HandleFunc("POST /api/notify/settings", s.auth(s.saveNotifySettings))
	api.HandleFunc("POST /api/notify/daily-test", s.auth(s.sendDailyTest))
	api.HandleFunc("POST /api/notify/channels", s.auth(s.saveChannel))
	api.HandleFunc("PUT /api/notify/channels/{id}", s.auth(s.saveChannel))
	api.HandleFunc("DELETE /api/notify/channels/{id}", s.auth(s.deleteChannel))
	api.HandleFunc("POST /api/notify/channels/{id}/test", s.auth(s.testChannel))
	api.HandleFunc("GET /api/storage", s.auth(s.storageState))
	api.HandleFunc("POST /api/storage/compact", s.auth(s.storageCompact))
	api.HandleFunc("POST /api/storage/prune-tick", s.auth(s.storagePruneTick))
	api.HandleFunc("GET /api/storage/backup-meta", s.auth(s.storageBackupMeta))
	api.HandleFunc("POST /api/storage/cleanup-backups", s.auth(s.storageCleanupBackups))
	api.HandleFunc("POST /api/storage/snapshots/export", s.auth(s.storageExportParquet))
	api.HandleFunc("POST /api/storage/snapshots/import", s.auth(s.storageImportParquet))
	api.HandleFunc("DELETE /api/storage/snapshots/{name}", s.auth(s.storageDeleteSnapshot))
	api.HandleFunc("GET /api/crypto", s.auth(s.cryptoState))
	api.HandleFunc("GET /api/crypto/klines", s.auth(s.cryptoKlines))
	api.HandleFunc("GET /api/crypto/price", s.auth(s.cryptoPrice))
	api.HandleFunc("GET /api/crypto/tickers", s.auth(s.cryptoTickers))
	api.HandleFunc("GET /api/crypto/resonance", s.auth(s.cryptoResonance))
	api.HandleFunc("GET /api/crypto/funding", s.auth(s.cryptoFunding))
	api.HandleFunc("POST /api/crypto/sync", s.auth(s.startCryptoSync))
	api.HandleFunc("GET /api/pm", s.auth(s.pmState))
	api.HandleFunc("GET /api/pm/events", s.auth(s.pmEvents))
	api.HandleFunc("GET /api/pm/events/{slug}", s.auth(s.pmEvent))
	api.HandleFunc("GET /api/pm/events/{slug}/markers", s.auth(s.pmEventMarkers))
	api.HandleFunc("GET /api/pm/search", s.auth(s.pmSearch))
	api.HandleFunc("GET /api/pm/prices", s.auth(s.pmPrices))
	api.HandleFunc("GET /api/pm/book", s.auth(s.pmBook))
	api.HandleFunc("GET /api/pm/books", s.auth(s.pmBooks))
	api.HandleFunc("GET /api/pm/signals", s.auth(s.pmSignals))
	api.HandleFunc("POST /api/pm/eval", s.auth(s.pmEval))
	api.HandleFunc("GET /api/pm/arb", s.auth(s.pmArb))
	api.HandleFunc("GET /api/pm/whales", s.auth(s.pmWhales))
	api.HandleFunc("POST /api/pm/whales", s.auth(s.pmWhaleSave))
	api.HandleFunc("DELETE /api/pm/whales/{addr}", s.auth(s.pmWhaleDelete))
	api.HandleFunc("GET /api/pm/trades", s.auth(s.pmTrades))
	api.HandleFunc("GET /api/pm/exec", s.auth(s.pmExecGet))
	api.HandleFunc("POST /api/pm/exec", s.auth(s.pmExecSave))
	api.HandleFunc("GET /api/pm/proposals", s.auth(s.pmProposals))
	api.HandleFunc("POST /api/pm/proposals/{id}/approve", s.auth(s.pmProposalApprove))
	api.HandleFunc("POST /api/pm/proposals/{id}/reject", s.auth(s.pmProposalReject))
	api.HandleFunc("POST /api/pm/watch", s.auth(s.pmWatch))
	api.HandleFunc("DELETE /api/pm/watch/{slug}", s.auth(s.pmUnwatch))
	api.HandleFunc("POST /api/pm/sync", s.auth(s.startPMSync))
	api.HandleFunc("GET /api/pm/sim", s.auth(s.pmSimState))
	api.HandleFunc("POST /api/pm/sim/accounts", s.auth(s.createPMSimAccount))
	api.HandleFunc("GET /api/pm/sim/accounts/{id}", s.auth(s.pmSimAccount))
	api.HandleFunc("PUT /api/pm/sim/accounts/{id}/params", s.auth(s.setPMSimParams))
	api.HandleFunc("DELETE /api/pm/sim/accounts/{id}", s.auth(s.deletePMSimAccount))
	api.HandleFunc("POST /api/pm/sim/orders", s.auth(s.placePMSimOrder))
	api.HandleFunc("POST /api/pm/halt", s.auth(s.setPMHalt))
	api.HandleFunc("GET /api/jobs/current", s.auth(s.currentJob))
	api.HandleFunc("POST /api/jobs/cancel", s.auth(s.cancelJob))
	api.HandleFunc("GET /api/jobs", s.auth(s.recentJobs))
	api.HandleFunc("GET /api/audit", s.auth(s.audits))
	api.HandleFunc("GET /api/screener", s.auth(s.screener))
	api.HandleFunc("POST /api/screener/sync-fundamentals", s.auth(s.syncFundamentals))
	api.HandleFunc("GET /api/screener/presets", s.auth(s.screenerPresetsList))
	api.HandleFunc("POST /api/screener/presets", s.auth(s.screenerPresetSave))
	api.HandleFunc("DELETE /api/screener/presets/{id}", s.auth(s.screenerPresetDelete))
	api.HandleFunc("GET /api/sector-etfs", s.auth(s.sectorETFs))
	api.HandleFunc("GET /api/stocks/watch", s.auth(s.stockWatchList))
	api.HandleFunc("POST /api/stocks/watch", s.auth(s.stockWatchAdd))
	api.HandleFunc("POST /api/stocks/watch/bulk", s.auth(s.stockWatchAddMany))
	api.HandleFunc("DELETE /api/stocks/watch/{kind}/{code}", s.auth(s.stockWatchDelete))
	api.HandleFunc("GET /api/notes", s.auth(s.notesList))
	api.HandleFunc("POST /api/notes", s.auth(s.noteSave))
	api.HandleFunc("PUT /api/notes/{id}", s.auth(s.noteSave))
	api.HandleFunc("DELETE /api/notes/{id}", s.auth(s.noteDelete))
	api.Handle("/api/", s.auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "not found")
	})))

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", s.healthz)
	root.Handle("/api/", s.guard(api))
	if s.opt.Static != nil {
		spa := spaHandler(s.opt.Static)
		root.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
			spa.ServeHTTP(w, r)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := requestHost(r.Host)
		if !hostAllowed(host, s.allowedHosts) {
			writeErr(w, http.StatusForbidden, "host "+host+" not allowed; configure allowed_hosts, MT_ALLOWED_HOSTS, or -allowed-hosts")
			return
		}
		root.ServeHTTP(w, r)
	})
}

func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
			writeErr(w, http.StatusForbidden, "origin mismatch")
			return
		}
		limit := int64(1 << 20)
		if r.Method == http.MethodPost && r.URL.Path == "/api/workspace/import" {
			limit = workspaceRequestLimit
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

func (s *Server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err == nil {
			ok, err := s.store.ValidSession(r.Context(), c.Value, s.now())
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			if ok {
				h(w, r)
				return
			}
		}
		writeErr(w, http.StatusUnauthorized, "未登录")
	}
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, s.opt.TrustProxy)
	now := s.now()
	if blocked, left := s.limiter.Blocked(ip, now); blocked {
		w.Header().Set("Retry-After", strconv.Itoa(int(left.Seconds())+1))
		writeErr(w, http.StatusTooManyRequests, "登录失败次数过多，请稍后再试")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	s.authMu.RLock()
	defer s.authMu.RUnlock()
	pwHash, err := s.passwordHash(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if pwHash == "" {
		writeErr(w, http.StatusPreconditionRequired, "尚未初始化管理员口令，请先设置口令")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(pwHash), []byte(req.Password)) != nil {
		s.limiter.Fail(ip, now)
		writeErr(w, http.StatusUnauthorized, "口令错误")
		return
	}
	s.limiter.Reset(ip)
	token := newToken()
	if err := s.store.CreateSession(r.Context(), token, now, sessionTTL); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	setSessionCookie(w, r, token)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = s.store.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteLaxMode})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type sourceOption struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

type metricView struct {
	ds.Metric
	Route             []string         `json:"route"`
	RouteLabels       []string         `json:"routeLabels"`
	AvailableSources  []sourceOption   `json:"availableSources"`
	Coverage          []store.Coverage `json:"coverage"`
	First             string           `json:"first"`
	Last              string           `json:"last"`
	Days              int              `json:"days"`
	Sources           []metricSource   `json:"sources"`
	BehindTradingDays int              `json:"behindTradingDays"`
}

type metricSource struct {
	Source   string `json:"source"`
	Label    string `json:"label"`
	First    string `json:"first"`
	Last     string `json:"last"`
	Days     int    `json:"days"`
	Priority int    `json:"priority,omitempty"`
}

func pluginDisplayLabel(kind plugin.Kind, name string) string {
	if name == "derived" || name == "ma200" {
		return "本地自动计算"
	}
	if mf, ok := plugin.Get(kind, name); ok && mf.Label != "" {
		return mf.Label
	}
	fallback := map[string]string{
		"csindex":        "中证指数",
		"eastmoney":      "东方财富",
		"eastmoney-fund": "天天基金",
		"tdx":            "通达信行情",
		"tencent":        "腾讯财经",
		"stockdb":        "StockDB",
		"binance":        "币安 Binance",
		"okx":            "欧易 OKX",
		"polymarket":     "Polymarket",
	}
	if l, ok := fallback[name]; ok {
		return l
	}
	return name
}

func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	cov, err := s.store.Coverage(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	byMetric := map[ds.MetricID][]store.Coverage{}
	for _, c := range cov {
		byMetric[c.Metric] = append(byMetric[c.Metric], c)
	}
	now := s.now()
	latestFinal := ds.LatestFinalDate(now)

	out := []metricView{}
	for _, m := range ds.Metrics() {
		route := s.hub.Route(m.ID)
		if route == nil {
			route = []string{}
		}
		labels := make([]string, 0, len(route))
		for _, name := range route {
			labels = append(labels, pluginDisplayLabel(plugin.KindMetric, name))
		}
		availNames := s.hub.AvailableProviders(m.ID)
		avail := make([]sourceOption, 0, len(availNames))
		for _, name := range availNames {
			avail = append(avail, sourceOption{Name: name, Label: pluginDisplayLabel(plugin.KindMetric, name)})
		}

		mcov := byMetric[m.ID]
		points, _, err := job.LoadMetricRange(r.Context(), s.store, m.ID, route, mcov, "", "")
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		priority := make(map[string]int)
		for i, source := range job.MetricSourceOrder(m.ID, route, mcov, "", "") {
			priority[source] = i + 1
		}
		sources := make([]metricSource, 0, len(mcov))
		for _, c := range mcov {
			sources = append(sources, metricSource{Source: c.Source, Label: pluginDisplayLabel(plugin.KindMetric, c.Source), First: c.First, Last: c.Last, Days: c.Count, Priority: priority[c.Source]})
		}
		slices.SortStableFunc(sources, func(a, b metricSource) int {
			if a.Priority == 0 || b.Priority == 0 {
				return b.Priority - a.Priority
			}
			return a.Priority - b.Priority
		})
		first, bestLast := "", ""
		if len(points) > 0 {
			first, bestLast = points[0].Date, points[len(points)-1].Date
		}
		behind := 0
		if bestLast != "" && bestLast < latestFinal {
			// 计算交易日滞后（跳过周末，减去指标自身披露延迟 LagDays）
			if t1, e1 := time.Parse("2006-01-02", bestLast); e1 == nil {
				if t2, e2 := time.Parse("2006-01-02", latestFinal); e2 == nil {
					weekdays := 0
					for d := t1.AddDate(0, 0, 1); !d.After(t2); d = d.AddDate(0, 0, 1) {
						if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
							weekdays++
						}
					}
					behind = max(0, weekdays-m.LagDays)
				}
			}
		}

		out = append(out, metricView{
			Metric:            m,
			Route:             route,
			RouteLabels:       labels,
			AvailableSources:  avail,
			Coverage:          mcov,
			First:             first,
			Last:              bestLast,
			Days:              len(points),
			Sources:           sources,
			BehindTradingDays: behind,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// saveMetricRoute 在数据同步页直接可视化切换某个指标的数据来源优先级，保存并热重载。
func (s *Server) saveMetricRoute(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Metric  string   `json:"metric"`
		Sources []string `json:"sources"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	m, ok := ds.Lookup(ds.MetricID(req.Metric))
	if !ok || m.Deprecated {
		writeErr(w, http.StatusBadRequest, "未知指标")
		return
	}
	if m.Derived {
		writeErr(w, http.StatusBadRequest, "该指标由本地日线自动派生计算，无需手工指定外部来源")
		return
	}
	cfg, _, _, exists, err := s.store.LoadAppConfig(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !exists {
		if s.opt.Config != nil {
			cfg = s.opt.Config.Clone()
		} else {
			cfg = config.Default()
		}
	}
	if cfg.Sources.Routes == nil {
		cfg.Sources.Routes = map[string][]string{}
	}
	var cleaned []string
	seen := map[string]bool{}
	for _, src := range req.Sources {
		src = strings.TrimSpace(src)
		if src != "" && !seen[src] {
			seen[src] = true
			cleaned = append(cleaned, src)
		}
	}
	if len(cleaned) == 0 {
		delete(cfg.Sources.Routes, req.Metric) // 空数组恢复自动默认路由
	} else {
		cfg.Sources.Routes[req.Metric] = cleaned
	}
	if err := s.store.SaveAppConfig(r.Context(), cfg, "db", s.now()); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.opt.OnReload != nil {
		_ = s.opt.OnReload(r.Context())
	} else {
		_ = s.hub.Reload(ds.Env{HTTP: &http.Client{Timeout: 60 * time.Second}, Now: s.now}, cfg.Sources.Enabled, cfg.Sources.Routes, cfg.Sources.Options)
	}
	s.audit(r.Context(), "metric.route", req.Metric, map[string]any{"sources": cleaned})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "route": s.hub.Route(m.ID)})
}

func (s *Server) series(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := ds.MetricID(q.Get("metric"))
	if _, ok := ds.Lookup(id); !ok {
		writeErr(w, http.StatusBadRequest, "unknown metric")
		return
	}
	source := q.Get("source")
	if source == "" {
		cov, err := s.store.Coverage(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		have := map[string]bool{}
		for _, c := range cov {
			if c.Metric == id {
				have[c.Source] = true
			}
		}
		for _, name := range s.hub.Route(id) {
			if have[name] {
				source = name
				break
			}
		}
	}
	pts := []ds.Point{}
	if source != "" {
		var err error
		if pts, err = s.store.Series(r.Context(), id, source, q.Get("from"), q.Get("to")); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"metric": id, "source": source, "sourceLabel": pluginDisplayLabel(plugin.KindMetric, source), "points": pts})
}

func (s *Server) startSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Full     bool `json:"full"`
		CoreOnly bool `json:"coreOnly"`
		Fast     bool `json:"fast"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	var (
		st  *job.Status
		err error
	)
	if req.Fast {
		st, err = s.runner.StartSyncFast()
	} else if req.CoreOnly {
		st, err = s.runner.StartSyncCore(req.Full)
	} else {
		st, err = s.runner.StartSync(req.Full)
	}
	if errors.Is(err, job.ErrBusy) {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, st)
}

func (s *Server) startBreadth(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Full bool `json:"full"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	var st *job.Status
	var err error
	if req.Full {
		st, err = s.runner.StartBreadth(true)
	} else {
		st, err = s.runner.StartSyncStocks()
	}
	switch {
	case errors.Is(err, job.ErrBusy):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, job.ErrNoStockSource):
		writeErr(w, http.StatusBadRequest, err.Error())
	case err != nil:
		writeErr(w, http.StatusInternalServerError, err.Error())
	default:
		writeJSON(w, http.StatusAccepted, st)
	}
}

func (s *Server) stockStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.StockStats(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.mu.RLock()
	srcLabel := s.stockSource
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"stats": st, "source": srcLabel})
}

func (s *Server) currentJob(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.runner.Current())
}

func (s *Server) cancelJob(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID <= 0 {
		writeErr(w, http.StatusBadRequest, "请提供正在运行的任务 ID")
		return
	}
	if err := s.runner.Cancel(req.ID); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	s.audit(r.Context(), "job.cancel", strconv.FormatInt(req.ID, 10), nil)
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

func (s *Server) recentJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.store.RecentJobs(r.Context(), 20)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if jobs == nil {
		jobs = []store.JobRun{}
	}
	writeJSON(w, http.StatusOK, jobs)
}

func spaHandler(static fs.FS) http.Handler {
	files := http.FileServerFS(static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if fi, err := fs.Stat(static, p); err == nil && !fi.IsDir() {
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(static, "index.html")
		if err != nil {
			http.Error(w, "前端尚未构建：请在 web/ 目录执行 pnpm build 后重新编译", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("web: encode: %v", err)
	}
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	if code >= http.StatusInternalServerError {
		requestID := strconv.FormatInt(time.Now().UnixNano(), 16)
		log.Printf("web: request %s failed: %s", requestID, msg)
		w.Header().Set("X-Request-ID", requestID)
		msg = "internal server error"
		writeJSON(w, code, map[string]any{"code": code, "error": msg, "requestId": requestID})
		return
	}
	writeJSON(w, code, map[string]any{"code": code, "error": msg})
}

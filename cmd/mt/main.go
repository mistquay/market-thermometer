// mt 市场波段温度计。
//
//	mt serve  [-db data/mt.db] [-listen 127.0.0.1:8080] [-trust-proxy] [-schedule=false]  启动 Web 服务与定时任务
//	mt sync   [-db data/mt.db] [-full]   命令行同步数据
//	mt breadth [-db data/mt.db] [-full]  计算市场广度
//	mt score  [-db data/mt.db]           按生效参数重算全部得分
//	mt import-bars [-db data/mt.db] [-source 名称] 文件.csv  导入日线（code,date,close[,mult]）
//	mt ext-backfill [-db data/mt.db] [-from 2015-01-01]  回填 A 股 OHLC、成交、估值
//	mt gapfill [-db data/mt.db] -source tencent 代码…    用数据源补齐个股日线缺口
//	mt hashpw                            从标准输入读口令，输出 bcrypt 哈希
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	"golang.org/x/crypto/bcrypt"

	"market-thermometer/internal/ai"
	"market-thermometer/internal/config"
	ds "market-thermometer/internal/datasource"
	_ "market-thermometer/internal/datasource/binance" // X2：注册内置币安源（现货镜像降级 + 永续），与 okx 一样优先于同名外部插件
	"market-thermometer/internal/datasource/cninfo"
	"market-thermometer/internal/datasource/events"
	newsds "market-thermometer/internal/datasource/news"
	"market-thermometer/internal/datasource/research"
	_ "market-thermometer/internal/derived/ma200"
	"market-thermometer/internal/engine"
	"market-thermometer/internal/importer"
	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
	"market-thermometer/internal/notify"
	"market-thermometer/internal/plugin"
	"market-thermometer/internal/plugin/ext"
	pmarket "market-thermometer/internal/plugin/market"
	"market-thermometer/internal/pmeval"
	"market-thermometer/internal/pmtrade"
	"market-thermometer/internal/store"
	_ "market-thermometer/internal/strategy/thermometer"
	"market-thermometer/internal/web"
	"market-thermometer/internal/webui"
)

var (
	version   = "dev"
	commit    = "none"
	buildDate = "unknown"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = cmdServe(os.Args[2:])
	case "sync":
		err = cmdSync(os.Args[2:])
	case "breadth":
		err = cmdBreadth(os.Args[2:])
	case "import-bars":
		err = cmdImportBars(os.Args[2:])
	case "ext-backfill":
		err = cmdExtBackfill(os.Args[2:])
	case "polymarket":
		err = cmdPM(os.Args[2:])
	case "crypto":
		err = cmdCrypto(os.Args[2:])
	case "news":
		err = cmdNews(os.Args[2:])
	case "tdx":
		err = cmdTDX(os.Args[2:])
	case "calendar":
		err = cmdCalendar(os.Args[2:])
	case "pmbook":
		err = cmdPMBook(os.Args[2:])
	case "pmeval":
		err = cmdPMEval(os.Args[2:])
	case "gapfill":
		err = cmdGapFill(os.Args[2:])
	case "score":
		err = cmdScore(os.Args[2:])
	case "config":
		err = cmdConfig(os.Args[2:])
	case "plugin":
		err = cmdPlugin(os.Args[2:])
	case "hashpw":
		err = cmdHashPW()
	case "healthcheck":
		err = cmdHealthcheck(os.Args[2:])
	case "mcp":
		err = cmdMCP(os.Args[2:])
	case "version", "-v", "--version":
		fmt.Printf("mt %s (commit %s, built %s)\n", version, commit, buildDate)
		return
	default:
		usage()
	}
	if err != nil {
		log.Fatal(err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "脉图投研 Market Terminal (mt) — 本地多市场量化投研与模拟交易终端")
	fmt.Fprintln(os.Stderr, "用法: mt serve|sync|breadth|score|config|plugin|crypto|news|tdx|calendar|mcp|polymarket|pmbook|pmeval|gapfill|import-bars|ext-backfill|hashpw|healthcheck|version [-db data/mt.db] [-listen 127.0.0.1:8080]")
	os.Exit(2)
}

type app struct {
	mu            sync.Mutex
	reloadMu      sync.Mutex
	serveCtx      context.Context // serve 的后台生命周期 ctx；非 nil 表示正在 serve（热启动后台同步用）
	shutdownOnce  sync.Once
	scheduleOn    bool
	newsMode      string
	newsConfigKey string
	cryptoStarted bool
	pmStarted     bool

	cfg        *config.Config
	cfgSource  string
	store      *store.Store
	pmgr       *pmarket.Manager
	hub        *ds.Hub
	runner     *job.Runner
	pusher     *job.Pusher
	webSrv     *web.Server
	crypto     *job.CryptoSyncer
	pm         *job.PMSyncer
	pmBook     *job.PMBookCollector
	shadow     *job.PMShadow
	news       *job.NewsHub
	tdxBoards  *job.TDXBoardSyncer
	tdxMonitor *job.TDXMonitor
	ai         *ai.Runtime // P10-B1 投研模型运行时配置，热重载时更新
}

func defaultDBPath() string {
	if v := strings.TrimSpace(os.Getenv("MT_DB")); v != "" {
		return v
	}
	return "data/mt.db"
}

func setup(fs *flag.FlagSet, args []string) (*app, error) {
	cfgPath := fs.String("c", "", "可选：旧版 YAML 配置文件导入路径（留空则零配置启动，完全从数据库读取配置）")
	dbFlag := fs.String("db", "", "SQLite 主数据库路径（默认 data/mt.db，时序库自动落盘至同目录 market.duckdb）")
	tickFlag := fs.String("tick-db", "", "可选：旧版高频盘口 SQLite 路径（启动时自动无损迁入 tick.duckdb）")
	listenFlag := fs.String("listen", "", "可选：临时覆盖 HTTP 监听地址（如 127.0.0.1:8091）")
	allowedHostsFlag := fs.String("allowed-hosts", "", "可选：额外允许的 Host，逗号分隔（也可用 MT_ALLOWED_HOSTS）")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	var (
		cfg       *config.Config
		cfgSource string
		yamlCfg   *config.Config
	)
	dbPath := *dbFlag
	tickPath := *tickFlag
	if *cfgPath != "" {
		var err error
		yamlCfg, err = config.Load(*cfgPath)
		if err != nil {
			return nil, err
		}
		if dbPath == "" {
			dbPath = yamlCfg.DBPath
		}
		if tickPath == "" {
			tickPath = yamlCfg.TickDBPath
		}
	}
	if dbPath == "" {
		dbPath = defaultDBPath()
	}
	if tickPath == "" {
		tickPath = strings.TrimSpace(os.Getenv("MT_TICK_DB"))
	}
	if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	st, err := store.OpenWithTick(dbPath, tickPath)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "lock") || strings.Contains(strings.ToLower(err.Error()), "used by another process") {
			return nil, fmt.Errorf("数据库正被运行中的 mt serve 占用，请直接在 Web 界面操作或先停止后台服务：%w", err)
		}
		return nil, err
	}
	ctx := context.Background()
	now := time.Now()
	switch {
	case yamlCfg != nil:
		cfg, cfgSource = yamlCfg, "yaml"
		if _, _, _, exists, err := st.LoadAppConfig(ctx); err == nil && !exists {
			_ = st.SaveAppConfig(ctx, yamlCfg, "imported", now)
			if yamlCfg.AdminPasswordHash != "" {
				_ = st.SaveAdminPasswordHash(ctx, yamlCfg.AdminPasswordHash, now)
			}
		}
	default:
		dbCfg, src, _, exists, err := st.LoadAppConfig(ctx)
		if err != nil {
			st.Close()
			return nil, fmt.Errorf("load db config: %w", err)
		}
		if exists {
			cfg, cfgSource = dbCfg, src
		} else if dbPath == defaultDBPath() {
			if legacy, lerr := config.Load("config.yaml"); lerr == nil {
				cfg, cfgSource = legacy, "imported"
				if err := st.SaveAppConfig(ctx, legacy, "imported", now); err != nil {
					st.Close()
					return nil, fmt.Errorf("import legacy config to db: %w", err)
				}
				if legacy.AdminPasswordHash != "" {
					_ = st.SaveAdminPasswordHash(ctx, legacy.AdminPasswordHash, now)
				}
				log.Printf("已自动迁移旧配置文件到数据库 app_config")
			}
		}
		if cfg == nil {
			cfg, cfgSource = config.Default(), "default"
			cfg.DBPath, cfg.TickDBPath = dbPath, tickPath
			if err := st.SaveAppConfig(ctx, cfg, "default", now); err != nil {
				st.Close()
				return nil, fmt.Errorf("init default config: %w", err)
			}
			if sets, serr := st.ListParams(ctx); serr == nil && len(sets) == 0 {
				_ = st.SaveParams(ctx, "方案C+昂贵卖顶（默认校准）", engine.CalibratedParams(), true, now)
			}
			log.Printf("零配置启动：已初始化内置默认配置到 %s", dbPath)
		}
	}
	if *listenFlag != "" {
		cfg.Listen = *listenFlag
	} else if v := strings.TrimSpace(os.Getenv("MT_LISTEN")); v != "" {
		cfg.Listen = v
	}
	allowedHosts := strings.TrimSpace(os.Getenv("MT_ALLOWED_HOSTS"))
	if strings.TrimSpace(*allowedHostsFlag) != "" {
		allowedHosts = strings.Trim(strings.TrimSpace(allowedHosts+","+*allowedHostsFlag), ",")
	}
	if allowedHosts != "" {
		seen := make(map[string]bool, len(cfg.AllowedHosts))
		for _, host := range cfg.AllowedHosts {
			seen[config.NormalizeHost(host)] = true
		}
		for _, raw := range strings.Split(allowedHosts, ",") {
			host := config.NormalizeHost(raw)
			if host == "" {
				log.Printf("忽略无效的 MT_ALLOWED_HOSTS 条目：%q", strings.TrimSpace(raw))
			}
			if host != "" && !seen[host] {
				cfg.AllowedHosts = append(cfg.AllowedHosts, host)
				seen[host] = true
			}
		}
	}
	if err := cfg.Normalize(); err != nil {
		st.Close()
		return nil, err
	}

	a := &app{
		cfg:        cfg,
		cfgSource:  cfgSource,
		store:      st,
		crypto:     job.NewCryptoSyncer(st, nil, nil, nil, 15*time.Minute),
		pm:         job.NewPMSyncer(st, nil, nil, 30, 10*time.Minute),
		tdxBoards:  job.NewTDXBoardSyncer(st),
		tdxMonitor: job.NewTDXMonitor(st),
		ai:         ai.NewRuntime(),
	}
	a.ai.Apply(cfg.AI, cfg.HTTPProxy)
	selectedNews := a.buildNewsSources(cfg)
	a.news = job.NewNewsHub(st, selectedNews)

	dataDir := filepath.Dir(dbPath)
	a.pmgr = pmarket.NewManager(
		st,
		dataDir,
		func() *http.Client {
			tr, _ := outboundTransport(a.currentCfg(), a.currentCfg().HTTPProxy != "")
			return &http.Client{Timeout: 60 * time.Second, Transport: tr}
		},
		func() string { return a.currentCfg().HTTPProxy },
	)

	// 1. 初始化插件市场并挂载本地已安装插件。
	if err := a.pmgr.Init(ctx); err != nil {
		log.Printf("插件管理器初始化警告：%v", err)
	}

	// 2. 兼容旧配置中的手工本地目录插件
	for _, pc := range cfg.Plugins {
		if pc.Disabled {
			continue
		}
		dir, _ := filepath.Abs(pc.Dir)
		p, err := ext.InstallOrReplace(ext.Spec{
			Dir: dir, Command: pc.Command, Timeout: time.Duration(pc.TimeoutS) * time.Second, PoolSize: pc.PoolSize,
		})
		if err != nil {
			log.Printf("本地插件 %s 加载失败（已跳过）：%v", pc.Dir, err)
			continue
		}
		p.SetConfig(pc.Config)
		m := p.Manifest()
		if saved, ok, err := st.PluginConfig(ctx, m.ID()); err == nil && ok {
			p.SetConfig(saved.Config)
			p.SetEnabled(saved.Enabled)
		}
		log.Printf("本地插件 %s（%s %s）已登记", m.Name, plugin.KindLabel[m.Kind], m.Version)
	}

	hub, err := ds.NewHub(ds.Env{HTTP: &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{Proxy: nil}}, Now: time.Now}, []string{}, nil, nil)
	if err != nil {
		st.Close()
		return nil, err
	}
	a.hub = hub
	a.runner = job.NewRunner(st, hub, market.CN, cfg.BackfillStartTime())

	// 3. 按当前数据库配置与已启用插件完成首次运行时绑定
	if err := a.applyRuntime(ctx, cfg); err != nil {
		st.Close()
		return nil, err
	}

	if b := cfg.Polymarket.Book; a.pm.Configured() && b.EveryMs > 0 {
		series := b.Series
		if len(series) == 0 {
			series = cfg.Polymarket.Series
		}
		a.pmBook = job.NewPMBookCollector(st, a.pm.Source(), series, time.Duration(b.EveryMs)*time.Millisecond, b.Levels, b.KeepDays)
		if a.crypto.Configured() {
			a.pmBook.WithSpot(a.crypto.Price)
		}
		if b.WS {
			pSpot, pPM := "", ""
			if cfg.Crypto.Proxy {
				pSpot = cfg.HTTPProxy
			}
			if cfg.Polymarket.Proxy {
				pPM = cfg.HTTPProxy
			}
			a.pmBook.WithWS(job.NewPMWSFeed(pSpot, pPM))
		}
	}
	if a.pmBook != nil && cfg.Polymarket.Strategy.Shadow {
		a.shadow = job.NewPMShadow(st, cfg.Polymarket.Strategy.MinEdge).WithDF(cfg.Polymarket.Strategy.DF).WithSource(a.pm.Source())
		a.pmBook.OnTick(a.shadow.Tick)
	}

	a.pmgr.SetReloadHook(a.Reload)
	return a, nil
}

func (a *app) currentCfg() *config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

// isPluginActive 判断某个类型与名称的外部插件当前是否已登记且处于启用状态。
func isPluginActive(kind plugin.Kind, name string) bool {
	id := string(kind) + "/" + name
	if p := ext.Get(id); p != nil {
		return !p.Status().Disabled
	}
	_, ok := plugin.Get(kind, name)
	return ok
}

// activePluginsOfKind 返回当前所有已安装且处于启用状态的某类插件名称列表（优先保留 preferred 顺序，其后追加新安装的同类型插件）。
func activePluginsOfKind(kind plugin.Kind, preferred []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, name := range preferred {
		if !seen[name] && isPluginActive(kind, name) {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, mf := range plugin.All() {
		if mf.Kind == kind && !mf.Builtin && !seen[mf.Name] && isPluginActive(kind, mf.Name) {
			seen[mf.Name] = true
			out = append(out, mf.Name)
		}
	}
	return out
}

// Reload 从数据库重新加载最新配置与已挂载插件，并在不中断 Web 服务的前提下热更新全链路运行时。
func (a *app) Reload(ctx context.Context) error {
	a.reloadMu.Lock()
	defer a.reloadMu.Unlock()
	dbCfg, _, _, exists, err := a.store.LoadAppConfig(ctx)
	if err != nil {
		return err
	}
	if !exists {
		dbCfg = a.currentCfg().Clone()
	}
	if err := dbCfg.Normalize(); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = dbCfg
	a.mu.Unlock()
	return a.applyRuntime(ctx, dbCfg)
}

func (a *app) applyRuntime(ctx context.Context, cfg *config.Config) error {
	env := ds.Env{HTTP: &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{Proxy: nil}}, Now: time.Now}

	metricNames := activePluginsOfKind(plugin.KindMetric, cfg.Sources.Enabled)
	if err := a.hub.Reload(env, metricNames, cfg.Sources.Routes, cfg.Sources.Options); err != nil {
		log.Printf("Hub 热重载部分回退: %v", err)
	}
	if a.ai != nil {
		a.ai.Apply(cfg.AI, cfg.HTTPProxy)
	}
	stockSrcs, _ := a.applyRuntimeStock(env, cfg)
	a.applyRuntimeNotify(cfg)
	a.applyRuntimeNews(cfg)
	cryptoNames := a.applyRuntimeCrypto(cfg)
	a.applyRuntimePM(cfg)

	var stockLabels []string
	for _, src := range stockSrcs {
		if mf, ok := plugin.Get(plugin.KindStock, src.Name()); ok && mf.Label != "" {
			stockLabels = append(stockLabels, mf.Label)
		} else {
			stockLabels = append(stockLabels, src.Name())
		}
	}
	if a.webSrv != nil {
		a.webSrv.UpdateRuntimeState(strings.Join(stockLabels, " → "), cryptoNames)
		a.webSrv.ConfigureLiveCrypto(cryptoNames, cryptoProxy(cfg))
	}

	a.mu.Lock()
	if a.scheduleOn && a.serveCtx != nil {
		if !a.cryptoStarted && (a.crypto.Configured() || a.crypto.PerpConfigured()) {
			a.cryptoStarted = true
			a.runner.Go(a.crypto.Run)
			log.Printf("加密行情后台同步已热启动：%v", a.crypto.Symbols())
		}
		if !a.pmStarted && a.pm.Configured() {
			a.pmStarted = true
			a.runner.Go(a.pm.Run)
			log.Printf("Polymarket 后台同步已热启动：%v", a.pm.Series())
		}
	}
	a.mu.Unlock()
	return nil
}

// applyRuntimeNews 按当前 scheduleOn/newsMode 绑定新闻源。
// setup 阶段以零值标志先跑一次，serve 启动标志生效后由 startServeNews 再跑一次。
func (a *app) applyRuntimeNews(cfg *config.Config) {
	newsSources := a.buildNewsSources(cfg)
	a.news.SetConfiguredSources(cfg.News.Sources)
	a.mu.Lock()
	scheduleOn, newsMode := a.scheduleOn, a.newsMode
	a.mu.Unlock()
	if !newsCollectionEnabled(cfg, scheduleOn, newsMode) {
		newsSources = nil
	}
	newsKey := newsRuntimeKey(cfg, scheduleOn, newsMode)
	a.mu.Lock()
	newsChanged := a.newsConfigKey != newsKey
	if newsChanged {
		a.newsConfigKey = newsKey
	}
	a.mu.Unlock()
	if newsChanged {
		a.news.Reconfigure(newsSources)
	}
}

// startServeNews 是 cmdServe 在 setup 之后设置启动标志的可测入口。
func (a *app) startServeNews(scheduleOn bool, newsMode string) error {
	if newsMode != "auto" && newsMode != "on" && newsMode != "off" {
		return fmt.Errorf("-news 必须是 auto、on 或 off")
	}
	a.mu.Lock()
	a.scheduleOn = scheduleOn
	a.newsMode = newsMode
	a.mu.Unlock()
	a.applyRuntimeNews(a.currentCfg())
	return nil
}

// enableNewsOnce 供 mt news fetch 等一次性命令显式启用新闻源，
// 不复用 serve 的 schedule/newsMode 判断。
func (a *app) enableNewsOnce() {
	a.news.Reconfigure(a.buildNewsSources(a.currentCfg()))
}

func newsCollectionEnabled(cfg *config.Config, scheduleOn bool, mode string) bool {
	if cfg == nil || !cfg.News.Enabled || mode == "off" {
		return false
	}
	return mode == "on" || scheduleOn
}

func newsRuntimeKey(cfg *config.Config, scheduleOn bool, mode string) string {
	if cfg == nil {
		return "disabled"
	}
	return strings.Join([]string{
		fmt.Sprintf("%t", cfg.News.Enabled),
		strings.Join(cfg.News.Sources, ","),
		fmt.Sprintf("%t", cfg.News.Proxy),
		cfg.HTTPProxy,
		fmt.Sprintf("%t", scheduleOn), mode,
	}, "|")
}

func (a *app) buildNewsSources(cfg *config.Config) []ds.NewsSource {
	if cfg == nil || !cfg.News.Enabled {
		return nil
	}
	transport, err := outboundTransport(cfg, cfg.News.Proxy)
	if err != nil {
		log.Printf("新闻代理配置无效，改用直连：%v", err)
		transport = &http.Transport{Proxy: nil}
	}
	all := newsds.NewBuiltin(&http.Client{Timeout: 15 * time.Second, Transport: transport})
	byName := make(map[string]ds.NewsSource, len(all))
	for _, source := range all {
		byName[source.Name()] = source
	}
	if a.tdxMonitor != nil {
		byName["tdx_unusual"] = job.NewTDXUnusualNewsSource(a.store, a.tdxMonitor)
	}
	selected := make([]ds.NewsSource, 0, len(cfg.News.Sources))
	for _, name := range cfg.News.Sources {
		if source, ok := byName[name]; ok {
			selected = append(selected, source)
		} else {
			log.Printf("未知新闻源 %q，已跳过", name)
		}
	}
	return selected
}

func cryptoProxy(cfg *config.Config) string {
	if cfg.Crypto.Proxy {
		return cfg.HTTPProxy
	}
	return ""
}

func outboundTransport(cfg *config.Config, proxy bool) (*http.Transport, error) {
	if cfg == nil || !proxy || cfg.HTTPProxy == "" {
		return &http.Transport{Proxy: nil}, nil
	}
	u, err := url.Parse(cfg.HTTPProxy)
	if err != nil {
		return nil, errors.New("http_proxy: 代理地址格式不正确")
	}
	return &http.Transport{Proxy: http.ProxyURL(u)}, nil
}

func buildNotifyEnv(httpProxy string) (notify.Env, error) {
	direct := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{Proxy: nil}}
	proxied := direct
	if httpProxy != "" {
		u, err := url.Parse(httpProxy)
		if err != nil || u.Host == "" {
			return notify.Env{}, errors.New("代理地址格式不正确")
		}
		proxied = &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(u)}}
	}
	return notify.Env{HTTP: direct, Proxy: proxied}, nil
}

func (a *app) newPusher() (*job.Pusher, error) {
	penv, err := buildNotifyEnv(a.cfg.HTTPProxy)
	if err != nil {
		return nil, err
	}
	return job.NewPusher(a.store, penv, market.CN), nil
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	trustProxy := fs.Bool("trust-proxy", false, "信任反向代理的 X-Real-IP 头（部署在 Caddy/Nginx 之后时开启；仅对 -trusted-proxies 网段内的来源生效）")
	trustedProxies := fs.String("trusted-proxies", web.DefaultTrustedProxies, "可信反向代理网段（逗号分隔的 CIDR 或 IP）；只有来自这些地址的请求才采信 X-Real-IP")
	setupLoopback := fs.Bool("setup-loopback", true, "允许本机回环直连（未经反代）免 setup token 初始化管理员口令")
	schedule := fs.Bool("schedule", true, "启用每日定时同步与推送（交易日 17:30 起，22:00 截止）")
	newsMode := fs.String("news", "auto", "新闻采集模式：auto 跟随 schedule，on 强制开启，off 强制关闭")
	logFile := fs.String("log", "", "日志文件路径（自动按 20MB 轮转，保留 5 份；为空输出到 stderr）")
	a, err := setup(fs, args)
	if err != nil {
		return err
	}
	if err := a.startServeNews(*schedule, *newsMode); err != nil {
		a.store.Close()
		return err
	}
	if *logFile != "" {
		rf, err := openRotatingFile(*logFile, 20<<20, 5)
		if err != nil {
			a.store.Close()
			return fmt.Errorf("open log: %w", err)
		}
		defer rf.Close()
		log.SetOutput(rf)
	}
	// 关停顺序（defer 后进先出）：取消信号 → 后台任务 Shutdown 并等待 → webSrv.Close → 插件 → 关库。
	defer a.store.Close()
	defer ext.CloseAll()
	defer a.shutdownBackground() // 早退路径同样先停后台任务再关库（幂等）
	proxies, err := web.ParseTrustedProxies(*trustedProxies)
	if err != nil {
		return err
	}
	mainPath, _ := a.store.Paths()
	setupToken, setupTokenFile := prepareSetupToken(context.Background(), a.store, a.cfg.AdminPasswordHash, filepath.Dir(mainPath), a.cfg.Listen)
	if err := a.store.FailStaleJobs(context.Background(), time.Now()); err != nil {
		return err
	}
	if res, err := job.Score(context.Background(), a.store, a.hub, market.CN, time.Now()); err != nil {
		log.Printf("启动重算得分提示（可先同步数据）：%v", err)
	} else {
		log.Printf("打分完成：参数 %s，%d 个交易日，最新 %s", res.Version, res.Days, res.Last.Date)
	}
	pusher, err := a.newPusher()
	if err != nil {
		return err
	}
	a.pusher = pusher
	newsPush := job.NewNewsPusher(a.store, pusher)
	newsPush.SetConfig(func() config.NewsPush { return a.currentCfg().News.Push })
	a.news.SetPusher(newsPush)
	newsTagger := job.NewNewsTagger(a.store, a.ai.Complete)
	newsTagger.SetEnabled(func() bool { return a.currentCfg().News.LLMTags && a.ai.Configured() })
	a.news.SetTagger(newsTagger)
	if a.pmBook != nil {
		a.pmBook.OnAlert(pusher.SendAlert)
	}
	pmBroker := pmtrade.NewRuntimeSim(a.store, a.pm.Source)
	if a.shadow != nil {
		a.shadow.WithBroker(pmBroker, pusher)
	}
	var pmArb *job.PMArbMonitor
	if a.pm.Configured() {
		pmArb = job.NewPMArbMonitor(a.store, a.pm.Source(), a.pm.Series(), 90*time.Second, pusher)
	}

	stocks, _, _ := a.runner.SourceNames()
	var stockLabels []string
	for _, name := range stocks {
		if mf, ok := plugin.Get(plugin.KindStock, name); ok && mf.Label != "" {
			stockLabels = append(stockLabels, mf.Label)
		} else {
			stockLabels = append(stockLabels, name)
		}
	}

	eventSyncer := job.NewEventSyncer(a.store, events.New(directHTTP(25*time.Second)))
	webSrv := web.New(web.Options{
		PasswordHash:       a.cfg.AdminPasswordHash,
		TrustProxy:         *trustProxy,
		TrustedProxies:     proxies,
		SetupToken:         setupToken,
		SetupTokenFile:     setupTokenFile,
		SetupAllowLoopback: *setupLoopback,
		Static:             webui.FS(),
		StockSource:        strings.Join(stockLabels, " → "),
		PluginManager:      a.pmgr,
		OnReload:           a.Reload,
		AI:                 a.ai,
		Pusher:             pusher,
		Crypto:             a.crypto,
		CryptoSources:      activePluginsOfKind(plugin.KindCrypto, a.cfg.Crypto.Sources),
		PM:                 a.pm,
		PMSim:              pmBroker,
		PMBook:             a.pmBook,
		PMShadow:           a.shadow,
		PMArb:              pmArb,
		Config:             a.cfg,
		ConfigSource:       a.cfgSource,
		News:               a.news,
		TDXMonitor:         a.tdxMonitor,
		Events:             eventSyncer,
		Research: job.NewResearchData(a.store, job.LiveResearchSources{
			Client: research.New(directHTTP(20 * time.Second)), Cninfo: cninfo.New(directHTTP(20 * time.Second)),
		}),
	}, a.store, a.hub, a.runner)
	a.webSrv = webSrv
	webSrv.ConfigureLiveCrypto(activePluginsOfKind(plugin.KindCrypto, a.cfg.Crypto.Sources), cryptoProxy(a.cfg))
	defer webSrv.Close()
	defer a.shutdownBackground() // 在 webSrv.Close 之前：后台循环可能仍在使用推流与盘中行情
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// 所有后台循环都经 Runner 生命周期启动：Shutdown 统一取消并等待，之后才关库（M5）。
	life := a.runner.Lifecycle()
	strategyWatcher := job.NewStrategyWatcher(a.runner, pusher)
	a.runner.SetStrategyWatcher(strategyWatcher)
	a.runner.Go(func(ctx context.Context) { strategyWatcher.Run(ctx, webSrv.PushResearchBriefAfterSync) })
	a.runner.Go(webSrv.RunPriceAlerts)
	if *schedule {
		a.runner.Go(webSrv.RunIndexWarmup)
	}
	if a.pmBook != nil {
		a.pmBook.SetLifecycle(life)
	}
	if a.shadow != nil {
		a.shadow.SetLifecycle(life)
	}
	if pmArb != nil {
		pmArb.SetLifecycle(life)
	}

	srv := &http.Server{
		Addr:              a.cfg.Listen,
		Handler:           webSrv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// ReadTimeout 只约束读取请求头与请求体：net/http 在请求体读完后会清除读截止时间再做后台读，
		// 因此不影响 SSE 长连接与长耗时处理；SSE 自身的写超时保持不变。
		ReadTimeout: 30 * time.Second,
		IdleTimeout: 120 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}

	a.mu.Lock()
	a.serveCtx = life.Context()
	a.scheduleOn = *schedule
	a.mu.Unlock()
	a.crypto.AttachLifecycle(life.Context())

	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		// 收到信号立即开始取消后台任务，与 HTTP 连接排空并行，压缩总关停时间。
		var background sync.WaitGroup
		background.Go(a.shutdownBackground)
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shut); err != nil {
			_ = srv.Close()
		}
		background.Wait()
	}()
	if a.news != nil {
		a.news.SetRetention(func() store.NewsRetention {
			cfg := a.currentCfg()
			return store.NewsRetention{DefaultDays: cfg.News.Retention.DefaultDays, ImportantDays: cfg.News.Retention.ImportantDays, AnnouncementDays: cfg.News.Retention.AnnouncementDays}
		})
		a.runner.Go(a.news.Run)
		if newsCollectionEnabled(a.cfg, *schedule, *newsMode) {
			log.Printf("新闻采集已启用：%v（schedule=%v）", a.cfg.News.Sources, *schedule)
		} else {
			log.Printf("新闻采集未启用（schedule=%v，-news=%s）", *schedule, *newsMode)
		}
	}
	if *schedule {
		a.runner.Go(job.NewScheduler(a.runner, pusher).Run)
		log.Printf("定时任务已启用：交易日 17:30 同步，不完整时每 30 分钟重试，22:00 截止")
		if a.crypto.Configured() || a.crypto.PerpConfigured() {
			a.mu.Lock()
			a.cryptoStarted = true
			a.mu.Unlock()
			a.runner.Go(a.crypto.Run)
			log.Printf("加密行情同步已启用：%v", a.crypto.Symbols())
		}
		if a.pm.Configured() {
			a.mu.Lock()
			a.pmStarted = true
			a.mu.Unlock()
			a.runner.Go(a.pm.Run)
			log.Printf("Polymarket 同步已启用：%v", a.pm.Series())
		}
		if a.pmBook.Configured() {
			a.runner.Go(a.pmBook.Run)
			log.Printf("Polymarket 盘口采集已启用：每 %s", a.pmBook.Status().Every)
		}
		if pmArb != nil {
			a.runner.Go(pmArb.Run)
			log.Printf("Polymarket 后台套利扫描已启用：每 90s")
		}
	}
	a.startServeTDXBoards(*schedule)
	a.startServeCalendar(*schedule)
	if *schedule {
		a.runner.Go(eventSyncer.Run) // P10-A2：每天 18:00 后同步一次自选 + 持仓事件
	}
	log.Printf("mt %s (%s) listening on http://%s  允许的 Host: %v  已启用指标源: %v  分析引擎: %s", version, commit, a.cfg.Listen, a.cfg.AllowedHosts, a.hub.Sources(), store.AnalyticalEngine)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-shutdownDone
	// 后台任务（含加密回填）已由 shutdownBackground 取消并等待，随后 defer 依次关闭插件与数据库。
	return nil
}

func cmdSync(args []string) error {
	fs := flag.NewFlagSet("sync", flag.ExitOnError)
	full := fs.Bool("full", false, "从回填起点全量回填")
	a, err := setup(fs, args)
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	job.RegisterFactorRankSync(a.runner, a.store)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	st, err := a.runner.RunSync(ctx, *full)
	if err != nil {
		return err
	}
	for _, line := range st.Log {
		fmt.Println(line)
	}
	if st.State != "done" {
		return fmt.Errorf("同步结束状态：%s", st.State)
	}
	return nil
}

func cmdBreadth(args []string) error {
	fs := flag.NewFlagSet("breadth", flag.ExitOnError)
	full := fs.Bool("full", false, "清空后从头回填")
	local := fs.Bool("local", false, "不同步个股日线，只从本地数据重算派生指标（市场广度）")
	a, err := setup(fs, args)
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	done := make(chan struct{})
	go func() {
		printed := 0
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if st := a.runner.Current(); st != nil {
					for ; printed < len(st.Log); printed++ {
						fmt.Println(st.Log[printed])
					}
				}
			}
		}
	}()
	run := func() (*job.Status, error) { return a.runner.RunBreadth(ctx, *full) }
	if *local {
		run = func() (*job.Status, error) { return a.runner.RunDerivedLocal(ctx) }
	}
	st, err := run()
	close(done)
	if err != nil {
		return err
	}
	time.Sleep(10 * time.Millisecond)
	for _, line := range st.Log[max(0, len(st.Log)-3):] {
		fmt.Println(line)
	}
	if st.State != "done" {
		return fmt.Errorf("结束状态：%s", st.State)
	}
	return nil
}

func cmdImportBars(args []string) error {
	fs := flag.NewFlagSet("import-bars", flag.ExitOnError)
	source := fs.String("source", "import", "写入 stock_bar.source 的来源名")
	a, err := setup(fs, args)
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	if fs.NArg() != 1 {
		return errors.New("用法：mt import-bars [-source 名称] 文件.csv（列：code,date,close[,mult]）")
	}
	f, err := os.Open(fs.Arg(0))
	if err != nil {
		return err
	}
	defer f.Close()
	bars, err := importer.ParseBars(f)
	if err != nil {
		return err
	}
	res, err := importer.ImportBars(context.Background(), a.store, bars, *source, time.Now())
	if err != nil {
		return err
	}
	fmt.Println(fmt.Sprintf("已导入 %d 只证券、%d 根日线（来源 %s）。", res.Codes, res.Rows, *source),
		"含股票时运行 mt breadth -local 重算市场广度。")
	return nil
}

func cmdExtBackfill(args []string) error {
	fs := flag.NewFlagSet("ext-backfill", flag.ExitOnError)
	from := fs.String("from", job.ExtBackfillFrom, "回填起点")
	a, err := setup(fs, args)
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	if _, err := time.Parse("2006-01-02", *from); err != nil {
		return fmt.Errorf("-from 格式应为 YYYY-MM-DD")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	done := make(chan struct{})
	go func() {
		printed := 0
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if st := a.runner.Current(); st != nil {
					for ; printed < len(st.Log); printed++ {
						fmt.Println(st.Log[printed])
					}
				}
			}
		}
	}()
	st, err := a.runner.RunExtBackfill(ctx, *from)
	close(done)
	if err != nil {
		return err
	}
	for _, line := range st.Log[max(0, len(st.Log)-2):] {
		fmt.Println(line)
	}
	if st.State != "done" {
		return fmt.Errorf("结束状态：%s", st.State)
	}
	return nil
}

func cmdPM(args []string) error {
	a, err := setup(flag.NewFlagSet("polymarket", flag.ExitOnError), args)
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	if !a.pm.Configured() {
		return errors.New("未安装或未启用 Polymarket 插件，请在 Web「插件与模块」页面一键安装")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err = a.pm.SyncOnce(ctx)
	for _, line := range a.pm.Status().Log {
		fmt.Println(line)
	}
	return err
}

func cmdPMBook(args []string) error {
	fs := flag.NewFlagSet("pmbook", flag.ExitOnError)
	d := fs.Duration("d", time.Minute, "运行时长")
	syncMarkets := fs.Bool("sync", false, "采集期间同步市场与结算结果，每分钟报告采集计数")
	a, err := setup(fs, args)
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	if !a.pmBook.Configured() {
		return errors.New("尚未启用 Polymarket 盘口采集，请在 Web「Polymarket」页面设置采集间隔")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *d)
	defer cancel()
	if *syncMarkets {
		var workers sync.WaitGroup
		workers.Go(func() { a.pm.RunMetadata(ctx) })
		workers.Go(func() { logPMBookProgress(ctx, a.pmBook, a.pm) })
		defer func() {
			cancel()
			workers.Wait()
		}()
	}
	a.pmBook.Run(ctx)
	s := a.pmBook.Status()
	for _, t := range s.Targets {
		fmt.Printf("%s  %s  %s → %s\n", t.Series, t.Slug, t.Start.Local().Format("15:04"), t.End.Local().Format("15:04"))
	}
	fmt.Printf("采集 %d 轮，写入盘口快照 %d 条、现货价 %d 条", s.Ticks, s.Books, s.Spots)
	if s.LastErr != "" {
		fmt.Printf("；最近错误（%s）：%s", s.ErrAt.Local().Format("15:04:05"), s.LastErr)
	}
	fmt.Println()
	return nil
}

func logPMBookProgress(ctx context.Context, collector *job.PMBookCollector, markets *job.PMSyncer) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s := collector.Status()
			m := markets.Status()
			log.Printf("盘口采集进度：目标 %d，成功 %d 轮，盘口 %d 条，现货 %d 条，连续采集错误 %d，最近市场同步错误 %d",
				len(s.Targets), s.Ticks, s.Books, s.Spots, s.Errors, m.Errors)
		}
	}
}

func cmdPMEval(args []string) error {
	fs := flag.NewFlagSet("pmeval", flag.ExitOnError)
	days := fs.Int("days", 14, "评估最近多少天（0 为全部）")
	from := fs.String("from", "", "起始时间（含，RFC3339，优先于 -days）")
	to := fs.String("to", "", "截止时间（不含，RFC3339）")
	coverage := fs.Bool("coverage", false, "检查样本区间的盘口与现货覆盖，须指定 -to")
	delayMs := fs.Int64("delay", 1000, "模拟下单延迟（毫秒）")
	minEdge := fs.Float64("min-edge", 0.03, "最小预期收益过滤")
	ksrc := fs.String("ksrc", "", "起始价来源过滤（exact/spot/bar，空为全部）")
	sizing := fs.String("sizing", "fixed", "仓位模式（fixed/kelly）")
	mode := fs.String("mode", "taker", "执行模式（taker=主动吃单 / maker=被动挂单0费）")
	askMin := fs.Float64("ask-min", 0, "卖一价格下限（0-1）")
	askMax := fs.Float64("ask-max", 0, "卖一价格上限（0-1，0为不限）")
	usd := fs.Float64("usd", 20, "单笔金额或凯利上限（USDC）")
	all := fs.Bool("all", false, "不过滤每市场重复信号（默认每市场只取第一条）")
	a, err := setup(fs, args)
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	cfg := pmeval.DefaultConfig()
	cfg.DelayMs, cfg.MinEdge, cfg.KSrc, cfg.Sizing, cfg.ExecMode, cfg.AskMin, cfg.AskMax, cfg.OrderUSD, cfg.FirstPerMarket =
		*delayMs, *minEdge, *ksrc, *sizing, *mode, *askMin, *askMax, *usd, !*all
	fromMs, toMs, err := pmEvalBounds(*from, *to, *days, time.Now())
	if err != nil {
		return err
	}
	if *from != "" || *to != "" {
		start, end := "最早记录", "最新记录"
		if fromMs != 0 {
			start = time.UnixMilli(fromMs).UTC().Format(time.RFC3339Nano)
		}
		if toMs != 0 {
			end = time.UnixMilli(toMs + 1).UTC().Format(time.RFC3339Nano)
		}
		fmt.Printf("样本区间 [%s, %s)\n", start, end)
	}
	if *coverage {
		return printPMEvalCoverage(a, fromMs, toMs)
	}
	rep, err := job.EvaluatePMSignals(context.Background(), a.store, fromMs, toMs, cfg)
	if err != nil {
		return err
	}
	fmt.Printf("信号：原始 %d → 过滤/去重 %d（%d 个市场，%d 个 %dm 聚类）\n",
		rep.RawSignals, rep.FilteredSignals, rep.UniqueMarkets, rep.Clusters, cfg.ClusterMin)
	fmt.Printf("总计：已结算 %d，胜率 %.1f%%（模型均价 %.1f%%），Brier=%.4f，均卖一 %.1f¢，理论1股累计 %+.2f\n",
		rep.Overall.Resolved, rep.Overall.WinRate*100, rep.Overall.AvgModelP*100, rep.Overall.Brier, rep.Overall.AvgAsk*100, rep.Overall.TheoreticalPnL)
	fmt.Println("--- 按起始价来源 ---")
	for _, b := range rep.ByKSrc {
		fmt.Printf("  %-6s  N=%-4d 已结算=%-4d 胜率=%5.1f%% 模型=%5.1f%% Brier=%.4f 理论1股=%+.2f\n",
			b.Key, b.N, b.Resolved, b.WinRate*100, b.AvgModelP*100, b.Brier, b.TheoreticalPnL)
	}
	fmt.Println("--- 按剩余时间 ---")
	for _, b := range rep.ByTau {
		fmt.Printf("  %-8s N=%-4d 已结算=%-4d 胜率=%5.1f%% 模型=%5.1f%% Brier=%.4f 理论1股=%+.2f\n",
			b.Key, b.N, b.Resolved, b.WinRate*100, b.AvgModelP*100, b.Brier, b.TheoreticalPnL)
	}
	fmt.Println("--- 按 Edge 区间 ---")
	for _, b := range rep.ByEdge {
		fmt.Printf("  %-8s N=%-4d 已结算=%-4d 胜率=%5.1f%% 模型=%5.1f%% Brier=%.4f 理论1股=%+.2f\n",
			b.Key, b.N, b.Resolved, b.WinRate*100, b.AvgModelP*100, b.Brier, b.TheoreticalPnL)
	}
	fmt.Println("--- 按卖一价格区间 ---")
	for _, b := range rep.ByAsk {
		fmt.Printf("  %-8s N=%-4d 已结算=%-4d 胜率=%5.1f%% 模型=%5.1f%% Brier=%.4f 理论1股=%+.2f\n",
			b.Key, b.N, b.Resolved, b.WinRate*100, b.AvgModelP*100, b.Brier, b.TheoreticalPnL)
	}
	r := rep.Replay
	fmt.Printf("--- 盘口回放（%s，延迟 %dms，%s $%.0f）---\n", cfg.ExecMode, cfg.DelayMs, cfg.Sizing, cfg.OrderUSD)
	fmt.Printf("  成交 %d 笔（胜 %d / 负 %d，胜率 %.1f%%），跳过：心跳超时 %d / 无盘口 %d / 风控 %d / 无法成交 %d\n",
		r.Executed, r.Wins, r.Losses, r.WinRate*100, r.SkippedStale, r.SkippedNoBook, r.SkippedRisk, r.SkippedNoFill)
	fmt.Printf("  净盈亏 %+.2f（期末权益 $%.2f），成交额 $%.2f，手续费 $%.2f，ROI %+.2f%%，最大回撤 %.2f%%，均滑点 %+.2f¢，聚类夏普 %.2f\n",
		r.NetPnL, r.FinalEquity, r.TotalGross, r.TotalFees, r.ROIOnVolume*100, r.MaxDD*100, r.AvgSlippage*100, r.ClusterSharpe)
	fmt.Printf("  成交时间聚类 %d 个，正收益聚类 %.1f%%\n", r.Clusters, r.ClusterWinRate*100)
	for _, section := range []struct {
		title   string
		buckets []pmeval.ReplayBucket
	}{{"Edge", r.ByEdge}, {"信号卖一", r.ByAsk}, {"信号 UTC 日期", r.ByDay}} {
		fmt.Printf("--- 回放净盈亏按%s分组 ---\n", section.title)
		for _, b := range section.buckets {
			fmt.Printf("  %-8s 成交 %d 笔，净盈亏 %+.2f\n", b.Key, b.Executed, b.NetPnL)
		}
	}
	return nil
}

func printPMEvalCoverage(a *app, fromMs, toMs int64) error {
	if toMs == 0 {
		return errors.New("覆盖核验须用 -to 指定截止时间")
	}
	series := a.cfg.Polymarket.Book.Series
	if len(series) == 0 {
		series = a.pm.Series()
	}
	if len(series) == 0 {
		return errors.New("覆盖核验须在配置中指定采集系列")
	}
	endMs := toMs + 1
	reports, err := job.PMEvalCoverage(context.Background(), a.store, series, fromMs, endMs)
	if err != nil {
		return err
	}
	span := float64(endMs - fromMs)
	for _, r := range reports {
		fmt.Printf("%s：已知市场 %d，已结算 %d，有双边盘口 %d，已知盘期占区间 %.2f%%，有双边盘口的盘期占区间 %.2f%%\n",
			r.Series, r.Markets, r.Resolved, r.WithBook, 100*float64(r.MarketMillis)/span, 100*float64(r.BookMillis)/span)
		if r.Markets > 0 {
			fmt.Printf("  双边盘口快照 %d 条，含盘期两端的最大盘内快照缺口 %s\n",
				r.BookSnapshots, time.Duration(r.BookMaxGapMs)*time.Millisecond)
		}
		fmt.Printf("  %s：现货样本 %d，心跳 P99 %dms，>10s 缺口 %d 次，含区间两端的最大缺口 %s\n",
			r.Spot.Symbol, r.Spot.Samples, r.Spot.P99Ms, r.Spot.GapsOver10s, time.Duration(r.SpotWindowGapMs)*time.Millisecond)
	}
	return nil
}

func pmEvalBounds(from, to string, days int, now time.Time) (int64, int64, error) {
	var fromMs, toMs int64
	anchor := now
	if to != "" {
		end, err := time.Parse(time.RFC3339, to)
		if err != nil || end.UnixMilli() <= 1 {
			return 0, 0, errors.New("-to 须为有效的 RFC3339 时间")
		}
		anchor = end
		toMs = pmEvalTimestamp(end) - 1 // 存储层采用包含截止毫秒的查询。
	}
	if from != "" {
		start, err := time.Parse(time.RFC3339, from)
		if err != nil || start.UnixMilli() <= 0 {
			return 0, 0, errors.New("-from 须为有效的 RFC3339 时间")
		}
		fromMs = pmEvalTimestamp(start)
	} else if days > 0 {
		fromMs = anchor.AddDate(0, 0, -days).UnixMilli()
	}
	if toMs != 0 && fromMs > toMs {
		return 0, 0, errors.New("-from 须早于 -to")
	}
	return fromMs, toMs, nil
}

func pmEvalTimestamp(at time.Time) int64 {
	ms := at.UnixMilli()
	if time.UnixMilli(ms).Before(at) {
		ms++
	}
	return ms
}

func cmdCrypto(args []string) error {
	perpOnly := len(args) > 0 && args[0] == "perp-sync"
	resetOnly := len(args) > 0 && args[0] == "perp-reset"
	if perpOnly || resetOnly {
		args = args[1:]
	}
	fs := flag.NewFlagSet("crypto", flag.ExitOnError)
	yes := fs.Bool("yes", false, "perp-reset: 实际执行删除（不带该标志只预览行数）")
	a, err := setup(fs, args)
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	if resetOnly {
		return cmdCryptoPerpReset(a, *yes)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if perpOnly {
		if !a.crypto.PerpConfigured() {
			return errors.New("crypto.perp 未启用或未配置 venues/symbols（用法：mt crypto perp-sync -db <path>）")
		}
		err = a.crypto.PerpSyncOnce(ctx)
	} else {
		if !a.crypto.Configured() {
			return errors.New("未安装或未启用加密行情插件，请在 Web「插件与模块」页面一键安装币安或欧易插件")
		}
		err = a.crypto.SyncOnce(ctx)
	}
	for _, line := range a.crypto.Status().Log {
		fmt.Println(line)
	}
	return err
}

// cmdCryptoPerpReset 显式清空永续数据（RN4）：不带 -yes 只预览行数，绝不触碰现货行。
// 不做启动时自动迁移：只在用户运行 mt crypto perp-reset -db <path> -yes 时执行。
func cmdCryptoPerpReset(a *app, yes bool) error {
	ctx := context.Background()
	c, err := a.store.PerpCounts(ctx)
	if err != nil {
		return err
	}
	if !yes {
		fmt.Printf("perp-reset 预览：永续 K 线 %d 行、资金费率 %d 行、持仓量 %d 行、多空比 %d 行（现货不受影响）\n", c.Bars, c.Funding, c.OI, c.LSR)
		fmt.Println("执行删除请追加 -yes：mt crypto perp-reset -db <path> -yes")
		return nil
	}
	got, err := a.store.ResetPerp(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("perp-reset 已删除：永续 K 线 %d 行、资金费率 %d 行、持仓量 %d 行、多空比 %d 行（现货不受影响）\n", got.Bars, got.Funding, got.OI, got.LSR)
	return nil
}

// startServeTDXBoards 只在 -schedule=true 时启动 TDX 板块每日同步（T1：schedule=false 不对外请求）。
func (a *app) startServeTDXBoards(scheduleOn bool) {
	if !scheduleOn || a.tdxBoards == nil {
		return
	}
	a.runner.Go(a.tdxBoards.Run)
	log.Printf("TDX 板块同步已启用：每天一次（MAC 行业/概念，单轮 ≤3000 次调用）")
}

// cmdTDX 通达信一次性命令（T1）：mt tdx boards-sync -db <path> 手动同步行业/概念板块（副本验证用）。
func cmdTDX(args []string) error {
	if len(args) > 0 && args[0] == "pack-sync" {
		return cmdTDXPackSync(args[1:])
	}
	if len(args) == 0 || args[0] != "boards-sync" {
		return errors.New("用法：mt tdx boards-sync -db <path> | mt tdx pack-sync -db <path> -date YYYY-MM-DD [-dry-run]")
	}
	fs := flag.NewFlagSet("tdx", flag.ExitOnError)
	a, err := setup(fs, args[1:])
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	stats, err := a.tdxBoards.SyncOnce(ctx)
	fmt.Printf("TDX 板块同步：行业板块 %d、概念板块 %d、成员 %d 行、调用 %d 次、失败板块 %d、耗时 %dms、截断=%v、落库=%v\n",
		stats.IndustryBoards, stats.ConceptBoards, stats.MemberRows, stats.Calls, stats.FailedBoards, stats.DurationMS, stats.Truncated, stats.Persisted)
	return err
}

func cmdNews(args []string) error {
	fs := flag.NewFlagSet("news", flag.ContinueOnError)
	db := fs.String("db", "", "SQLite 主数据库路径")
	filtered := make([]string, 0, len(args))
	found := false
	for _, arg := range args {
		if arg == "fetch" && !found {
			found = true
			continue
		}
		filtered = append(filtered, arg)
	}
	if !found {
		return errors.New("用法：mt news fetch -db <path>")
	}
	if err := fs.Parse(filtered); err != nil {
		return err
	}
	a, err := setup(flag.NewFlagSet("news-fetch", flag.ContinueOnError), []string{"-db", *db})
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	a.enableNewsOnce()
	pusher, err := a.newPusher()
	if err != nil {
		return err
	}
	newsPush := job.NewNewsPusher(a.store, pusher)
	newsPush.SetConfig(func() config.NewsPush { return a.currentCfg().News.Push })
	a.news.SetPusher(newsPush)
	newsTagger := job.NewNewsTagger(a.store, a.ai.Complete)
	newsTagger.SetEnabled(func() bool { return a.currentCfg().News.LLMTags && a.ai.Configured() })
	a.news.SetTagger(newsTagger)
	reports, err := a.news.FetchOnce(context.Background())
	for _, report := range reports {
		fmt.Printf("%s fetched=%d saved=%d", report.Source, report.Fetched, report.Saved)
		if report.Error != "" {
			fmt.Printf(" error=%s", report.Error)
		}
		fmt.Println()
	}
	newsPush.Drain(context.Background())
	newsTagger.Drain(context.Background())
	if a.currentCfg().News.LLMTags {
		s := newsTagger.Stats()
		fmt.Printf("news-llm submitted=%d tagged=%d skipped=%d dropped=%d quotaHit=%d invalid=%d failed=%d\n",
			s.Submitted, s.Tagged, s.Skipped, s.Dropped, s.QuotaHit, s.Invalid, s.Failed)
	}
	if a.currentCfg().News.Push.Enabled {
		s := newsPush.Stats()
		fmt.Printf("news-push triggered=%d pushed=%d queued=%d summarized=%d deduped=%d muted=%d dropped=%d dryRun=%v\n",
			s.Triggered, s.Pushed, s.Queued, s.Summarized, s.Deduped, s.Muted, s.Dropped, a.currentCfg().News.Push.DryRun)
	}
	return err
}

func cmdGapFill(args []string) error {
	fs := flag.NewFlagSet("gapfill", flag.ExitOnError)
	source := fs.String("source", "tencent", "用于补缺口的个股数据源插件名")
	a, err := setup(fs, args)
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	if _, err := a.runner.StartGapFill(*source, fs.Args()); err != nil {
		return err
	}
	printed := 0
	for {
		time.Sleep(time.Second)
		st := a.runner.Current()
		for ; printed < len(st.Log); printed++ {
			fmt.Println(st.Log[printed])
		}
		if st.State != "running" {
			if st.State != "done" {
				return fmt.Errorf("结束状态：%s", st.State)
			}
			return nil
		}
	}
}

func cmdScore(args []string) error {
	a, err := setup(flag.NewFlagSet("score", flag.ExitOnError), args)
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	start := time.Now()
	res, err := job.Score(context.Background(), a.store, a.hub, market.CN, time.Now())
	if err != nil {
		return err
	}
	d := res.Last
	fmt.Printf("参数 %s，%d 个交易日，耗时 %v；数据源 %v\n", res.Version, res.Days, time.Since(start).Round(time.Millisecond), res.Sources)
	fmt.Printf("最新 %s：收盘 %.2f  V=%.1f(%s)  T1=%.1f T2=%.1f T4=%.1f  T_base=%.1f T_pct=%.1f T_s=%.1f  降级=%v\n",
		d.Date, d.Close, d.V, d.Tier, d.T[0], d.T[1], d.T[3], d.TBase, d.TPct, d.TS, d.Degraded)
	return nil
}

func cmdHashPW() error {
	fmt.Fprint(os.Stderr, "输入管理员口令（至少 8 位）：")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return err
	}
	pw := strings.TrimRight(line, "\r\n")
	if len(pw) < 8 {
		return errors.New("口令至少 8 位")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	fmt.Printf("admin_password_hash: %q\n", string(h))
	return nil
}

func healthcheckURL(listen string) string {
	addr := strings.TrimSpace(listen)
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://127.0.0.1:8080/healthz"
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/healthz"
}

func cmdHealthcheck(args []string) error {
	fs := flag.NewFlagSet("healthcheck", flag.ExitOnError)
	target := fs.String("url", "", "健康检查 URL（留空则按 MT_LISTEN 自动推导本机 /healthz）")
	timeout := fs.Duration("timeout", 4*time.Second, "请求超时时间")
	if err := fs.Parse(args); err != nil {
		return err
	}
	u := strings.TrimSpace(*target)
	if u == "" {
		u = healthcheckURL(os.Getenv("MT_LISTEN"))
	}
	cli := &http.Client{
		Timeout:   *timeout,
		Transport: &http.Transport{Proxy: nil},
	}
	resp, err := cli.Get(u)
	if err != nil {
		return fmt.Errorf("healthcheck %s: %w", u, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck %s: status %d", u, resp.StatusCode)
	}
	return nil
}

# Market Thermometer 全量代码体检与下一阶段实施方案（Codex 执行手册）

> **编制日期**：2026-11-30  
> **适用对象**：后续接手实施的编码 Agent（Codex 等）与维护者  
> **提交纪律**：严格遵守根目录 [AGENTS.md](../AGENTS.md) —— **每完成一个带编号的子任务（如 `T1.1`、`T1.2`），立即验证并独立提交一次本地 Git Commit，不要跨任务攒大提交，且未经要求不要 `git push`。**

---

## 0. 当前基线与背景

截至 `2026-11-30`（Commit `ef7f6be`）：
- **验证状态**：`gofmt -l` 零差异、`go vet ./...` 零警告、14 个核心 Go 包单测全绿、前端 `tsc -b && vite build` 零错误。
- **已具备的核心能力**：
  - 三库冷热分层（SQLite `mt.db` + DuckDB `analytics.duckdb` + DuckDB `tick.duckdb`）与外部子进程插件体系；
  - A 股大盘温度计（`T_s` + `V`）、多宽基估值雷达、8 大宽基指数历史叠加；
  - 极速核心同步（`coreOnly` + 两阶段即时打分）与个股/ETF/加密按需刷新 + 左拖无限回溯加载；
  - A 股/ETF 盘中实时报价（五档）与分钟级 K 线（`1m/5m/15m/30m/60m`）；
  - 加密 2s 实时跳动 K 线与自动换根；
  - 自定义风格模板管理与 16 因子分批建仓/减仓可视化策略回测引擎；
  - Polymarket 盘口采集、Student-t 影子模型、套利扫描与模拟盘。

本文先列出全量体检发现的真实问题（P0/P1/P2），再将其拆解为 **4 个阶段、逐任务可落地的工程实施方案**。

---

## 1. 体检问题总览

| 级别 | 编号 | 问题摘要 | 核心位置 | 目标任务 |
|---|---|---|---|---|
| **P0** | P0-1 | 外部子进程插件 `ext.Process` 单锁串行阻塞所有并发 RPC | `internal/plugin/ext/process.go` | `T1.1` |
| **P0** | P0-2 | 估值雷达 `radarCache` 将 403 失败结果缓存 1 小时，且 4 个宽基缺本地/备用兜底 | `internal/web/radar.go` | `T1.2` |
| **P0** | P0-3 | `csindex` 对 `000300` 重复请求（收盘/PE），且 PE 与全收益无第二免费兜底源 | `internal/job/sync.go`, `internal/plugin/ext/adapters.go` | `T1.3` |
| **P1** | P1-1 | 前端 10+ 处独立 `setInterval` 轮询，未复用后端 WebSocket + SSE 推流 | `web/src/Crypto.tsx`, `web/src/Quote.tsx`, `internal/job/pmws.go`, `internal/web/stream.go` | `T1.4` |
| **P1** | P1-2 | 同步完成后内存 `screenerCache` 未自动失效 | `internal/web/screener.go`, `internal/job/sync.go` | `T1.5` |
| **P1** | P1-3 | `stock_daily_ext` 存在约 625 行异常高低价（`high < close` / `low > close`）污染策略因子 | `internal/web/custom_strategy.go`, `internal/store/` | `T1.6` |
| **P1** | P1-4 | `tdxIntradayPool` 退出未优雅关闭；8 大指数历史仅内存缓存，重启即失 | `internal/web/intraday.go`, `internal/web/scores.go` | `T1.5`, `T1.6` |
| **P1** | P1-5 | 自定义策略未接入每日收盘信号推送、模拟盘一键联动与多标的轮动 | `web/src/CustomStrategy.tsx`, `internal/backtest/custom.go`, `internal/job/` | `T2.1` ~ `T2.4` |
| **P2** | P2-1 | 新增接口（`intraday`、`custom-strategies`、`indices/history`）缺 `httptest` 路由测试 | `internal/web/` | `T1.7` |
| **P2** | P2-2 | `data/` 残留旧版迁移备份 `mt-tick.db.migrated.bak`（55MB）无 Web 清理入口 | `internal/web/storage.go`, `web/src/Settings.tsx` | `T1.7` |

---

## 2. 阶段一：底座加固、真实时推流与工程收口（优先执行）

> **阶段目标**：消除高并发阻塞、403 单点/脏缓存、前端高频率轮询与历史脏数据，补齐集成测试。建议按 `T1.1` → `T1.7` 顺序逐个实施、逐个提交。

### T1.1 解除外部插件 `ext.Process` 单锁串行阻塞
- **建议 Commit**：`perf(plugin): add process worker pool and concurrent RPC support for ext plugins`
- **现状问题**：
  - `internal/plugin/ext/process.go` L52 & L115-L124 使用单把 `p.mu.Lock()` 串行化所有 `Call(...)`。
  - 后果：① `breadth.go` 多协程同步 7,823 只股票时在 `tdx` 插件管道处完全串行排队；② 加密 15m 后台归档调用 `crypto.klines` 时会阻塞前端 2s 一次的 `crypto.price`。
- **实施方案**：
  1. 在 `internal/plugin/ext/process.go` 为 `Spec` 增加可选 `PoolSize int`（默认 `1`，对无状态并发读型插件 `stock_source` / `crypto_source` 在宿主加载处默认设为 `2~4`），或在 `Process` 内部维护轻量 worker 槽位池（每个子进程独立 stdin/stdout 管道，空闲槽位通过 buffered channel 分配）。
  2. 若保留单进程模式，也可在 `Process` 中实现 **JSON-RPC 按 `id` 异步多路复用**（写锁只保护 `stdin.Write`，后台读协程按 `id` 分发到 `pending map[int64]chan rpcResp`），前提是确认现有 Go 子进程插件支持并发处理请求；**推荐优先采用「子进程池（PoolSize）」方案**——完全兼容任意语言（包括单线程 Python）的现有插件协议，无需修改插件源码！
  3. 保持 `SetConfig`、`SetEnabled`、`Close` 广播到池内所有 worker；`Status` 聚合上报活跃 worker 数与最近错误。
  4. 可选优化（若平滑支持）：在 `docs/plugin-protocol.md` 与 `internal/plugin/ext/adapters.go` 预留 `stocks.barsBatch` 批量接口，回退到单只 `stocks.bars`。
- **验收标准**：
  - 新增 `internal/plugin/ext/process_pool_test.go`：验证并发 `Call`（例如 4 个耗时 100ms 的模拟子进程请求）总耗时显著低于串行耗时（< 250ms），且 `SetConfig`/`SetEnabled`/`Close`/超时重启均无竞态（`go test -race ./internal/plugin/ext/...` 全绿）。

---

### T1.2 修复估值雷达 403 脏缓存并增加备用兜底与 DuckDB 持久化
- **建议 Commit**：`fix(radar): prevent caching failed 403 snapshots and persist radar index history`
- **现状问题**：
  - `internal/web/radar.go` L209-L237：当 6 个宽基全部因 `csindex` 403 失败时，`radarCache = &resp` 仍写入 1 小时缓存，导致首页雷达长时间全空白。
  - 仅 `000300` / `H00300` 有本地兜底，其余 4 个宽基（`000905`、`000852`、`000922`、`000688`）失败即报错。
- **实施方案**：
  1. **拒绝缓存失败快照**：统计 `okCount`（无 `Error` 的条目数）。
     - 若 `okCount == 0`：绝不覆盖 `radarCache`；若存在历史成功快照则继续返回旧快照并附带 `stale: true` 标记，同时设置 2 分钟失败冷却防止风暴。
     - 若部分失败（`0 < okCount < len(radarIndices)`）：合并保留旧快照中对应成功项，并将缓存 TTL 缩短为 5 分钟而非 1 小时。
  2. **串行限速避免瞬时并发触发 403**：`radar.go` 当前用 6 个并发 goroutine 同时打 `csindex`；改为受控并发（最多 1~2 路）并统一走 `ds.PaceCSIndex(ctx)`。
  3. **价格/动量/MA200 兜底**：当 `csindex` 403 时，对中证500/中证1000/科创50/中证红利等价格序列回退调用 `ds.FetchIndexCloses(ctx, code, from, to)`（腾讯/通达信），至少保证收盘价、涨跌幅、MA200 偏离、区间动量可用；PE 若本地有历史点则复用最近可用点并标记日期。
  4. **本地 DuckDB 持久化**：将成功拉取的宽基收盘/PE 缓存到本地 DuckDB 表（或复用 `raw_metric` 命名空间 `radar.<code >.close` / `radar.<code>.pe`），服务重启后雷达秒开且不依赖外网瞬时可用性。
- **验收标准**：
  - 新增 `internal/web/radar_test.go`：模拟 `csindex` 返回 403 时验证不污染长缓存、能保留上次成功数据、且降级路径能返回价格指标。

---

### T1.3 合并 `csindex` `000300` 单次拉取并为 PE/全收益补齐第二免费源
- **建议 Commit**：`feat(datasource): coalesce csindex 000300 fetches and add secondary PE fallback`
- **现状问题**：
  - `internal/job/sync.go` 同步 `cn.hs300.close` 和 `cn.hs300.pe_ttm` 时分别发起两次 RPC/HTTP。
  - `cn.hs300.pe_ttm` 与 `cn.hs300.tr_close` 仍只有 `csindex` 一个数据源，遭遇 403 即同步失败。
- **实施方案**：
  1. 在 `internal/datasource/csindex/csindex.go` 与 `internal/plugin/ext/adapters.go` 中，针对同一 `(code, from, to)` 的 `index-perf` 响应做 **原始 JSON 行级缓存（TTL 5 分钟 + `singleflight` 合并并发）**，一次请求同时服务 `close` 与 `pe_ttm`，将中证请求量减半。
  2. 在 `internal/datasource/index_fallback.go` 新增 `FetchHS300PEFallback(ctx, from, to)` 免费备用源（优先调研东财公开指数估值接口或基于本地 DuckDB 沪深300 成分/大盘加权估值兜底，确保无需 API Key、零新依赖、遵守限速）。
  3. 在 `internal/job/sync.go` 的 `fallbackMetric` 中为 `cn.hs300.pe_ttm` 接入上述兜底；对 `cn.hs300.tr_close` 在 `csindex` 失败时允许用已有全收益基准 + 当日 `cn.hs300.close` 涨跌幅估算并标注 `source="estimated"`（待下次 `csindex` 恢复自动覆盖为精确值）。
- **验收标准**：
  - 单元测试验证同步 `cn.hs300.close` + `cn.hs300.pe_ttm` 仅触发 1 次底层 `csindex` 请求；403 时 `coreOnly` 同步依然全部成功并打出当日温度计得分。

---

### T1.4 统一实时行情推流底座（`LiveQuoteHub` + WebSocket + SSE）
- **建议 Commit**：`feat(stream): build LiveQuoteHub with OKX/Binance WS and SSE push for Crypto & A-share`
- **现状问题**：
  - 后端已有 `internal/ws`（零依赖 WebSocket 客户端）、`internal/job/pmws.go`（币安 WS）与 `internal/web/stream.go`（SSE），但前端 `Crypto.tsx`（2s）、`Quote.tsx`（5s）、`Predict.tsx` 等仍有 10+ 处独立 `setInterval` REST 轮询。
- **实施方案**：
  1. **后端 `internal/job/livehub.go`（`LiveQuoteHub`）**：
     - **加密实时通道**：维护 OKX / Binance 公共 WebSocket（复用 `internal/ws`），订阅已配置的 `crypto` 交易对 Ticker（价格、24h 涨跌）与 1m K 线推送；断线指数退避重连，自动回退 REST。
     - **A 股/ETF 盘中按需订阅**：提供订阅引用计数 `Subscribe(topic)` / `Unsubscribe(topic)`（如 `quote:stock:600519` 或 `quote:fund:513180`）。仅当至少有 1 个前端页面打开该标的且处于交易时段时，后台按 3 秒周期合并拉取一次腾讯盘口（多标签页共享同一份请求，零放大）。
     - 将最新 tick 推送至现有 SSE broker（`GET /api/stream?topics=...`），新增事件类型 `crypto_tick`、`crypto_bar`、`stock_quote`。
  2. **前端接入**：
     - 封装统一 Hook `web/src/hooks/useLiveStream.ts`（管理 `EventSource` 连接、断线自动重连、退化到低频 REST 轮询兜底）。
     - 改造 `web/src/Crypto.tsx` 与 `web/src/Quote.tsx` 优先消费 SSE 实时推流，移除高频 `setInterval` 轮询，保持图表毫秒级丝滑跳动与自动换根逻辑不变。
- **验收标准**：
  - `go test -race ./internal/job/... ./internal/web/...` 通过（含 `LiveQuoteHub` 订阅/退订、多客户端广播、断线重连单测）；
  - 前端 `npm run build` 通过；打开 2 个浏览器标签页查看同一标的时，后端上游请求频率不翻倍。
- **双标签验收**：使用独立临时库和模拟上游，在两个 Chrome 标签页打开 `600519`。两个页面均收到并显示 SSE 行情，两个连接并存的 10 秒内上游采样 3 次，相邻间隔为 3,001、2,999 和 3,000 毫秒，关闭浏览器后两个订阅均已释放。

---

### T1.5 选股缓存自动失效 & 8 大宽基指数日线持久化到 DuckDB
- **建议 Commit**：`feat(store,web): auto-invalidate screener cache on sync and persist index history in DuckDB`
- **现状问题**：
  - `internal/web/screener.go` 的 `screenerCache` 在全市场同步或单股刷新后不会自动失效。
  - `internal/web/scores.go` 的 `indexHistCache` 仅存在内存中，重启后首次在「历史走势」叠加 8 大指数要重新拉取 10 年数据。
- **实施方案**：
  1. 为 `job.Runner` 增加 `OnStocksUpdated(fn func())` 回调注册（同步个股完成、单股按需刷新、扩展字段回填完成时触发），在 `web.Server` 初始化时绑定 `s.invalidateScreenerCache()`。
  2. 在 DuckDB `analytics.duckdb` 新增 `index_bar(code VARCHAR, date VARCHAR, close DOUBLE, source VARCHAR, updated_at VARCHAR, PRIMARY KEY(code, date))` 表与读写方法（`UpsertIndexBars` / `IndexBars`）。
  3. 改造 `GET /api/indices/history`（`internal/web/scores.go`）：先读 DuckDB，仅当本地为空或最新日期落后于 `LatestFinalDate` 时向腾讯/通达信增量补拉尾部并写回 DuckDB。
- **验收标准**：
  - 单元测试验证：同步回调触发后 `screenerCache` 清空；`index_bar` 增量写入后二次查询不触发外网请求。

---

### T1.6 清洗 `stock_daily_ext` 历史脏高低价 & `tdxIntradayPool` 优雅关闭
- **建议 Commit**：`fix(store,web): sanitize dirty stock_daily_ext OHLC rows and close tdx pool on shutdown`
- **现状问题**：
  - `stock_daily_ext` 有约 625 行历史 `stockdb` 数据出现 `high < close` 或 `low > close`，会污染自定义策略的 `KDJ / ATR / 海龟突破` 因子。
  - `internal/web/intraday.go` 中的 `tdxIntradayPool` 在服务关闭时未释放连接。
- **实施方案**：
  1. 在 `internal/store/duckdb.go` 启动初始化阶段执行一次幂等清洗 SQL（或提供 `SanitizeStockDailyExt` 方法并记入 `meta` 标记避免重复全表扫描）：
     - 当 `high < greatest(open, close)` 时修正 `high = greatest(open, close)`；
     - 当 `low > least(open, close)` 且 `low > 0` 时修正 `low = least(open, close)`。
  2. 在 `internal/web/custom_strategy.go` 构造 `backtest.CustomBar` 时增加防御性校验，确保 `High >= max(Open, Close)` 且 `Low <= min(Open, Close)`。
  3. 为 `web.Server` 增加 `Close()` 方法关闭 `tdxIntradayPool`，并在 `cmd/mt/main.go` 收到关闭信号退出时调用。
- **验收标准**：
  - `internal/store` 单测构造 `high < close` / `low > close` 脏行，验证清洗后全部满足 `low <= min(open,close) <= max(open,close) <= high`；`custom_strategy` 防御性单测通过。

---

### T1.7 补齐 HTTP 集成测试与旧迁移备份清理入口
- **建议 Commit**：`test(web): add httptest coverage for intraday, custom strategy & index APIs and backup cleanup`
- **实施方案**：
  1. 新增 `internal/web/custom_strategy_test.go`：覆盖 `GET/POST/PUT/DELETE /api/custom-strategies`、`POST /api/backtest/custom`（含非法参数、空标的、分批建仓、样本内外切分）、`DELETE /api/params/{version}`（含禁止删除生效参数集）。
  2. 新增 `internal/web/intraday_test.go`：覆盖 `/api/securities/{kind}/{code}/quote`、`/intraday`、`/api/indices/history` 的参数校验与错误码。
  3. 在「系统设置 → 存储管理」增加检测并清理 `data/*.migrated.bak`（及同名 `-shm/-wal`）的 API（`POST /api/storage/cleanup-backups`，受白名单路径限制，仅允许删除 `data/` 下 `*.migrated.bak*` 文件）与前端按钮。
- **验收标准**：
  - `go test -count=1 ./...` 全部通过；`cd web && npm run build` 通过；同步勾选本文件阶段一完成状态。

---

## 3. 阶段二：策略平台实战闭环（核心价值跃升）

> **阶段目标**：把「自定义可视化策略」从单标的回测升级为 **多 ETF 轮动 + 每日自动收盘巡检推送 + 一键联动模拟盘** 的完整实战系统。

### T2.1 多标的 ETF / 宽基动量轮动回测引擎
- **建议 Commit**：`feat(backtest,ui): add multi-asset ETF momentum rotation strategy engine and UI`
- **设计要点**：
  - 在 `internal/backtest/rotation.go` 实现组合级轮动引擎 `RunRotation(spec RotationSpec, universe map[string][]CustomBar)`:
    - 标的池（例如：`510300` 沪深300ETF、`159915` 创业板ETF、`588000` 科创50ETF、`510880` 红利ETF、`518880` 黄金ETF、`511010` 国债ETF）；
    - 排名打分因子：支持近 N 日动量（`roc`）、动量/波动率（夏普动量）、均线斜率 `R²` 加权动量；
    - 调仓周期：每 N 个交易日 / 每周 / 每月调仓，选 Top K 等权或逆波动率加权；
    - 避险过滤：若 Top K 标的均跌破 `MA(N)` 或动量 `< 0`，自动切换至指定避险标的（如国债 ETF）或空仓持现金；
    - 计入双边交易成本（`costBps`），输出净值曲线、轮动持仓甘特/占比图、换手率、分年度收益表与样本内外对比。
  - 前端在 `Backtest.tsx` 顶栏新增第三个模式标签：`大盘温度回测` / `单标的可视化策略` / `多标的轮动策略`，内置 3 套经典 ETF 轮动模板（大小盘动量轮动、股债金全天候动量、红利+成长双轮驱动）。
- **验收标准**：
  - 纯函数单测覆盖等权轮动、避险切债、交易成本扣减、停牌/缺失日期对齐；前端可一键运行模板并持久化保存。
- **浏览器验收**使用独立临时库和六只 ETF 的模拟日线运行三套内置模板，均生成净值、持仓占比和调仓统计。保存红利与成长轮动配置后，刷新并重开轮动页，可从已保存列表恢复原名称、标的池和动量指标。

### T2.2 自定义策略每日自动巡检与消息推送
- **建议 Commit**：`feat(job,notify): evaluate watched custom strategies after daily sync and push signals`
- **设计要点**：
  - SQLite `custom_strategy` 表新增字段：`watch_enabled INTEGER DEFAULT 0`、`last_signal_date TEXT DEFAULT ''`、`last_signal_side TEXT DEFAULT ''`、`last_signal_summary TEXT DEFAULT ''`（通过安全 `ALTER TABLE` 增量迁移）。
  - 新增表 `custom_strategy_signal` 记录每日触发历史，按 `(strategy_id, date, side)` 去重，防止重复推送。
  - 每天收盘同步（`coreOnly` 或完整同步）完成后，异步评估所有 `watch_enabled = 1` 的策略（含轮动策略）：若最新交易日触发买入/加仓/减仓/止盈/止损/换仓信号，自动复用现有 `notify` 渠道（钉钉/飞书/企微/Telegram）发送结构化通知（含标的、最新价、触发因子、建议仓位变化）。
  - 前端在 `CustomStrategy.tsx` 策略列表与顶部操作区提供「开启每日收盘监控」开关与最新信号状态徽章。
- **验收标准**：
  - 单测覆盖：重复同步不重复推送、关闭开关不推送、新信号入库并触发 mock notifier。

### T2.3 策略报告一键联动模拟盘调仓
- **建议 Commit**：`feat(sim,ui): generate paper-trading rebalance orders directly from custom & rotation strategies`
- **设计要点**：
  - 新增接口 `POST /api/sim/accounts/{id}/from-strategy`：根据指定策略的最新目标仓位（单标的仓位比例或轮动策略各 ETF 目标权重），计算相对当前模拟盘持仓的差额，生成标准「调仓预览订单」（遵守整手、T+1、风控限额检查），经用户在弹窗二次确认后提交委托。
  - 在策略回测结果页与每日信号通知页提供「一键带入模拟盘调仓」入口。
- **验收标准**：
  - 模拟盘联调单测验证目标仓位 → 预览单 → 风控校验 → 委托提交全链路。

### T2.4 自定义策略稳健性检验（参数热力图 + 分年度收益表 + 多策略同屏对比）
- **建议 Commit**：`feat(backtest,ui): add parameter sensitivity scan, yearly breakdown & multi-strategy comparison`
- **设计要点**：
  - 后端 `POST /api/backtest/custom/scan`：允许对选定的 1~2 个规则参数（如均线周期、止损百分比）执行网格扫描，返回二维矩阵（收益 / 夏普 / 最大回撤），防止调出过拟合孤点。
  - 在 `CustomBacktestResult` 中新增 `yearly: YearlyStat[]`（逐年策略收益 vs 基准收益 vs 超额 vs 最大回撤）。
  - 前端支持勾选 2~4 条已保存策略在同屏净值曲线与核心指标表对比 PK。

---

## 4. 阶段三：多市场视角、基本面因子与 Python 策略扩展

> **阶段目标**：补齐 A 股基本面价值/红利因子，打通美股/港股宏观与 QDII ETF 投研，并开放外部 Python 策略插件。

### T3.1 免费基本面与红利因子接入
- **建议 Commit**：`feat(datasource,screener): ingest free fundamental metrics (ROE, dividend yield, profit YoY)`
- **设计要点**：
  - 在 DuckDB 新增 `stock_fundamental(code, report_date, roe, net_profit_yoy, rev_yoy, div_yield_ttm, debt_ratio, updated_at)`；
  - 接入免费公开财报摘要源（如东财 `datacenter` 公开财报接口，严格限速、按季度增量同步）；
  - 在选股器（`Screener.tsx`）与自定义策略因子库（`custom.go`）新增 `roe`、`div_yield`、`profit_yoy`、`debt_ratio` 四个因子，支持一键筛选「高股息红利低波」「GARP 成长价值」。

### T3.2 美股 / 港股核心指数与全球宏观对比
- **建议 Commit**：`feat(market,ui): add US/HK benchmarks (SPX, NDX, HSTECH, US10Y, Gold, VIX) & cross-market history`
- **设计要点**：
  - 接入免费公开源（如 FRED CSV / Yahoo / Stooq / 腾讯港美股指数接口，具体接入前先实测连通性与代理配置），入库标普500、纳斯达克100、恒生科技、美债 10Y 收益率、美元指数、COMEX 黄金、VIX；
  - 在「历史走势」支持跨市场对比（如中美 10Y 利差、纳指 vs 恒科 vs 沪深300 归一化走势），服务于 QDII ETF（纳指 ETF、恒生科技 ETF）的择时与轮动。
- **2026-12-01 数据源验收**：使用项目的行情客户端直连查询 11 月 20 日至 30 日的日线。腾讯返回 7 条恒生科技日线，Yahoo 返回其他 6 个指标各 6 至 7 条日线，7 个指标的最近数据日期均为 11 月 30 日。

### T3.3 外部 Python 策略插件协议（`strategy.run`）
- **建议 Commit**：`feat(plugin): implement external strategy.run JSON-RPC adapter with Python example`
- **设计要点**：
  - 复用 `docs/plugin-protocol.md` 协议，在 `internal/plugin/ext` 实现 `KindStrategy` 适配；
  - 提供 `examples/plugins/py_strategy/` 示例，演示用 Python（`pandas`/`numpy`）接收本地 K 线序列并返回每日目标仓位与买卖理由，直接复用核心回测统计、前端图表展示与模拟盘联动。

---

## 5. 阶段四：Polymarket 实盘验证与 AI 投研副驾（中长期）

### T4.1 Polymarket 样本外实证与分级放权闭环
- **前置门禁**：必须先积累 **≥ 7~14 天连续高质量 `pm_book` + `pm_spot` 样本**。
- 使用 `mt pmeval`（含 `-mode maker` 与 `ByEdge` / `ByAsk` 归因）检验 Student-t + 混合波动率模型在时间聚类样本外是否具备稳定正期望；
- 仅在样本外确认正期望且通过模拟盘与 HITL 人工审批验证后，再推进海外小额实盘 Broker 插件（遵循 `docs/roadmap.md` §3 安全红线）。
- **2026-11-30 样本核验**：从 `tick.duckdb` 和对应 WAL 副本统计，北京时间 11 月 26 日 15:40 至 11 月 30 日 21:07 约 101.5 小时。`pm_book` 有 229,544 行，`pm_spot` 有 64,276 行，两类数据共同覆盖 103 个钟点窗口中的 29 个。连续覆盖尚未达到门槛，样本外回放与分级放权待验收。
- 北京时间 11 月 30 日 22:40 启动独立影子采集，覆盖 BTC 与 ETH 的 15 分钟系列，现货来自 OKX。首个进度报告记录了 43 条盘口和 24 条现货数据。连续样本按 `data/scratch/t41-shadow-20261130` 中的新库核验。
- 影子采集使用 Student-t 自由度 `6`，融合 30 分钟和 5 分钟实现波动率，每股扣费后 Edge 阈值为 `0.03`。盘口每 2.5 秒采样，数据保留 21 天。
- 首个固定窗口 `[2026-11-30 23:45, 2026-12-14 23:45)` 因 12 月 1 日 09:33 主机重启而中断。对停机时的数据库副本核验，两个系列各缺一个有双边盘口的盘期，至恢复启动的现货缺口约 22 分 56 秒。首轮数据继续保留，单独存有中断时的数据库副本。
- 12 月 1 日 09:55 使用同一模型配置恢复独立采集。新候选窗口预先固定为北京时间 `[2026-12-01 10:30, 2026-12-15 10:30)`，为重启后的 30 分钟实现波动率预留预热时间。采集退出并释放库锁后，在仓库根目录执行以下命令。通过覆盖核验后，对同一批信号分别回放 Maker 和 Taker。

  ```powershell
  $sampleRoot = 'data/scratch/t41-shadow-20261130'
  $sampleWindow = @('-db', "$sampleRoot/mt.db", '-tick-db', "$sampleRoot/tick.duckdb",
    '-from', '2026-12-01T10:30:00+08:00', '-to', '2026-12-15T10:30:00+08:00')
  $replaySettings = @('-min-edge', '0.03', '-delay', '1000', '-sizing', 'fixed', '-usd', '20')
  go run ./cmd/mt pmeval @sampleWindow -coverage
  go run ./cmd/mt pmeval @sampleWindow @replaySettings -mode maker
  go run ./cmd/mt pmeval @sampleWindow @replaySettings -mode taker
  ```

- 覆盖报告按采集系列列出已知、已结算及盘期内有双边盘口的市场，报告双边快照数量和含盘期两端的最大盘内快照缺口，也统计现货心跳、超过 10 秒的缺口及含区间两端的最大缺口。「有双边盘口的盘期占区间」按有快照的盘期并集计算，连续性同时参考快照缺口和现货心跳。盘口采集会去重，快照间隔还反映盘口变更频率。
- `pmeval` 同时报出按信号时刻卖一计算的理论盈亏，以及按信号 Edge 和卖一分组的回放净盈亏。回放汇总还包含有成交的时间聚类数、正收益聚类占比，以及按信号 UTC 日期统计的成交数和净盈亏，可检查收益是否集中于少数交易日。
- 模拟盘人工审批已通过并发、撮合期间过期和全局熔断的回归测试。并发批准同一提案只保存一笔委托，委托和批准状态在同一事务中提交。HTTP 集成测试覆盖了认证、批准、重复批准返回 HTTP 409，以及成交后的模拟结算。

### T4.2 AI 每日盘后简报与自然语言建策略
- 结合每日温度计得分、多宽基估值雷达、自选股异动与 `watch_enabled` 策略信号，生成结构化每日盘后投研简报（支持通过可配置 OpenAI-compatible 模型接口或纯规则模板生成，零强依赖）；
- 在「自定义可视化策略」页提供自然语言转 `CustomSpec` JSON 草稿入口（用户输入一句话 → 预览生成的规则积木 → 手动点击运行回测）。
- **使用入口**：总览的「盘后投研简报」可按最近已入库交易日生成，大盘、估值、自选异动与策略信号使用本地记录。策略工作台的「用自然语言创建策略草稿」先展示草稿，再由用户载入规则编辑器。
- **可选模型**：服务环境中设置 `MT_RESEARCH_AI_BASE_URL`（含 `/v1` 的 OpenAI-compatible 基础地址）、`MT_RESEARCH_AI_MODEL`，需要鉴权时另设 `MT_RESEARCH_AI_API_KEY`。勾选使用模型后才发送当前简报事实或策略文本。默认使用本地规则。
- **浏览器验收**使用独立临时库验证总览按入库交易日生成四节简报，策略工作台可预览并载入均线、RSI 和止损规则。生成及载入草稿期间回测请求计数保持不变，点击「运行回测」后新增一次请求并展示回测结果。

---

## 6. 执行进度追踪表（供 Codex 逐项勾选）

- **阶段一（底座加固与真实时）**
  - [x] `T1.1` 外部插件 `ext.Process` 并发池 / 多路复用
  - [x] `T1.2` 估值雷达防 403 脏缓存 + 备用兜底 + DuckDB 持久化
  - [x] `T1.3` `csindex` `000300` 单次响应合并 + PE 第二免费兜底源
  - [x] `T1.4` 统一 `LiveQuoteHub`（OKX/Binance WS + A 股按需聚合）+ SSE 推送改造
  - [x] `T1.5` 同步后自动失效选股缓存 + 8 大宽基日线 DuckDB 持久化
  - [x] `T1.6` 清洗 `stock_daily_ext` 历史异常高低价 + `tdxIntradayPool` 优雅关闭
  - [x] `T1.7` 补齐新增接口 `httptest` 路由测试 + 旧迁移备份 Web 清理入口
- **阶段二（策略平台实战闭环）**
  - [x] `T2.1` 多标的 ETF / 宽基动量轮动回测引擎与前端模式
  - [x] `T2.2` 自定义策略每日收盘自动巡检与消息推送
  - [x] `T2.3` 策略报告一键联动模拟盘调仓
  - [x] `T2.4` 参数热力图扫描 + 分年度收益表 + 多策略同屏对比
- **阶段三（多市场与基本面扩展）**
  - [x] `T3.1` 免费基本面与红利因子接入（ROE / 股息率 / 增速 / 负债率）
  - [x] `T3.2` 美股 / 港股核心指数与宏观对比
  - [x] `T3.3` 外部 Python 策略插件（`strategy.run`）
- **阶段四（实盘验证与 AI 副驾）**
  - [ ] `T4.1` Polymarket 14 天样本外实证与分级放权
  - [x] `T4.2` AI 每日盘后简报与自然语言构建策略积木

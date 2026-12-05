# Market Thermometer 阶段九实施方案（定盘加固、交互收敛与投研闭环）

> **编制日期**：2026-12-05  
> **基线 Commit**：`46fa769`（阶段八收口）  
> **协作模式**：Antigravity（总控架构与审核）+ Claude Code（分批开发与单测）无人值守闭环  
> **纪律**：严格遵守根目录 [AGENTS.md](../AGENTS.md)。每个编号任务单独提交（Conventional Commits，带任务编号后缀如 `P9-A1`），提交前必须通过全套门禁（`gofmt -l ./cmd ./internal` 为空、`go vet ./...`、受影响包 `CGO_ENABLED=1 go test -count=1`、并发修改包 `-race`；涉及前端时在 `web/` 下跑 `npm run build`、`npm test`、`npm run lint`）。**严禁 `git push`；严禁运行闭源 `stockdb`；严禁修改生产库 `data/mt.db` / `data/market.duckdb` / `data/tick.duckdb`；严禁改动 `data/scratch/t41-shadow-20261130/`；严禁引入付费接口或重量级外部依赖。**

---

## 阶段九完成记录（2026-12-06 收口）

**范围**：基线 `46fa769` → 收口，共 13 项任务（A1–A4、B1–B4、C1–C4、D1–D2）；收口文档提交之前有 34 个提交（28 个带任务编号，其余为进度文档），213 个文件，+12,484 / −1,521 行。全部为本地提交，未 push。

**各批次做了什么**

- **Batch A（量化口径与后端 P0）**：因子研究改为 `mult` 链式复权、只取个股、反向因子取负、缓存写入纳入写锁；选股器停牌判断改为自然日差，后验收益按全市场交易日历计算并把退市计入样本；滚动股息率统一按送转折算；修复 `Stocks.Options` 数值配置失效、`LiveQuoteHub` 死锁、`PMSyncer` / `CryptoSyncer` 数据竞争及多处无界缓存；DuckDB 四类写入改为分批多行 `VALUES`，SQLite 新增只读连接池，选股和广度改用 `singleflight`。
- **Batch B（前端总线与交互）**：全站 SSE 合并为单条 `/api/stream?mux=1` 连接，含连接与配额上限；7 个工作区、18 个路由统一导航，消除导航孤岛；设置页改为单一 `AppConfig` 防覆盖，补上永续配置 UI，新闻抽屉可滚动；12 处轮询改为后台暂停，请求加超时，Predict 等按需懒加载。
- **Batch C（投研闭环与风控）**：A 股模拟盘新增熔断、单日金额与笔数上限、持仓占比、黑白名单、ST 拦截，并写审计；组合再平衡计入成本并做逐日精确归因；通达信行业 / 概念板块接入选股器，重要新闻条件接入复合告警，模拟盘与组合页展示持仓新闻；永续指标接入告警引擎，自定义策略支持加密标的；新增多股多因子截面组合回测，可从选股器带入参数，并能生成经风控的模拟盘调仓提案。
- **Batch D（安全、健壮性与收口）**：`isHTTPS` 只在 `-trust-proxy` 时采信转发头；改口令时的旧口令错误计入登录限流；代理检测只允许 http/https 并关闭空闲连接；新闻源接入 source-health；插件池取消调用只退还自己拉起的那次启动计数，`stop()` 等待设 3 秒上限；新建 `internal/ai` 包，`cmd/mt` 的 AI 调用不再经由 `internal/web`；实验室锁改为实例字段；三处 csindex 缓存合并为一份；`ma200` 与指数回退补齐单测；修复板块同步同一毫秒导致的偶发测试失败。

**关键量化对比（实测）**

| 项目 | 阶段八 | 阶段九 | 来源 |
|---|---|---|---|
| 选股快照冷构建（7,442 行，含落盘） | 2 分 31 秒 | 8.1 秒 | 生产副本（P9-D2） |
| 快照写入持 DuckDB 写锁 | 约 67 秒（逐行 INSERT） | 287 毫秒（冷构建落盘后对同一批 7,442 行重写一次，走 `ON CONFLICT DO UPDATE`，非首次插入） | 生产副本（P9-D2） |
| 从 12-01 生产库冷启动到首个选股响应 | — | 9.5 秒（5.5 秒开始监听） | 生产副本（P9-D2） |
| 因子研究首次计算 / 命中缓存 | — | 25.7 秒 / 9 毫秒（609,967 个样本，142–154 个月） | 生产副本（P9-D2） |
| 多因子回测：月频 48 期 / 周频 100 期 | — | 27.4 秒 / 57.5 秒（超时 170 秒；P9-C4 记录的约 20 秒为不同权重与过滤条件） | 生产副本（P9-D2） |
| 因子排名、财报、分红批量写入 | 8.28 秒 / 14.3 秒 / 16.5 秒 | 0.28 秒 / 1.41 秒 / 0.57 秒 | 空库基准（P9-A4，口径见进度表） |
| 主包体积（gzip） | 100.06 kB（P9-B4 之前） | 99.82 kB（Predict 入口 101.78→3.25 kB） | `npm run build` |
| 前端单测 / Go 测试包 | — | 157 条 / 40 个包全部通过 | 收口门禁 |

**收口门禁（P9-D2 复跑）**：`gofmt -l ./cmd ./internal` 为空；`go vet ./...` 通过；`CGO_ENABLED=1 go test -count=1 ./...` 共 40 个包 ok、0 个失败（另有 7 个包无测试文件，其中 2 个是 `data/scratch` 下未纳入 git 的临时目录）；`-race` 跑 store、job、web、sim、portfolio、backtest、plugin/ext 与 datasource 下全部 10 个包，共 17 个包全部通过；前端 `npm run build` 通过，`npm test` 157/157，`npm run lint` 无错误无警告。

**已知限制**

- 生产库（12-01）**没有财报与分红数据**（`stock_fundamental`、`stock_cash_dividend` 均为 0 行），所以质量 / 红利 / 成长因子的研究样本为 0，多因子回测中这三项按中性处理。生产库也**没有通达信板块**：副本验收时从 p8 真实副本（12-04 同步）导入了 397 个板块、52,720 条成员。
- 多因子回测的 ST 识别与行业归属使用当前简称和当前板块成分，存在后视偏差（响应中会披露）；未模拟整手、涨跌停与成交量约束。
- 选股器行业 = 通达信成分最少的板块，粒度较细（如银行分为全国性 / 地方性），「单行业上限」实际可能放进更多同大类股票。
- `-race` 与浏览器验收都在 Windows 本机完成；P9-D1 的插件池 `stop()` 超时在 Go 1.26 / Windows 上属于防御性措施：关闭管道时会通过 `CancelIoEx` 打断阻塞读，孙子进程继承句柄的场景实测并不会卡住。
- 真实推送渠道、真实 LLM 接口、生产 HTTPS 反向代理部署仍未在生产验证。P9-D2 只做了接口级实测，没有用最终二进制做浏览器点验（最近一次浏览器点验在 Batch B/C 的 p9b 副本上）。

**待用户确认 / 操作**

1. 按 [handoff](handoff.md)「阶段九生产升级与 T4.1 重启操作手册」备份三库并升级生产 `mt.exe`（推断：生产库文件最后修改于 12-01 且没有板块数据，说明此前未运行阶段八版本，升级时会一并执行阶段八迁移；副本演练无迁移错误）。
2. **T4.1 采样已失效**：12-03 10:02 起断采，12-04 21:36 进程停止，窗口 `[12-01 10:30, 12-15 10:30)` 只有约 1.98 天有效样本。请按手册用新二进制在新目录重启干净的 14 天窗口（命令已空跑验证），并每天巡检一次。
3. 是否在生产执行「同步财报与分红」（选股页按钮），以启用质量 / 红利 / 成长因子。
4. 若部署在反向代理之后，启动时加 `-trust-proxy`。

---

## 0. 阶段目标与原则

经过阶段一～阶段八的快速扩张，项目已有 7.7 万行生产代码与 2.3 万行 Go 测试，但全仓审计暴露出四类亟待收口的结构性问题：
1. **量化口径硬伤**：因子研究未复权/混入 ETF/反向因子未翻转/绕过写锁、选股器跨年整数相减误杀停牌股、后验回测幸存者偏差、滚动股息率未做送转折算。
2. **后端并发、配置与性能热点**：JSON 反序列化致 `Stocks.Options` 数值配置静默失效、`LiveQuoteHub.Subscribe` 持锁阻塞发送风险、`PMSyncer` 数据竞争、DuckDB 选股快照/因子排名逐行 `INSERT` 占全局写锁 ~67s、SQLite 单连接长事务阻塞全站鉴权、`hotReloadKeys` 声明与实际热更新不一致。
3. **前端架构与交互债**：多路独立 `EventSource` 在 HTTP/1.1 下极易打满 6 连接上限致全站假死、18 路由压入 7 侧栏后出现 6 处导航孤岛、设置页双份 `AppConfig` 静默覆盖、`crypto.perp` 缺失前端配置 UI、新闻抽屉溢出不可滚动、10 处后台标签页空转轮询。
4. **投研业务闭环断层**：阶段八新增的 9 源实时新闻、TDX 5.2 万行板块/资金流、加密永续指标停留在“看板层”，未串联到选股、复合告警、回测与复盘；A 股模拟盘核心风控明显落后于 Polymarket；选股器与周期调仓回测/模拟盘跟单断层。

**核心原则**：
- 每次修复先写可复现原缺陷的失败回归测试，再修复并通过；
- 不破坏现有 REST API 向下兼容，新增字段一律可选或带安全默认值；
- 真实数据验收一律复制副本到 `data/scratch/p9/` 并先禁用 `notify_channel` 与 `price_alert`，用 `mt-dev.exe -schedule=false -news=off -listen 127.0.0.1:8091`。

---

## 1. 执行顺序

```text
Batch A（量化口径止血 + 后端并发/配置/批量写 P0）→ 审核
→ Batch B（前端 SSE 单连接总线 + 导航统一 + 设置页修复与轮询/包体优化）→ 审核
→ Batch C（A 股风控与归因 + TDX/新闻/永续业务闭环 + 多因子截面回测）→ 审核
→ Batch D（安全/健壮性解耦收口 + 副本真实数据验收 + 文档与升级手册）→ 终审收口
```

---

## 2. 详细任务清单

### Batch A：量化口径止血 & 后端并发/性能 P0

#### `P9-A1` 修复月度因子研究五连 Bug
- **范围**：`internal/store/factor_research.go` 及新增单元测试 `internal/store/factor_research_test.go`
- **要求**：
  1. 改用基于 `stock_bar.mult` 的链式后复权价格计算 `mom20`/`mom60`、`low_vol` 波动率及 `f20..f240` 未来收益（严禁用不复权 `close` 直接相除）；
  2. 关联 `stock_list` 仅保留 `kind = 'stock'`，剔除场内 ETF；
  3. 为每个因子定义明确的多头方向（`pe_ttm`/`pb`/`low_vol` 越小越优，其余越大越优），统一 Rank IC 符号与五分位组序号（Q5 恒为多头组，`Turnover` 统计多头组换手）；
  4. 财报关联解决同日多份公告重复行（优先 `report_date DESC` 且单标的单月末仅一行）；红利因子在 `stock_fundamental.div_yield_ttm` 缺失时回退关联 `stock_cash_dividend` 近 365 天分红并做送转复权折算；
  5. `factor_research_cache` 的建表与写入统一纳入 `s.duckWriteMu` 保护，缓存键升版并纳入数据最新日期/版本标记（如 `v4|<max_bar_d>|<max_fund_pub>|<from>|<to>`），确保新数据同步后自动失效。
- **验收**：单测覆盖除权送转复权、ETF 过滤、反向因子方向、同日双报去重、分红回退与并发安全（`-race`）。

#### `P9-A2` 修复选股器跨年停牌误杀、后验回测偏差与滚动股息率送转折算
- **范围**：`internal/store/screener.go`、`internal/store/screener_ext.go`、`internal/store/fundamental.go`、`internal/web/custom_strategy.go` 及测试
- **要求**：
  1. `screener.go:239` 停牌过滤改用真实日历天数差（解析 `asOfInt` 与 `buf[n-1].d`，超过 45 天才跳过），彻底修复跨年 `20250102 - 20241231 = 8871 > 100` 误杀；
  2. `FillScreenerForwardReturns` 使用市场统一交易日历（如基准或全市场日期序列）确定截面后第 20/60/120 个交易日 `targetDate`；对在目标日前退市或彻底无后续日线的股票，按其截止 `targetDate` 的最后可用复权价计算收益并计入样本，消除幸存者偏差与停牌日期错位；
  3. 滚动 12 个月股息率计算（`screener.go`、`custom_strategy.go` 等共用辅助函数）按除权日之后至目标日的累积 `mult` 比例将历史 `cash_per_share` 折算至当前股本口径再除以当日不复权 `close`（避免 10 送 10 后股息率翻倍）。
- **验收**：单测覆盖跨年 1 天停牌不被误杀、中途退市股计入后验收益、10 送 10 除权后股息率保持准确。

#### `P9-A3` 修复后端配置失效、锁死锁、数据竞争与无界内存缓存
- **范围**：`internal/datasource/tdx/tdx.go`、`internal/datasource/tencent/tencent.go`、`internal/job/livehub.go`、`internal/job/polymarket.go`、`internal/job/crypto.go`、`internal/job/pmws.go`、`internal/job/tdx_monitor.go` 及测试
- **要求**：
  1. 新增/复用 `optInt(v any)` 兼容 `int`/`int64`/`float64`/`json.Number`，修复 `tdx.go:56`（`connections`）与 `tencent.go:36`（`interval_ms`）经 SQLite JSON 反序列化后静默失效问题，并补 `app_config` JSON 往返回归测试；
  2. 修复 `LiveQuoteHub.Subscribe` 持 `h.mu.Lock()` 期间阻塞发送 `client <- last.event` 的死锁风险（先按需估算缓冲或在锁内只拷贝快照切片、锁外非阻塞/安全发送）；`unsubscribe` 清理对应 `liqStates` 防止只增不删；`Close()` 停止 `newsTimer`；
  3. `PMSyncer.run` 与 `CryptoSyncer.Run` 支持在 `Reconfigure` 修改 `every` 时通过信号通道安全重置 `Ticker`，消除 `polymarket.go:105` 对 `p.every` 的无锁读数据竞争；
  4. `PMWSFeed.SetTargets` 清理已移出目标集合的旧 `f.books[assetID]`，防止 14 天长跑内存无限增长；
  5. `TDXMonitor` 淘汰过期缓存条目（设上限/惰性清理），且 `singleflight.Do` 内部使用带独立合理超时的上下文（如 `context.WithoutCancel` + 15s timeout），避免首个请求被浏览器取消时把 `context.Canceled` 缓存 60s 污染其他并发请求。
- **验收**：`go test -race -count=1 ./internal/job ./internal/datasource/... ./internal/store` 全绿。

#### `P9-A4` DuckDB 批量写入加速、SQLite 读写防阻塞与选股缓存 `singleflight`
- **范围**：`internal/store/screener.go`、`internal/store/factor_rank.go`、`internal/store/fundamental.go`、`internal/store/boards.go`、`internal/store/store.go`、`internal/web/screener.go`、`internal/web/market_breadth.go`、`internal/web/http_helpers.go`
- **要求**：
  1. `saveScreenerSnapshot`、`SaveFactorRanks`、`SaveFundamentals`、`SaveCashDividends` 改用分批 multi-row `VALUES` / `bulkUpsert`（如每批 400 行），大幅缩短 `duckWriteMu` 持锁时间（目标 7,000+ 行从 ~67s 降至 <2s）；
  2. `ReplaceBoardSync` 在事务内改用批量 `VALUES` / Prepared 语句，显著缩短 SQLite 写锁持有时间；
  3. 评估并引入 SQLite 只读连接池（`readDB`，WAL 模式下允许并发读，仅写操作走单连接 `db`），让高频 `ValidSession` 和只读查询不再被长写事务阻塞（兼容 `:memory:` 降级为共享单连接）；
  4. `web.loadScreener` 与 `web.loadMarketBreadth` 改用 `singleflight` 取代“持有互斥锁扫描 DuckDB”，避免预热与用户请求相互死等且支持请求侧 `ctx.Done()` 提前返回；
  5. 优化 `normalizeListJSON` 热路径避免对已确保非 nil 切片的超大列表做无谓深拷贝（保持顶层及嵌套 nil 切片输出 `[]` 的既有契约不变）。
- **验收**：新增批量写入耗时/正确性单测、WAL 并发读写单测、`singleflight` 取消回归测试，全量 `-race` 通过。

---

### Batch B：前端 SSE 总线、导航收敛与设置大修

#### `P9-B1` 全局 SSE 单连接多路复用总线（根治 HTTP/1.1 连接池耗尽）
- **范围**：`web/src/hooks/streamHub.ts`（新建）、`web/src/hooks/useLiveStream.ts`、`web/src/newsStore.tsx`、`web/src/PriceAlerts.tsx`、`web/src/Crypto.tsx`、`web/src/CryptoPerpPanel.tsx`、`web/src/Quote.tsx`、`web/src/PredictHome.tsx`、`internal/web/stream.go`
- **要求**：
  1. 实现前端全局单例 `StreamHub`：维护引用计数的 `topic -> listeners`，将所有订阅者的 topics 去重合并后只开 **1 条 `EventSource(/api/stream?topics=...)`**；订阅集合变动时短防抖（如 80ms）重建连接，避免切页瞬间反复抖动；
  2. 统一处理：断线指数退避重连、重连成功后触发订阅者 `onReconnect` 增量补拉、`visibilitychange` 后台标签页降级/切回前台立刻触发补拉校验；
  3. 向调用方暴露实时连接状态（`connected | reconnecting | offline`），修复 `Crypto.tsx` 硬编码绿点「实时 · 2s」；
  4. 迁移全站 7 处独立 `EventSource`（`news`、`alerts`、`crypto` strip/chart/liq、`quote` 主/侧栏、`pm`）至统一总线，保证单标签页并发 SSE 恒为 **≤ 1 条**；
  5. 后端 `internal/web/stream.go` 放宽或明确记录单连接混合 topic 上限（保证单页复用全部主题不被 16 上限误伤，如 `news`/`alerts`/`pm` 不计入动态标的配额），并增加每用户/全局并发 SSE 连接数合理上限（如单会话 8、全局 64）防止重连风暴打垮鉴权。
- **验收**：补充 `streamHub` 纯逻辑单测（引用计数、topic 合并/退订、重连通知、状态机）及后端 SSE 限流单测；前端 `build`/`test`/`lint` 全绿。

#### `P9-B2` 消灭导航孤岛与统一工作区二级子导航
- **范围**：`web/src/App.tsx`、`web/src/navigationModel.mjs`、`web/src/ui/WorkspaceSubnav.tsx`（新建）、`web/src/Plugins.tsx`、`web/src/OnboardingModal.tsx` 及各一级页面页头
- **要求**：
  1. 抽取统一导航元数据模型，确保 `WORKSPACE_NAV`、`BREADCRUMB_GROUP`、`activeNavPath`、`parentPath` 单一事实来源（彻底修正 `portfolio`/`sim`/`calendar`/`temperature-lab` 归属与高亮冲突）；
  2. 提供共用 `<WorkspaceSubnav>` 组件，为所有多子页工作区提供一致的顶部二级导航，按模块开关自动过滤隐藏项：
     - **市场**：今日市场 (`overview`) / 历史走势 (`history`) / 择时信号 (`signals`)
     - **看盘**：K 线看盘 (`quote`) / 场外基金 (`funds`)
     - **策略工作台**：策略回测 (`backtest`) / 温度计实验室 (`temperature-lab`) / 研究笔记 (`notes`)
     - **组合与模拟盘**：组合与定投 (`portfolio`) / 模拟交易 (`sim`) / 事件日历 (`calendar`)
     - **全球市场**：加密行情 (`crypto`) / Polymarket (`predict`)
     - **系统**：数据同步 (`data`) / 健康诊断 (`quality`) / 插件与模块 (`plugins`) / 系统设置 (`settings`)
  3. 统一 `Plugins.tsx` 与 `OnboardingModal.tsx` 的模块定义清单（共享常量，补齐 `tdxUnusual`/`tdxTopBoard`，极简模式不抹除未知新模块键）。
- **验收**：18 个页面均可从 7 个一级侧栏经 ≤2 次点击直达；更新导航/面包屑回归单测全绿。

#### `P9-B3` 修复设置页配置覆盖、补齐加密永续 UI、新闻抽屉与热更新对齐
- **范围**：`web/src/Settings.tsx`、`web/src/ConfigPanel.tsx`、`web/src/api/types.ts`、`web/src/newsStore.tsx`、`web/src/App.tsx`、`web/src/styles.css`、`web/src/Screener.tsx`、`web/src/EventCalendar.tsx`、`internal/web/config.go`、`cmd/mt/runtime_stock.go`
- **要求**：
  1. `Settings` 与 `ConfigPanel` 共享单一 `AppConfig` 状态（由 `Settings` 托管并下发 `cfg` + `onConfigUpdated`，或每次保存以最新快照合并），彻底根除跨 Tab 保存静默覆盖；加载 `appConfig` 失败时显式展示错误与重试按钮；
  2. `api/types.ts` 补全 `crypto.perp` 与 `news.llmTags` 类型；在设置页新增清晰的「加密永续合约」配置区（启用开关、交易所多选 `okx`/`binance`、品种输入、保存热生效），让 `Crypto.tsx` / `CryptoPerpPanel.tsx` 的「前往设置开启永续」指引闭环；
  3. 修复新闻抽屉：加上 `max-h-[calc(100vh-5.5rem)] flex flex-col` 与列表 `overflow-y-auto`；支持 `Escape` 键与点击外部关闭；抽屉打开期间新消息不再递增未读红点；请求失败展示明确错误与重试按钮而非假装空列表；
  4. `styles.css` 补全 `.input` 通用控件样式（适配暗色主题），`Screener.tsx` Tab 补齐 `.tab-btn`，修复 `EventCalendar.tsx:22` 渲染期原地 `items.sort` 改为 `[...items].sort`；
  5. 对齐后端 `internal/web/config.go`：`pluginsReadOnly` 改为 `true`；`OnReload` 失败记录日志并返回非静默状态（或清晰 warning）；修正 `hotReloadKeys`/`restartKeys` 使声明与真实行为一致（`polymarket.book/shadow` 如无法安全热重建则移入 `restartKeys`，或补齐热重建）；修正 `runtime_stock.go` 不强行把用户主动移除的内置源加回。
- **验收**：前后端单测覆盖配置合并防覆盖、永续配置读写与 `hotReloadKeys` 一致性。

#### `P9-B4` 前端后台轮询收敛、主题 Hook、错误处理与懒加载减重
- **范围**：`web/src/hooks/useVisibilityPoll.ts`（新建）、`web/src/hooks/useChartTheme.ts`（新建）、`web/src/api/endpoints.ts`、`web/src/Quote.tsx`、`web/src/Predict.tsx`、`web/src/App.tsx` 及相关轮询/图表页
- **要求**：
  1. 封装 `useVisibilityPoll`（自动处理 `document.hidden` 暂停、防重入 `inFlight` 锁、切回前台立即刷新），替换 10 处无保护的后台 `setInterval` 轮询；清理零引用的 `useAsync.ts` / `useJobPoll.ts` 及重复 `pct()` / `dir()` / `KIND_TEXT`；
  2. 封装 `useChartTheme()` 返回响应式色板对象，替换主要图表页面里为绕过 `cssVar` 而写的 `eslint-disable react-hooks/exhaustive-deps` 抑制，并清理 `CryptoPerpPanel` / `PredictEventDetail` 硬编码颜色；
  3. 对 `Predict` 下 5 个重量级子面板以及 `App.tsx` 中的 `CommandPalette`、`OnboardingModal` 实施 `React.lazy` 懒加载；
  4. `api/endpoints.ts` 增加默认请求超时（如普通请求 30s，长回测/同步放宽或可配）；`Quote.tsx` 向左拖拽加载更早 K 线失败时提示重试，不再永久锁死 `hasMoreRef = false`。
- **验收**：`npm run build` 主包与 `Predict` 分块明显瘦身，`npm test` 与 `npm run lint`（0 error 0 warning）全绿。

---

### Batch C：投研闭环串联与核心风控补全

#### `P9-C1` A 股模拟盘完整核心风控 + 组合再平衡成本与精确归因
- **范围**：`internal/sim/risk.go`、`internal/store/sim.go`、`internal/web/sim.go`、`internal/portfolio/portfolio.go`、`internal/backtest/combo.go`、`internal/job/combo.go`、`web/src/Sim.tsx`、`web/src/Portfolio.tsx`
- **要求**：
  1. 补齐 A 股模拟盘核心风控（强制在 `sim.Checkers` 执行，不可绕过）：
     - 全局一键熔断开关（持久化在 `app_config` / `sim` 配置，开启后拒绝所有新开仓/自动跟单并记录审计日志）；
     - 单日累计买入/成交金额上限、单标的持仓市值占比上限、单日最大委托笔数上限、标的黑白名单（支持 ST 禁止买入选项）；
     - 在模拟盘 Web 页面提供风控规则展示与熔断开关；
  2. 组合分析 `portfolio.go` 与母组合 `combo.go` 补齐可配置再平衡双边成本（`costBps`，默认兼容 0 或合理默认并显式展示），修正启用再平衡后的单资产收益贡献为逐期加权累加（确保各资产贡献之和与组合总收益守恒），修复 `job/combo.go` 温度计子策略硬编码 `CostBps=0`；
  3. `portfolio.go` 对区间内提前退市/停牌截断的标的发出明确 warning，避免静默平推掩盖退市风险。
- **验收**：风控每条规则均有通过/拦截单测；再平衡归因守恒单测精度 `< 1e-6`。

#### `P9-C2` 通达信板块融入选股器 + 新闻/公告排雷进复合告警与模拟复盘
- **范围**：`internal/store/screener.go`、`internal/web/screener.go`、`internal/store/composite_alerts.go`、`internal/job/alerts.go`、`internal/web/sim.go`、`web/src/Screener.tsx`、`web/src/CompositeAlerts.tsx`、`web/src/Sim.tsx`
- **要求**：
  1. 选股器快照与查询接入 `board` / `board_member`：返回个股主行业（`industry`）与概念标签（按需），支持按行业/概念板块筛选，计算并可选展示「行业内 PE/PB 分位」；
  2. 复合告警新增 `news_important` 条件（支持配置“近 N 小时出现重要度 ≥ X 的关联新闻/公告”），在收盘/周期评估路径安全求值并支持去重推送；
  3. 模拟盘持仓与组合页增加「持仓关键新闻」轻量关联查询（复用 `/api/news?codes=...&minImportance=1`），持仓异动时一眼看到相关公告与突发新闻。
- **验收**：单测覆盖板块筛选、新闻复合告警触发与去重；前后端门禁全绿。

#### `P9-C3` 加密永续合约指标接入告警引擎 + 加密标的策略回测支持
- **范围**：`internal/store/composite_alerts.go`、`internal/job/alerts.go`、`internal/job/crypto_derivatives.go`、`internal/backtest/custom.go`、`internal/web/custom_strategy.go`、`web/src/CompositeAlerts.tsx`、`web/src/CustomStrategy.tsx`、`web/src/CryptoPerpPanel.tsx`
- **要求**：
  1. 扩展复合告警支持加密永续衍生品指标条件：`funding_annual`（资金费率年化）、`oi_growth_24h`（24h 持仓增幅）、`basis_pct`（期现基差%）、`perp_signal`（杠杆过热 `overheat` / 冰点 `freeze` 共振触发），复用到期冷却与多渠道推送；
  2. 扩展自定义策略回测支持 `kind = "crypto"`（支持指定 `symbol`、`venue`、`market = spot|perp`、`interval = 1d`），从 `crypto_bar` 加载 OHLCV 序列并复用现有 20 因子规则、止盈止损、参数扫描与样本内外评估引擎；前端自定义策略页允许选择加密标的回测。
- **验收**：单测覆盖永续指标告警求值与 `crypto` 现货/永续自定义策略回测全流程。

#### `P9-C4` 多股多因子截面组合回测引擎（选股器 → 周期调仓回测 → 模拟盘跟单）
- **范围**：`internal/backtest/multifactor.go`（新建）、`internal/web/multifactor.go`（新建）、`internal/job/sim_follow.go`、`web/src/Backtest.tsx` / `web/src/MultiFactorBacktest.tsx`（新建）、`web/src/Screener.tsx`
- **要求**：
  1. 基于本地 DuckDB 全市场复权日线 + 六因子排名/估值基本面 + TDX 主行业映射，构建纯本地多股多因子截面回测引擎：
     - 支持六因子权重配置、基础过滤（排除 ST、停牌、最低日均成交额、单行业最大持仓数/权重上限）；
     - 支持调仓频率（`monthly` / `biweekly` / `weekly`）、持仓只数 `TopN`（如 5–30）、等权/逆波动加权、双边交易成本与滑点（含卖出印花税）；
     - 严格遵守点时纪律（仅使用调仓日前一日已知数据，次日收盘成交，无未来函数；中途退市按最后交易日清算）；
     - 输出净值曲线（对照沪深 300 基准）、年化收益/波动/最大回撤/夏普/信息比率/换手率、分年度统计与逐期调仓明细；
  2. 支持从选股器一键带入参数试跑，支持将验证通过的多因子方案保存并接入模拟盘调仓提案生成（`sim_follow` 预览→确认下单，不绕过核心风控）。
- **验收**：使用离线多股合成夹具验证无未来函数、退市清算、成本扣除、行业上限约束及与模拟盘提案衔接。

---

### Batch D：安全/健壮性收口、副本验收与文档收尾

#### `P9-D1` 后端安全细节、插件池加固与核心包解耦/补测
- **范围**：`internal/web/auth.go`、`internal/web/config.go`、`internal/datasource/news/sources.go`、`internal/plugin/ext/process.go`、`internal/ai/`（新建）、`internal/web/ai.go`、`internal/web/temperature_lab.go`、`internal/web/radar.go`、`internal/derived/ma200/`、`internal/datasource/index_fallback_test.go`
- **要求**：
  1. 安全加固：`isHTTPS` 校验 `s.opt.TrustProxy`；`authChangePassword` 接入登录失败限流；`configTestProxy` 校验 `http/https` scheme 并关闭临时 `Transport` 空闲连接；
  2. 新闻源 HTTP 请求接入统一 `ds.RecordSourceHealth`，让 `/api/data/source-health` 可观测 9 个新闻源的健康状态；
  3. 修复 `ext/process.go`：`ctx.Done()` 不误扣无关的历史启动崩溃计数；`stop()` 等待管道退出加超时上限防 Windows 句柄继承卡死；
  4. 解耦清理：抽离 `internal/ai` 解除 `job`→`web` 反向依赖；将包级 `temperatureLabMu` 挪入 `web.Server` 实例字段；统一 `radar` 与 `csindex` 的 `PerfCache`；
  5. 为零测试核心模块补齐单测：`internal/derived/ma200`、`internal/datasource/index_fallback.go`。
- **验收**：全量 `go test -count=1 ./...` 与核心并发包 `-race` 全部通过。

#### `P9-D2` 真实数据副本全量验收、全套门禁与文档收口
- **范围**：`docs/phase9-plan.md`、`docs/roadmap.md`、`docs/handoff.md`、`AGENTS.md`（更新必读文档顺序）
- **要求**：
  1. 复制生产三库至 `data/scratch/p9/`，先在副本中禁用 `notify_channel` 与 `price_alert`，构建 `mt-dev.exe` 启动在 `127.0.0.1:8091`（`-schedule=false -news=off`）实测：冷启动选股预热耗时、因子研究接口、板块选股、多因子回测、永续配置读写、SSE 单连接推流、模拟盘风控熔断；测完关闭 `mt-dev.exe`；
  2. 执行完整收口门禁：`gofmt -l ./cmd ./internal`、`go vet ./...`、`CGO_ENABLED=1 go test -count=1 ./...`、并发包 `go test -race -count=1`、前端 `npm run build` / `npm test` / `npm run lint`；
  3. 同步更新 `docs/phase9-plan.md` 进度表与实测数据、`docs/roadmap.md`、`docs/handoff.md`（补充给用户的**生产一键升级步骤 + T4.1 采样窗口重启手册**）。

---

## 3. 进度表

| 编号 | 任务 | 状态 | 验证说明 |
|---|---|---|---|
| P9-A1 | 修复月度因子研究五连 Bug | [x] | `e3f878e`：`stock_bar.mult` 链式复权计算动量/低波/未来收益；仅 `kind=stock`（`stock_list` 在 SQLite，Go 侧过滤）；PE/PB/低波取负后排序，Q5 恒为多头组；财报按 `report_date DESC` 单行；红利缺失回退 `stock_cash_dividend` 近 365 天并按送转折算（共用 `CorpActions`）；缓存建表/写入纳入 `duckWriteMu`，键 `v4\|max_d.rows\|max_pub\|max_ex\|from\|to` 并清理旧版本。单测：送转复权、ETF 过滤、方向、同日双报、分红回退、并发 + 新数据失效（`-race` 通过）。 |
| P9-A2 | 修复选股器跨年停牌误杀、后验偏差与股息率折算 | [x] | `b12d8ba`：停牌过滤改为真实自然日差 >45 天；`FillScreenerForwardReturns` 以全市场交易日历定第 20/60/120 个交易日，基准取截面日前最后收盘，目标取目标日前最后可用复权价（退市/停牌计入样本）；基准指数按日期对齐；滚动股息率在选股器与 `job/custom_strategy.go` 统一用 `CorpActions.CashTTM`（股本因子 = `mult × (1 − 现金/前收)`）。单测：跨年 1 天停牌、36 天停牌保留、退市计入后验、截面日停牌基准、10 送 10 股息率。 |
| P9-A3 | 修复配置失效、LiveQuoteHub 死锁、竞态与缓存泄漏 | [x] | `9883140`：新增 `ds.OptInt`（int/int64/float64/json.Number/数字字符串），修复 tdx `connections`、tencent `interval_ms`，补 `app_config` JSON 往返测试；`Subscribe` 先收集快照再按容量建通道、锁内非阻塞发送；退订清理 `liqStates`、`Close()` 停 `newsTimer`；`PMSyncer`/`CryptoSyncer` 以关闭广播通道重置 Ticker，另修 `syncOnce` 对 `src/series/historyDays` 的无锁读（每轮锁内快照）；`PMWSFeed.SetTargets` 清理移出目标的 `books`（迟到消息不再写入）；`TDXMonitor` 用 `DoChan` + `WithoutCancel`+15s 拉取、调用方取消不写缓存、缓存过期淘汰 + 上限 256。旧实现上回归测试分别复现死锁、泄漏、DATA RACE。`go test -race ./internal/job ./internal/datasource/... ./internal/store` 全绿。 |
| P9-A4 | DuckDB 批量写入加速、SQLite 读写与 singleflight | [x] | `25c5779` + `93c8d34`（失效清理不再持缓存锁等待写锁）：四个 DuckDB 写入改为每批 400 行多行 `VALUES`（锁外编码、批内按主键去重；分红按确认/未确认归并后批量删除 + upsert + `NOT EXISTS` 插入）；`ReplaceBoardSync` 用 `bulkUpsert` 每批 500 行。空临时库实测（口径不同：旧实现 7,200 行整测 600s 内未跑完，故旧值取 1,000 行；新值为 7,200 行；生产副本验收留待 P9-D2）：选股快照 9.53s → 0.40s、因子排名 8.28s → 0.28s、财报 14.3s → 1.41s、分红 16.5s → 0.57s；板块 52,000 成员 0.54s → 0.18s。SQLite 新增只读池 `readDB`（`query_only`，4 连接，`:memory:` 降级共享），目前仅 `ValidSession` 切换；长写事务下鉴权由超时 1s 变为即时返回。`loadScreener`/`loadMarketBreadth` 改 `singleflight`（等待方响应 `ctx.Done()`、代际防失效后回写、refresh 独立 key）。`normalizeListJSON` 按类型缓存判定，7,000 行 `ScreenerRow` 14.9ms/35,003 次分配 → 106ns/1 次分配，并与旧实现做 JSON 对拍。全量 `go test ./...` 与 store/web/job `-race` 通过。 |
| P9-B1 | 前端全局 SSE 单连接多路复用总线 | [x] | `ff2aa3f` + `d0c3ce0`（`LiveQuoteHub` 行情主题清零后轮询器保留 5s 宽限，切页重建不再触发腾讯批量行情立即全量重拉；非交易时段新主题仍补一次首帧；告警中心在非首次重连后补拉监控状态与漏推日志）：后端新增 `mux=1`（按主题分别订阅后汇流，事件包装 `{topic,data}`，前端据此精确路由，避免 `crypto_tick` 等同名事件跨别名/交易所串台；旧格式保留兼容），`pm` tick 并入 live 流；固定主题 `news`/`news:important`/`alerts`/`pm` 不计配额，A 股行情主题 ≤16、动态主题 ≤64；并发 SSE 单会话 8 / 全局 64，超限 429 + `Retry-After`（旧 PM 路径同样计数）。前端 `hooks/streamHubCore.mjs`（纯逻辑）+ `streamHub.ts`：引用计数、80ms 防抖重建、手动指数退避、`onReconnect`/`onResume` 补拉、`connected/reconnecting/offline` 状态；`newsStore`、`PredictHome` 与全部 `useLiveStream` 调用迁移，Crypto 徽标显示真实状态。单测：hub 11 条（合并/去重/退订、按 topic 路由、退避与状态机、可见性）；Go `-race`：单连接混合扇出、配额、连接上限 429 与释放、并发 limiter。浏览器冒烟（`data/scratch/p9b` 空库 + `mt-dev.exe` 8091）：首页/加密/Polymarket/设置切页始终 1 条 `/api/stream`，旧连接 `ERR_ABORTED` 关闭。 |
| P9-B2 | 消灭导航孤岛与统一工作区二级子导航 | [x] | `402609a`：`navigationModel.ts`（仓库实际为 `.ts`，非任务书写的 `.mjs`）成为 7 个工作区 / 18 个路由 / 面包屑 / 侧栏高亮 / 模块过滤 / 关闭模块回退的单一事实来源，`portfolio`/`sim`/`calendar` 归「组合与模拟盘」、`temperature-lab`/`notes` 归「策略工作台」；工作区只要有一个子页启用即显示，入口指向首个启用子页。新增 `ui/WorkspaceSubnav.tsx`（页头胶囊，移动端落到正文顶部），替换 6 处手写 `.seg` 链接。`moduleCatalog.ts` 供插件页与新手引导共用，补齐 `tdxUnusual`/`tdxTopBoard`，极简模式保留未知键。单测：18 页均 ≤2 次点击、归属唯一、子页清单与过滤、回退、模块清单。 |
| P9-B3 | 设置页配置防覆盖、加密永续 UI、新闻抽屉与热更新对齐 | [x] | `bc747aa` + `0742daa`（出厂默认 `stocks.sources` 本身非空，改为：用户自定义过列表才严格按其顺序；仍是默认列表时照常追加新启用的外部个股插件，stockdb 除外）：`Settings` 托管唯一 `AppConfig` 并下发给 `ConfigPanel`（只编辑网络草稿，保存时合并到最新快照），各卡片经 `mergeConfigSection` 保存，加载失败显示错误与重试按钮；补充 `CryptoPerpConfig`、`news.llmTags` 类型；新增「加密永续合约」卡片（`#/settings?tab=system`），Crypto/永续面板的引导直达该卡片。新闻抽屉：`max-h-[calc(100vh-5.5rem)]` 弹性列 + 列表滚动、Esc 与点外部关闭、打开期间不累加未读、失败时显示错误与重试；`.input` 样式、Screener `tab-btn`、日历排序不再改写原数组。后端：`pluginsReadOnly=true`；`polymarket.book`/`polymarket.strategy.shadow` 列入 `restartKeys`，变更时 `restartRequired` 与 `restartKeys` 生效；`OnReload` 失败写日志并返回 `warnings`（`ok:true` 不变）；显式 `stocks.sources` 列表不再补回内置源。单测：前端合并防覆盖、永续表单、源码回归；Go `-race`：元数据、仅重启项触发、热重载失败告警、永续往返、数据源顺序。浏览器实测保存永续后 `/api/crypto` 中 `perpEnabled` 立即为 true。 |
| P9-B4 | 前端后台轮询收敛、主题 Hook、超时重试与懒加载 | [x] | `2e4b82f` + `d00290c`（对照 `routes.go` 把按需在线拉取或重计算的接口纳入 180s 名单）：`useVisibilityPoll`/`startVisibilityPoll`（核心 `visibilityPoll.mjs`：后台暂停、回前台立即拉取、`inFlight` 防重入、`setTimeout` 链）迁移 12 处（任务所列 11 处 + `DataFreshness`）；`useChartTheme` 替换 29 处仅为主题重算而写的 `exhaustive-deps` 抑制（剩余 3 处与主题无关），永续徽标和事件详情的写死色值改为主题变量；删除 `useAsync`/`useJobPoll`（及零监听的 `publishJobCompletion`），合并 `dir`/`pct`/`KIND_TEXT`；Predict 的 5 个子面板以及 `CommandPalette`、`OnboardingModal` 改为懒加载；请求默认超时 30s，回测/实验室/同步/选股/AI/存储等接口 180s，超时返回 408；Quote 加载更早 K 线失败后冷却 3s 即可重试。包体：主包 319.63→310.74 kB（gzip 100.06→97.72），Predict 入口 101.78→3.25 kB（其余拆为按需分块），echarts 分块哈希不变。`npm test` 101→139 全过，lint 0 error 0 warning。真实数据点验（`data/scratch/p8/db` 副本复制到 `data/scratch/p9b/real/`，已禁用推送渠道；`mt-dev.exe` 8091）：16 个路由无渲染异常；明暗主题切换（Quote/Backtest/History/Crypto/Overview）、换股票、K 线两种渲染器来回切换均正常；Predict 各 Tab 懒加载面板、命令面板、新手引导正常；Console 无报错；`/api/stream` 全程串行只保留 1 条。未做浏览器验证：Quote 向左拖拽加载更早 K 线的失败重试（只有单测与源码回归）。 |
| P9-C1 | A 股模拟盘核心风控 + 组合再平衡成本与精确归因 | [x] | `6820b3f` + `0447625`（勾选框样式）：`sim.RiskRules` + `RiskChecker` 加入 `sim.Checkers`（零值不限制）：全局熔断（拒绝一切买入与非人工来源委托，人工下单 / 人工确认的组合调仓中的卖出仍放行以便止损降仓）、单账户单日买入金额、单日委托笔数（已撤已拒也计数）、单标的持仓占比（含待成交买单与同批次）、黑白名单（只限买入）、禁止买入 ST/*ST/退市整理（按当前简称）。规则存 meta `sim:risk`；`GET/PUT /api/sim/risk`、`POST /api/sim/halt`（持 `LockSimOrders`，与下单串行），变更与每次风控拦截（`sim.risk.reject`）写审计。组合分析与母组合新增 `costBps`（再平衡按双边成交额收取，组合侧迭代求扣费后市值）与逐日精确归因（上一日持仓 × 当日涨跌累计），单测各模式贡献合计 − 累计成本 = 总收益（误差 <1e-9）；组合对数据提前截断 / 连续 20 个交易日无数据的持仓给出 warnings；母组合温度计子策略透传 `costBps`。前端：模拟盘风控面板（规则编辑 + 一键熔断）、组合页交易成本与截断提示、母组合成本与贡献列。真实副本点验：熔断后人工买入被拒并留痕、解除后恢复；组合 review-T1 三种再平衡模式守恒误差 ~1e-16。 |
| P9-C2 | 通达信板块入选股器 + 新闻排雷进复合告警与复盘 | [x] | `133c75e` + `df3c32e`（条件行改为比例列，修复复合告警编辑器在弹窗中横向溢出约 20px）：选股器在 Web 层按通达信主行业富集（不改快照表；板块表版本戳变化时重建一次全表映射），行业内 PE/PB 分位在全市场股票（PE/PB>0）上先算后筛、样本 <5 为 null；`industry` / `board`（代码或名称）/ `industryPePctMax` 筛选与排序，`GET /api/boards` 返回板块与成分数；历史截面时响应披露「板块为当前成分」。复合告警 `news_important`（近 N 小时、默认 24、1–168，阈值 1/2/3，只允许 ≥，收盘评估，只查本地 `news_item`/`news_code`，无新闻按 0 不阻塞规则），复用单日认领与冷却。模拟盘 / 组合页「持仓关键新闻 / 公告」卡片（纯文本、只放行 http/https、点代码跳看盘、组合剔除场外基金）。条件行抽为 `CompositeConditionRow` + `compositeConditions.mjs`。单测：行业分位与小样本、行业 / 概念筛选、新闻条件校验 / 窗口 / 同日去重、未订阅实时主题。真实副本：「全国性银行」筛选与行内 PE 分位列正常。 |
| P9-C3 | 加密永续指标入告警引擎 + 加密标的策略回测 | [x] | `0d9d188` + `bc9ba42`（标签与名称）+ `179ec65`（过热信号要求持仓与基差本身新鲜：共振信号内部取窗口内最新点不判过期，资金费率新鲜而持仓 / 1h K 线停更时曾会误报）+ `9126f8e`（加密策略拒绝开启收盘巡检与放入母组合：巡检按 A 股交易日、母组合按共同交易日与 242 天年化，口径不符）：复合告警新增 `funding_annual` / `oi_growth_24h` / `basis_pct`（百分比口径）与 `perp_signal`（1 过热用 ≥1、-1 冰点用 ≤-1），仅限加密交易对、可指定 venue；永续规则只能组合永续条件，由 `AlertEngine` 每 5 分钟用 `LoadCryptoDerivatives` 只读本地库评估（资金费率 >12h、基差 / 持仓 >3h 视为过期），永续未启用、交易对未配置或数据过期按不满足处理并在列表说明；复用 `ObserveComposite` 冷却 / 静默与多渠道投递，收盘路径不再认领永续规则。自定义策略 `kind=crypto`（`BTCUSDT`，venue 可选、`spot`/`perp`）：读本地 `crypto_bar` 1d（UTC 日界、剔除未收盘、不跨所拼接），365 天年化、小数份额（无整手 / 涨跌停 / 印花税），拒绝 A 股专属条件、指数基准与插件；永续回测不含资金费；`ErrCryptoNotTradable` 禁止加密策略跟单或生成模拟盘委托。前端：永续面板「过热 / 冰点设为告警」预填、自定义策略加密标的选择。单测：校验、指标计算、禁用 / 启用 / 冷却 / 过期、现货永续回测、年化口径、参数扫描、红线。真实副本：BTCUSDT 现货 2021–2026 回测 21 笔交易；副本永续日 K 仅 3–30 天。 |
| P9-C4 | 多股多因子截面组合回测引擎与模拟盘跟单衔接 | [x] | `22f0bb3` + `4fc05a0`（调仓次数上限 260 期，约 100 秒，留足 170 秒超时余量）+ `68b5457`（估值取决策日及以前 30 天内最新一条：真实数据中扩展数据常晚一天入库，原实现最新一期估值因子全部为 50；无数据因子逐期披露）+ `0ff9e4a`（前端）+ `e92c6bd`：纯函数引擎 `backtest.RunMultiFactor` 读 `MultiFactorData` 接口；决策日 T 用 T 收盘及以前行情、`published_at < T` 财报、除权日 ≤ T 分红（`CorpActions` 送转折算）打分，口径与选股器综合打分一致（另加纯 PB），T+1 收盘按复权价成交；月 / 双周 / 周，TopN 3–50，等权 / 逆波动，剔除 ST、20 日日均成交额、单行业持股上限，单边佣金滑点 + 卖出印花税；停牌买不进 / 卖不出分别计数，退市在最后交易日后按最后价清算，长期无日线的期末持仓单独提示。`store.MultiFactorSource` 每期在 DuckDB 中聚合截面（不全量装载），股票池含已退市股票；方案存 `multifactor_strategy`。`PlanMultiFactor` / `ConfirmMultiFactor` 用最新已收盘截面生成目标持仓提案，确认码核对后经 `placeSimOrders`（`sim.Checkers` 含熔断、审计）提交，单批 >100 笔拒绝。前端独立懒加载 `MultiFactorBacktest.tsx`（11.6 kB 分块，ECharts 分块不变）、选股器「带入多因子回测」、模拟盘「多因子方案调仓」。单测（合成夹具）：只在决策日取截面、T→T+1 跳涨不计入、退市清算、买卖成本与印花税、换手、行业上限、停牌、逆波动、中性因子、点时财报与估值回退、与选股器得分一致、提案 + 熔断 + 确认码。真实副本：2023-01→2026-12 月频 48 期约 20s（2025 起 24 期 11.6s），提案生成 10 笔买单并经风控提交。 |
| P9-D1 | 后端安全/插件池加固、核心包解耦与零测补齐 | [x] | `a535968`（安全与健壮性）+ `cbd3f15`（解耦与补测）。`isHTTPS(r, trustProxy)`：只有开启 `-trust-proxy` 才采信 `X-Forwarded-Proto`，会话 Cookie 改为 `s.setSessionCookie`；`authChangePassword` 的旧口令错误计入 `s.limiter`，超限返回 429 + `Retry-After`，成功后清零；`configTestProxy` 只接受带主机名的 http/https 目标（file/gopher/ftp/无 scheme 返回 400），并 `defer transport.CloseIdleConnections()`。新闻源请求（含 4xx/5xx、传输失败和 200 但解析失败）计入 `ds.RecordSourceHealth`，调用方取消不计入；内置 10 个源对应 9 个主机。插件池：worker 记录本次调用拉起进程时的启动时间戳，只有取消且该进程由本次调用拉起时才撤销这一条，不再弹出历史记录；`stop()` 等待回收最多 3 秒（`stopWaitTimeout`），超时写宿主日志，迟到的回收协程只清除仍属于自己的 PID。新建 `internal/ai`（`Configured`/`Complete`/`StripCodeFence`，不跟随重定向、错误不含上游正文），`cmd/mt` 的新闻 LLM 标签改用它，`web` 只保留策略草稿与简报的适配；`temperatureLabMu` 改为 `web.Server` 字段；`csindex.SharedPerfCache()` 由内置指标源、外部 csindex 插件和雷达共用。单测：Cookie Secure 与 TrustProxy、改口令限流与清零、代理 scheme 与空闲连接关闭（去掉修复后测试失败）；新闻健康（成功、403、解析失败、连接失败、取消不计）；插件取消只退还自己的启动（旧实现 Starts 被清零）、回收信号永不到达时 `stop` 约 300 毫秒返回、孙子进程持有管道的真实场景；`internal/ai` 配置校验、请求格式、错误不泄露、不跟随重定向；`ma200` 临时库集成（剔除 ETF、计入退市、除权按 `mult` 复权、增量等于全量、状态损坏报错、取消后已处理部分落盘）；指数回退（腾讯分页、裁剪未收盘、坏行、第二页失败保留部分、回退顺序、限速）。`TestTDXBoardSyncListFailureKeepsKind` 偶发失败的根因：`ReplaceBoardSync` 依靠 `updated_at < 本轮` 删除旧成员，两轮落在同一毫秒时删不掉；现改为本轮时间戳不大于库中最大值时顺延到最大值 + 1（同时覆盖时钟回拨），新增存储层回归测试（旧实现失败），`-count=20` 无失败。受影响包 `-race` 通过。 |
| P9-D2 | 真实数据副本验收、全量门禁与文档收口 | [x] | 本提交。12-01 生产三库原样复制到 `data/scratch/p9/`（生产无推送渠道与告警，仍执行了禁用语句；副本口令改为验收口令，生产未改），`mt-dev.exe -schedule=false -news=off` 在 8091 启动。实测：5.5 秒开始监听、迁移无错误；选股快照冷构建 7,442 行（独立副本计时：冷构建含落盘 8.14 秒，对同一批行重写一次持写锁 287 毫秒，热加载 44 毫秒；阶段八为 2 分 31 秒 / 67 秒）；因子研究 25.7 秒 → 缓存 9 毫秒，价值 / PB / 低波 RankIC 分别为 +0.043 / +0.061 / +0.096，动量为 −0.078（A 股月度反转效应，按设计不翻转），质量 / 红利 / 成长因无财报与分红数据，样本为 0；板块数据从 p8 副本导入后，`GET /api/boards` 返回 397 个，「全国性银行」15 只，加行业 PE 分位 ≤50 后剩 8 只，「5G概念」按名称和代码筛选结果一致，均为 441 只；`POST /api/multifactor/backtest` 月频 48 期 27.4 秒（年化 22.0%、最大回撤 −11.4%、夏普 1.15、基准年化 1.26%），周频 100 期 57.5 秒；`GET/PUT /api/sim/risk` 读写一致，黑名单、单日买入上限、全局熔断分别拦截，解除熔断后下单成功，审计中有 `sim.risk.reject` 3 条、`sim.halt.on/off` 各 1 条；`/api/stream?mux=1&topics=news,alerts` 返回 200 `text/event-stream`，首包为 `: connected`，连接保持到客户端超时；`/api/data/source-health` 正常（币安 WS 451），另用独立副本以 `-news=on` 运行约 90 秒，可见 8 个新闻主机（7 个成功，CoinDesk 429 计为失败）；永续配置读写：`GET /api/config` → `PUT` 打开 `crypto.perp`（okx / BTCUSDT）后无需重启，`/api/crypto` 立即返回 `perpEnabled=true`，缺省字段由 `Normalize` 补齐，再关闭后恢复为 false。T4.1 重启命令用当前二进制以 `-d 3m` 空跑通过。两个 `mt-dev.exe` 均已停止，8091 无监听。全量门禁结果见上方完成记录。 |

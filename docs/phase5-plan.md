# Market Thermometer Review 返修清单与下一期（阶段五）实施方案

> **编制日期**：2026-12-01  
> **基线 Commit**：`e554525`（阶段一～三及 `T4.2` 已完成；`gofmt` / `go vet` / 全量 `go test` / `-race` / 前端 `npm run build` 均已通过）  
> **适用对象**：Codex 等后续编码 Agent  
> **提交纪律**：严格遵守根目录 [AGENTS.md](../AGENTS.md) —— **每完成一个带编号的子任务（`R1`–`R6`、`T5.1`–`T5.10`），立即跑通门禁验证并做一次独立本地 Commit（Conventional Commits），顺手勾选底部进度表，未经要求严禁 `git push`。**

---

## 第一部分：2026-12-01 Code Review 返修清单（最高优先级，先清零再开新功能）

> **执行顺序**：按 `R1` → `R5` 逐项修复并分段提交；全部清零后执行 `R6` 验收并重编 `mt.exe`。

### R1 修复外部策略插件 `000300` `Low=0` 畸变 & 模拟盘指数映射显式校验
- **建议 Commit**：`fix(job): clamp low price for external strategy bars and guard 000300 ETF mapping`
- **发现的问题**：
  1. `internal/job/custom_strategy.go` L105-L112 构造 `000300` 点位时未设置 `High/Low`（均为 `0`）；L38 传给 `ext.RunStrategy` 时仅对 `High` 做了 `max(point.High, point.Close)`，但 `Low` 直接传了 `0`，导致外部 Python 策略计算 ATR / KDJ / 区间低点时结果严重失真。
  2. `internal/job/strategy_sim.go` L47-L49 只要 `Kind == "index"` 就一律硬编码映射到 `"510300"`，未来扩展其他宽基单标的策略时存在误买沪深300ETF的风险。
- **修复方案**：
  1. 在 `internal/job/custom_strategy.go` L105-L112 为 `000300` 显式赋 `High: d.Close, Low: d.Close`；并在 L38 构造 `ext.StrategyBar` 时统一做防御性钳制：
     ```go
     hi := max(point.High, point.Close)
     lo := point.Low
     if lo <= 0 || lo > point.Close {
         lo = point.Close
     }
     ```
  2. 在 `internal/job/strategy_sim.go` L47-L49 显式校验指数代码映射表（当前仅 `000300 -> 510300`，未知指数返回清晰错误，提示用户改用对应场内 ETF 代码）。
- **验收标准**：
  - 补充单测验证 `000300` 传给外部策略插件的 `StrategyBar` 满足 `Low == Close && High == Close`；
  - 补充单测验证未知指数代码调用 `PlanFromStrategy` 返回明确错误。

---

### R2 选股页财报同步改用有效季末选择器 & 东财分页空数据防死循环
- **建议 Commit**：`fix(screener,eastmoney): use quarter-end selector for fundamental sync and guard empty pages`
- **发现的问题**：
  1. `web/src/Screener.tsx` L559 使用自由 `<input type="date">` 让用户输入财报「起始报告期」，但后端 `internal/job/fundamental.go` L51-L53 严格要求必须精确等于最近 6 年内某个已结束季末（`03-31`/`06-30`/`09-30`/`12-31`），用户选任意非季末日期都会触发 400 错误。
  2. `internal/datasource/eastmoney/fundamental.go` L41-L66 的 `fundamentalPages` 循环仅判断 `page >= reply.Result.Pages`，若上游异常返回超大 `Pages` 且 `Data` 为空会导致无效空转。
- **修复方案**：
  1. 前端 `web/src/Screener.tsx` 将「起始报告期」改为 `<select>` 下拉框：首项 `""`（「默认最近两季」），其余动态生成最近 6 年已结束的季末日期列表（降序，如 `2026-09-30`、`2026-06-30`、`2026-03-31`、`2025-12-31`…），与后端 `fundamentalQuarters` 口径 100% 对齐。
  2. `internal/datasource/eastmoney/fundamental.go` L62-L65 增加 `if len(reply.Result.Data) == 0 || page >= reply.Result.Pages { return out, nil }`，并设置合理安全页上限（如 `page >= 100`）。
- **验收标准**：
  - `internal/datasource/eastmoney` 新增单测验证上游返回 `Pages=999` 但 `Data=[]` 时立即结束且不死循环；
  - 前端 `npm run build` 通过。

---

### R3 放宽沪深300 PE 备用源成分数量校验 & 消除估值雷达双重限速
- **建议 Commit**：`fix(datasource,radar): tolerate minor HS300 constituent count drift and avoid double pacing`
- **发现的问题**：
  1. `internal/datasource/index_pe.go` L46、L68、L79 硬编码只拉 3 页且强校验 `response.Data.Total == 300 && len(quotes) == 300`。实盘中东财 `BK0500` 在调样/停牌窗口偶发返回 299 或 301 只，会导致备用源误判失败（下方 L98 已有 `count >= 270 && covered >= 0.9*total` 的严格覆盖率护栏）。
  2. `internal/web/radar.go` L36-L46 在查 `PerfCache` 之前调用了 `ds.PaceCSIndex(ctx)`，而 `internal/datasource/csindex/cache.go` L44 内部又调用了一次 `ds.PaceCSIndex`，导致即使命中 5 分钟缓存也会先无谓限速等待，未命中时更会双重限速。
  3. `internal/web/radar.go` L99-L100 持 `cache.mu` 跨越最长 35s 网络请求，并发访问首页时会阻塞读取已有快照。
- **修复方案**：
  1. `internal/datasource/index_pe.go`：放宽总数为 `290 <= Total <= 310` 且 `len(quotes) >= 290`；第 1 页返回后按 `pages := min(4, (response.Data.Total+99)/100)` 动态拉完所有分页。
  2. `internal/web/radar.go`：移除 `fetchRadarPerf` L37-L39 的重复 `ds.PaceCSIndex`（统一由 `csindex.PerfCache` / `ext.FetchCSIndexPerf` 内部仅在 cache miss 时限速）；对 `serveRadar` 拆分「快速读锁/检查快照」与「singleflight 刷新」，刷新期间不阻塞直接返回已有未过期/旧快照。
- **验收标准**：
  - `internal/datasource/index_pe_test.go` 新增 299 只和 301 只（4 页）用例全绿；
  - `internal/web/radar_test.go` 验证命中缓存时不触发限速延迟，且并发请求不会互相阻塞超长锁。

---

### R4 增强 AI 策略草稿 JSON 容错解析（Markdown 围栏与多余字段）
- **建议 Commit**：`fix(ai): harden markdown fence stripping and JSON error handling in strategy draft`
- **发现的问题**：
  - `internal/web/ai.go` L236-L240 仅剥离小写前缀 ```` ```json ````，当模型输出 ```` ```JSON ```` 或普通 ```` ``` ```` 代码块时直接 JSON 解码失败。
  - `internal/web/ai.go` L43-L47 使用 `DisallowUnknownFields()`，当模型附带额外说明字段时直接判废，并把原始 Go 英文错误 `json: unknown field "..."` 暴露给前端。
- **修复方案**：
  1. 封装 `stripCodeFence(s string) string`：兼容剥离首尾任意 ```` ```[a-zA-Z0-9_-]*\r?\n ... \r?\n``` ````；若响应包含少量前后解释文字，可安全提取最外层 `{ ... }` JSON 对象后再解码。
  2. 移除对非关键附加字段的硬拒绝（改为正常 `json.Unmarshal` 后严格经由 `backtest.ValidateStrategyDraft(draft)` 校验所有规则、操作符、范围与逻辑字段，保持强安全边界不变）；JSON 解码失败时统一返回清晰中文错误（如“模型未返回有效的策略 JSON 结构，请重试或改用本地规则解析”）。
- **验收标准**：
  - `internal/web/ai_test.go` 补充 ```` ```JSON ````、普通 ```` ``` ````、带额外无关字段的 JSON 与非法 JSON 四个测试用例全绿。

---

### R5 修复前端参数扫描轴失效残留 & 策略插件卡片三列错行
- **建议 Commit**：`fix(ui,backtest): reset stale scan axis on rule edits and keep 3-column strategy grid aligned`
- **发现的问题**：
  1. `web/src/StrategyDiagnostics.tsx` L39-L41：若用户选中某条规则参数作为扫描轴（如 `buy-1-param1`）后删除了该规则，`x` / `y` state 仍保留旧 key，下拉框视觉上回退到第一项但点“运行扫描”会误报校验错误。
  2. `web/src/CustomStrategy.tsx` L836-L847：当存在外部策略插件且当前处于“可视化规则”模式时，`lg:grid-cols-3` 内会出现 4 个子元素（插件选择卡 + 买入 + 卖出 + 风控），导致三列网格错行。
- **修复方案**：
  1. 在 `StrategyDiagnostics.tsx` 中计算 `effectiveX = options.some(o => o.key === x) ? x : (options[0]?.key ?? 'stopLossPct')`、`effectiveY = y && y !== effectiveX && options.some(o => o.key === y) ? y : ''`，并在 `useEffect` 或提交时统一使用有效轴。
  2. 在 `CustomStrategy.tsx` 中将插件选择器卡加上 `lg:col-span-3`（或移至三列网格 `<section>` 上方独立展示）。
- **验收标准**：
  - `cd web && npm run build` 零错误通过。

---

### R6 返修收口验收与本地二进制重编
- 跑通全量门禁：`gofmt -l ./cmd ./internal`、`go vet ./...`、`go test -race -count=1 ./...`、`cd web && npm run build`。
- 提醒：若用户需要直接运行最新二进制，确认无运行中的 `mt.exe` 后执行 `CGO_ENABLED=1 go build -o mt.exe ./cmd/mt`（`mt.exe` 不入 Git）。

---

## 第二部分：下一期规划（阶段五：实战化、专业化与平台自愈）

> **规划原则**：聚焦用户每日高频真实痛点，100% 免费数据源与本地计算优先，零付费强依赖，不引入复杂外部中间件。按 **Batch A（看盘与告警实战） → Batch B（回测与模拟盘深度闭环） → Batch C（平台自愈与资产备份）** 顺序推进。

```mermaid
flowchart LR
  R["返修 R1-R6<br/>清零 Review 缺陷"] --> BA["Batch A (T5.1-T5.3)<br/>盯盘告警 + K线技术副图 + 市场广度热力图"]
  BA --> BB["Batch B (T5.4-T5.6)<br/>全指数回测 + 模拟盘自动跟随/归因 + 走步前向与蒙特卡洛"]
  BB --> BC["Batch C (T5.7-T5.10)<br/>数据健康自愈 + 工作区备份恢复 + 简报归档推送 + T4.1验收"]
```

---

### Batch A：看盘与告警实战化（高频高感知）

#### T5.1 多条件价格 / 估值 / 指标盯盘告警引擎（Watchlist Alerts）
- **建议 Commit**：`feat(alert,ui): add price, valuation & indicator alert engine with live SSE and push delivery`
- **背景与价值**：目前用户只能监控收盘策略信号，无法针对自选股票、ETF、加密货币设置即时价格/估值/指标预警（如“513180 跌破 0.43 提醒”、“600519 PE 分位 ≤ 20% 提醒”、“BTCUSDT 突破 100000 提醒”）。
- **实施方案**：
  1. **存储层（SQLite `price_alert` + `price_alert_log`）**：
     - 字段：`id, kind (stock|fund|crypto), code, name, metric (price|change_pct|pe_pct|rsi14), op (gte|lte), threshold, cooldown_min (默认 60), enabled, last_triggered_at, note, created_at`。
     - `price_alert_log` 记录触发历史（时间、触发值、消息），便于复盘。
  2. **评估引擎（`internal/job/alerts.go`）**：
     - **盘中/实时告警（`price` / `change_pct`）**：挂接 `LiveQuoteHub`（复用已有 WS 加密流与 A 股盘中订阅，对已启用且非休市的 `price` 告警标的自动轻量订阅，零重复抓取）；触发后遵守 `cooldown_min` 冷却防刷屏。
     - **收盘后告警（`pe_pct` / `rsi14`）**：在每日同步完成回调后统一扫描本地 DuckDB 指标并评估。
     - **双通道触达**：复用现有 `notify` 渠道推送（钉钉/飞书/企微/Telegram）+ 通过 `GET /api/stream` 广播 `alert_triggered` 事件在 Web 端弹出 Toast 与提醒红点。
  3. **HTTP API & 前端 UI**：
     - `GET/POST/PUT/DELETE /api/alerts`、`GET /api/alerts/logs`。
     - 在 `Quote.tsx`、`Crypto.tsx`、`Screener.tsx` 工具栏提供快捷「设告警」弹窗，并在顶部或独立抽屉查看/开关全部告警与触发记录。
- **验收标准**：
  - 单测覆盖：阈值穿越触发、冷却期不重复推送、停用状态不触发、并发安全（`-race` 通过）；
  - HTTP `httptest` 覆盖 CRUD 与非法参数校验；前端构建通过。

---

#### T5.2 K 线看盘专业技术副图与主图叠加（BOLL / MACD / RSI / KDJ）
- **建议 Commit**：`feat(ui,kline): add toggleable BOLL overlay and MACD/RSI/KDJ sub-panes in Kline charts`
- **背景与价值**：自定义策略已支持 `MACD / RSI / KDJ / BOLL` 等 20 个因子，但 `Quote.tsx` 与 `Crypto.tsx` 的 K 线图目前只有均线和成交量，看盘时无法直观对照策略指标形态。
- **实施方案**：
  1. 在 `web/src/kline/indicators.ts` 实现纯前端确定性技术指标计算（与 `internal/backtest/custom.go` 公式口径完全一致）：
     - 主图可选叠加：`MA(5/20/60/250)`、`BOLL(20, 2)`（上/中/下轨半透明通道）。
     - 底部可切换副图：`成交量 VOL`（默认） | `MACD(12, 26, 9)`（DIF/DEA + 红绿柱） | `RSI(6/14)`（含 30/70 超买超卖虚线） | `KDJ(9, 3, 3)`（K/D/J 三线）。
  2. 在 `LwcKline.tsx` 与 `EChartsKline.tsx` 同步支持副图切换与十字线联动，切换副图不重建主图视口、不丢失缩放位置；用户偏好持久化到 `localStorage`。
  3. 在 `Quote.tsx` 日线模式下可选开启「叠加沪深300相对强弱对比线」，快速判断个股/ETF 是否跑赢大盘。
- **验收标准**：
  - 为 `web/src/kline/indicators.ts` 增加边界验证（空数据、不足周期、NaN 处理），`tsc -b && vite build` 零报错；
  - 浏览器实测 `Quote.tsx`（A 股/ETF）与 `Crypto.tsx`（2s 实时跳动）切换 `BOLL / MACD / RSI / KDJ` 时实时更新流畅、无内存泄漏。
- **验证记录**：Chrome 用独立合成行情覆盖 A 股、ETF 和每 2 秒更新的加密行情，并在 TradingView、ECharts 上检查切换后保留原画布与时间轴。60 次连续切换后，主动垃圾回收测得保留堆约增加 1.8 MiB，DOM 增加 29 个节点，事件监听器增加 1 个。偏好刷新后可恢复。

---

#### T5.3 纯本地市场广度详情与核心行业 ETF 热度面板
- **建议 Commit**：`feat(web,ui): add local market breadth distribution and core ETF theme heatmap`
- **背景与价值**：仅看沪深300和单一 `MA200` 广度难以感知市场赚钱效应与结构轮动；本地 DuckDB 已有全市场 5,500+ 股票与 2,200+ ETF 日线，完全可以**零外部网络请求**算出高价值盘面全景。
- **实施方案**：
  1. 后端新增 `GET /api/market/breadth-detail`（优先从 DuckDB 聚合最新交易日并带按日期失效的内存缓存）：
     - 涨跌家数分布（涨停 / `>5%` / `0~5%` / 平盘 / `-5~0%` / `<-5%` / 跌停，按主板 10%、创业/科创 20%、北交所 30% 近似口径）；
     - 多周期均线广度：全 A 站上 `MA20` / `MA60` / `MA200` 占比；
     - 核心主题 ETF 热度表（从本地 `stock_bar` 精选代表性行业/风格 ETF：沪深300、科创50、创业板、中证红利、半导体、消费、医药、新能源、券商、军工、黄金、国债、恒生科技、纳指100，展示 1D/5D/20D 涨跌与相对 MA20 位置）。
  2. 前端在「今日市场」或「历史走势」新增紧凑型「市场赚钱效应与主题 ETF 热度」面板，点击任意主题 ETF 直达 `Quote.tsx` 看盘。
- **验收标准**：
  - 后端单测验证 DuckDB 聚合统计准确性与零外网调用；前端构建通过。
- **验证记录**：独立 DuckDB 样本覆盖各交易板涨跌停、除权、停牌、均线分母和 ETF 收益。Chrome 在 1480px 和 390px 下验证了面板及沪深300ETF看盘跳转。

---

### Batch B：回测、组合与模拟盘深度打通

#### T5.4 自定义策略支持全宽基与海外指数回测 + 交易明细联动看盘
- **建议 Commit**：`feat(backtest,ui): support all CN/global indices in custom backtest and trade-to-chart jump`
- **背景与价值**：目前单标的可视化策略的 `index` 类型被硬锁在 `000300`，而 `index_bar` 表已经持久化了 8 大 A 股宽基与 7 大海外/宏观指数（`SPX`、`NDX`、`HSTECH`、`GOLD` 等）。
- **实施方案**：
  1. 扩展 `internal/job/custom_strategy.go`：`kind == "index"` 支持 `000300` 及 `CN_INDICES` 全量宽基，同时支持 `global:SPX`、`global:NDX`、`global:HSTECH`、`global:GOLD`（优先读取 DuckDB `index_bar`，缺失时自动按需补拉）。
  2. 为 `CustomSpec` 新增可选基准字段 `benchmark`（默认自身买入持有，可选 `000300` 或指定宽基），精准评估个股/行业 ETF 策略是否跑赢大盘。
  3. 在 `CustomStrategy.tsx` 回测结果的「交易明细表」每行增加「定位 K 线」按钮，点击跳转至 `#/quote?kind=...&code=...&date=...` 并在 K 线图高亮标出该笔买卖区间。
- **验收标准**：
  - 单测验证非 `000300` 宽基（如 `399006`、`global:NDX`）正常完成自定义回测；前端标的选择器支持快速切换全部内置指数。
- **验证记录**：本地测试覆盖创业板指、纳斯达克100、基准异日对齐与缺失行情回填。Chrome 验证了全部 15 个可选指数、独立基准和交易区间跳转，并检查了两种渲染器中的买卖点和区间高亮。

---

#### T5.5 模拟盘策略自动跟随（提案审批 / 自动模拟）与持仓收益归因
- **建议 Commit**：`feat(sim,ui): add strategy auto-follow (proposal/auto_sim) and per-holding P&L attribution`
- **背景与价值**：用户绑定好满意的策略后，希望模拟盘能每天自动跟踪验证（而不是天天手动点预览），并看清每只持仓分别贡献了多少盈亏、胜率与换手成本。
- **实施方案**：
  1. **数据模型扩展（SQLite 增量迁移）**：
     - `sim_account` 新增：`follow_strategy_id INTEGER DEFAULT 0`、`follow_mode TEXT DEFAULT 'off'`（`off` | `proposal` 每日生成待确认调仓提案 | `auto_sim` 每日自动提交模拟委托，**绝不触发实盘**）。
     - 新增 `sim_proposal` 表存储待确认调仓提案（`id, account_id, strategy_id, signal_date, plan_json, status, created_at, resolved_at`）。
  2. **每日同步联动（`internal/job/sim.go`）**：
     - 每日收盘同步完成且模拟盘撮合结束后，对启用跟随的模拟账户计算 `PlanFromStrategy`：
       - `proposal` 模式：落库 `sim_proposal`（按 `(account_id, strategy_id, signal_date)` 去重）并可选推送提醒，用户在 `Sim.tsx` 一键审批提交（复用核心风控与原子事务）；
       - `auto_sim` 模式：直接走核心 `PlaceSimOrders`（强制经过全部 `sim.Checkers` 风控校验，违规则拒绝并记审计日志，不可绕过）。
  3. **持仓归因接口（`GET /api/sim/accounts/{id}/attribution`）**：
     - 基于历史成交委托计算分标的：已实现盈亏、浮动盈亏、累计佣金/印花税、胜率、平均持有天数、收益贡献占比；在 `Sim.tsx` 展示归因表格与收益贡献柱状图。
- **验收标准**：
  - 单测覆盖：`proposal` 去重、并发审批不重复下单、`auto_sim` 触发风控限额时严格拦截、分标的归因与账户总权益对账一致。
- **验证记录**：竞态测试覆盖 8 个并发审批请求、自动模拟单笔限额拦截与审计，归因样本覆盖拆股、部分卖出和已清仓 ETF。Chrome 使用合成账户验证审批、自动模拟二次确认和归因展示。

---

#### T5.6 走步前向检验（Walk-Forward）与蒙特卡洛回撤压力测试
- **建议 Commit**：`feat(backtest,ui): add rolling walk-forward validation and Monte Carlo drawdown stress test`
- **背景与价值**：单一固定 `split` 分界日容易受特定年份行情误导；纯 Go 数学即可为自定义策略与轮动策略补上机构级防过拟合检验。
- **实施方案**：
  1. 在 `internal/backtest/diagnostics.go` 实现两个纯函数（零外部依赖，支持 `ctx` 取消）：
     - **滚动走步检验（`RunWalkForward`）**：按窗口（例如训练 2 年 / 测试 1 年，步长 1 年）滚动切分历史区间，在每个训练窗内用指定 1 个扫描参数择优，在紧随其后的样本外测试窗独立评估并拼接出「纯样本外走步净值曲线」与每窗胜率/超额收益。
     - **蒙特卡洛交易重抽样（`RunMonteCarlo`）**：基于策略真实交易收益序列执行固定种子（可复现）500–1000 次 Bootstrap 重抽样，输出终值收益分布（P5 / P25 / P50 / P75 / P95）、最大回撤 P95 极端风险值与亏损概率。
  2. 新增 `POST /api/backtest/custom/diagnostics` 接口，并在 `StrategyDiagnostics.tsx` 以简洁卡片与分位条形图展示。
- **验收标准**：
  - 单元测试验证走步窗严格无未来函数泄漏（训练窗结束日严格早于测试窗起始日）、蒙特卡洛固定种子结果确定且耗时代价 < 200ms。
- **验证记录**：单测逐窗核对择参调用顺序和实际样本外复利，固定种子 1,000 × 300 笔重抽样单次约 1.7 ms。HTTP 与 Chrome 均验证了单标的和轮动入口。

---

### Batch C：平台自愈、资产备份与长期门禁

#### T5.7 全域数据健康总览与后台自动保鲜（财报周检 + 指数预热）
- **建议 Commit**：`feat(job,ui): add unified data freshness matrix and scheduled fundamental/index warm-up`
- **背景与价值**：目前财报与分红同步只能手动触发，8 大指数与海外指数也是首次打开页面才懒加载，体验割裂。
- **实施方案**：
  1. 在 `internal/job/scheduler.go` 增加可配置轻量化例行任务：
     - 交易日收盘同步完成后，后台低速预热 8 大 A 股宽基 `index_bar`（遵守限速，不阻塞主任务）与刷新估值雷达缓存，保证次日或晚间打开首页/历史页 < 100ms 秒开；
     - 每周末（可配置开关，默认开启）自动检查并增量同步最近 2 个报告期财报与现金分红。
  2. 新增 `GET /api/data/freshness` 统一汇总 6 大数据域（大盘核心指标、全市场个股日线、财报与分红、8 大宽基指数、海外/宏观指数、加密行情）的最新日期、覆盖率与状态，在 `DataPage.tsx` 顶部以紧凑健康矩阵卡片呈现并支持一键补齐缺口。
- **验收标准**：
  - 单测验证调度防重入、预热失败不影响核心同步状态；前端 `DataPage.tsx` 正常展示 6 域状态。
- **验证记录**：周检默认在北京时间周六或周日 10:00 后运行，成功周次持久化。竞态测试验证周检和预热防重入、预热失败不改核心同步结果。Chrome 使用合成数据验证六域、开关与一键补齐。本地未用生产库测量页面延迟。

---

#### T5.8 用户投研工作区 JSON 一键备份与选择性恢复（不含密钥）
- **建议 Commit**：`feat(web,ui): add sanitized workspace export and merge-restore for strategies, watchlists & notes`
- **背景与价值**：用户沉淀的自定义策略、轮动策略、风格参数集、组合、自选股、选股预设、盯盘告警、研究笔记价值极高，需要轻量化跨设备迁移与防误删备份能力。
- **实施方案**：
  1. 新增 `GET /api/workspace/export`（返回带版本号 `schemaVersion: 1` 的 JSON 下载文件）与 `POST /api/workspace/import`（支持 `mode: "merge" | "preview"`，先预览新增/跳过数量，二次确认再导入）。
  2. **严格脱敏安全红线**：导出包**绝对不包含**管理员密码哈希、登录会话、通知渠道 Webhook/Secret、代理密码、外部插件可执行命令路径或任何 `MT_RESEARCH_AI_API_KEY`。
  3. 在 `Settings.tsx` / `ConfigPanel.tsx` 增加「导出投研工作区」与「导入恢复」入口。
- **验收标准**：
  - 单测验证导出 JSON 不包含任何 secret/password/webhook/command 字段；重复导入幂等且不破坏现有数据；非法超大 JSON（> 5MB）返回 400。
- **验证记录**：源、目标独立库验证八类资产、组合笔记 ID 重映射及原时间保留、同包重复合并、已有生效参数保留。已知长度和流式超限请求均返回 400。Chrome 验证了 JSON 下载、仅恢复笔记、预览与二次确认。导入请求包含 `mode`、`workspace`、可选 `selection`，合并时提交预览返回的 `confirm`。

---

#### T5.9 盘后投研简报历史归档与每日自动推送
- **建议 Commit**：`feat(ai,job): persist daily research briefs as journal history and support post-sync push`
- **背景与价值**：`T4.2` 已落地按需生成简报，但刷新页面即丢失，也无法每天盘后自动推送到手机。
- **实施方案**：
  1. SQLite 新增 `research_brief(trade_date TEXT PRIMARY KEY, sections_json TEXT NOT NULL, narrative TEXT NOT NULL DEFAULT '', model_used INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL)`。
  2. 新增 `GET /api/ai/research-briefs?limit=30` 读取历史简报归档；`POST /api/ai/research-brief` 生成后默认持久化当日记录。
  3. 在配置项增加可选开关 `notify.daily_brief`（默认关闭），开启后每日收盘同步完成自动生成本地规则简报（若用户同时开启模型润色则调用已配置模型，失败自动降级纯规则版）并推送至已启用通知渠道。
  4. `ResearchBrief.tsx` 增加历史日期切换下拉框，方便按日期翻阅复盘日志。
- **验收标准**：
  - 单测验证持久化覆盖、历史列表倒序查询、模型失败自动降级纯规则推送。
- **验证记录**：简报按交易日覆盖，历史倒序。定时生成在策略信号持久化后执行，按交易日和渠道记录已送达。假模型与假渠道验证规则降级、只重试失败渠道和默认关闭。Chrome 验证历史切换、刷新读取归档及两个推送设置。阶段五可执行任务通过全量竞态门禁。

---

#### T5.10（延续门禁）`T4.1` Polymarket 14 天样本外实证验收
- **时间节点**：待固定采样窗口 `[2026-12-01 10:30, 2026-12-15 10:30)` 结束并释放库锁后执行（完整验收命令见 [docs/next-phase-plan.md](next-phase-plan.md#L236-L244)）。
- **Go / No-Go 放权门禁**：
  1. `pmeval -coverage` 确认盘口与现货覆盖连续、无长缺口；
  2. `pmeval -mode maker` 与 `-mode taker` 均检验时间聚类正收益占比、按日收益集中度与扣费后净期望；
  3. **仅当样本外确认稳定正期望且用户明确授权后**，才启动海外小额实盘 Broker 插件接入；否则继续优化概率/盘口模型或保持影子/模拟模式。

---

## 第三部分：执行进度追踪表（供 Codex 逐项勾选）

### 返修阶段（Review Fixes · 优先清零）
- [x] `R1` 修复外部策略插件 `000300` `Low=0` 畸变 + `strategy_sim.go` 显式校验 `000300`
- [x] `R2` 选股页财报同步改用季末下拉框 + 东财分页空数据防死循环
- [x] `R3` 放宽沪深300 PE 备用源成分数量校验 + 消除估值雷达双重限速与长锁
- [x] `R4` 增强 AI 策略草稿 Markdown 围栏剥离与 JSON 容错解析
- [x] `R5` 修复 `StrategyDiagnostics` 扫描轴失效残留 & `CustomStrategy` 插件卡三列错行
- [x] `R6` 返修收口全量门禁通过（`gofmt`、`go vet`、`go test -race -count=1 ./...`、`npm run build`、`go build ./...`），本地 `mt.exe` 已用 `CGO_ENABLED=1` 重编。

### 阶段五：实战化、专业化与平台自愈
- **Batch A（看盘与告警实战）**
  - [x] `T5.1` 多条件价格 / 估值 / 指标盯盘告警引擎（WS/SSE + 推送）
  - [x] `T5.2` K 线看盘技术副图与主图叠加（BOLL / MACD / RSI / KDJ + 相对强弱）
  - [x] `T5.3` 纯本地市场广度详情与核心主题 ETF 热度面板
- **Batch B（回测与模拟盘深度闭环）**
  - [x] `T5.4` 自定义策略支持全宽基与海外指数回测 + 交易明细定位 K 线
  - [x] `T5.5` 模拟盘策略自动跟随（提案审批 / 自动模拟）与分标的收益归因
  - [x] `T5.6` 滚动走步前向检验（Walk-Forward）与蒙特卡洛回撤压力测试
- **Batch C（平台自愈与资产备份）**
  - [x] `T5.7` 全域数据健康矩阵与定时自动保鲜（指数预热 + 财报周检）
  - [x] `T5.8` 用户投研工作区脱敏 JSON 一键备份与选择性恢复
  - [x] `T5.9` 盘后投研简报历史归档与每日自动推送
  - [ ] `T5.10`（延续 `T4.1`）Polymarket 14 天样本窗到期验收与放权决策

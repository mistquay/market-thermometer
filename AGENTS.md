# AGENTS.md — Market Thermometer（脉图投研）工程与协作规范

> 本文件面向所有接手本仓库的编码 Agent（Codex、Claude Code、Antigravity 等）。动手改代码前请先通读本文件以及 `docs/phase10-plan.md`。

---

## 1. 项目概览与必读文档

`market-thermometer` 是一个 **Go + React/TypeScript/Vite** 的本地量化投研终端（A 股大盘温度计、全市场选股与分钟线看盘、20 因子可视化自定义策略与多 ETF 轮动回测、基本面与跨市场对比、加密 WebSocket/SSE 实时行情、Polymarket 预测市场分析与模拟交易、AI 盘后简报与自然语言建策略、Web AI 投研副驾与 `mt mcp` 只读工具服务端）。

### 必读文档（按顺序）

1. `docs/phase10-plan.md`：**阶段十完成记录（2026-12-06 收口）**——a-stock-data 精华源吸收、Web AI 投研副驾与 MCP 底座（`P10-A1`–`P10-D2`）：深交所日历、通达信盘后包、财联社电报、巨潮公告、事件日历、研报 / 互动问答 / 龙虎榜 / 宏观、本地 CYQ；AI 配置入库与密钥脱敏、多轮 Tool Calling 引擎与 11 个只读工具、`#/ai` 副驾与四大场景、`mt mcp`；端到端实测与已知边界。快速上手见 `docs/handoff.md` 末节「阶段十快速上手手册」。
2. `docs/phase9-plan.md`：阶段九完成记录（2026-12-06 收口）——定盘加固、交互收敛与投研闭环（`P9-A1`–`P9-D2`）：量化口径修复、DuckDB 批量写入、SSE 单连接总线、A 股模拟盘风控、通达信板块选股、多因子截面回测、安全与插件池加固；生产升级与 T4.1 重启手册见 `docs/handoff.md`「阶段九生产升级与 T4.1 重启操作手册」。
3. `docs/phase8-plan.md`：阶段八完成记录（2026-12-04 收口）——数据源扩展：实时新闻采集与分析（`N1`–`N8`）、加密多交易所与永续合约（`S4`、`X1`–`X4`）、通达信能力深挖（`T1`–`T3`），含「阶段八生产验证清单」。
4. `docs/phase7-plan.md`：阶段七完成记录（2026-12-03 收口）——审查修复（安全、量化口径、竞态）、真实数据闭环、工程与交互地基、投研进阶（`A1`–`A12`、`Q1`–`Q21`、`B1`–`B9`、`C1`–`C8`、`D1`–`D8`），含「真实数据副本验证规范」与分批审核节奏。
5. `docs/phase6-plan.md`：阶段六完成记录（2026-12-01）——包含 P0 核心缺陷根治（多源序列合并、首页 5 秒极速优先同步、ERP 独立曲线与估值解耦、K 线看盘开屏即用、回测排版与图例重叠修复）、UI 重塑与高级投研功能长周期规划（`T6.1`–`T6.18`）。
6. `docs/phase5-plan.md`：阶段五（`R1`–`R6`、`T5.1`–`T5.9`）完成记录与 `T5.10`（延续 `T4.1`）门禁说明。
7. `docs/next-phase-plan.md`：阶段一～四完成记录与 `T4.1` Polymarket 14 天采样窗口验收明细。
8. `docs/roadmap.md`：平台整体演进历史、核心与插件边界、交易安全红线。
9. `docs/design.md`：温度计打分模型、数据源实测结论、回测基线结论。
10. `docs/plugin-protocol.md`：外部子进程插件 JSON-RPC 2.0 协议规范。
11. `docs/handoff.md`：历史踩坑记录、实盘/本地验证清单。

### 当前架构基线（2026-12-01）

- **三库冷热分层**：
  - `data/mt.db`（SQLite）：元数据、配置（`app_config`）、参数集、自定义/轮动策略与监控信号、模拟盘、笔记、审计日志、Polymarket 元数据。
  - `data/market.duckdb`（DuckDB，需 `CGO_ENABLED=1`）：全市场 A 股/ETF 日线（`stock_bar`、`stock_daily_ext`）、宽基与海外指数日线（`index_bar`）、财报与分红（`stock_fundamental`、`stock_cash_dividend`）、加密 K 线（`crypto_kline`）、历史选股截面。
  - `data/tick.duckdb`（DuckDB）：Polymarket 高频盘口与现货快照（`pm_book`、`pm_book_token`、`pm_spot`）。
- **外部子进程插件**：`internal/plugin/ext`（已支持 `PoolSize` 并发进程池与 `strategy.run`），实际可执行插件位于 `data/plugins/`（由 `installed_plugin` 表管理）。
- **实时推流底座**：`job.LiveQuoteHub`（OKX/Binance WS + A 股按需聚合）经 `GET /api/stream?topics=...` 推送至前端 `useLiveStream`。
- **前端构建产物**：`web/` 通过 `npm run build` 输出至 `internal/webui/dist/` 并由 Go `embed` 打入单一二进制 `mt.exe`。

---

## 2. Git 分段提交规范（强制执行）

> **核心原则：后续所有改动必须严格按「功能边界」或「独立任务」分段提交，禁止把多个不相关功能或跨任务改动攒成一个大提交。**

1. **一任务 / 一功能边界一提交**：
   - 每完成一个独立子任务（例如：修复一个 P0 缺陷、新增一个后端接口、完成一个前端交互模块、补齐一组测试或文档），在进入下一个独立任务前**立即验证并本地提交**。
   - **每个提交都必须能独立编译通过**（`go build ./...` 与前端 `npm run build` 均不报错），且不能遗留半成品死代码。
   - 若同时涉及后端接口与前端页面，建议按分层或紧耦合边界拆分：
     - 独立领域/存储层提交 → HTTP API 层提交 → 前端 UI 提交；
     - 或单个小功能前后端合并为 1 个干净的功能提交。
2. **提交信息格式（Conventional Commits）**：
   - 格式：`<type>(<scope>): <concise summary>`
   - 常用 `type`：`feat`、`fix`、`refactor`、`perf`、`test`、`docs`、`chore`、`style`、`ci`。
   - 示例：
     - `perf(plugin): multiplex ext.Process RPC calls to remove global serialization`
     - `fix(radar): avoid caching 403 error responses and add fallback persistence`
     - `feat(stream): add LiveQuoteHub with exchange WebSocket and SSE fan-out`
3. **提交前必跑检查门禁**：
   - Go 改动：
     - `gofmt -l ./cmd ./internal`（输出必须为空）
     - `go vet ./...`
     - `go test -count=1 ./...`（至少跑通所有受影响包；阶段收口前必须跑全量）
   - 前端改动（`web/`）：
     - `cd web && npm run build`（含 `tsc -b && vite build`）
     - `cd web && npm test`
     - `cd web && npm run lint`（React Hooks `rules-of-hooks` 必须无 error，`exhaustive-deps` 为 warning）
   - 若用户需要直接运行最新二进制：先停掉正在运行的 `mt.exe`，再执行 `go build -o mt.exe ./cmd/mt`。
4. **禁止擅自推送远端**：
   - 除非用户明确要求，**严禁执行 `git push`**、**严禁强推（`--force`）** 或重写已推送历史。
   - 不要把 `data/`、`config.yaml`、`mt.exe` 等运行期/本地产物加入 Git 跟踪。

---

## 3. 工程与安全红线

- **交流语言与风格**：全程中文沟通；遵守 KISS、渐进式推进、先验证再扩展。
- **免费数据源优先**：优先使用免费公开数据源与本地计算；引入付费接口或新增重量级第三方依赖前先征得用户同意。
- **核心与插件边界**：除核心存储/宿主/调度/Web 外壳/审计/风控外，数据源、因子、通知、交易通道优先插件化。
- **严禁运行闭源 `stockdb`**：绝不替用户启动 `stockdb` 的 exe/pyd；对 `stockdb` 严禁发 `k1=*` 全市场查询。
- **严禁破坏用户本地库与口令**：
  - 开发调试/自测请使用独立临时库和端口（例如 `mt-dev.exe serve -schedule=false -news=off -db data/scratch/dev.db -listen 127.0.0.1:8091`），不要同时启动两个进程写入 `data/mt.db` / `data/*.duckdb`。需要验证新闻链路时显式使用 `-news=on`。需要真实数据验收时，复制 `data/mt.db` 与 `data/market.duckdb` 到 `data/scratch/<任务>/`，并先在副本中禁用 `notify_channel` 与 `price_alert`（见 `docs/phase7-plan.md` §0.3）。
  - 严禁结束 `mt-t41.exe` 或改动 `data/scratch/t41-shadow-*/`（`T4.1` Polymarket 长期采样；`t41-shadow-20261130` 已于 12-04 21:36 停止、留档勿改，用户按 `docs/handoff.md` 重启的新目录同样不得改动）；只结束自己启动的 `mt-dev.exe`。
  - 严禁改动生产库中的管理员口令哈希；不要在日志、API 响应或文档中泄露 webhook / secret / token。
- **交易安全红线**：所有下单/模拟撮合必须经过核心风控校验（不可被插件绕过）；未经用户明确授权不得开启实盘自动下单。

---

## 4. 已知坑位速查（避免重踩）

1. **DuckDB 需要 CGO**：Windows/Linux 构建 `mt` 时须保持 `CGO_ENABLED=1`。
2. **`pm_market` 表历史兼容性**：生产库 `data/mt.db` 中 `pm_market` 为 `WITHOUT ROWID`，**严禁**在查询中引用 `rowid`（如 `ORDER BY rowid`）。
3. **中证官网 `csindex` 接口特性**：
   - `index-perf` 的 `endDate` 对部分指数按左闭右开截断，请求时必须传 `to + 1 天` 并在本地按 `to` 裁剪；
   - 高频并发易触发 HTTP 403，必须经由 `datasource.PaceCSIndex` 限速 + 本地缓存，绝不可把 403 错误响应写入长周期缓存。
4. **东财与腾讯接口限流**：
   - 东财 `push2his`（K 线）容易封 IP，已配置 10 分钟冷却短路，核心指标不依赖它；
   - 腾讯 `fqkline` 批量高频易触发 WAF 501，且其“后复权”口径不一致（不要用后复权）。
5. **`stock_daily_ext` 历史脏数据**：约 625 行历史 `stockdb` 数据存在 `high < close` 或 `low > close`，因子/回测读取高低价时必须做防御性修正（`high = max(high, open, close)`, `low = min(low, open, close)`），并在阶段一执行一次性清洗。
6. **文档同步**：每完成当前阶段计划（`docs/phase10-plan.md`，及历史门禁项 `docs/phase7-plan.md` / `docs/phase6-plan.md` / `docs/phase5-plan.md` / `docs/next-phase-plan.md`）中的任务项，顺手勾选状态并在阶段完成时同步更新 `docs/roadmap.md`。

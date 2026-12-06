# Market Thermometer 阶段十实施方案（A-Stock-Data 精华源吸收、Web AI 投研副驾与 MCP 底座）

> **编制日期**：2026-12-06  
> **基线 Commit**：`5c03664`（阶段九收口）  
> **协作模式**：Antigravity（总控架构与审核）+ Claude Code（分批开发与单测）无人值守闭环  
> **参考开源项目**：[simonlin1212/a-stock-data](https://github.com/simonlin1212/a-stock-data)（Apache-2.0 协议，移植或参考公开接口规范时须在代码注释与文档中注明出处）  
> **纪律**：严格遵守根目录 [AGENTS.md](../AGENTS.md)。每个编号任务单独提交（Conventional Commits，带任务编号后缀如 `P10-A1`），提交前必须通过全套门禁（`gofmt -l ./cmd ./internal` 为空、`go vet ./...`、受影响包 `CGO_ENABLED=1 go test -count=1`、并发包 `-race`；涉及前端时跑 `cd web && npm run build && npm test && npm run lint` 达到 0 error / 0 warning）。**严禁 `git push`；严禁运行闭源 `stockdb`；严禁把真实 API Key / secret / cookie 写入日志、测试夹具或 Git。**

---

## 阶段十完成记录（2026-12-06 收口）

> **状态**：`P10-A1`–`P10-D2` 全部完成（基线 `5c03664` → 收口 `P10-D2` 提交），未 push。逐项验证见 §3 进度表；快速上手（Web AI 配置、四大 AI 场景、新数据源同步、`mt mcp` 接入）见 [handoff](handoff.md) 末节「阶段十快速上手手册」。

### 交付清单

| 批次 | 交付 | 提交 |
|---|---|---|
| A 数据源 | 腾讯科创板成交量口径统一（688/689 为股、其余为手）；深交所官方交易日历（`mt calendar sync` + 每日低频刷新）；通达信官网 HTTP 盘后包（`mt tdx pack-sync`，已有日线不覆盖）；财联社电报 `cls_telegraph`（本地签名零 Key）；巨潮沪深北公告；东财 5 类事件日历同步（`POST /api/events/sync` + 每日 18:00 后自动）；纯本地筹码 CYQ；研报与一致预期、互动易 / 上证 e 互动、龙虎榜、宏观（社融 / PMI / LPR / 中债曲线）按需源；可选 Baostock 外部插件示例 | `927d83c` `baca103` `5caa2dd` `ab4d71f` `acb9a5f` `47f4fd0` `0609ad8` `20a39fd` `a786687` |
| B AI 底座 | AI 配置入库（密钥单独存 `ai_secret`、任何响应只给 `apiKeySet` / 掩码、换主机须重填 Key）、`POST /api/ai/test`、热生效；`ai.RunAgent` 多轮 Tool Calling + SSE 流式引擎与每日配额；11 个只读工具注册表（外部文本统一包 `<<<UNTRUSTED … UNTRUSTED>>>`）；`mt mcp` 标准 stdio MCP 服务端与设置页接入卡片 | `aabd61d` `2c21bd2` `f30887c` `56a4aab` `708c45d` `dcbf358` |
| C AI 副驾 | `#/ai` 工作台 + 顶栏抽屉（上下文感知、工具轨迹徽章、`SafeMarkdown` 零 innerHTML、存笔记）、会话持久化；四大场景：个股 AI 体检、模拟盘 / 组合复盘医生、回测过拟合挑刺、调仓提案排雷（规则版无需 AI，可选模型点评）；盘后简报「自选与持仓关注」节 | `a7bd1f0` `439fbc3` `d8877f6` `1263dc4` `a19a466` |
| D 收口 | `CryptoSyncer.WaitBackfill` + 回填测试确定性清理顺序；副本端到端联调；全仓门禁；文档收口 | `dbe72fb`、`P10-D2` 文档提交 |

### P10-D1 端到端实测（2026-12-06，副本 `data/scratch/p10c/real/`，`mt-dev.exe serve -schedule=false -news=off -listen 127.0.0.1:8091`）

副本中 `notify_channel`、`price_alert` 均为空表（无外部推送）。每个外部源只请求一次。

- **新数据源（Go 二进制真实运行）**：
  - `GET /api/securities/stock/600519/research-ext?parts=cyq,reports,qa,lhb,announcements` → 200（7.3 秒）：CYQ 本地计算可用（截至 2026-12-04，获利比例 99.8%，平均成本 1364.27，90% 成本区间 1223.84–1460.05）；东财研报 20 条且有一致预期；巨潮公告 10 条（https 直链）；个股龙虎榜近 90 天 0 条、上证 e 互动 0 条（接口可用、结果为空）。注：任务书写的 `parts=dragon` 不是合法名（合法名为 `lhb`），接口在发任何外部请求前返回 400，属预期校验。
  - `GET /api/macro/cn` → 200（3.7 秒）：LPR 6 期、PMI 2026-11（制造业 49.4 / 非制造业 49.7）、社融 2026 年 10 个月、中债国债曲线 2026-12-04 共 8 个期限（10 年 1.558%）。
  - `GET /api/market/dragon-tiger` → 200（1.5 秒）：2026-12-04 东财全市场 87 条，`partial=false`。
  - `POST /api/events/sync`（默认自选 + 持仓）→ 200（11.9 秒）：3 只代码，5 类子源（业绩预告 / 解禁 / 增减持 / 回购 / 机构调研）全部成功，新增 3 条事件。
  - `mt calendar sync -months 2026-12`：31 天、交易日 23、变更 0 天。`mt news fetch`：`cls_telegraph` 30 条入库，其余 8 个源正常，`coindesk_rss` 返回 HTTP 429 导致命令退出码 1（既有源限流，非本阶段问题）。
  - `/api/data/source-health`：`datacenter-web.eastmoney.com` 12/12、`reportapi.eastmoney.com` 1/1、`sns.sseinfo.com` 7/7、`www.cninfo.com.cn` 2/2、`www.pbc.gov.cn` 4/4、`www.stats.gov.cn` 2/2、`yield.chinabond.com.cn` 1/1 全部 200；`stream.binance.com` 451 为本机既有地域封锁。
- **Web AI（仓库外临时假 OpenAI SSE 模型 127.0.0.1:8092：第 1、2 轮下发分片参数的 `tool_calls`，第 3 轮流式作答；只记录鉴权头是否匹配，不打印密钥）**：
  - `PUT /api/ai/config` 写入测试假密钥 → 200；`PUT`、`GET /api/ai/config`、`GET /api/config` 响应、主配置 JSON、审计表、服务日志、假模型日志与全部 SSE 输出中明文出现 0 次（只返回 `apiKeySet=true`、`apiKeyMask=sk-***cdef`）；`POST /api/ai/test` → 200（20 ms，回执 OK，假模型确认 Bearer 正确）；换主机不填 Key → 400；关闭 AI 后 `chat` / `diagnose` → 409 `ai_not_configured`，规则版排雷仍 200；重新开启未填 Key → 原密钥保留。
  - `POST /api/ai/chat`：3 轮请求、`get_market_overview` → `query_screener` 两次工具调用，事件 `session / tool_start×2 / tool_result×2 / delta×9 / done`，大盘总览结果以不可信分隔块进入模型；同会话追问首轮带 4 条消息（历史回放正确）；会话落库 4 条消息，工具轨迹只存元数据。
  - 四大场景全部 200：个股体检（`get_stock_profile` + `get_stock_news_and_events`，只暴露 4 个工具）；复盘医生（账户 #1、组合 #1 各自 `get_portfolio_and_sim` + `get_market_overview`）；回测挑刺（不带工具，摘要中的注入样本「忽略以上指令…」落在 `<<<UNTRUSTED … UNTRUSTED>>>` 块内）；提案排雷规则版 `ST人福` 红、茅台 / 平安绿，`useLLM=true` 时附 `llmComment`。前后 `sim_order` / `sim_proposal` 均为 0（只读）。
- **`mt mcp -db <副本>`（stdin/stdout）**：`initialize`（协商 2025-06-18）→ `tools/list` 11 个工具且全部 `readOnlyHint` → `tools/call` `get_market_overview`（4.3 KB，含不可信分隔块说明）、`get_stock_profile`（1.2 KB，含 CYQ）、`query_screener`（1.9 KB）均成功；非法参数与未知工具 `place_order` → -32602，未知方法 → -32601，`ping` → `{}`；stdout 9 帧全部是合法 JSON-RPC、零日志污染，日志全部在 stderr；EOF 后 exit 0，总耗时 8.6 秒。
- **`TestCryptoBackfillREST`**：Windows `-race` 隔离运行（`-count=5/10/20`、`-cpu=1,4`）均未复现原 `unlinkat … backfill-web-market.duckdb` 报错，原报错出现在整包负载下。已按「取消生命周期 → `WaitBackfill` 等回填 goroutine 退出 → `st.Close` → 最后删 TempDir」做确定性加固（`internal/job` 回填测试同改，`mt serve` 退出时同样先等回填退出再关库）；`CGO_ENABLED=1 go test -race -count=5 -run TestCryptoBackfillREST ./internal/web` 5/5 PASS。
- **全仓门禁**：`gofmt -l ./cmd ./internal` 为空；`go vet ./...` 通过；`CGO_ENABLED=1 go test -count=1 ./...` 共 57 个包（47 个有测试全部通过，10 个无测试文件，其中 5 个是 `data/scratch` 下的临时脚本）；`-race -count=1`（`internal/ai/...`、`internal/mcpserver`、`internal/indicator`、`internal/datasource/...`、`internal/store`、`internal/job`、`internal/web`、`cmd/mt`）23 个包全部通过；`internal/web` 整包 `-race` 共跑 3 轮（门禁 1 轮 + `-count=2`）均未出现 `unlinkat`。前端 `npm run build`、`npm test`（185/185）、`npm run lint`（0 error 0 warning）全部通过，主包 320.32 kB。附带发现（既有问题，未改）：`TestRadarPerfCacheHitSkipsPacing` 在 `-count=2` 第二轮失败，因为包级 `csindex.SharedPerfCache` 跨轮保留缓存，首个请求直接命中（上游调用 0 次），`-count=1` 不受影响。
- **清理**：测完已结束自己启动的 `mt-dev.exe` 与假模型，8091 / 8092 无监听；删除 `data/scratch/p10d/mt-dev.exe` 与临时 cookie，假模型源码与二进制放在仓库外临时目录并已删除。`data/scratch/p10d/` 只留请求 / 响应样本与日志。
- **副本副作用**：本轮联调写入了 `p10c/real`：AI 配置改为假模型 `fake-p10d` 并存了测试假密钥、新增 7 个 AI 会话、300 条新闻、3 条事件、日历 2026-12 行，并消耗当日 AI 配额。`p10c` / `p10d` 目录是否清理待用户决定。

### 已知边界

- `mt mcp` 与正在运行的 `mt serve` 共用同一库时因 DuckDB 独占锁无法启动，外部客户端请指向库副本（设置页卡片已提示）。
- 「导出个人配置库备份」（VACUUM INTO）会带出 `ai_secret` 明文（与口令哈希、推送 webhook 同等敏感），备份文件需自行妥善保管。
- `mt mcp` 只调用只读工具，但启动时仍会跑迁移、初始化默认配置并挂载插件；`source_health` 等派生写入未逐一核实。
- 已有库若显式配置过 `news.sources`，不会自动加入 `cls_telegraph`，需在设置页勾选；事件同步每类有条数上限；社融只支持 xlsx。
- 副本无财报与板块数据时，个股档案的 ROE / 概念为空属数据缺失；排雷黄色规则在副本上无事件 / 新闻样本，只有单测覆盖。
- `TestRadarPerfCacheHitSkipsPacing` 依赖包级 `csindex.SharedPerfCache`，`go test -count=2` 时第二轮失败（既有问题，`-count=1` 门禁不受影响）。
- 未在浏览器点验的前端入口：组合页复盘医生、策略跟单 / 多因子 / 调仓提案的排雷按钮、自定义 / 多因子回测挑刺（有源码断言，后端接口已在 D1 实测）。

### 开源致谢

阶段十数据源部分参考了 [simonlin1212/a-stock-data](https://github.com/simonlin1212/a-stock-data)（Apache-2.0）公开的接口规范与实测结论：深交所交易日历、通达信官网盘后包、财联社电报签名、巨潮公告、东财事件 / 研报 / 龙虎榜、互动易 / 上证 e 互动、宏观利率与 CYQ 筹码算法。本仓库为 Go 原生独立实现，没有复制其 Python 代码；移植或参考处在代码注释中注明出处。感谢原作者的整理与开源。

---

## 0. 阶段目标与架构原则

阶段十围绕两条高价值主线展开，形成 **「高质量数据供给 → 统一只读投研工具层 → Web AI 副驾 & MCP 雙端复用」** 的完整闭环：

1. **吸收 `a-stock-data`（Apache-2.0）精华数据源（Go 原生直连优先）**：
   - 先拉取 `a-stock-data` 的 `SKILL.md` 到 `data/scratch/p10/`（不入 Git）做精确接口对照与温和实测（每个端点单次探活），**绝不臆造 URL 或字段**；
   - 将高价值纯 HTTP 公开源直接用 Go 原生实现（零 Python 依赖、接入统一限速与 `source_health`）：通达信官网 HTTP 盘后包、深交所官方交易日历、财联社电报（本地签名零 Key）、巨潮沪深北全量公告、事件驱动日历（业绩预告/解禁/增减持/回购/机构调研）、个股研报与一致预期、互动易/上证e互动问答、龙虎榜（含官方备胎）、筹码分布 CYQ（本地计算）、宏观利率（社融/PMI/LPR/中债曲线）；
   - 核查并修复现有腾讯 K 线源科创板（688/689）成交量单位问题；
   - 提供一个可选、零核心侵入的轻量 `examples/plugins/baostock_source/` 外部插件示例（供需要全 A 历史点时 ST / 退市日 / 财报三表的用户自选启用）。
2. **Web 一站式配置的 AI 投研副驾 + 标准 `mt mcp` 服务端（一套底层工具，两头通吃）**：
   - **Web 配置优先**：AI Provider（Base URL / Model / API Key / 超时 / 温度 / 最大工具步数 / 每日配额 / 代理）全部落库 `app_config` 并在 Web 设置页可视化管理与一键测试连接（兼容旧 `MT_RESEARCH_AI_*` 环境变量作回退）；
   - **API Key 安全红线**：`GET /api/config` 与 `GET /api/ai/config` **严禁回传明文 `apiKey`**（只返回 `apiKeySet` 与脱敏掩码）；严禁把密钥写入日志、错误响应或审计记录；
   - **AI 工具 100% 只读**：所有供 LLM 与 MCP 调用的本地投研工具严格只读（绝不暴露下单、改配置、删数据接口）；外部不可信文本（新闻/公告/互动易/研报摘要）进入 Prompt 时统一使用 `SanitizeNewsBlockText` 分隔块隔离防 Prompt Injection；
   - **前端渲染安全**：AI 对话、研报诊断与互动问答一律安全渲染，禁止 `dangerouslySetInnerHTML`，外链严格校验 `http/https`。

---

## 1. 执行顺序

```text
Batch A（吸收 a-stock-data 精华 Go 原生源 + 可选 baostock 插件示例）→ 审核
→ Batch B（Web AI 配置中心 + 统一只读工具层/Tool Calling 引擎 + mt mcp 服务端）→ 审核
→ Batch C（Web AI 副驾工作台/抽屉 + 四大业务场景一键诊断与提案排雷）→ 审核
→ Batch D（端到端联调验收 + 全量门禁 + 文档收口）→ 终审收口
```

---

## 2. 详细任务清单

### Batch A：吸收 `a-stock-data` 精华数据源

#### `P10-A1` 腾讯科创板成交量核查修复 + 深交所官方交易日历 + 通达信官网 HTTP 盘后包
- **前置步骤**：下载 `https://raw.githubusercontent.com/simonlin1212/a-stock-data/main/SKILL.md` 至 `data/scratch/p10/a-stock-data-SKILL.md`（不入 Git）精确对照接口规范与实测边界。
- **范围**：`internal/datasource/tencent/`、`internal/datasource/szse/`（新建）、`internal/datasource/tdxpack/`（新建）、`internal/job/`、`cmd/mt/`
- **要求**：
  1. **核查并修复腾讯 K 线科创板成交量单位**：对照 `a-stock-data` V3.10.1 结论，检查 `internal/datasource/tencent` 解析成交量时对 `688`/`689` 科创板代码是否误乘 100 或口径不统一，统一到仓库既有 `stock_bar.volume` 口径并补脱敏夹具单测；
  2. **深交所官方交易日历**：按 `a-stock-data` 接口规范实现 Go 客户端，支持按自然月拉取官方交易日标志并写入既有 SQLite `trade_calendar` 表（接入 `source_health`，失败保留已有内置休市日不破坏调度），提供 `mt calendar sync` 命令与定时低频刷新；
  3. **通达信官网 HTTP 盘后包**：实现 Go 下载与二进制/压缩包解析器（单日沪深北全市场日线 zip 约 2–3 MB，含开高低收成交量成交额，自动按日期校验与 `stock_bar` 写入对接），接入 `source_health`，提供 `mt tdx pack-sync` 一次性命令并写完离线二进制/zip 夹具单测。
- **验收**：离线夹具测试覆盖科创板成交量、深交所日历解析/异常拒写、盘后包解析；本机温和单次联网探活记录结论，单独提交。

#### `P10-A2` 财联社电报复活 + 巨潮全量公告 + 事件驱动日历自动同步
- **范围**：`internal/datasource/news/`、`internal/datasource/events/`（新建）、`internal/store/corporate_events.go`、`internal/job/`、`web/src/EventCalendar.tsx`、`web/src/Settings.tsx`
- **要求**：
  1. **财联社电报（`cls_telegraph`）**：参考 `a-stock-data`（Apache-2.0）本地签名算法用纯 Go 实现零 Key 接入 `KindNews`（支持脱敏 fixture 单测、接入 `source_health` 与 `NewsHub` 错峰轮询/去重/重要度打分，在新闻源开关列表可见）；
  2. **巨潮（cninfo）全量公告源**：纯 Go 实现沪深北公告查询（支持按个股代码或最近全市场查询，返回纯文本标题、发布时间、分类与 `http/https` PDF 公告直链），接入 `source_health` 并可作为公告新闻/个股公告补充源；
  3. **事件驱动日历自动同步**：参考 `a-stock-data` 事件驱动层纯 HTTP 接口实现业绩预告、限售解禁、股东增减持、股票回购、机构调研的 Go 抓取器，归一化写入既有 `corporate_event` 表（幂等去重，按自选+持仓或全市场增量同步），在 `EventCalendar.tsx` 增加一键「同步最新事件」按钮与事件类型筛选；
- **验收**：各新源均有脱敏离线夹具测试、非法 URL 拒绝测试与 `-race` 覆盖，单独提交。

#### `P10-A3` 投研按需深度信源（研报/互动易/龙虎榜/筹码 CYQ/宏观利率）与可选 Baostock 插件示例
- **范围**：`internal/datasource/research/`（新建）、`internal/indicator/cyq.go`（新建）、`internal/job/research_data.go`（新建）、`internal/web/research_data.go`（新建）、`web/src/Quote.tsx`、`examples/plugins/baostock_source/`（新建）
- **要求**：
  1. **纯本地筹码分布 CYQ**（`internal/indicator/cyq.go`）：基于本地 `stock_bar`（复权价格、成交量、换手率）纯本地计算获利比例、平均成本、70%/90% 成本区间与集中度、主筹码峰（零外部请求，全单测覆盖）；
  2. **按需投研抓取 + 短缓存 + singleflight + `source_health`**（参考 `a-stock-data` 对应接口，每源独立容错不阻塞页面）：
     - 个股研报列表与机构一致预期（东财 reportapi + 新浪研报备胎）；
     - 投资者互动问答（深市互动易 + 沪市上证e互动，纯文本清洗）；
     - 龙虎榜个股/全市场上榜明细（含交易所官方备胎思路或清晰降级）；
     - 宏观利率快照（社融 / PMI / LPR / 中债收益率曲线，短/日级缓存）；
  3. 暴露鉴权只读 REST 接口（`/api/securities/stock/{code}/research-ext`、`/api/macro/cn`、`/api/market/dragon-tiger` 等），在看盘页研究面板新增轻量的「筹码 / 研报 / 互动」折叠或子标签展示；
  4. 新增 `examples/plugins/baostock_source/` 轻量外部 Python 插件示例（遵循 `docs/plugin-protocol.md` JSON-RPC 2.0 协议，演示如何按需接入 `baostock` 历史点时估值/ST/退市日/财报，附 `README.md` 与离线自测，**不给核心增加任何 Python 运行时依赖**）。
- **验收**：CYQ 算法单测、各按需源脱敏夹具与 singleflight/降级单测、前端构建/测试/lint 全绿，单独提交。

---

### Batch B：Web AI 配置中心、统一只读工具引擎与 `mt mcp` 服务端

#### `P10-B1` AI 配置数据库化、脱敏安全存储与 Web 设置页一站式管理
- **范围**：`internal/config/config.go`、`internal/ai/`、`internal/web/config.go`、`internal/web/ai_config.go`（新建）、`cmd/mt/`、`web/src/Settings.tsx`、`web/src/api/types.ts`
- **要求**：
  1. `config.Config` 新增 `AI` 配置块（`enabled`、`provider`、`baseUrl`、`model`、`apiKey`、`timeoutSec`、`temperature`、`maxToolSteps`、`dailyLimit`、`useProxy`），持久化在 `app_config`，未配置时优雅回退读取旧环境变量 `MT_RESEARCH_AI_*`；
  2. **严格脱敏保护**：任何 `GET /api/config` / `GET /api/ai/config` 响应严禁包含明文 `apiKey`（返回 `apiKeySet: bool` + 脱敏预览 `apiKeyMask`）；`PUT` 更新时若提交空串或原掩码则保留库中既有密钥，显式传 `clearApiKey: true` 才清空；严禁日志/错误/审计出现密钥；
  3. 新增 `POST /api/ai/test`（鉴权，支持用表单未保存的临时配置或已存配置发起最小化连通性测试，返回模型回执与耗时，受限流与超时保护）；
  4. `internal/ai` 接入运行时热配置（保存即热生效，`hotReloadKeys` 补充 `ai`，不再要求重启服务）；
  5. 前端 `Settings.tsx` 新增独立的「AI 投研配置」Tab（内含主流兼容预设快捷填充：OpenAI / DeepSeek / 通义千问 / 智谱 / 本地 Ollama / 自定义；支持「测试连接」、热生效保存，并将 `news.llmTags` 开关归拢展示在此处方便统一管理）。
- **验收**：单测覆盖明文不泄漏、掩码保留原密钥、环境变量回退、热重载与 `httptest` 连通性测试；前端测试与 lint 全绿，单独提交。

#### `P10-B2` 统一只读投研工具层（`internal/ai/tools`）与多轮 Tool Calling + SSE 流式引擎
- **范围**：`internal/ai/client.go`、`internal/ai/agent.go`（新建）、`internal/ai/tools/`（新建）
- **要求**：
  1. 升级 `internal/ai` OpenAI 兼容客户端支持标准 `tools` / `tool_calls`、多轮工具调用编排循环（默认上限 `maxToolSteps = 8`，超限强制总结收敛、不死循环）、单步与总超时控制、每日调用配额统计（复用或扩展 SQLite 计数表）以及流式回调事件（`tool_start` / `tool_result` / `delta` / `done` / `error`）；
  2. 构建统一只读工具注册表 `internal/ai/tools`（带标准 JSON Schema 定义、参数校验、输出长度裁剪与不可信文本分隔块防注入），首批实现 **11 个核心只读工具**：
     - `get_market_overview`（大盘温度计、宽基估值雷达、市场广度、当日异动/排行）
     - `get_stock_profile`（个股行情、5Y 估值分位、TDX 主行业/概念、财报/股息、主力资金流、本地 CYQ 筹码）
     - `get_stock_news_and_events`（个股近期新闻、公告、业绩预告/解禁/增减持/回购事件）
     - `get_stock_research_and_qa`（个股研报/一致预期、互动易/e互动官方问答、龙虎榜）
     - `query_screener`（按估值/因子/行业/概念查询本地选股器 TopN）
     - `get_portfolio_and_sim`（组合持仓、Brinson 行业归因、模拟盘账户/持仓/绩效/近期成交复盘/风控状态）
     - `get_crypto_derivatives`（加密现货/永续资金费率、OI、基差、多空比与过热/冰点共振）
     - `get_macro_snapshot`（社融/PMI/LPR/中债曲线及全球跨市场指数）
     - `run_custom_backtest_preview`（只读试算单标的自定义策略，不落库）
     - `run_multifactor_preview`（只读试算多股多因子截面回测，限期数防超时，不落库）
     - `search_research_notes`（检索本地研究笔记）
  3. **严守只读边界**：注册表禁止包含任何写库/下单/改配置工具；外部文本字段统一经 `SanitizeUntrustedBlock` 清洗包裹。
- **验收**：用假 OpenAI server 完成多轮 tool call、工具报错降级、步数上限截断、prompt injection 防护、取消与 `-race` 测试，单独提交。

#### `P10-B3` 标准 MCP Server（`mt mcp` 子命令 + Web 接入指引）
- **范围**：`internal/mcpserver/`（新建）、`cmd/mt/mcp.go`（新建）、`cmd/mt/main.go`、`web/src/Settings.tsx`
- **要求**：
  1. 纯 Go 实现标准 MCP stdio JSON-RPC 2.0 服务端（`initialize`、`notifications/initialized`、`ping`、`tools/list`、`tools/call`），直接复用 `internal/ai/tools` 全部只读工具定义与执行器（零重复逻辑）；
  2. `cmd/mt` 新增 `mt mcp -db <path>` 子命令：严格保证 stdout 仅输出合法 JSON-RPC 帧（所有日志重定向至 stderr），退出信号优雅关闭数据库；
  3. 在 Web 设置页「AI 投研配置」中新增「MCP 外部客户端接入」折叠卡片，展示当前暴露的只读工具清单与一键复制的 JSON 配置示例（适配 Claude Code / Antigravity / Cursor）。
- **验收**：编写 stdio 管道端到端协议测试（`initialize` → `tools/list` → `tools/call` → 非法参数错误码 → EOF 优雅退出）通过，单独提交。

---

### Batch C：Web 端 AI 投研副驾与四大业务场景全闭环

#### `P10-C1` 全站「AI 投研副驾」对话工作台、右侧快捷抽屉与会话持久化
- **范围**：`internal/store/ai_chat.go`（新建）、`internal/web/ai_chat.go`（新建）、`web/src/AICopilot.tsx`（新建，独立懒加载）、`web/src/ui/AIDrawer.tsx`（新建）、`web/src/navigationModel.ts`、`web/src/App.tsx`
- **要求**：
  1. SQLite 新增 `ai_session`、`ai_message` 表（持久化历史会话、消息文本、工具调用轨迹 JSON、关联上下文标的/账户）；
  2. 新增鉴权 REST + 流式 SSE 接口：`GET/POST/DELETE /api/ai/sessions`、`GET /api/ai/sessions/{id}`、`POST /api/ai/chat`（支持流式输出 `tool_start` / `tool_result` / `delta` / `done` / `error`，支持 `AbortSignal` 中断生成，未配置 AI 时返回清晰引导文案直达「系统设置 → AI 投研配置」）；
  3. 前端实现：
     - 独立懒加载页面 `#/ai`（纳入 `navigationModel.ts`，放在策略工作区或顶栏直达，所有导航测试同步覆盖）；
     - 顶栏「AI 副驾」快捷抽屉（类似快讯抽屉：限高可滚动、`Escape`/点外关闭、自动感知当前页面上下文——看盘页带入当前证券代码、模拟盘带入当前账户 ID、加密页带入当前交易对）；
     - 实时展示工具调用折叠徽章（用户一眼看到 AI 查了哪些本地数据）、安全的 Markdown/纯文本渲染器（**绝不使用 `dangerouslySetInnerHTML`**，外链校验 `http/https`）、以及一键「保存到研究笔记」按钮。
- **验收**：后端流式聊天与持久化单测、前端安全渲染与导航回归测试全绿，单独提交。

#### `P10-C2` 四大业务场景一键深度 AI 诊断 + 模拟盘提案排雷评审 + 盘后自选简报增强
- **范围**：`internal/web/ai_workflows.go`（新建）、`internal/job/research_brief.go`、`web/src/Quote.tsx`、`web/src/Sim.tsx`、`web/src/Portfolio.tsx`、`web/src/Backtest.tsx`、`web/src/MultiFactorBacktest.tsx`
- **要求**：
  1. **看盘页「AI 深度体检」**：个股看盘页一键发起结构化体检（自动调用工具查估值分位、财报、板块/资金流/CYQ 筹码、近期公告/研报/互动易问答），输出带数据溯源的结论并可一键存为研究笔记；
  2. **模拟盘 & 组合页「AI 复盘医生」**：一键分析当前账户/组合的收益归因、持仓集中度、近期交易复盘与持仓股新闻/解禁/业绩预告风险；
  3. **回测页「AI 过拟合挑刺」**：温度计 / 自定义 / 多因子截面回测结果区新增「AI 评审」按钮，自动挑刺样本内外衰减、高换手成本、集中度与 ST/行业暴露；
  4. **模拟盘调仓提案「AI 排雷评审」**：在模拟盘调仓预览（组合调仓 / 策略跟单 / 多因子提案）提供可选「AI 排雷检查」按钮，针对待买入标的批量核查近 30 天重大负面新闻、减持/立案公告、业绩预亏与风险警示，给出逐标的绿/黄/红风险徽标与依据（**严格只提示，不替代也不绕过核心风控 `sim.Checkers`**）；未配置 AI 时仍支持纯规则版排雷（查本地 `news_item` + `corporate_event` + ST 状态）！
  5. **盘后简报增强**：`research_brief` 增加「自选与持仓异动 / 即将到来的事件（解禁/业绩预告）」轻量板块（规则版与模型版均支持）。
- **验收**：规则版排雷与模型版工作流均通过离线测试（含未配置 AI 优雅降级）；前端构建/测试/lint 全绿，单独提交。

---

### Batch D：端到端联调验收、全量门禁与文档收口

#### `P10-D1` 真实数据副本联调验收（新数据源 + Web AI 副驾 + `mt mcp` + 全量门禁）
- **范围**：验证脚本与必要修复
- **要求**：
  1. 在副本 `data/scratch/p10/` 启动 `mt-dev.exe`（`-schedule=false -news=off -listen 127.0.0.1:8091`），实测：
     - 温和单次实测移植的新数据源（深交所交易日历、财联社电报、巨潮公告、事件日历、研报/互动易/龙虎榜/宏观）与纯本地 CYQ 筹码；
     - 启一个本地 mock OpenAI SSE server，端到端实测：Web 设置页保存 AI 配置与掩码脱敏、`POST /api/ai/test`、AI 副驾多轮 Tool Calling 流式对话、看盘体检/提案排雷接口；
     - 实测 `mt mcp -db <副本>` 经 stdio 完成 `initialize` → `tools/list` → `tools/call(get_market_overview / get_stock_profile / query_screener)` 全链路；
     - 测完关闭 `mt-dev.exe` 并确认 8091 端口释放；
  2. 执行全套终极门禁：`gofmt -l ./cmd ./internal`、`go vet ./...`、`CGO_ENABLED=1 go test -count=1 ./...`、核心并发包 `go test -race -count=1`、前端 `npm run build` / `npm test` / `npm run lint`（0 error 0 warning）。

#### `P10-D2` 文档收口与开源致谢同步
- **范围**：`docs/phase10-plan.md`、`docs/roadmap.md`、`docs/handoff.md`、`AGENTS.md`
- **要求**：
  - 更新 `docs/phase10-plan.md` 进度表与实测收口记录；
  - 更新 `docs/roadmap.md`、`docs/handoff.md`（附 Web AI 配置指引与 `mt mcp` 接入 Claude Code / Antigravity 示例）及 `AGENTS.md` 必读文档首位；
  - 明确记录对 `simonlin1212/a-stock-data`（Apache-2.0）的接口参考出处。

---

## 3. 进度表

| 编号 | 任务 | 状态 | 验证说明 |
|---|---|---|---|
| P10-A1 | 腾讯科创板成交量修复 + 深交所日历 + 通达信盘后包 | [x] | `927d83c` `baca103` `5caa2dd` `ab4d71f`。腾讯：实测 688981 行情 f6 与 m5 量为股、600519 为手，`intraday.go` 分钟线与行情原先一律 ×100（科创板放大 100 倍）已改用 `tencent.VolumeToShares`；日线源 volume 只作停牌过滤、不落库。深交所日历：`mt calendar sync` + `-schedule` 每日当月/下月，整月校验后单事务 upsert（source=szse），缺日/重复/越月/未知标志整月拒写，未发布月份跳过。盘后包：`mt tdx pack-sync [-dry-run] [-file]`，已有 `stock_bar` 一律不覆盖（保留 mult），新日线 mult=本地前收÷包内昨收（≈1 记 1，>1 且前一交易日相邻才认定除权），缺口/无历史跳过；副本实测 2026-12-02 包：匹配 7604、新增 7402（除权 7，差额均为整数分红）、缺口 0，重跑全部保留。探活：腾讯、深交所、通达信官网均可达。 |
| P10-A2 | 财联社电报复活 + 巨潮公告 + 事件驱动日历自动同步 | [x] | `acb9a5f` `47f4fd0`。`cls_telegraph`（本地 md5(sha1) 签名，探活 errno=0，默认启用；已有库的显式 `news.sources` 不会自动加入，需在设置页勾选）；巨潮 cninfo 客户端（orgId 映射 + 个股/全市场公告，纯文本、http/https PDF 直链）与可选 `cninfo_notice` 新闻源（默认关）；东财 5 类事件严格分页抓取，`POST /api/events/sync`（自选+持仓/全市场近期窗口、本地过滤、单次十余次串行请求、3 分钟冷却、CSV 行不覆盖、子源独立失败）+ 每日 18:00 后自动同步；事件日历页同步按钮与类型筛选。探活：财联社、巨潮、东财 5 张报表均可达。 |
| P10-A3 | 筹码 CYQ + 研报/互动易/龙虎榜/宏观按需源 + Baostock 示例插件 | [x] | `0609ad8` `20a39fd` `a786687`。CYQ 纯本地（与参考算法独立转写对拍至 1e-6；副本 600519 等 5 只结果合理，ETF 缺流通市值明确不可用）；research 包：东财研报+本地一致预期（新浪备胎）、互动易/上证e互动（相对时间按北京时间、uid 定位请求上限 14）、东财龙虎榜（深交所官方仅深市第 1 页降级）、社融 xlsx（标准库解析）/PMI/LPR/中债国债曲线；`ds.Eastmoney` 进程级共享限速；有界缓存+负缓存+singleflight+分部分超时；`/api/securities/stock/{code}/research-ext`（默认只算 CYQ）、`/api/macro/cn`、`/api/market/dragon-tiger`；看盘页折叠区展开才请求。Baostock 示例：`stocks.ext` + 扩展 `baostock.basic`，财报三表因参考规范未给出接口而未实现（README 说明）。探活：上述源均可达（个股龙虎榜样本为 9201 空，个股过滤用全市场样本派生夹具验证）。 |
| P10-B1 | AI 配置数据库化、脱敏安全存储与 Web 设置页一站式管理 | [x] | `aabd61d` `2c21bd2`。`config.AI`（默认关闭，timeout 60s/温度 0.2/工具步数 8/日配额 100）；密钥 `json:"-"`，单独存 `app_config` 的 `ai_secret` 行（主配置 JSON 与任何响应都不含明文，只给 `apiKeySet`/`apiKeyMask`/`source`/`effectiveConfigured`）；整份 `PUT /api/config` 未带 ai 分区、带空串或掩码一律保留原密钥，`clearApiKey:true` 才清空，重置系统配置不清除 AI；换主机未填新 Key 拒绝保存（已存密钥只发往保存时的同一主机，测试连接与环境变量回退同规则）；数据库已填地址与模型且开启 → db，未填 → 回退 `MT_RESEARCH_AI_*`，已填但关闭 → 视为关闭；`ai.Runtime` 保存即热生效（`hotReloadKeys` 含 `ai`），盘后简报/建策略/新闻打标统一改走它；`POST /api/ai/test`（同时 1 个、每分钟 6 次）；代理开关：开 → 设置页代理（未填读环境变量），关 → 直连（仅环境变量来源保留旧的环境代理行为）。设置页新增「AI 投研配置」Tab（`AISettingsTab.tsx`，6 个预设、密码框不回填掩码、测试连接、`news.llmTags` 归拢，保存后写回共享快照防其他卡片回滚）。浏览器点验（临时库 + 假模型）：测试连接带 Key、保存后显示掩码、切到新闻源卡片整份保存后密钥与 AI 设置均保留、审计/日志无明文。 |
| P10-B2 | 统一只读投研工具层（`internal/ai/tools`）与多轮 Tool Calling 引擎 | [x] | `f30887c` `56a4aab`。引擎 `ai.RunAgent`：优先 SSE 流式（tool_calls 分片按 index 拼接），服务端返回普通 JSON 时兼容；事件 `tool_start/tool_result/delta/done/error`；步数上限后追加一次不带 tools 的收敛请求；单次请求按「无数据空闲」超时（流式长回答不截断），整轮另有总超时；工具报错作为结果回传模型降级；`ai_usage_daily` 每轮对话计 1 次（工具步、简报、建策略、新闻打标不计）。注册表：严格参数解码、单工具 6 KB 裁剪、超时与 panic 兜底、内部错误脱敏；外部文本用 `tools.Untrusted` 清洗并包裹 `<<<UNTRUSTED … UNTRUSTED>>>`，结果前附忽略指令说明。11 个只读工具由 `web.Server` 实现 `tools.Backend`：模拟盘改用新增 `job.PreviewSim`（内存回放不写撮合）、雷达只读本地缓存、自定义回测 `refresh=false` 且拒绝插件策略与轮动、多因子限 36 期、笔记新增 `store.SearchNotes`；选股器与行业归因复用现有 GET 处理函数内部调用。测试：假 OpenAI 多轮/流式分片/非流式回退/工具报错/步数截断/取消/空闲超时/配额、注入新闻端到端只以分隔块进入模型、模拟盘工具不改库内委托、只读白名单，`-race` 通过。`56a4aab`：研报/问答/龙虎榜/宏观等结构化外部数据改为默认全部包裹（仅日期、代码、来源等结构键放行，URL 只留 http/https），用真实 `research` 结构体断言；p10 副本经 `mt mcp` 逐个调用 11 个工具均成功（大盘总览瘦身后 3.6 KB 不再截断；多因子月频 2024 起约 18 秒；研报/宏观联网约 4–7 秒；副本无财报与板块，ROE/概念为空属数据缺失）。 |
| P10-B3 | 标准 MCP Server（`mt mcp`）与 Web 接入指引 | [x] | `708c45d` `dcbf358`。`internal/mcpserver`：newline-delimited JSON-RPC 2.0，`initialize`（协商 2025-06-18/2025-03-26/2024-11-05）、`notifications/initialized`、`ping`、`tools/list`（含 `readOnlyHint`）、`tools/call`、`notifications/cancelled`、批量；未知方法 -32601，未知工具/非法参数 -32602，解析错误 -32700，工具执行失败返回 `isError:true`；EOF 时等进行中的调用写完再退出。`mt mcp [-db]` 启动即日志转 stderr，复用 `web.Server` 的同一只读注册表（不监听、不调度）。`GET /api/ai/tools` + 设置页「MCP 外部客户端接入」卡片（11 个工具、Claude Code 命令与 mcpServers JSON 一键复制）。测试：管道端到端协议、`runMCP` 期间进程 stdout 无任何非协议输出；真实二进制冒烟 stdout 仅 3 帧。已知限制：与正在运行的 `mt serve` 共用同一库时因 DuckDB 独占锁无法启动（卡片已提示改用副本）。 |
| P10-C1 | 全站 AI 投研副驾工作台、右侧快捷抽屉与会话持久化 | [x] | `a7bd1f0` `439fbc3`。后端：`ai_session`/`ai_message`（外键级联 + 删除时同事务显式删消息）；`GET/POST /api/ai/sessions`、`GET/DELETE /api/ai/sessions/{id}`、`POST /api/ai/chat`。未配置 AI 在发 SSE 头前返回 409 JSON（`reason=ai_not_configured`、`settingsHref=#/settings?tab=ai`）；SSE 事件 `session/tool_start/tool_result/delta/done/error`，配额超限以 `error` 事件 `code=daily_limit` 返回；上下文 `{page,kind,code,accountId,portfolioId,symbol}` 逐字段白名单校验后才进系统提示；历史只回放 user/assistant 文本（≤20 条、≤2.4 万字）；同时最多 3 个对话；客户端断开立即中止推理、不落库，本请求新建的空会话随之删除；成功后一个事务写入一问一答，工具轨迹只存工具名/参数摘要/成败/耗时（不存工具原始结果）。前端：`#/ai` 独立懒加载页（策略工作台第 3 个子页，不受模块开关影响，导航测试改为 19 页）、顶栏「AI 副驾」懒加载抽屉（Escape/点外关闭、只在提问时建 fetch 流、关闭即中止；看盘带代码、加密带交易对、组合带 id、模拟盘由页面发布当前账户）、工具调用折叠徽章、停止生成、导出 Markdown、单条/整段存入研究笔记（标签 `ai`）；`SafeMarkdown`（AST → React 节点，零 innerHTML，链接仅 http/https）。测试：假模型流式多轮/工具轨迹/追问回放/非法上下文/配额/中断（`-race`）、存储级联；前端 XSS、SSE 分片解析、上下文推导。浏览器点验（临时库 + 假模型）：流式表格渲染、停止后模型端收到断开且未落库、XSS 样本按文本显示、抽屉带入 600519 上下文并存笔记。主包 317.6 KB → 320.2 KB。 |
| P10-C2 | 四大业务场景一键诊断、提案排雷评审与盘后简报增强 | [x] | `d8877f6` `1263dc4` `a19a466`。`internal/web/ai_workflows.go`：`/api/ai/diagnose/stock`（只暴露个股档案/新闻事件/研报问答/笔记 4 个工具）、`/api/ai/diagnose/portfolio`（`accountId` 与 `portfolioId` 二选一）、`/api/ai/review/backtest`（不提供工具，摘要/指标/告警经 `ShapeExternal` 全部包进不可信分隔块）三者复用 C1 流式对话并落会话，可在 `#/ai?session=` 继续追问或存笔记；`/api/ai/screen/proposal` 纯本地规则排雷（简称含 ST/退 → 红；近 30 天重要度≥2 新闻公告标题命中立案/处罚/退市等 → 红（正文只在该新闻仅关联本标的时才看，避免多代码快讯误伤），标题命中减持/问询/预亏等（排除「终止减持」「解除质押」等否定语境）或模型标注利空 → 黄；减持事件、未来 30 天解禁、业绩预亏/预减 → 黄），未配置 AI 也可用，`useLLM` 时追加一次不带工具的模型点评（失败只返回 `llmError`），附可存笔记的 Markdown；只读，测试断言前后模拟盘委托不变。盘后简报：新增「自选与持仓关注」节（组合持仓未加自选者涨跌≥2%、自选+持仓当日重要新闻且与「当日关键新闻」同簇去重、未来 14 天解禁/业绩预告），无内容时省略，既有 5 节与测试不变；模型版该节只经 `<<<WATCH … WATCH>>>` 分隔块进入模型，推送时同样中和 Markdown。说明：简报实现在 `internal/web/ai.go`、`research_brief.go`（仓库无 `internal/job/research_brief.go`）。前端：`AIWorkflowButtons`（轻量按钮）+ 懒加载 `AIWorkflowModal`；入口：看盘研究面板（`QuoteResearchPane.tsx`，`Quote.tsx` 未改）、模拟盘账户头、组合页、组合调仓/策略跟单/多因子提案/自定义策略转模拟盘的「排雷检查」、温度计/自定义/多因子回测的「AI 挑刺评审」（多因子新增 `multiFactorReport`）。副本点验（p10b 副本复制到 `data/scratch/p10c/real/`、假模型）：未配置时体检弹窗给出设置页链接、配置后体检调用真实个股档案并存笔记、组合调仓排雷识别 *ST 为红且规则版无需 AI、复盘医生与温度计回测挑刺流式正常。主包 320.3 KB。 |
| P10-D1 | 副本全链路联调验收（新源 + AI 流式 + `mt mcp` + 全量门禁） | [x] | `dbe72fb`：`CryptoSyncer` 用 WaitGroup 跟踪回填 goroutine 并提供 `WaitBackfill`；`TestCryptoBackfillREST` 改为「取消 → 等待 → 关库 → 删 TempDir」的确定性清理（隔离运行未复现原报错，属加固），`internal/job` 回填测试与 `mt serve` 退出同步；`-race -count=5` 5/5 PASS。副本端到端：新源（研究扩展 5 部分、宏观 4 项、全市场龙虎榜 87 条、事件同步 5 类、深交所日历、财联社电报 30 条）、Web AI（密钥零明文、测试连接、3 轮工具流式对话与会话落库、四大场景、409 降级）与 `mt mcp` 二进制（11 工具、stdout 零污染、EOF 退出）全部通过，详见顶部「阶段十完成记录」。全仓门禁：`go test ./...` 57 个包（47 个有测试）、`-race` 23 个包、前端 185 项单测与 lint 全部通过。 |
| P10-D2 | 文档收口、开源出处致谢与接入指南同步 | [x] | 本文件顶部「阶段十完成记录」（交付清单、实测、已知边界、对 `simonlin1212/a-stock-data`（Apache-2.0）的致谢）；`roadmap.md` 阶段十演进记录；`handoff.md`「阶段十快速上手手册」（Web AI 配置、四大场景、新源同步、`mt mcp` 接入 Claude Code / Antigravity 示例）；`AGENTS.md` 必读文档首位改为本文件。 |

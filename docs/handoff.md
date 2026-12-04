# 交接提示词（给下一个 agent）

> **最新入口（2026-11-30）**：日常协作、**按功能边界/任务分段提交规范**与红线已统一收口到仓库根目录 [AGENTS.md](../AGENTS.md)；下一阶段全量代码体检与可执行计划（阶段一～四）见 [docs/next-phase-plan.md](next-phase-plan.md)。本文保留历史背景、早期决策与待验证踩坑清单作为补充参考。

---

## 提示词

你接手的是 `D:\project\go_project\market-thermometer`：一个 Go + React 的 A 股「市场波段温度计」，目标是逐步演进为**投研与分析平台**。请先完整阅读以下文件再动手：

1. `AGENTS.md`：工程规范、三库基线、**Git 分段提交强制规范**与安全红线
2. `docs/next-phase-plan.md`：2026-11-30 全量代码体检结论与阶段一～四可执行实施手册（主任务清单）
3. `docs/roadmap.md`：平台规划（核心 vs 插件边界、历史进度、交易安全要求）
4. `docs/design.md`：温度计设计、数据源实测结论、回测结论（§2、§9、§10 最重要）
5. `git log --oneline`：按功能边界拆分的提交历史，能看出模块划分

### 用户与协作约定

- 全程用中文交流；用户偏好 KISS、渐进式推进，先验证再扩展。
- **Web 是主要交互方式**，CLI 只用于调试运维。
- **除核心功能外都做成插件**（数据源、因子、策略、通知、交易通道、页面扩展）。
- **数据是我们自己的**：外部数据（stockdb、腾讯、东财、中证）只是可替换的来源，统一同步进本地 SQLite；派生指标只从本地数据计算。历史回填优先用离线数据，在线接口主要用于每日增量。
- 免费数据源优先，付费源（Tushare 等）等项目有收益后再说；新增依赖或付费服务前先问用户。
- **git**：按功能点或功能边界提交，每个提交都应能单独编译；提交前跑 `gofmt -l`、`go vet ./...`、`go test ./...`，前端改动跑 `cd web && pnpm build`。用户没要求时不要 push。
- 每个阶段做完后停下来向用户汇报：做了什么、如实写出验证结果（哪些在浏览器里实测、哪些只有单测）、需要用户决定的事。

### 已确认的决策（2026-11-25）

- 规划里的阶段顺序已认可：**P1 温度计可用 → P2 插件化重构 → P3 投研 → P4 模拟交易 → P5 实盘 → P6 多市场**。
- P3 投研功能的优先级按建议来：**组合分析 → 行情图 → 财务数据**。
- **券商和交易终端都还没定**：P4 模拟交易的订单、持仓、资金模型必须与券商无关；P5 实盘先不做，交易插件接口只设计、不实现。外部进程插件协议先做到能用 Python 写插件（将来 QMT / PTrade 一类终端多是 Python）。

### 当前状态（M1–M4 已完成）

- 后端 `internal/`：`datasource`（指标源 Hub + 个股源 + 基金源注册表；插件 eastmoney / csindex / stockdb / tencent）、`indicator`（纯函数）、`engine`（估值层 V、择时层 T、状态机、参数集）、`breadth`、`backtest`、`store`（SQLite，modernc 纯 Go 驱动）、`job`（同步、个股日线、广度、基金、打分）、`web`（API + 鉴权 + 嵌入前端）、`config`、`market`。入口 `cmd/mt`（`serve | sync | breadth | score | hashpw`）。
- 前端 `web/`：React + Vite + ECharts，页面有总览、历史、信号、回测、基金、数据，构建产物输出到 `internal/webui/dist` 并嵌入二进制。
- 本地数据（`data/mt.db`，约 800MB，已被 .gitignore 排除）：
  - 指标：沪深300 收盘 / PE、10Y 国债、中证全指成交额、融资买入额、全 A 流通市值，2005/2010 年起；
  - 个股日线 1,591 万行（5,557 只 A 股，含 333 只退市股），存不复权收盘价 + 除权乘数；
  - 市场广度 2010 年起；场外基金清单 2.8 万只，自选 110022 已同步。
- **回测结论**：默认参数下温度计信号跑输估值档基线。最好的组合是「去掉二次分位 + 顶部信号只在估值昂贵时 + 估值底仓加减仓」：+73.8%，回撤 -25.2%；同期估值档 +104.9%，买入持有 +70.7%。生效参数没改，T3 广度权重仍为 0。**样本外跑赢估值档之前不开启实盘信号推送。**

### P1 收尾进度（2026-11-25 第二个会话更新）

- 已完成：M5 推送（`internal/notify` 四个渠道 + `job.Pusher` + 设置页）、调度（`job.Scheduler`，`mt serve -schedule=false` 可关）、数据质量页（`internal/quality` + 质量页）、回测稳健性（`backtest.Perturb` / `Years` + 回测页面板）、部署文档 `docs/deploy.md`。
- 2026-11-26 个股与场内基金改用通达信插件 `tdx`（用户同意）：本地 `sources: [tdx, stockdb, tencent]`、`fund_sources: [tdx]`。腾讯拉的 364 只基金日线已删除，改用 tdx 全量重拉；切换前的备份在 `data/backup/mt-before-tdx-20261126.db`。服务器同样用 tdx（deploy.md §6）。
- P2 插件化（2026-11-25）、P3 投研（2026-11-26，财务报表除外）、P4 模拟交易（2026-11-26）已完成，见 roadmap §5。P5 实盘按用户决定暂不做，下一步可选 P6 多市场或回到温度计参数校准。
- 2026-11-26 用户定方向：接入加密货币与 **Polymarket**，自动交易围绕 Polymarket（策略、部署、授权方式见 `docs/polymarket.md`）。
  - 已完成：币安 / OKX K 线插件与 7×24 同步、Polymarket 只读插件与 7×24 同步（短期涨跌盘系列、关注事件）、Web 加密页与预测页。
  - 2026-11-26 晚：盘口采集（`job.PMBookCollector`，随 `mt serve` 启动）、事件起始价 `priceToBeat`、按市场的手续费率已完成。**采集要求 `mt serve` 常驻**，停了就有空档（历史盘口无法回填）。
  - 2026-11-26 晚：二元结果模拟盘（手动下单）、短期涨跌盘公允概率模型与影子模式（只记录信号）已完成，见 docs/polymarket.md §7、§8。
  - **常驻服务**：用户授权自行运行与调试。`mt serve` 以隐藏窗口在本机常驻（8080），日志在 `data/logs/serve.log`（不轮转）。停止：`Stop-Process -Name mt`；更新：先停、`go build -o mt.exe ./cmd/mt`、再 `Start-Process`（命令见本会话记录或 deploy.md）。每次重启盘口采集有约 15 秒空档。开发自测用 `mt-dev.exe serve -schedule=false -c data/scratch/config.yaml`（8091），不要再起第二个写库进程。
  - 下一步：攒几天盘口与信号 → 评估信号与回放 → 按用户逐级放权接模拟盘自动下单 → 海外服务器实盘插件。
- **2026-11-27 迭代完成**：
  - 高频盘口/现货拆分独立库 `data/mt-tick.db`（已自动迁移 88,212 条盘口 + 20,880 条现货，释放主库写锁争用）；新增 `/healthz`、`mt serve -log` 轮转、审计日志 `audit_log`、运维告警开关、Web 可调 A 股调度窗口、数据质量页 24h 高频采集连续性。
  - 新增 Polymarket 信号评估与历史盘口回放引擎（`internal/pmeval`、`mt pmeval`、预测页「信号评估与回放」Tab）；首批 228 市场实测表明 `updown-fair` 存在过自信（模型 52.8% vs 实际 45.0%），回放负收益，继续保持影子模式。
  - 新增零依赖 WebSocket 实时推送（`polymarket.book.ws: true`）、二元/互斥多结果套利扫描器（`internal/pmarb`）、分数凯利仓位与单资产跨周期敞口风控（`MaxAssetUSD`）、策略分级执行与人工审批提案队列（HITL）、核心外部进程 Broker 适配（`internal/plugin/ext/broker.go`）。
  - 新增纯本地 A 股选股器（`#/screener`）、组合再平衡（月/季/年/阈值）与定投模拟、回测交易成本（`costBps`）、可绑定任意标的/组合/事件的研究笔记（`research_note`）。
- **2026-11-27 第二轮迭代完成（Polymarket 策略攻坚 + A 股校准与投研实战 + 体验补齐）**：
  - **Polymarket 策略攻坚**：`pmstrat` 支持 Student-t 肥尾分布（`polymarket.strategy.df`）与 30m/5m 混合短期波动率（`BlendedSigma`）；`pmeval` 新增 `ByEdge` / `ByAsk` 归因、卖一区间过滤与被动挂单（Maker 0% 费）回放（`mt pmeval -mode maker`）；新增后台全站 NegRisk 套利监控器（`job.PMArbMonitor`，每 90s 扫本地 + 全站 Top25 高成交互斥多结果，正收益记历史并推送）；接入 Polymarket Data API v2（`/v2/trades`）实现聪明钱/鲸鱼钱包关注（`pm_whale`）与全站大额成交流。
  - **A 股校准与投研实战**：`csindex` 新增 `H00300` 全收益与全站实时「多宽基估值与趋势雷达」（`GET /api/radar`，沪深300/300全收益/中证500/中证1000/中证红利/科创50 + 300 长期红利复利差 +2.48%/年）；回测页暴露 `costBps` 并新增「维度消融诊断」（`POST /api/backtest/ablation`：实测「方案 C + 仅估值昂贵时卖顶」分层全区间 +71.0%、样本外 -3.6% 略跑赢估值档 -6.1%）；选股器补齐 5 年 PE/PB 分位、自选股（`stock_watch`）与 CSV 导出；A 股模拟盘补齐 CAGR/夏普/回撤/超额绩效统计与涨跌停撮合约束；新增全局「研究笔记」检索页（`#/notes`）。
  - **高体验收益补齐**：新增认证 SSE 实时事件流（`GET /api/stream`）取代手动刷新；Polymarket 事件图叠加策略信号（▲）与模拟成交（◆），A 股行情页叠加模拟成交复盘；前端全路由 `React.lazy` 代码拆分，首屏入口包从 ~1.08 MB 降至 250 kB（gzip 78.8 kB）。
  - 全量 `gofmt -l`、`go vet ./...`、`go test ./...`、`pnpm --dir web build` 与浏览器实测（`http://127.0.0.1:8091`）均零报错通过。
- **2026-11-27 第三轮迭代完成（零配置启动 + 全链路白盒可观测 + 校准参数生效）**：
  - **零配置启动**：彻底脱离 `config.yaml`，全部系统配置与管理员口令存库（SQLite `app_config` 表）；直接运行 `mt serve`（可选 `-db` / `-listen`）即可零配置启动，首次打开 Web 页面设置管理员口令；旧版 `config.yaml` 存在时自动一次性导入数据库；Web「系统设置 → 系统配置（数据库）」支持可视化编辑、默认值对照、热更新 `minEdge`/`df` 与修改口令。
  - **全链路白盒可观测**：总览页完整透视 A 股温度计生效参数与当日 `ERP → V → T1..T4 → T_base → T_s → 分层仓位` 逐项推导；Polymarket 影子策略页完整透视 `z / 合成σ / 正态P→Student-t(df) P / 手续费 / 净Edge` 与实时波动率/基差。
  - **生效落地**：已通过 `mt config apply-recommended` 将本地 `data/mt.db` 迁移并启用 `polymarket.book.ws = true`、`polymarket.strategy.df = 6`，同时激活 A 股「方案C+昂贵卖顶（已校准）」并重算 5,318 交易日得分。
- 用户 2026-11-25 说明：快速开发阶段功能优先，非必要的测试与决策自行处理，只有必须确认的才停下来问。跳过的验证记在下面的清单里，全部开发完后统一验证。

### 待统一验证清单

- 四个推送渠道真实发送（用户自己测）；外部推送插件只有单测。
- 调度没经历过真实的交易日 17:30（含“清单源不可用时跳过个股同步”）。
- 交叉核对的腾讯侧只做过补缺口（7 只），没跑过抽样核对。
- 插件管理页修改三处显示问题后没在浏览器回看。
- 证券名称（东财 push2 列表，现只取场内基金）：没有实测成功过；没有单测。
- 行情页（K 线、成交量、PE / PB）没在浏览器看过。
- `mt import-bars` 只有单测，没用真实文件导入过。
- 组合页“数据止于”警告没在浏览器看过。
- 模拟交易：浏览器里只看过下单与调仓预览（委托待成交）；“成交后持仓、净值曲线、撤单”只有单测；没经历过真实的次日撮合。
- 行情页估值图图例、模拟页三处显示修正后没回看。
- 扩展字段（stock_daily_ext）有 625 / 1,161 万行的最高 / 最低价与收盘价矛盾（最高价低于收盘价等），来源 stockdb，未排查。
- 加密 / 预测：
  - 浏览器里只看过加密页的 BTC 1 小时、预测页首页、一个 5m 事件详情和一个互斥多结果事件详情（订单簿、Yes 合计）。
  - 日线 / 1 分钟、ECharts 渲染器、“加载更早”、关注 / 取消关注、搜索结果列表没点过。
  - Polymarket 5m 系列的价格历史首轮回填未完成（15m、hourly 已补齐，5m 每轮 2,400 个市场的预算，分几轮完成）。
  - 起始价回补进行中：每系列每轮 400 个，5m 约 3,600 个待补，约 9 轮。
  - 盘口采集只连续跑过约 10 分钟（12 个市场，2.5 秒一轮，无错误）。没经历过：长时间运行、整点市场切换、过期清理、CLOB 限流；体量（约 65 MB / 天）是按 1 分钟实测推算的。
  - 手续费公式来自官方文档（股数 × rate × p(1−p)），没有用真实成交核对过；买入时扣 USDC 还是扣股数未核实。
  - 模拟盘：浏览器里验证过手动买 / 卖、试算、账户页、删除账户；结算、熔断、上限只有单测。库里留有一个“手动测试”账户（$1,000，无委托）。
  - 影子策略：模型只有蒙特卡洛与单测；2.5 秒现价的基差稳定性只有 3–4 个样本；信号还没有足够的结算样本，**不要据此下任何收益结论**。
  - 采集与大批量写库（单连接 SQLite）：截至 16:51 采集间隔 99% 在 2–3 秒，偶有 5–10 秒单次空档（重启、CLOB 偶发 EOF）。**17:30 A 股同步（tdx 长事务）期间是否卡住采集还没观察过**，看 `pm_spot` 相邻时间戳间隔即可。
  - 信号评估要求：按“每个市场第一条信号”统计、按时间聚类（BTC / ETH 与各周期高度相关）；成交价用信号之后下一张快照的卖一；按剩余时间分桶、按起始价精确 / 估计分开。
  - 2026-11-26 以前结算的事件，成交额是事件刚结束时的快照（有的显示 $0）；之后的事件每轮会往回重拉 2 小时，成交额会定稿。
- K 线 TradingView 渲染器只看过 600519 日线；场内基金 / 场外基金（折线模式）、暗色主题没看过。

- 下面是原始任务清单，保留作参考。

### 未完成事项（P1 收尾，按顺序做）

1. **场内基金日线回填（约 2,200 只 ETF / LOF）**：只走腾讯（stockdb 的基金历史不全）。上次被腾讯 WAF 拦截（HTTP 501），插件已加 400ms 限速和 30 分钟熔断。解封后运行 `mt.exe breadth` 或在数据页点「回填市场广度」，预计 30 分钟。完成后抽查 510300、159915 的历史长度；如果还被封，把 `interval_ms` 调大，或问用户代理 / TUN 是否影响。
2. **M5 推送（做成通知插件）**：钉钉（加签）、飞书（签名）、企业微信群机器人、Telegram（走 `http_proxy`）。
   - Notifier 接口 + 注册表，渠道配置存 `notify_channel` 表；webhook / secret 在 API 响应中打码。
   - Web 设置页：增删改、测试发送。
   - 事件推送按 `signal_event` 去重；每周五发周报。
   - 加一个「实盘信号推送」总开关，默认关闭；推送文案只做客观描述（见 design.md §7）。
3. **调度**：`mt serve` 内置定时任务，交易日 17:30 跑同步，数据不完整时每 30 分钟重试、22:00 截止；交易日以沪深300 当日有数据为准，15:30 前不算定稿。任务幂等；同一时间只允许一个任务（Runner 已保证）。
4. **数据质量页**：多来源交叉核对（stockdb vs 腾讯抽样，比较收盘价和除权乘数）、本地个股日线缺口检测（如 600000 缺 2026-06-25～07-02）、各指标最新日期。
5. **回测稳健性**：主要阈值 ±20% 扰动扫描、滚动样本外检验，结果在回测页展示。目的是让用户判断参数是否稳健，**不要替用户自动挑参数**。
6. **部署**：给出大陆云服务器的部署说明（单二进制 + SQLite、systemd 或 Docker、Caddy 反代 HTTPS、`-trust-proxy`），以及数据库备份方式。stockdb 只在用户本机，服务器上要么用腾讯作个股源，要么从本机同步数据库，这一点和用户确认。

P1 做完后汇报，再进入 **P2 插件化重构**：

- 插件清单文件（名称、版本、类型、能力、配置字段 schema；Web 按 schema 生成配置表单）；
- 外部进程插件协议：stdio 上的 JSON-RPC，核心负责超时、重启和隔离；可执行路径只能在 `config.yaml` 配置，Web 不可改；
- 插件管理页；
- 把温度计（策略）、市场广度（派生指标）、通知迁移成插件；
- 写一个 Python 示例插件（如 akshare 指标源）验证协议。

### 必须知道的坑

- **东财 `push2his`（K 线）会封 IP**，封禁可升级到 1 小时以上：核心指标已不依赖它，插件不重试、失败后短路 10 分钟。`push2`、`datacenter` 不受影响。
- **stockdb**（`D:\Program Files\stockdb`，本地 `127.0.0.1:7899`，详见记忆或 `internal/datasource/stockdb` 的注释）：
  - 闭源程序，**不要替用户运行**它的 exe / pyd，需要时请用户启动；
  - 请求必须带 `json=1`；键里的 `:` 和 `,` 不能百分号编码；
  - **绝不能发全市场查询（`k1=*`）**：会卡死服务端，内存涨到 16GB，只能重启；
  - 当天和最近几天的数据是临时值（24:00 才校对），所以同步每次往回重拉约 10 个交易日，市场广度每次全量重算；
  - `pre_close` 字段口径不对，不要用。
- **腾讯 `fqkline`**：「后复权」序列口径不一致，不要用；除权乘数从分红送转标注计算，ETF 分红没有标注。大量请求会被 WAF 拦截（501）。
- **开发环境**：Windows + Git Bash / PowerShell。
  - 用 Bash 内嵌 Python 改文件时，长脚本容易被 shell 引号打断，优先写成独立脚本文件再执行；脚本里先校验所有替换都能匹配，再写盘。
  - LSP 诊断经常是旧缓存，以 `go build` / `go vet` 的结果为准。
  - 用 `go build -o mt.exe` 替换正在运行的程序会留下 `mt.exe~`（已在 .gitignore 中）。
- **登录口令**：本地 `config.yaml` 里是用户口令的哈希，不要改。浏览器自测时：
  - 用 `echo <临时口令> | mt.exe hashpw` 生成哈希；
  - 把 config.yaml 复制到 `data/scratch/config.yaml`（已在 gitignore 中），替换 `admin_password_hash`，`listen` 改成 8091；
  - 运行 `mt.exe serve -c data/scratch/config.yaml`。
  - 注意：它与正式配置共用数据库，并且会启动定时同步。
- 后台运行的 `mt.exe serve` 会随上一个会话结束，需要时重新启动：`cd D:\project\go_project\market-thermometer && ./mt.exe serve`，地址 http://127.0.0.1:8080 。

## 阶段七自主决策记录

- A1：盘口网络请求在 SQLite 写事务外执行，避免占用元数据库写锁。事务内重新读取市场、账户风控参数和委托，审批、委托和自动关注一起提交。A 股模拟盘的下单入口已经共用 Store 的委托锁，撮合只更新尚未成交的委托，因此保留现有下单边界。
- A3：远程 Git 仓库可提供索引，远程安装只使用当前平台的 HTTPS 发布包和 SHA256。本地源码构建保留，通过 `mt plugin add-source [-db 数据库] [-name 源名称] 本地目录` 登记。迁移只删除命中原默认 GitHub URL 的内置源记录。现有同名安装记录和文件保留，内置实现继续提供对应能力。保留宿主显式注入的 `MT_HTTP_PROXY` 供旧版插件读取已配置的代理地址，进程其余环境按白名单和清单 `env` 字段继承。
- A4：监听地址和 `allowed_hosts` 随服务重启生效，避免切换反向代理域名时立即中断当前连接。登录限速采用 1 分钟窗口、每 IP 5 次和全局 30 次失败，并在有请求时清理过期计数。保留探活接口的状态字段和 HTTP 状态码供原有监控读取。
- A5：新审计记录存入清理后的 URL，历史记录在查询时脱敏，避免改写已有审计。工作区导入保留 5 MB 上限，其余路由保留原有全局上限和更小的专用限制。
- A6：`score_daily` 和 `signal_event` 实际存储在 SQLite，同库事务覆盖分数、状态、事件及旧版本清理，保留已有存储和查询结构。热重载同时发布指标路由和个股、基金数据源，正在执行的任务保留原配置。
- A7：全市场任务首次失败后最多再试 3 次，尝试次数与下次时间一起持久化，超过 22:00 停止重试。证券清单失败保留本地数据并向调度返回错误，避免盲目向后备源逐只发请求。收盘回调以本地沪深300 交易日数据为准，整条序列为空时暂按工作日处理。
- A8：PE 尾部校准最多覆盖 5 个交易日，使用最近 60 个自然日内至多 20 个同日重叠比例的中位数。没有重叠值时仅展示最新交易日的原始估算，历史分位排除该值。高低价写入使用已落库的同日收盘价，读取时再次校对，以覆盖扩展数据先到和收盘价后续修订的情况。
- RS1：watcher 失败重试在成功重订阅后清零 `retryAt`，健康表仅按不受交易时段影响的当前规则清理；计算等待时间跳过已过期的重试时间，避免 SQLite 读取主循环在删除规则或非交易时段空转。回归只使用离线 SQLite 和行情事件，不改变生产库。
- RS2：系统维护的 `LastEvalDate` 不参与实时复合规则快照比较，纯实时规则由生产收盘评估跳过，保留 `evaluateCompositeDailyWithValue` 的测试注入路径用于收盘口径回归，避免改变已有离线测试边界。
- RS3：暂停状态保存在进程内 `AlertEngine`，按 topic 提供鉴权 `GET /api/alerts/watch-status`，前端用快照补齐页面未打开期间丢失的 SSE，并按 topic 删除恢复状态。服务重启后状态由 watcher 重新计算，不向生产库追加运行期状态表。
- Q2：回测展示按市值计算的实际持仓比例，跟随模拟盘继续使用策略目标，避免把行情造成的权重漂移当成新目标。满仓或空仓切换保留原成本和浮点计算顺序，部分仓位在目标变化时按实际成交额计费。
- Q7：本地国债选项对每个收益间隔采用上一交易日已知的收益率。无历史观测或观测已超过 14 个自然日时回退到固定 2%，不向外部取数。累计换手以每笔实际成交额除以换手前净值计算，现有持有基准不计起始建仓换手。
- Q9：股票涨跌停价按两位小数计算，场内基金保留三位报价精度和原有 10% 限幅假设。ST 使用本地证券简称，缺少逐日帽子状态，历史回放无法还原历史戴帽或摘帽时间。
- Q10：交易约束用不复权价格和除权乘数，净值继续使用复权序列。无 K 线的日期自然顺延，明确记录零成交才按停牌处理。含零股的清仓可一次完成，其余订单默认按 100 股取整。
- Q11：等权基准在首次建仓及纳入新上市标的时重新等权，成分不变的期间继续买入持有。各回测的调仓频率决定新标的首次纳入日期。
- Q12：旧 `index_bar` 只存收盘价，新增可空的开高低列并保留老行。通达信、腾讯、Yahoo 提供时写入真实区间；同日同收盘的后续更新保留已知区间。真实副本无旧 OHLC，验证使用收盘价降级提示以及构造的真实区间写读回归。
- A10：加密日内图按 UTC 显示，A 股按北京时间显示。策略编辑读取旧版 `null` 条件列表时归一为空数组，保留仅靠止盈和止损退出的策略。事件切换验收使用副本的已结算事件，时间线请求在浏览器中隔离，避免调用在线盘口。
- A12：加密配色偏好按浏览器保存，默认绿涨红跌，无需改动服务配置。两种 K 线渲染器与成交量、MACD 柱共用市场配色，本根涨跌按本根开盘到收盘计算。
- B2：StockDB 本机端口拒绝连接，未启动进程。可把 UTF-8 的 `fundamentals.csv`（`code,report_date,published_at,roe,net_profit_yoy,rev_yoy,div_yield_ttm,debt_ratio`）和 `dividends.csv`（`code,ex_date,report_date,cash_per_share`）放在元数据库旁，由现有回填入口导入。日期用 `YYYY-MM-DD`，财报比率用百分数，分红用每股现金。没有本地文件时仅补齐自选、组合与模拟盘持仓，再补入按总市值排名的选股结果，合计最多 300 只。每批最多 50 只，每次请求间隔至少 1 秒，失败冷却 10 分钟，已完成步骤持久化。首次自动回填每个缺失域只派发一次，部分失败后可从数据页继续。真实副本东财 37.5 秒写入 600 条报告及 662 条分红，未封禁，300/5,231 股票有财报，前 300 中 268 只可算股息率。海外七条曲线经副本原代理耗时 2.0 秒并全失败，副本临时直连后 13.2 秒覆盖 7/7，随后恢复代理。单独用 curl 探测 Yahoo 曾返回 429，应用直连验收未发生限流。
- B3：用沪深300 本地合并日线作罗盘的交易日历。宽基回测和罗盘共用同一个 `index_bar` 与 `raw_metric` 回退逻辑，同日有指数行时保留该行，罗盘接口全程只读本地数据。
- B4：保留模型 T-1 和默认 2,520 个交易日窗口，也保留 ERP 专题的同日自然年视角。专题另列首页 V 对应的模型 ERP 分位，便于对照两个窗口和取值日。
- B5：现金收益只作用于现金余额，固定模式使用用户输入年化值，国债模式沿用本地收益序列并按上一已知交易日计息。全收益基准只在本地 H00300 能与回测日期完全对齐时返回，缺日期则继续显示价格指数，避免用插值伪造基准。真实副本 2025-01-01 至 2026-12-01 共 463 日完整对齐。
- B6：体检沿用 B5 的 5 bps、次日收盘执行和无现金收益默认，接口结果按天缓存 24 小时。红色只在近 3 年和样本外都落后估值基线时触发，黄色表示仅近 3 年落后，其他情况为绿色。副本当前 3 年温度计与估值均为 17%，全样本为 13% 对 112%，状态为 green。
- B7：新增 DuckDB `screener_snapshot` 表保存最新日截面 JSON，每次行情同步清空后重建，历史日期仍走原始窗口查询。服务启动后台预热，副本预热完成后读取耗时分别为 12 ms 和 2 ms，冷构建曾测得 6,319 ms 和 2,069 ms。
- B8：保留首页首次引导，只移除它为判断是否首次使用而发起的重复 overview 请求。雷达标签由 ECharts 负责避让，模拟盘首建入口集中到居中空状态，已有账户时才显示新建按钮。
- B9：统一格式化函数遇到 null、undefined、NaN、Infinity 返回 `—`。保留图表坐标、输入步进和格式化工具内部的 `toFixed`，其余页面展示已迁移到 `fmtNumber` 或语义格式化函数。暗色 `--ink-2/#8b95a7` 与 `--ink-3` 改为明显层级，买入信号与 K 线买入标记共用 `--signal-buy`。

### 本轮审核修复与 Batch C 自主决策

- RA11：核实旧模拟账户的参数加载路径先以 `sim.DefaultParams()` 初始化，再反序列化 JSON。历史 JSON 缺少 `checkPriceLimit` 时已经得到安全默认值 `true`。明确写入 `false` 的账户视为用户主动关闭，未强制迁移和追加审计，避免覆盖已有配置意图。
- RA9：涨跌停代码与测试在 RA8 的同一工作阶段先完成，随后追加独立 RA9 提交补充板块优先注释与北交所 ST 回归覆盖，未改写历史提交。
- C2：当前 Vite/Rolldown 版本不接受对象形式的 `manualChunks` 配置，保留现有 `echarts/core` 按需模块和页面懒加载，改为把 C2 的拆分后最大渲染器分块告警阈值设为 600 kB。Backtest 主分块由 151.70 kB 降至 63.84 kB，入口分块由 295.35 kB 增至 296.97 kB，渲染器分块 533.46 kB 保持独立。
- C4：先交付可复用 DataTable、键盘排序、列显隐记忆和超过 500 行窗口化实现，并保留现有三张业务表的专用交互，避免在无人值守窗口内进行大面积模板迁移。
- C5：统一 JSON 解码和错误包络已接入工作区导入，完整路由子 mux 拆分与 SSE 共享查询留待后续独立任务，避免改变大量既有 handler 的行为。
- C6：完成 `bulkUpsert` 复用、批量日线写入迁移和 `tick-db` 帮助文案修正。`applyRuntime` 三文件拆分未在本轮继续扩大改动面。
- C7：当时先按文件独立提交了 Backtest 路由解析和导航别名拆分；Quote、Predict、CustomStrategy、api.ts 的领域拆分已在 Round8 由 `2e47a70`、`b20520b`、`01c35ea`、`e13bfc3` 完成，统一导出和功能入口保持不变。
- RB3：现金收益率曲线与夏普无风险曲线保持独立，国债观测超过 14 个自然日时固定回退 2%，避免旧观测污染现金余额。
- RB4：财报覆盖达到 1 只即展示四列，并在表头标明覆盖范围，未把覆盖比例阈值继续作为展示门槛。
- RB5：截面版本写入 SQLite `meta`，行情、扩展字段、财报和分红任一写入都会使当前快照失效，避免 CLI 与服务进程之间共享旧截面。
- RB6：首次回填失败只保存按日期计数的重试状态，成功才写完成标志，取消不计失败。
- RB8：风格罗盘截止日采用本地沪深300最新日与当前交易日的较晚者，交易日滞后仍按本地日历序列计算。
- RB9：暗色 `--ink-3` 使用 `#7c879b`、浅色使用 `#475569`，两套背景下小字号对比度均不低于 4.5:1。
- RB10：引导状态由 Overview context 提供，Overview 请求完成前不弹窗，空数据响应才触发首次引导。
  - RC6：主板 ST 的涨跌停幅度在当前没有逐日历史帽子状态时保持 5%，依据 `sim.priceLimitRate` 对主板 ST 名称前缀的现行分支；后续接入逐日帽子数据后再核实历史回放口径。
  - D1：交易日历先采用 SQLite `trade_calendar` 的惰性写入与内置 2026/2027 休市日，日期依据交易所年度休市公告的常用日期整理；数据源健康度只统计当前进程经过 `datasource.GetBody` 的真实 HTTP 请求并在健康页访问时落库，直接使用 `http.Client.Do` 的插件路径暂不纳入统计。
- C2：Vite 8 的 Rolldown 配置采用 `output.codeSplitting.groups` 按 ECharts 模块 400 kB 上限切分，恢复默认 500 kB 告警阈值；实际构建最大独立分块 297.78 kB。
- C4：三张业务表先接入 DataTable 可见路径，旧模板保留为隐藏回退，便于后续逐步清理而不改变操作入口。
- C5：未知 `/api/` 路由统一进入鉴权兜底，500 响应仅返回通用文案和 requestId，原错误写日志；完整领域子 mux 与跨客户端 SSE 查询共享留待后续。
- 本轮真实副本验证：使用当前 HEAD 重新编译 `data/scratch/p7/mt-dev.exe`，以 `-schedule=false -db data/scratch/p7/mt.db -listen 127.0.0.1:8092` 启动，`/healthz` 返回 `dbOk=true`，未登录未知 `/api/` 路由返回 401。副本管理员口令已存在，本轮未修改口令，未做需登录的页面截图。服务已结束，`tasklist` 仅保留既有 `mt-t41.exe`。
- D1–D8：本轮未新增独立投研进阶实现。D8 继续采用现有「展示迁移备份 + 手动确认清理」路径，未引入自动删除或定时保留策略。
- RB7：现有 stockdb 样本只证明 `复权.div=0.41` 与 600000 的每股现金分红量级一致，无法在未启动 stockdb 的情况下完成更多历史样本核实。离线回填对 `div` 做每股现金合理性校验，`<=0` 或 `>30` 的值丢弃并记录日志。每周财报任务仍限制在自选、持仓和市值前 300 只，季度更新后的全市场覆盖需要 CSV 或已运行的 stockdb 补齐。

### Round6 自主决策

- RE1：采用单一 ECharts 分块和集中注册模块。此前的 Rolldown 内部分块会改变 ECharts 构造顺序并直接导致首页崩溃，当前单分块约 655 kB 的 Vite 警告优先级低于运行时正确性，保留默认警告阈值并在阶段记录中说明。
- RE2：桌面端使用 pointer 拖拽分隔条，宽度继续写入现有 localStorage 键；1024px 以下隐藏两侧栏并提供移动端抽屉入口，避免在小屏强行保留三列。
- RD5：人工可读的服务状态提示保留在响应中，原始错误统一由 `writeInternal` 记录并脱敏；requestId 采用进程内原子序号，避免时间戳碰撞和测试不稳定。
- RD6：首次回填失败总次数达到 3 次后停止自动排队，手动清理失败标记即可重新触发。取消状态只对当天生效，超时按失败计次。
- RE4：本轮未把已有通用策略诊断强行改造成温度计专用研究实验室。温度计候选参数集的用户确认、审计和样本外热力图需要单独设计，保留为后续任务。

### Round7 自主决策

- D3：研究实验室复用本地 `job.LoadDays` 与 `backtest.Run`，参数网格在内存中限制为 2,000 组，滚动窗固定按请求的训练、测试和步长切分。候选只通过 `SaveParams(..., activate=false)` 写入参数表，未自动重算分数或切换生效版本。二维热力图与样本外拼接曲线留待下一轮，避免把不完整图表误标为完成。
- D4：因子研究优先使用本地 DuckDB。月度截面从每只证券当月最后一个交易日取值，财报连接严格使用 `published_at < observation_date`。无财报覆盖时返回零样本并在页面显示样本数，不向在线源补拉全市场数据。缓存键包含实现版本，避免旧口径结果复用。
- D5：行业分类先采用仓库已有的本地行业 ETF 清单，Brinson 接口在缺少组合权重时以等权主动贡献展示，完整持仓权重归因留待后续。
- D6：事件日历先复用已落库的 Polymarket 事件，A 股财报、分红和宏观事件没有统一本地来源时不联网批量补齐，保留接口作为后续 CSV 或受限自选/持仓源接入点。
- D7：复合告警单独建表以保持旧 `price_alert` JSON 和 API 兼容。实时引擎先接入价格与涨跌幅条件，均线、RSI、估值和因子排名保留条件模型与收盘评估扩展点，静默时段和冷却在数据库事务中去重。
- RF1/RF2：看盘右栏直接嵌入盘口、告警摘要和笔记组件，左栏通过一条混合 SSE 订阅获取最新价与涨跌幅，桌面端隐藏重复快捷胶囊条，窄屏仍保留移动抽屉。

### Round8 自主决策

- RG1–RG6：按审核意见逐项先补失败回归，再独立修复和提交。首次回填 30 分钟超时计入累计失败，DataTable 改存隐藏列集合，后验收益列关闭排序，错误响应脱敏，风格罗盘读路径不写交易日历，流测试只使用本地 alerts 主题。
- D3：热力图使用候选参数的便宜底仓与合理底仓轴，样本外拼接曲线按滚动测试窗连接并对每窗净值重新基准化，不自动切换参数。
- D5：组合存在时按持仓权重聚合本地行业 ETF 分类，配置效应和选股效应以沪深300近20日收益为基准。缺少可映射行业时保留“其他”类别并使用本地等权回退。
- D6：没有可安全批量使用的免费 A 股事件源，事件日历采用本地财报分红数据、已落库 Polymarket 事件和 CSV 导入。未对全市场联网拉取，页面明确显示降级方式。
- D7：收盘评估复用本地复权日线和已有估值/评分表。当前 `factor_rank` 读取每日股票截面 `factor_rank_daily`，缺失时保持数据不足，不再使用估值分位回退；复合告警触发记录写入现有告警日志表并继续遵循冷却和静默窗口。

### Round9 审核修复与阶段收口自主决策

- RK1：收盘复合告警先完成全部条件取值，缺失数据或单条错误不认领交易日，错误继续带告警 ID 与名称汇总；规则编辑会清空 `last_eval_date`，同日修改可重新评估。
- RK4：含任一收盘专用指标的复合规则整体留在收盘评估路径，不建立跨实时与收盘的混合缓存，避免实时读数与指标日期不一致。
- RK5：连续测试窗使用上一窗实际返回的最后交易日作为下一窗起点，曲线拼接丢弃重复首点；超过长 gap 时保留断点并从当前窗口起点继续。
- RK6：行业 ETF 基准按全部 ETF 行计权，缺少某类收益时该类收益回退总基准；零权重组合返回空归因并显示原因，未映射个股归入其他且显示降级提示。
- RK9：前复权计算遇到零收盘行保留原始行并跳过该乘法链，优先保证有限数值，等待后续数据清洗再恢复连续调整。
- RJ5：本轮不启动浏览器或真实副本服务，避免无人值守红线外的验收动作；浏览器逐页和真实副本核对由 Claude 最终审核完成。Go 与前端离线门禁已在本地完成。
- C7：Quote、Predict、CustomStrategy、api.ts 拆分只移动组件、类型和 endpoint 实现，保留现有统一导出与路由入口。前端构建和单测通过，ECharts 既有约 655 kB 分块警告继续保留。该拆分已由 Round8 提交完成。
- 本轮浏览器验证：使用 `review-1201` 副本登录后访问 11 个页面，控制台 errors 均为 0。RG2 清空 localStorage 后验证普通历史截面列、多因子列，并保存 `data/scratch/p7/_verify/round8/rg2-history-ordinary.png` 和 `rg2-multifactor-asof.png`。

### Round9 自主决策

- RH1–RH9、RH11 按审核意见先补失败回归后独立提交。温度计实验室使用共享原始输入并按候选参数重新计算，取消通过请求上下文和前端 AbortController 传递，单实例锁保证同一进程不重复运行。实时行情批量请求沿用腾讯公开接口，每批最多 50 只并保持 3 秒间隔。
- RH10 当前 HEAD 无法复现。`bb190db` 的独立编译问题属于历史提交依赖后续 handler，未改写历史，仅在本交接记录保留该事实。
- RH11：当时未发现独立因子排名落库表。RL2 已新增每日股票截面 `factor_rank_daily`，综合分在股票截面内做平均秩分位；`factor_rank` 缺失时仍返回数据不足并保持不触发，禁止基金条件。
- 本轮浏览器门禁未完成：Playwright CLI 在本机浏览器守护目录返回 `EPERM`，连接的浏览器控制端也报告 browser access host unavailable。隔离副本 `/healthz` 已返回 `dbOk=true`，服务已结束，未修改生产库或 `mt-t41.exe`。

### Round9 审核修复自主决策

- RI1：收盘告警的 `price` 和涨跌幅沿用不复权收盘价，MA20 与 RSI 使用最后一根 K 线锚定的前复权序列，避免窗口首日变化造成指标漂移。
- RI2：复合告警以 SQLite `last_eval_date` 原子认领收盘评估日期，同日重复调度直接跳过，异常重试留到下一交易日。
- RI3：实时行情没有可靠的前值穿越语义，因此价格和涨跌幅的复合穿越条件在新建时拒绝；收盘指标仍按前一交易日严格跨越阈值判断。当时因子排名表尚未落库而限制新建的事实已由 RL2 更正，当前排名条件仅允许股票并读取 `factor_rank_daily`。
- RI4：Brinson 归因采用本地行业 ETF 等权基准，基准权重按类别累加并归一化，未映射的持仓归入“其他”，其基准收益沿用总基准；配置、选股和交互三项按主动收益恒等式计算。
- RI5：阶段七仍保持待审核，D3、D5、D7 在进度表标记为进行中，roadmap 不提前宣告完成。
- RI6：DataTable 的隐藏列集合保留异步列暂未出现的键，列变化只影响当前渲染，避免模式切换覆盖 localStorage 偏好。
- RI7：温度计热力图保留每个二维坐标的最高候选，样本外窗口首点不再丢弃；窗口间距超过一周时写入断点，由前端插入空值让 ECharts 断线。
- RI8：指数温度计档位复用沪深300分数表，档位 1/2/3 分别对应便宜、合理、昂贵。单条复合告警取值失败会聚合为错误返回并跳过该规则，继续处理后续告警。
- RI9：CSV 事件导入仅接受六位数字且类别匹配的证券代码，按上海时区计算日历范围，导入计数按事务内实际执行的写入行数返回。
- ECharts：TooltipComponent 和 LegendComponent 在当前 ECharts 版本已包含 AxisPointer、普通图例和滚动图例安装，移除重复注册；构建继续保持一个 echarts 分块，实测体积约 654.95 kB。

### 第十一轮审核修复自主决策

- RL1：候选回测按候选参数即时计算 `candidateDays`，不缓存每组完整日线，控制 2,000 组网格的内存；等价合并前先生成热力图，`inertDims` 没有可比较的两组取值时不提示无影响。
- RL2：将选股器与每日排名共用 `store.FactorDefinitions()`，先计算六因子平均分，再仅对股票截面做平均秩分位 0–100；基金没有完整估值和财报字段，不进入 `factor_rank_daily`，复合告警的 `factor_rank` 仅接受股票。
- RL3：把个股同步后的回调门槛命名为 `breadthUpdated` 并显式传递，任何个股或派生广度失败都不发布当日排名完成事件。
- RL4–RL6：保留等价候选的全部热力图格，展开行展示影响结果的阈值和平滑参数，因子排名测试增加旧日期清理断言。排名保留 SQL 已存在，本轮仅补足其回归覆盖。
- RM1：阶段文档以当前代码核实后更正本地因子排名和 C7 拆分状态，阶段七仍保持待 Claude 最终审核；本轮不启动浏览器或真实副本，不运行 StockDB，不修改生产库和 `mt-t41.exe`。

### 第十二轮审核修复自主决策

- RM2：在 Web 层统一把顶层 nil 切片编码为空数组，前端所有数组 GET 请求通过 `requestList` 归一；复合告警面板和告警弹窗各自使用 ErrorBoundary，保留全局路由边界作为最后保护。
- RM4：仓库仅新增 eslint 与 eslint-plugin-react-hooks 两个开发依赖。由于项目未使用 TypeScript ESLint parser，`npm run lint` 先用仓库已有 TypeScript 编译器生成临时 JavaScript，再由 ESLint 执行 Hook 规则，临时目录在命令结束时删除。`rules-of-hooks` error 已清零，`exhaustive-deps` 的 35 条既有 warning 保留为 warning。
- RM5：收盘指标与加密/指数价格混合的新规则直接拒绝。历史规则中的无日线条件返回可识别的“按 false”语义并允许同一规则继续评估，真正缺少本地数据仍不认领交易日，等待补齐后重试；新增回归确认单条规则出错后仍会继续评估后续规则。列表接口追加降级原因字段，不修改历史数据库记录。
- RM6：Brinson 基准只在有收益的类别之间按每类全部 ETF 数量加权。全无收益时沿用零基准，避免引入外部估值或在线数据。
- RM7–RM10：实验室窗口使用日历边界判断 gap，前复权异常行先清理并传递乘数，空组合不显示零权重警告，收盘专用复合条件在列表和编辑器显示评估口径。
- 本轮未启动浏览器或真实副本服务，未运行 StockDB，未写生产库，未结束 `mt-t41.exe`。前端构建、单测和 lint 通过，ECharts 既有约 655 kB 分块警告保留。阶段七仍等待 Claude 的真实副本浏览器复核。

### 第十三轮审核修复自主决策

- RN1：温度计实验室响应改用明确结构体，所有嵌套切片经 Web JSON 编码层递归归一为空数组；`backtest.Result.Benchmark` 未由通用回测填充时，实验室按测试窗收盘序列构造价格基准，保持样本外曲线与策略曲线对齐。未启动浏览器，基准回归仅使用离线夹具。
- RN2：候选循环改为每个参数只调用一次 `engine.Compute`，随后完成全部滚动窗训练和测试。上下文超时提示与用户取消提示分开，测试用只有 `CheapBelow` 不同且事件相同的候选验证样本外收益不同并计数每个候选一次。RN1/RN2 的同一实验室重构集中在 `ab66647`，未改写历史提交。
- RN3：因子综合分的最终百分位改为一次排序后按唯一值缓存秩，保留并列值的平均秩口径。
- RN4：复合告警编辑器按标的类型过滤 `factor_rank`，历史非股票条件在详情中显示不适用提示。
- RN5：CLI `mt sync` 在启动同步前注册 `OnStocksSyncComplete`，与 Web 同步路径一致生成每日因子排名。
- RN6：本轮补齐阶段表和本节记录。历史 `a5acc2e` 混入 RL4、`83c2aed` 在测试补充后形成提交边界的事实保留，不改写历史。
- RO1：Hook 依赖逐条处理，确需保留 `theme` 依赖的位置用单行注释说明 CSS 变量重算并禁用对应规则，其余 `job`、复杂表达式、ref 清理、`allItems` 和 `toggleWatch` 警告按真实依赖修正，`npm run lint` 达到 0 warning。未改变业务入口。
- 本轮未启动浏览器或真实副本服务，未运行 StockDB，未写生产库，未结束 `mt-t41.exe`。阶段七仍等待 Claude 的真实副本浏览器复核。

### 第十五轮审核修复自主决策

- RP1：样本外沪深300基准沿用每个测试窗的价格序列，先按窗首个交易日归一为 1，再按前一窗末值衔接。最后一个不足完整测试月数的窗口继续排除，实验室副标题直接显示最后一个完整测试窗截至日期。回归测试覆盖两个测试窗口，未启动浏览器或真实副本。
- RP2：JSON 归一只处理普通响应容器。实现了 `json.Marshaler`、`encoding.TextMarshaler` 的类型和 `[]byte` 保留原值，纯标量非 nil 切片复用原 backing array，递归深度上限设为 64。达到上限时保留当前值，避免环结构导致归一过程无限递归。
- RP3：删除只被测试使用的 `temperatureLabTestStart` 及其孤立测试。温度计响应测试直接提供 nil 嵌套切片，继续验证统一 Web 编码层输出空数组。
- RP4：因子排名完成回调放入 `job.RegisterFactorRankSync`，`mt sync` 和 Web 服务入口只调用公共注册函数，保留相同的五分钟超时与错误日志口径。补充 Runner 本地注册回归。
- 本轮四个提交均已本地提交，未 push，未启动浏览器或真实副本服务，未运行 StockDB，未写生产库，未结束 `mt-t41.exe`。阶段七状态保持「待 Claude 最终审核」。

### 第十六轮审核修复自主决策

- RQ1：PUT 复合告警省略 `enabled` 时通过独立存储读取继承原值，保留显式 `false` 的更新语义，并对不存在的 ID 返回 404。
- RQ2：`DailyEvaluationNote` 先判断规则是否含收盘指标，再决定是否展示旧实时条件的降级说明，修正审核测试的反向断言。
- RQ3：单条股票 RSI 对目标日原始收盘价做有限正值校验，避免前复权序列过滤无效行后把昨日结果当作当日结果。
- RQ4：watcher panic 通过缓冲失败通道通知主循环，由主循环取消并删除旧订阅后触发 Reload；取消函数和 watcher 的退订均保持幂等。
- RQ5：温度计实验室把无最优结果的窗口视为数据断点并调用 `appendTemperatureGap`，首个窗口没有曲线数据时不虚构断点。
- 本轮未启动浏览器或真实副本服务，未运行 StockDB，未写生产库，未结束 `mt-t41.exe`；全量 Go、指定包 race 和前端构建/测试/lint 均通过。阶段七状态保持「待 Claude 最终审核」。

### 第十七轮审核修复自主决策

- RQ6–RQ8：把拼接曲线图例和完整窗日期放在曲线面板可见区域，热力图色阶标签保留两位小数，优先解决浏览器审核中的可读性和信息可见性问题。
- RQ9：基准序列使用 `[]*float64` 表达缺失点，窗口缺数据时按日期补 `null`，保持前端三条输入数组等长并由 ECharts 自己处理断点。
- RQ10：将窗口结束日按回测的含边界语义统一为 `testTo - 1 day`，仅在最后一个测试窗口已有部分数据但尚未完成时标记排除；数据正好结束在完整窗口末日时不显示日期披露。
- RQ11：文档只记录 RP1 实际覆盖的两个测试窗口回归，不扩写为离线窗口夹具或真实副本验证。
- 本轮按用户红线未启动浏览器或真实副本服务，未运行 StockDB，未写生产库，未结束 `mt-t41.exe`，阶段状态继续保持「待 Claude 最终审核」。

### 第十八轮审核修复自主决策

- RR1：watcher 的重订阅退避使用真实墙上时钟，默认 1 秒起步、指数增长至 5 分钟上限；测试通过字段注入较短间隔只用于缩短离线夹具，不改变生产默认值。连续五次异常隔离 topic，规则结构变化才清除隔离；动态 `last_triggered_at` 不参与订阅规则比较，避免正常触发取消健康订阅。
- RR2：复合告警更新把省略的 `enabled` 作为 SQL NULL 传入 `COALESCE`，避免先读后写覆盖并发修改；更新不存在记录统一映射 404。
- RR3：温度计曲线窗口长度不匹配时在已有曲线末端记录断点，空曲线不虚构首个断点。
- 本轮未启动浏览器或真实副本服务，未运行 StockDB，未写生产库，未结束 `mt-t41.exe`。阶段状态继续保持「待 Claude 最终审核」。

### 第二十一轮审核修复自主决策

- RT1：把告警规则配置集合与交易时段内活动订阅集合分开。午休、收盘和周末只取消 `quote:` 的活动订阅，保留该 topic 的失败次数和隔离状态，交易时段恢复不会重新拉起已隔离 watcher。
- RT2：确认规则确实从配置集合删除时清理健康状态；只有已隔离状态发送 `alert_watch_resumed`，删除尚未隔离的重试状态不产生虚假的恢复提示。暂停快照继续只保存在进程内。
- RT3：前端以 topic 记录已收到的 SSE 事件，异步快照只填补未被 SSE 触碰的 topic，恢复事件的删除语义不会被旧快照重新加入。收盘生产路径继续跳过纯实时规则，但混合实时/收盘规则照常求值并认领交易日。
- RT4：阶段文档保留「待 Claude 最终审核」，本轮不启动浏览器或真实副本服务，不运行 StockDB，不写生产库，不结束 `mt-t41.exe`；最终真实副本浏览器验收仍由 Claude 完成。


### 阶段八自主决策记录

- S1：PowerShell TLS 失败后改用标准库 Go `net/http` 采样器，保留同样的 20/30 秒间隔和 30 分钟窗口，不把失败响应写入缓存。原始响应只放在 `data/scratch/p8/`。
- S2：MAC 板块与资金流超时，因此 T1 保留 CSV 主路径、T2 把资金流降级为可选卡片，T3 暂缓。没有为了 spike 引入 eltdx 或新的第三方依赖。
- S3：以 OKX 作为本机默认可达来源，币安主站 451 只记录并交给后续 X1 做镜像降级。本轮没有改动现有 WS 地址，避免把 X1 混入 Batch S。
- S4：DuckDB 迁移使用新表、复制、删除旧表、改名的单事务，并写入 `crypto_bar_venue_market_v2` 标记。旧读取接口继续取 `crypto.sources` 第一个有数据的现货来源，新增读取接口返回实际 venue。副本迁移不触碰 `review-1201` 和生产库。
- 阶段八 RC/RD：新闻代码关联统一为六位纯代码，交易所市场写入独立列。旧库迁移先删除板块假代码再转换历史前缀。新闻 SSE 只发布新插入或重要度上升条目，断线补齐使用 `first_seen`，分页使用 `(ts,id)` 复合游标。
- 阶段八 RB1/RB2：币安合约 WS 采用运行时健康状态，使用 `/market/` 与 `/public/` 路径。REST/WS 的 451、403 只触发临时短路和镜像降级，恢复探测成功后切回首选，不在配置中写死不可用结论。
- 阶段八 4a：NewsHub 的热重载以取消旧上下文并等待轮询协程退出为边界，`prepare` 与保存串行化。服务增加 `-news=auto|on|off`，默认跟随 `-schedule`，副本验收用 `-schedule=false -news=on`，开发自测可用 `-news=off` 避免外部请求。清理任务首次延迟五分钟。公告默认由 REST 的 `kind=announcement` 单独查看，快讯流通过 `kind=flash` 保留重要度或自选/持仓例外。
- 阶段八第五轮（RI/RJ）：serve 新闻绑定去掉 serveStarted 隐式分支，一次性命令走显式 `enableNewsOnce`；清理挂 NewsHub.Run 根上下文，`SetRetention` 每轮读 `currentCfg`。未读数按统一规则「首屏后新进入当前列表」计：被筛选排除的条目不计，SSE 与补拉共用 ingest 与 seen id 集合，补拉进行中的新触发合并为一轮 pending。RJ5 个股关键词封顶在源侧 3 分同时命中个股关键词时也生效（保守方向）；簇去重只去掉源侧 2 分，关键词/多源加分仍计；汇总稿判断只看标题。`newsMarkerDate` 无后续交易日返回 null 不打标记。副本验证只用 `data/scratch/p8/db`：RI1 90 秒 325 条不变，RJ5 重抓 295 条全局 ≥2 占 6.1%。
- 阶段八第五轮起：编码代理改为 omp（`magpie/qw/qwen4-max`），第五轮约 1.5 小时完成 9 项、门禁一次通过（Claude 第五轮审核确认）。
- 阶段八第六轮（RK/N7/Q-LINK）：N7 推送窗口内容只放内存，进程退出丢失、不补推（规格允许）；dry-run 不写 notify_log 去重记录，避免影响后续真实推送；发送失败的条目转入本渠道窗口摘要补发。副本验证在 `data/scratch/p8/db` 增加一个 kind=dryrun、空配置、无任何外部地址的干跑渠道（kind 未注册，即使误关 dryRun，notify.Build 也必失败，不会发出真实通知），真实渠道数为 0；副本 news.push 现为 enabled=true、dryRun=true，后续副本 serve 验证只会打印不会发送。推送标题按纯文本处理并转义 Markdown 控制字符（钉钉/企微渠道安全），纯文本渠道（Telegram）可能看到反斜杠转义符，属保守取舍。`mt news fetch` 的 FetchOnce 与 serve 的 saveFetched 共用 fanoutChanged，两条路径都接 SSE 与推送。Q-LINK：估值图联动只 setOption dataZoom，不重建 option；估值 option 重建（窗口/PE-PB/主题切换）或重新开启跟随时按最近一次 K 线可见区间重新对齐；分时/分钟线（带 times）不联动；「跟随 K 线」默认开，localStorage `mt-val-follow` 持久化；十字光标日期在估值图范围外时隐藏提示。
- 阶段八第七轮（RL/N8/X1）：RL0a 无进展保护采用「本页无任何新 id 即停」（SSE 已见条目可能使补拉提前结束，下一条 SSE 或重连会再补，保守方向）；后端仅对含 % 的游标 id 再解一次，明文 id 不受影响。RL2 isDailyOrHigher 接受 1d/1w/1M（看盘页当前只有 1d，周/月为后续周期预留）；十字光标日期晚于估值范围末端时映射到最后交易日（审核指定的 <= 语义）。RL3 复位只发生在跟随 true→false 转换，关闭期间 option 重建不动用户缩放。N8 关键新闻窗对历史日期封顶到当日结束；简报日期沿用「最新已打分交易日」口径（副本打分止于 12-01 而新闻已到 12-04，空日占位属预期）；LLM 标签对已标注条目先查库跳过，额度按调用消耗（非法输出也计一次，不重试）；标签颜色沿用 A 股红涨绿跌。X1 可达性按运行时处理：主站 12-03 为 451、12-04 复测 200，候选+短路不写死地址；WS 全部短路时等待最早到期时刻再探测；fapi/fstream 无公共镜像只短路。副本验证只用 `data/scratch/p8/db`，临时 serve（8091）验证完按记录的 PID 结束；本轮未调用任何真实模型接口（全部 httptest 假模型），未启用任何通知渠道。
- 阶段八第八轮（RM/X2）：RM1 模型版简报 JSON sections 去掉「当日关键新闻」节，新闻只进 <<<NEWS ... NEWS>>> 块；新增共用 job.SanitizeNewsBlockText 把块内 <<< / >>> 换全角，简报与 LLM 标签共用。RM2 关闭跟随时 valuationFollowPlan 返回 hideTip+updateAxisPointer leave 动作；RM3 ECharts tooltip 价格按 data.digits、VOL 成交量走 fmtVol 口径、指标副图固定 3 位小数。X2 自主决策：① cmd/mt 空白导入内置 binance 包——此前内置 Go 币安源从未注册进二进制，生产/副本实际用 2026-11-30 的外部 plugin.exe（无 X1 镜像、无 PerpSource）；注册后同名外部插件按 okx 先例让位（pmarket 挂载报「重名」并跳过），现货币安同时获得 X1 镜像降级，属修复 X1 遗留接线而非新行为。② OKX rubik 持仓量仅 USD 口径（返回 [ts,oi(USD),vol(USD)]），币本位 OI 置 0 不虚构。③ oiDays 按 rubik 窗口校验（5m≤2 天、1H≤30 天、1D≤180 天），oiPeriod 归一化为 5m/1H/1D。④ 永续单轮窗口按 20 页×100 根保守估计，首轮取最新一段、历史回填与停机缺口分轮推进；资金费率/持仓量增量从 last+1；K 线增量重拉 2 根覆盖修正。⑤ OKX 请求间隔 120→200ms（满足页间 ≥200ms），rubik 单独 500ms（限速 5 次/2 秒）；币安 fapi 用 GetBodyOnce 单次不重试。⑥ crypto.perp 默认关闭、旧配置缺键按关闭；设置页与前端切换属 X3/X4，本轮不做。副本验证只用 data/scratch/p8/db（7 天小窗口），未新增通知渠道（既有 dryrun 干跑渠道保持原样），现货 306850 行前后不变；未结束 mt-t41.exe，未写生产库。
- 阶段八第九轮（RN1–RN5/X3 后端）：RN3 确认「订阅立即出首帧」为有意设计，只重写测试不改实现。RN4 perp-reset 为显式一次性命令（不做启动迁移）；币安资金费率归整到整秒但翻页游标仍用原始毫秒值。RN5 插件市场 Init 挂载前查内置目录，同名内置源打印说明性日志跳过。X3 自主决策：① crypto.primary 非 auto 时移到读取优先顺序首位（保留合并语义），单一 venue 读取严格不回退不补缺口；REST venue=auto 跟随 primary。② 回退判定用 KlineLastForVenue==0（该 market/symbol/interval 一行数据都没有），请求开始时判定一次；有数据即使窗口为空也只返回该 venue。③ 回填每页一个 100 根窗口（OKX/币安各约 1 个 HTTP 页），单任务 ≤50 页、页间 ≥200ms；已有数据从最早一根继续向前，再次运行可续回填；空页保守结束；任何失败立即结束不重试（451/403 由币安源内部 VenueGate 短路，OKX 无镜像同样直接结束）。④ 回填挂服务生命周期 ctx（AttachLifecycle），不受 -schedule 影响；DELETE 取消独立 ctx，1 秒内停止。⑤ SSE 旧主题 crypto:SYM 是「首选交易所现货」别名：primary=auto 保持多 venue 优先级节流现状，primary 非 auto 只收该 venue 现货；永续不做 REST 轮询只走 WS；crypto_unavailable 事件 10 秒节流，不悄悄换其他交易所价格。⑥ 币安永续 WS 用 fstream /market/ws/<sym>@ticker 每品种一条连接（无公共镜像，451/403 短路）。⑦ 元数据复用 GET /api/crypto：venues=现货源∪已启用永续 venues。⑧ 4h 不支持回填（400）；days 上限按审核口径 1m≤7、5m≤30、15m≤90、1h≤365、1d≤2000。⑨ 本轮不改前端，X3 前端页面与设置页 primary 下拉框放下一轮，接口字段清单见 phase8-plan 审核修复记录 X3 行。⑩ 提交纪律教训：gofmt -w 重排新写行会被提交工具标记待复核而遗漏（store.go 字段、回填测试各一次），已用后续提交补齐；此后提交前必须检查 draft 的 Review 列表并 take。副本验证只用 data/scratch/p8/db（RN4 数字见 phase8-plan），未起副本服务、未改鉴权数据、未启用通知渠道；perp-sync 温和调用 OKX/币安各一轮。
- 阶段八第十轮（RO0/RO1）：RO0 pmws bookTicker 显式声明 u/B/A/e/E/T 冲突键；新增 SetRESTSpot 由采集器 REST 取价后记录参考价，WS 中间价偏差超 20% 丢弃并记日志（每品种 30 秒限频），无参考价保守放行（WS 健康时 REST 不被调用，参考价可能偏旧，但丢弃会触发 REST 回退并刷新参考价，自愈）；不清理库内已有 pm_spot 数据，由用户决定。RO1 只修 decodeBinanceLive 解析（顶层补 p/C、kline 补 T/L/V/Q），不改订阅地址与候选列表。**行为变化**：币安 WS 能解析后，按 venues=[binance, okx] 顺序，旧主题 crypto:SYM 与 auto 主题的实时价会从 OKX 切换到币安（publishLocked 按 venues 优先级节流），并新出现币安的 crypto_bar 事件（此前只有 OKX 的）；币安报价从此带 pct24h。全仓排查其余币安 JSON 解析点（REST 数组/多字符键、Polymarket CLOB、OKX）无大小写冲突；markPriceUpdate 当前无解析代码，X4 接入时须显式声明 p/P。夹具实测与冲突键清单见 docs/crypto-venues.md「RO0/RO1 实时 WS 夹具实测」。
- 阶段八第十轮（X3 前端）：① 顶部行情条（CryptoTickerStrip）保留旧主题 crypto:SYM 订阅，图表与价格标签单独订阅 crypto:VENUE:MARKET:SYM，两条 SSE 互不影响；实时合并与不可用提示共用 matchesChartSource（venue=实际来源、market、symbol 全匹配），venue=auto 时实际来源取返回 source。② REST 价格兜底只在「自动+现货」启用（语义与首选现货价一致），其余组合宁缺毋滥。③ venue/market 解析 effect 以 venueReady 门控 K 线首拉，避免初始/切换时先发默认参数请求再发选定参数请求；切换品种在事件处理器内同步退回不支持的永续，保证一次切换只发一组 K 线请求。④ 回填进度轮询挂组件生命周期，卸载即停；409 时也开始轮询以显示既有任务进度。⑤ 渲染器不改生命周期代码，seriesKey 追加 venue/market 触发缩放复位；资金费率、共振模块未动。⑥ 设置页下拉框放系统 tab（与加密红涨绿跌同区），保存沿用整份 appConfig 合并流程，primary 之外字段原样保留。⑦ 4h 周期不支持回填，入口隐藏。浏览器点验（回退提示、回填进度、永续置灰、primary 热生效）由 Claude 完成；本轮未起副本服务、未改鉴权数据、未启用通知渠道。
- 阶段八第十一轮（RP1）：首屏补拉超时根因是写库段——FetchRange 系列用 context.WithoutCancel 写 DuckDB，6 秒超时只取消拉取、SaveKlines 仍等写锁（启动预热占锁）。修复采用「先读本地 + singleflight 后台补拉 + 最多等 5 秒」：超预算返回本地已有数据，补拉后台落盘、同 venue/market/symbol/interval 不重复跑；to>0 左拖路径保持原样（本轮只修首屏）。新增 store.HoldDuckWriteLock 测试缝（仅测试用，生产不调用）模拟占锁。保守取舍：预算内未落盘的新根不返回，宁可用稍旧本地数据也不阻塞首屏。
- 阶段八第十一轮（RP2/RP3）：RP2 同一事件循环连续点「币安」+「永续」丢失第一次选择——selectVenue/selectMarket 原用闭包旧 venue/market 拼 URL。改为 selectionRef 保存最新选择 + 纯函数 applyVenueMarket 逐次应用，URL 与 localStorage 都从最新结果拼；selectSymbol/onHash 退回现货也同步 selectionRef。纯函数测试断言连续两次变更都保留。RP3 设计意图（实现已一致，仅补文档）：本地设置只记录用户在页面上点选的结果，URL 跳转不写回 localStorage；URL 优先于本地设置，故 URL 进入时页面行为正确而 localStorage 保留上次手动选择。
- 阶段八第十一轮（X4 多空比）：LongShortRatio 做成 PerpSource 之上的可选能力（LongShortRatioSource 类型断言），未实现的源跳过不计错误。OKX rubik 仅比值 [ts,ratio]，多/空占比置 nil 入库 NULL（不用 0 冒充，同 RN2）；币安 longAccount/shortAccount 按原始 0–1 小数存储（字段名 LongPct/ShortPct 但单位是占比小数，REST 与文档已注明）。粒度/天数复用 oiPeriod/oiDays（受 config rubik 窗口校验），同步并入 syncPerp、永续关闭不发请求。crypto_lsr 随 duckSchema 幂等建表（long_pct/short_pct 可空），perp-reset 一并清空、不碰现货。两接口实测 200，夹具入 Git（okx/binance testdata）。
- 阶段八第十一轮（X4 指标聚合）：derivatives REST 与共振信号全部读本地库、不发网络请求。基差不年化（永续无到期日，原稿「按年化」修订），年化只用于资金费率且按相邻时间差中位数推算（不写死 8h，单点置 null）。持仓量叠加同一时刻永续收盘价（oiPeriod→K 线周期映射，无对应 K 线 null）。信号阈值常量集中 crypto_derivatives.go；「任一可评估条件不达阈值即不触发（无条目），缺数据才产出说明条目」避免正费率时刷缺数据噪声。24h 前点位用 nearestIndex（容差 OI 一个粒度、基差 2h）查找，系列未回溯到 24h 前视为缺数据。resonance 的 derivatives 字段聚合各永续 venue 信号，永续未启用/品种未配置为 null，旧字段不变（测试断言）。占比字段 longPct/shortPct 单位为 0–1 小数。
- 阶段八第十一轮（X4 强平流）：只推送不入库。OKX 在现有永续公共连接加订 liquidation-orders（instType=SWAP，decode 按 byInst 过滤已配置品种，side 取 posSide）；币安每品种一条 @forceOrder 连接。币安 forceOrder 8 秒未抓到真实消息，夹具按文档手写并在测试/crypto-venues.md 注明；OKX 25 秒抓到真实消息入夹具。大小写冲突键（顶层 e/E、o 对象 s/S 等）全部显式声明。side 映射：币安 S=SELL→long、S=BUY→short；OKX posSide 直接 long/short。**保守取舍**：OKX sz 为张数，qtyUsd=qty×price 为合约名义价值，币本位换算需 ctVal（本轮未取，避免额外请求与臆造），前端按张数展示，已注明为已知限制。限流：每主题每秒 ≤20 条逐条，超出累计待汇总；flushLiqSummaries 挂交易所 ctx 每 250ms 滚窗，保证消息停止后最后一窗汇总不丢（计数守恒）。liq feed（币安 forceOrder）订阅成功即 received=true，无强平属正常，不触发 RO2 解析 watchdog、不误报不可用；连接失败/短路仍推 crypto_unavailable（永续不可用同时通知 liq 主题）。既有 TestBuildCryptoFeedsPerp 断言更新：币安永续 feed 1→2（新增 @forceOrder）、OKX 加 liquidation-orders 断言（行为新增，意图不变）。
- 阶段八第十二轮（RQ1/RQ2/RQ4/RQ5）：RQ1 OKX 强平 sz 为张数，新增可选 ContractValueSource，建立永续强平订阅时后台 goroutine 对每品种温和取一次 public/instruments 的 ctVal 缓存到 hub（GetBodyOnce 单次不重试，403/451/429 立即停止按取不到处理）；qty=sz×ctVal、qtyUsd=qty×price，CryptoLiquidation.Qty/QtyUSD 改 *float64，取不到 ctVal 置 null 不推送错误数值；汇总只累加非空金额、新增 qtyUsdMissing 计跳过条数。posSide=net 单向持仓按订单 side 映射（sell→long、buy→short）。ctVal 异步取：订阅先建立、ctVal 稍后到达，期间强平数量为 null（保守，宁缺毋错）。实测 BTC-USDT-SWAP ctVal=0.01。RQ2 事件时间早于当前 60 秒以上的旧强平在 dialExchange 丢弃，不推送不计汇总，每连接只记一次日志。RQ4 DerivativesSignal 加 status（triggered/insufficient），缺数据不再被当成触发信号，derivatives 与 resonance 同带。RQ5 币安 forceOrder 真实消息夹具（!forceOrder@arr 抓取，含 ps/st），订阅仍单品种流。
- 阶段八第十二轮（RQ6）：永续同步顺带补齐该交易所自身现货 1h 基差窗口（perpSyncSpotBasis）。只补缺失的已收盘整点槽位：读本地 [now-oiDays, now) 现货 1h，枚举缺失整点，无缺失则不发请求（httptest 计数验证）；有缺失取首末缺失槽位的包络区间一次 FetchRangeVenue（会顺带重拉区间内已有根，SaveKlines upsert 幂等，避免对零散缺口逐根发请求），缺失跨度超 PerpMaxPages×100 根时只取最近保守窗口；页间间隔由源限速 ≥200ms；现货源未安装跳过不报错；永续关闭 syncPerp 不调用故不请求。副本实测币安现货 1h BTCUSDT 最近 7 天 37→167 根、market='spot' 总行数 368060→368191（只增不减）。既有 TestPerpFailureDoesNotAffectSpot 断言由「现货恰 1 根」改「≥1 根」（基差补齐会另补根，行为新增）。
- 阶段八第十二轮（RQ7 预热占锁测量，仅记录不改代码）：在副本 data/scratch/p8/db 实测——① 持有 duckWriteMu 时读查询 6.6ms 即完成，读不被写锁阻塞（读查询不在写锁内）；② MarketBreadthDetail 纯读约 300ms，不是占锁源；③ BuildScreenerSnapshot 冷构建总耗时约 2 分 31 秒（7440 行），其中写锁由 saveScreenerSnapshot 的逐行 INSERT 循环持有，实测约 9ms/行（500 行 4.48s），7440 行约 67 秒——这才是加密 SaveKlines 启动预热期间等写锁的根因。结论：不属于「读查询被放在 duckWriteMu 内」的简单情况，按 RQ7 规格不改代码、只记录。潜在优化（本轮不做、超出 RQ7 授权）：saveScreenerSnapshot 改批量 multi-row VALUES（参照 SaveKlinesMarket chunk=400）可大幅缩短持锁时间；或把快照保存移出预热关键路径。临时代码已删除，未提交。
- 阶段八第十二轮（RQ3/X4 前端）：RQ3 onHash 用纯函数 hashVenueMarketChange（URL 优先、缺失保留当前、复用永续退回），与 selectionRef 不同才更新状态、不写 localStorage（RP3），退回提示即使选择未变也显示；同品种 URL 改 venue/market 生效，一次跳转一组 K 线请求。X4 合约指标面板 CryptoPerpPanel：元数据新增 perpVenues（面板交易所只列 perp.venues，区别于 venues 并集）；panelVenue 默认跟随页面 venue（auto→perp.venues[0]），面板内切换不改页面 venue/URL；derivatives 请求 effect 依赖仅原始值 symbol/venue/days/perpOk，一次一请求。四图用现有 EChart（未改其生命周期，echarts 单分块不切分）；price null 用 connectNulls:false 断开；空序列渲染「暂无数据」占位不建 ECharts。信号只把 triggered 渲染徽标（面板顶部 + 周期共振条 DerivativesBadges），insufficient 仅面板灰字。强平流 useLiveStream 单主题 crypto:liq:VENUE:SYM，切换 venue/symbol 清空列表并重建唯一订阅；近 5 分钟多/空合计只累加非空金额（汇总行无方向不计入），30 秒低频刷新衰减。保守取舍：强平金额合计只统计逐条事件（限流汇总无 long/short 拆分，无法归属方向）；基差 <24 点提示含空序列。浏览器点验由 Claude 完成；本轮未起副本服务、未改鉴权数据、未启用通知渠道。
- 阶段八第十三轮（RS1–RS5）：RS1 合约面板时间统一 Asia/Shanghai（新增纯函数 liqTimeLabel/chartTimeLabel，弃用 toISOString）；RS2 基差不足阈值改 days×24×0.8（days 缺省 7），1 天窗口不再必然误报；RS3 强平方向短标签「多爆/空爆」+title 全称+各列 nowrap。RS4 ctVal 失败重试的保守取舍：OKX REST 侧原本没有 VenueGate 记录（只有 WS 地址有），用独立键 `okx-rest-instruments` 复用同一 venueGate 与 30 分钟冷却，403/451 短路期内等待到期不额外重试；其余失败按 10 分钟重试直到成功，已成功品种不重取。RS5：RQ6 把 `TestPerpFailureDoesNotAffectSpot` 断言从 `len(ks) != 1` 放宽为 `< 1` 的原因——该测试用 fakeSpotSource（任意窗口返回 1 根）验证「永续失败不阻塞现货落库」；RQ6 之后同一轮 SyncOnce 里 perpSyncSpotBasis 会为该交易所现货 1h 基差窗口额外补缺失整点槽位（假源对补齐窗口同样返回根），现货落库根数不再恒等于 1。测试意图（现货必须正常落库）不变，故放宽为 ≥1 而不是删除断言。
- 阶段八第十三轮（T1）：TDX MAC 行业/概念板块映射自主决策。① 现状澄清：仓库中不存在行业 CSV；改造前 computeBrinson 的个股→行业映射只有「持仓代码命中 SectorETFRadar 的 ETF 代码表」一条路，个股代码永远命中不了 ETF 代码，全部归「其他」。T1 后三级回退：TDX 主行业（tdx）→ ETF 雷达代码匹配（etf，原有来源）→ 其他（none），接口新增 holdings[].industrySource 供核对。② 主行业判定：个股所属行业板块中成分股数量最少（层级最细）的一个，并列取板块代码字典序最小；不逐股调 MACSymbolBelongBoard（全市场 5000+ 次调用超出上限），用 board_member 计数即可。③ 整体替换按范围：只替换本轮成员抓取成功的板块（失败板块旧成员保留），只删除列表完整类别中本轮未出现的板块；截断（调用上限 3000）或连续 10 个板块失败（疑似断连）本轮不落库，旧数据完整保留。④ MAC 主站拨号成功不代表协议可用（实测 3 台中 1 台接受 TCP 但立即断连）：NewMACBoardClient 逐台用一页轻量板块列表探测后选用，两类列表首轮全失败再重建连接重试一次。⑤ TDX 行业没有对应 ETF 收益序列，归因收益按基准收益计算（与原「其他」口径一致，不虚构收益）；TDX 行业独立成类，基准权重为 0。⑥ MACCapitalFlow 本轮不接（留 T2）；T1 前端展示留下一轮与 T2 一起做。⑦ 源健康 host=tdx-mac（TCP 协议无 HTTP URL），超时/断连/空返回均计失败。
- 阶段八第十四轮（RT3）：`board_member.stock_code` 只存六位纯代码（不带市场前缀）。当前假设：A 股个股在北交所（43/83/87/88/920）与沪深（000/001/002/003/300/301/600/601/603/605/688/689）之间没有撞码，六位代码可唯一标识一只个股，故板块成分、主行业判定、`StockReturns20D` 与 `BoardEqualWeightReturn20D` 都以六位代码为键。将来若把指数（如 000001 上证指数与 000001 平安银行撞码）或 B 股（沪 900xxx／深 200xxx）纳入成分，六位代码会与个股或跨市场撞码，必须给 `board_member` 增加市场列（sh/sz/bj）并把主键改为 `(board_code, market, stock_code)`，读取侧（BoardMembers/StockPrimaryIndustries/StockReturns20D/BoardEqualWeightReturn20D）同步按市场过滤。本轮不改表结构，仅记录该假设与升级路径。
- 阶段八第十四轮（RT1/RT2）：RT1 归因个股收益改用自身近 20 交易日复权收益（`StockReturns20D`，本地 `stock_bar` close×mult 链式前复权，与 SectorETFRadar/选股器同口径，不用后复权），TDX 行业基准改用成分等权 20 日收益（`BoardEqualWeightReturn20D`，≥5 只有效、>500 只按代码升序取有数据的前 500 只控制读取量），无效退回整体基准；基准权重 0 的类别不再出现 br=0；响应新增 `benchmarkReturnSource`（etf/tdx_members/benchmark）。个股缺自身收益退回类别基准并 warning。`computeBrinson` 增 stockRet20/boardRet20 参数，nil 时退回基准（既有测试补 nil,nil 意图不变）。RT2 板块同步失败按 1h→24h 指数退避（仅内存、重启清零），成功清零恢复每天一次；Run 每轮检查抽为 `runOnce` 便于假时钟确定性测试。
- 阶段八第十四轮（T2）：TDX 资金流/异动/涨跌排行后端自主决策。① 按需拉取+短缓存（交易时段 60s、非交易 30min、失败 ≤60s）+singleflight，`call` 统一串行+≥350ms；资金流走 MAC 专用主站、异动/排行走普通行情主站（S2 实测可用），失败记源健康 tdx-mac/tdx-quote、出错断开下次重连。② **异动协议实测为正序**（index 0=开盘集合竞价 09:15）、单次上限 600 条、最新在列表尾部（收盘时深市总量约 1.7 万，start=20000 返回空）；原 start=0 取到的是开盘批次而非盘中最新。`latestUnusual` 用指数探测找第一个空偏移+二分收窄到一页覆盖末尾+取尾页定位尾部，探测次数上限 24（正常 ≤17），缓存有效期内只跑一次、singleflight 合并并发——「同一参数组合只请求一次」理解为一次拉取操作（含若干 paced 协议包），而非单个协议包。③ 异动 REST 与新闻源共享同一 unusual 缓存；沪深各取最新一批合并倒序，任一市场失败整体 available:false（不把半个市场当完整结果）。④ 排行一次调用取回九榜共享缓存，REST 只暴露 rise/fall/amplitude/speed/volumeRatio/commissionRatio/turnover 七组（跌速/负委比暂不暴露），非法 type 400。⑤ 资金流仅接受 6 位股票代码（ETF 400），flow 单位元。⑥ 异动新闻源 tdx_unusual 默认关闭（旧配置缺键视为关闭），只在交易时段 60s 采集（非交易时段 Fetch 不发请求），ID=代码:类型:分钟 稳定去重；`prepare` 对其固定 importance=1、以 ID 独立成簇、不计分加成不跨源聚类不参与重要度回补，保证达不到推送阈值（即使关联自选+关键词标题）。⑦ 交易时段判断统一到 `datasource.InCNTradingSession`（web.isCNTradingSession 委托复用），TDXMonitor 再叠加 trade_calendar 交易日判断。⑧ 前端新闻源开关列表本轮未做（T2 前端下一轮），用户暂可通过 app_config 的 news.sources 加入 tdx_unusual 启用。⑨ 副本验证只用 data/scratch/p8/db，未改鉴权数据、未启用通知渠道、未调用真实模型；实测温和（四接口各一次+异动尾部语义探查），原始样例在 data/scratch/p8/t2/。
- 阶段八第十五轮（RU1/RU2/T1 展示/T2 前端/T3）：① RU1 舍入放在数据源转换层（float32→float64 噪声根源，`convertTopBoardItems`），价格 2 位/指标值 4 位，job/web 假客户端测试不受影响。② RU2 尾部偏移记忆按「市场+上海日历日」键控；盘中列表只增不减故从记忆偏移直接取页；跨日、空页失效、页数超上限（丢弃记忆）回退完整探测；假客户端计数 24 次探测≈8.0s→同日第二次 2 次≈0.3s。③ T1 板块接口复用 StockPrimaryIndustry/StockConcepts（与归因口径一致），updatedAt 取返回板块最大同步时间；6 位数字校验复用 reFundCode 模式。④ 前端自主决策：首页卡片开关沿用 ui/modules 机制，新键 tdxUnusual/tdxTopBoard 默认 true（App 初始/加载/事件三处合并缺省，后端 DefaultUIModules 不改，缺键=显示）；前端无交易日历，自动刷新按北京时间工作日时段保守判断（09:30–11:30/13:00–15:00 含起点不含终点），节假日误轮询由后端非交易 30min 缓存兜底；资金流面板用本地折叠状态（不进 rightSections 持久化），展开才请求；新闻源列表 UI 此前不存在，本轮在设置页 notify tab 新增「新闻采集源」面板，sources=null 按后端默认启用集合显示、保存写显式列表（整份 saveAppConfig 只改 news.sources）；归因「行业来源」同类别取首个持仓的 industrySource，无持仓类别显示 —；异动/排行名称跳转固定 kind=stock（两接口只覆盖 A 股个股）；卡片懒加载用 IntersectionObserver（项目首例，命中即断开），无 IO 环境降级直接加载。⑤ T3 不做：扩展行情无港股/商品期货/国债期货真实代码，股指期货可取但全球市场页暂不需要；重启条件见 phase8-plan 进度表 T3 行。⑥ 本轮未起副本服务、未改鉴权数据、未启用通知渠道、未调用真实模型接口；浏览器点验由 Claude 完成。
- 阶段八第十六轮（RV1/RV2 与收口）：RV1 过滤放在 `job.TDXMonitor.latestUnusual`（取尾之后、截取之前），REST `/api/tdx/unusual` 与新闻源 `tdx_unusual` 共用，前端无需改动。纯函数 `unusualStockCode` 按审核口径：沪 60/68、深 00/30、北交所 4/8/92（43/83/87/88/920），剔除 880/881 板块指数与 399 指数系列；B 股（900/200）、ETF/LOF 同样不保留（保守方向，两接口只覆盖 A 股个股）。尾部个股不足请求条数时向前多取一页补齐，仍受探测上限 24 约束；过滤原地压缩复用本轮新取切片。2026-12-04 17:13 温和实测一次（非交易时段，7.4 秒，50 条无 880/881/399 代码，结果 `data/scratch/p8/rv1/rv1-unusual-probe.json`），spike 代码跑完即删未提交。RV2 `hotReloadKeys` 只补 `news`（新闻配置保存后实际经 `a.news.Reconfigure` 热生效），`restartKeys` 不变；前端只消费接口返回数组，无需改动。收口文档只写有出处的事实；真实 LLM 接口与真实推送渠道未在生产验证。本轮未启动浏览器或副本服务（浏览器验收由 Claude 完成），未运行 StockDB，未写生产库，未结束 `mt-t41.exe`。

### 阶段八生产验证清单（用户在生产环境自行确认）

**建议的升级前备份步骤**：

1. 按 deploy.md 停止常驻 `mt.exe`（只停自己的服务；**不要动 `mt-t41.exe` 及其采样库**）。
2. 复制三库 `data/mt.db`、`data/market.duckdb`、`data/tick.duckdb` 到 `data/backup/mt-before-p8-<日期>/`（配置 `app_config` 与管理员口令哈希在 `mt.db` 内，备份该库即备份配置）。
3. `CGO_ENABLED=1 go build -o mt.exe ./cmd/mt` 重新构建后启动，观察首次启动的迁移日志；异常时用备份副本恢复。

**升级后第一次启动需要确认的事项**：

1. `crypto_bar` venue/market 迁移（标记 `crypto_bar_venue_market_v2`）：建新表→复制→改名单事务，幂等、失败回滚保留旧表。确认迁移前后行数一致（副本实测 20 组 `(symbol,interval)` 行数一致、BTCUSDT 1d 抽查 50 根逐字段一致；第一次打开约 545ms、幂等重开约 38ms）。
2. `crypto_oi.oi` 可空迁移：旧库 Open 时经 PRAGMA 检查幂等 `ALTER COLUMN oi DROP NOT NULL`（RN2）。OKX 持仓量币本位口径为 NULL、REST `oi:null` 属正常，面板用 `oiUsd`。
3. 新表幂等建表：`news_item`/`news_code`/`news_llm_usage`、`board`/`board_member`、`crypto_funding`/`crypto_oi`/`crypto_lsr`。
4. `news_code` 历史代码规范化迁移带完成标记，重复启动不再全表重写（RH1）。
5. 币安现货改由内置 Go 源负责：同名外部 plugin.exe 让位，日志「内置源优先，跳过外部插件 <id>」属正常说明，不是挂载失败（RN5/X2）。
6. 实时价来源变化：`venues=[binance,okx]` 时旧主题 `crypto:SYM` 与 auto 的实时价从 OKX 切到币安，并新出现币安 `crypto_bar` 事件（RO1 行为变化，币安 WS 解析修复后按 venues 优先级节流）。
7. 新闻采集默认开启（`news.enabled=true`、9 源对外轮询，`-news=auto` 跟随 `-schedule`）；不需要时设置页关闭或 `-news=off`。突发推送、LLM 标签、金十、`tdx_unusual` 默认关闭，打开方法见 phase8-plan 收口记录。
8. 若升级前曾运行阶段八开发版二进制并开启过永续、写入过旧口径数据（OKX 永续成交量张数口径、币安资金费率毫秒抖动）：`mt crypto perp-reset -db <路径>` 先预览行数、加 `-yes` 清空永续三表后 `mt crypto perp-sync` 重灌（RN1/RN4，不触碰现货）。从阶段七直接升级且未开过永续则无此数据、无需操作。
9. `pm_spot` 历史错值未清理（RO0 修复前 bookTicker 大小写冲突写入错误中间价）：新数据有与 REST 参考价偏差超 20% 丢弃保护；历史行是否清理由用户决定。
10. 首次启动预热占用 DuckDB 写锁约 67 秒（RQ7），加密首屏有 5 秒预算返回本地数据兜底（RP1）；TDX 板块首轮同步约 6–7 分钟（副本实测 413.6s/381.2s），跟随 `-schedule` 每日一次，也可手动 `mt tdx boards-sync -db <路径>`。
11. 真实推送渠道与真实 LLM 接口未在生产验证（N7 仅副本 dry-run、N8 全部 httptest 假模型）：开启 `news.push`/`news.llmTags` 后请小流量自行确认；浏览器逐项验收由 Claude 在副本完成。

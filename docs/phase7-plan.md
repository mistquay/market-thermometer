# Market Thermometer 阶段七实施方案（审查修复 + 真实数据闭环 + 工程地基 + 投研进阶）

> **编制日期**：2026-12-01 晚  
> **审查基线 Commit**：`163aa90`（阶段六 `T6.1`–`T6.18` 全部勾选）  
> **审查方式**：四路只读代码审查（数据管道 / 量化引擎 / API·安全·插件 / 前端），并用生产库副本（`data/scratch/review-1201/`，端口 8091，`-schedule=false`）实测各页面。  
> **适用对象**：Codex（开发）+ Claude（审核）  
> **纪律**：严格遵守根目录 [AGENTS.md](../AGENTS.md)。每个编号任务单独提交一次，提交前跑通门禁（`gofmt -l ./cmd ./internal` 为空、`go vet ./...`、受影响包 `go test -count=1`、涉及前端时 `cd web && npm run build`），然后在本文底部进度表勾选并写一行验证说明。**严禁 `git push`。**

---

## 0. 本期要点与执行规则

### 0.1 审查得出的四个核心判断

1. **阶段六的验收大量依赖合成数据**，真实库里有几块功能是空的或者过期的：
   - 财报与分红覆盖 `0 / 5,231`，选股页的 ROE、股息率、净利同比、负债率四列全部显示「—」；多因子打分里的质量、红利、成长三个维度实际上没有数据。
   - 海外与宏观指数覆盖 `0 / 7`，跨市场走势没有数据。
   - 风格罗盘的「大盘/小盘」「科技/核心」两组停在 `2026-11-19`，但数据新鲜度页显示境内宽基 `8/8` 已是最新，界面也没有任何过期提示。
   - 数据页的「沪深300 收盘价」行显示主源为东财、覆盖 `2026-11-20 ~ 2026-12-01`、共 8 天、状态「最新」。这正是 T6.1 修的那个问题在展示层的残留：打分已经合并了多源，但展示仍按单一来源统计。
2. **核心策略跑输自己的基线，而首页仍给出「目标仓位 100%」**。真实数据回测 2014-01 ~ 2026-12：「估值底仓 + 温度计加减仓」+68.1%，「纯估值档」+111.0%，「200 日均线择时」+99.5%，「买入持有」+75.8%；默认交易费率 0 bps，基准是不含分红的价格指数，空仓部分收益按 0 计。需要做一次诚实的模型体检和口径修正（见 Batch B、D）。
3. **安全与一致性有几处真实缺口**：模拟盘风控可被并发绕过；插件市场允许 http 明文下载、不强制校验 SHA256、可以覆盖内置插件；改口令后旧会话仍然有效；Windows 下快照名 `...` 会删除整个快照目录。
4. **前端已经能用，但缺少地基**：请求竞态有 6 处以上，缺失值被显示成假数字，红涨绿跌在加密页混用，数字格式化散落在 246 处 `.toFixed` 调用里，首屏 echarts chunk 533KB，侧栏 13 项。

### 0.2 执行顺序与审核节奏

```
Batch A（P0/P1 正确性与安全，约 12 项）→ Claude 审核 → Batch B（真实数据闭环与口径，约 9 项）→ Claude 审核
→ Batch C（工程与交互地基，约 8 项）→ Claude 审核 → Batch D（投研进阶方向，按剩余额度挑做）
```

- **先复现再修**：本文的问题有两种来源。一种是 Claude 亲自核实的（量化 Q1–Q3，以及 Batch B 中所有「现象」：都在真实副本上实测过）；另一种是审查代理读代码报告的（其余各项，行号可能有偏差）。对每一项，Codex 都要先写一个会失败的测试或复现脚本，再动手修。如果复现不了，就在进度表里写「无法复现」并附上原因，**不要硬改**。
- **用户已拍板的决定（2026-12-01，本期按此执行，不再询问）**：
  1. **接受**：`A9` 的 Q2 / Q3 会改变历史回测数值，也可能改变首页「模型目标仓位」和线上信号。照修，并在提交说明里写明修复前后的对比。
  2. **离线数据优先**：`B2` 的数据来源按以下优先级：
     - 先用本地离线数据。例如 free-stockdb（`127.0.0.1:7899`）的 `复权` 表里有每股分红 `div`，可以推导现金分红和股息率；如果 stockdb 里有财务相关的表，也优先使用。注意：只有在用户自己已经启动 stockdb 时才能访问；严禁运行它的二进制文件；严禁发 `k1=*` 全市场查询，必须逐只查询。
     - 其次用 CSV / 文件导入通道。
     - 在线东财只作为补充：范围仅限自选、持仓和选股前 N 只（N ≤ 300），按 `docs/handoff.md` 和腾讯 / 东财的封禁阈值限速，分批进行，失败后进入冷却；**不做全市场在线批量拉取**。
     - 海外指数只有 7 条序列，允许在线低频补齐。
  3. **兜底 GitHub 组织不属于用户**：`A3` 中删除 `manager.go:150` 默认内置的第三方插件源，并关闭首次启动时的自动安装推荐插件（`:176`）。已安装的插件不动。
  4. **接受**：安装第三方插件时要求再次输入口令（`A3` 第 6 点）；修改为公网监听时需要额外确认（`A4` 第 7 点）。
- **无人值守模式**：用户要求整夜连续执行，**Codex 不得停下来向用户提问**。遇到本文没有覆盖的取舍，按「安全、保守、向后兼容、离线优先」自行决定，并把决定和理由追加到 `docs/handoff.md` 的「阶段七自主决策记录」小节。仍然**绝对禁止**的操作：`git push`、写生产库、结束 `mt-t41.exe`、运行 stockdb 二进制、新增付费服务、引入重量级新依赖、开启实盘下单。
- **Codex 每做完一个 Batch 就结束本轮会话**，结束前在进度表下方的「批次交付记录」写明：提交列表、门禁结果、真实数据验证截图或数值，以及跳过的项和原因。Claude 审核后会启动下一轮会话，把审核意见和下一批任务一起交给 Codex。
- 审核未通过的项由 Codex 按审核意见追加 `fix(...)` 提交，**不要 amend 或 rebase 已有提交**。
- 如果额度紧张，按任务编号顺序做，Batch A 和 B 优先于 C 和 D。

### 0.3 真实数据验证规范（本期新增，强制执行）

- **严禁结束 `mt-t41.exe`，也不要碰 `data/scratch/t41-shadow-20261130/`**：那是一个正在运行、为期 342 小时的 Polymarket 采样任务（`T4.1`）。只能结束自己启动的 `mt-dev.exe` 或用户明确同意结束的 `mt.exe`。
- 复制前先确认没有进程正在打开 `data/mt.db` 和 `data/market.duckdb`（`mt.exe` 在运行时，要先征得用户同意再停掉它），否则复制出的文件可能损坏。如果存在 `mt.db-wal` / `mt.db-shm`，一并复制。然后把副本放到隔离目录里启动：

  ```bash
  mkdir -p data/scratch/p7 && cp data/mt.db data/market.duckdb data/scratch/p7/
  sqlite3 data/scratch/p7/mt.db "UPDATE notify_channel SET enabled=0; UPDATE price_alert SET enabled=0;"
  CGO_ENABLED=1 go build -o data/scratch/p7/mt-dev.exe ./cmd/mt
  ./data/scratch/p7/mt-dev.exe serve -schedule=false -db data/scratch/p7/mt.db -listen 127.0.0.1:8092
  ```

  > 必须先禁用副本里的通知渠道和告警，否则开发实例会往用户真实的 webhook 推送消息。
- 凡是涉及「数据展示 / 回测数值 / 页面渲染」的任务，**验收必须包含一次真实数据副本上的核对**（数值或截图）。合成数据只能用于单测。
- 严禁写 `data/mt.db`、`data/market.duckdb`、`data/tick.duckdb`；严禁启动 `stockdb`；联网同步要遵守限速（腾讯 / 东财封禁阈值见 `docs/handoff.md`）。

---

## Batch A：P0 / P1 正确性与安全修复（最高优先级）

### A1 全进程唯一模拟撮合实例 + 风控检查与落库同事务
- **Commit**：`fix(pmtrade,sim): share a single broker and run risk checks inside the order transaction`
- **问题**：
  - `internal/pmtrade/pmtrade.go:58,113` 只靠实例自己的锁串行下单。
  - 但进程里有多个 Sim 实例：`cmd/mt/main.go:595`（影子 broker）、`internal/web/server.go:97`，并且 `server.go:133` 每次热重载都会新建一个。
  - 后果：auto_sim 自动单和人工 / 人工审批单同时下到同一账户时，都能通过现金和日限额检查，导致超买。
  - 同类问题：`internal/web/pmsim.go:20,39,99,165` 读取 `s.pmSim` 不加锁，而 `server.go:133` 加锁写入，存在数据竞争，可能读到 nil 导致 panic。
- **修法**：
  1. 在 `cmd/mt` 只构造一个 broker，通过 `web.Options` 和 shadow 注入；热重载时复用这个实例，不再新建。
  2. 把 `place` 的「状态回放 → 风控检查 → 写库」放进同一个 SQLite `BEGIN IMMEDIATE` 事务。
  3. `s.pmSim` 统一走加锁的 getter，一个请求只取一次。
  4. 同时检查 A 股模拟盘 `internal/sim` 下单路径是否有相同模式，如有一并修复。
- **验收**：新增并发测试（20 个 goroutine 同时下单，总额超过现金），断言成交总额不超过现金、日限额不被突破；`go test -race ./internal/pmtrade/... ./internal/sim/... ./internal/web/...` 全绿。

### A2 熔断告警上下文修复 + Polymarket WS 重连退避
- **Commit**：`fix(pm): detach breaker alerts from request context and back off websocket reconnects`
- **问题与修法**：
  1. `internal/web/pmsim.go:197` 执行 `go SendAlert(r.Context(), …)`，handler 返回后 ctx 立即被取消，告警基本发不出去。改为 `context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)`。
  2. `internal/job/pmws.go:159-162,242-245` 拨号成功就重置 backoff，读取返回后立即重拨；`:238-240` 写失败直接 `continue`。如果服务端握手后立刻断开，会形成热循环，有被封 IP 的风险。参照 `liveexchange.go:86` 修改：**收到第一条有效数据后**才重置 backoff，每次重连前按 backoff 加 ±20% jitter 等待。
- **验收**：用 httptest WS 服务端模拟「握手后立即关闭」，断言 5 秒内重连次数 ≤ 4；告警测试断言 handler 返回后告警仍然送达。

### A3 插件市场信任模型收紧
- **Commit**：`fix(plugin): require https and sha256 for marketplace installs and forbid overriding builtins`
- **问题**：roadmap 规定「Web 不能修改可执行路径」，但插件市场实际上绕过了这条限制：
  - `internal/plugin/market/manager.go:260` 的 `AddSource` 接受任意 URL 和本机目录；
  - `:348`、`:397` 允许 http 明文下载；`:959` 的 SHA256 可以不填；
  - `internal/plugin/ext/adapters.go:41,93,106,111` 的 `replace=true` 允许清单覆盖同名内置插件，例如插件名叫 `notifier/telegram` 就能接管已保存渠道的 token；
  - `:466` 没有校验 `entry.ID` 与 `mf.ID()` 是否一致；
  - `:389` 的 `git clone` 没有加 `--`；
  - `ext/process.go:247` 让子进程继承全部环境变量，第三方插件能读到 `MT_RESEARCH_AI_API_KEY`。
- **修法**：
  1. Web 端只接受 `https://` 源；本地目录源只能通过 CLI（`mt plugin add-source`，没有就新增）添加。
  2. 下载必须带 SHA256，校验不通过就拒绝安装。
  3. 禁止外部插件与内置插件（Builtin）重名，并要求 `mf.ID() == entry.NormalizedID()`。
  4. `git clone -- <url>`，并只允许 `https://` 协议。
  5. 子进程环境改为白名单：`PATH`、`SYSTEMROOT`、`TEMP`、`TMP`、`PYTHON*`、`HTTP(S)_PROXY`，以及插件清单里显式声明的变量。
  6. 安装或升级第三方源插件时，要求再次输入管理员口令。
- **已决定**：`manager.go:150` 的兜底 GitHub 组织不属于用户。删除这个默认源，关闭首次启动 `:176` 的自动安装；已安装的插件和用户手动添加的源都保留。
- **验收**：单测覆盖 http 源被拒、缺 SHA256 被拒、与内置插件重名被拒、ID 不一致被拒、子进程拿不到未列入白名单的环境变量。

### A4 Web 鉴权与会话加固
- **Commit**：`fix(web): host allowlist, revoke sessions on password change and harden setup`
- **问题与修法**：
  1. **DNS rebinding**：`internal/web/auth.go:89` 只比对 Origin 和 Host。在 guard 中增加 Host 白名单：`localhost`、`127.0.0.1`、`[::1]`、配置的 `listen` 主机名，以及新增的可选配置 `allowed_hosts`。
  2. **改口令后旧会话仍有效**（`config.go:121`）：store 新增 `DeleteAllSessions`；改口令时清空 `web_session`，并给当前请求重新签发会话。
  3. **首次初始化竞态**（`config.go:53` 与 `store/appconfig.go:90`）：改为 `INSERT … WHERE NOT EXISTS`，冲突时返回 409。
  4. **登录限速 map 不清理**（`auth.go:63`）：加定期清理。另外，由于本机请求全部来自 127.0.0.1，按 IP 限速会让攻击者把管理员锁在门外，需要改为「按 IP 计数 + 全局计数」并设置较短的冷却时间。
  5. 静态页面加 `X-Frame-Options: DENY`，以及 `Content-Security-Policy: frame-ancestors 'none'`。
  6. `audit.go:27` 中不需要鉴权的 healthz 不再返回 `dbError` 原文，只返回 `ok` 或 `degraded`。
  7. 修改监听地址（`config.go:161-204`）为非回环地址时，要求请求体带 `confirmPublic: true`，前端弹出风险确认。
- **验收**：httptest 覆盖：伪造 Host 返回 403；改口令后旧 cookie 返回 401；并发 setup 只有一个成功；healthz 不泄露错误原文。

### A5 文件与敏感信息泄露修补
- **Commit**：`fix(store,web): reject dot-only snapshot names, redact proxy credentials and per-route body limits`
- **问题与修法**：
  1. `internal/store/storage_ops.go:120` 的快照名正则允许 `...`。在 Windows 上 `snapshots\...` 会解析成 snapshots 目录本身，导致 `DELETE /api/storage/snapshots/...` 删除全部快照。正则改为「首字符必须是字母或数字，且不能以点结尾」，并用 `filepath.Rel` 二次校验路径确实在快照目录内。
  2. `internal/web/config.go:208` 把含 `user:pass` 的 httpProxy 原样写进 `audit_log`，`/api/audit` 也会返回。记录前去掉 userinfo。另外检查其它审计和日志点有没有同类问题。
  3. `server.go:337` 的全局 1MB 请求体限制先于 `workspace.go:40` 的 5MB 生效，所以超过 1MB 的工作区导入一定失败，报错文案却写「5MB」。改为按路由设置上限。
  4. `notify.go:161` 删除推送渠道、`pmsim.go:141` 删除账户时补写审计日志。
- **验收**：Windows 下 `...`、`..`、`.` 均返回 400，快照目录保持完好；审计接口不出现代理口令。

### A6 Runner 运行时配置无锁竞态 + 打分写库原子化
- **Commit**：`fix(job): snapshot runtime config per job and persist score bundles atomically`
- **问题**：
  1. `internal/job/sync.go:122-131`、`breadth.go:30-38`、`funds.go:19` 的各个 Set 方法写 `r.start`、`r.stocks`、`r.funds`、`r.skipFunds`、`r.fundNAV` 时不加锁，而同步 worker 在并发读取这些字段。全市场同步运行期间如果用户保存配置，会触发 `cmd/mt/main.go:367` 的 Reload → `applyRuntime`，出现撕裂读，或同一次同步中途换了数据源链。`applyRuntime` 本身也没有串行化。
  2. `score.go:135-151` 的 `ReplaceScores`、`UpdateStates`、`ReplaceEvents`、`PruneDerived` 是 4 次独立写入，读者可能看到新分数配旧状态；`config_cmd.go:107`、`main.go:1145`、`web/backtest.go:81` 还可能与 Runner 并发调用 Score。
- **修法**：
  1. 把这组字段收拢成不可变的 `runtimeCfg`，用 `atomic.Pointer[runtimeCfg]` 存放，Set 方法整体替换；每个任务在 `begin()` 时取一次快照，整个任务期间只用这个快照。
  2. `applyRuntime` 加 `a.reloadMu`；删除没有调用方的 `SetHub`。
  3. store 新增 `ReplaceScoreBundle(ctx, scores, states, events, pruneBefore)`，用单个 DuckDB 事务完成；Runner 增加进程级 `scoreMu`。
- **验收**：新增「同步进行中热重载」的 `-race` 测试；打分中途注入失败时，断言旧数据保持不变。

### A7 调度健壮性：失败重试、跨午夜、节假日、错误可见
- **Commit**：`fix(schedule): retry failed full-market sync, use trading calendar for post-close hooks`
- **问题与修法**：
  1. `internal/job/schedule.go:155-163`：`syncStocks` 无论因为什么失败都把 `full_stocks.done` 写成今天，当天不再重试，市场广度停在旧数据。改为只有 `err == nil`、`ErrNoStockSource`、`ErrJobCanceled` 时才写 done；其它错误写 `full_stocks.due = now + 30min`，当天最多重试 3 次，22:00 截止。
  2. `:128/139` 的 `due` 等于当前时间加 90 秒，可能落到次日，按 `today+"T"` 前缀匹配就再也匹配不上。改为比较日期：`done < date(due)`。
  3. `sync.go:417-424` 的 `dailySyncDate` 只排除了周末，工作日节假日也会触发 `priceAlerts.QueueDaily` 和 `indexWarmup.QueueDaily`。新增 `job.IsTradingDay(ctx, date)`：优先用沪深300 收盘价序列的最新日期判断，没有数据时回退到「排除周末」。（Batch D 的交易日历落库会替换这个实现。）
  4. `schedule.go:276` 日志打印的是 `s.Deadline`，应改为用户实际配置的 `dl`。
  5. `sync.go:452` `JobFinish` 的错误被丢弃，需要用 `log.Printf` 记录。
  6. `migrate_duck.go:412-424` 迁移旧 tick 库失败时也会写 `migrated_v1=1`，以后永远不再重试；`:390` 的 `DROP TABLE` 错误也被忽略。改为失败时记日志，并写 `duckdb.legacy_tick_pending`，下次启动重试。
  7. `breadth.go:375` 每个批次都调用 `r.Current()` 复制整份日志，改用 `r.update` 读取 Done 计数；任务日志上限 500 行。
- **验收**：单测覆盖：网络失败后 30 分钟重排、当天第 4 次失败后放弃、截止时间 23:59 时跨午夜、节假日（周三、沪深300 当日无数据）不触发收盘回调。

### A8 日线数据质量：写入即修正 + 估值备用口径隔离
- **Commit**：`fix(store,job): clamp OHLC on write and keep fallback PE out of historical percentiles`
- **问题与修法**：
  1. `internal/store/ext.go:54-113`：`sanitizeStockDailyExt` 只是一次性迁移，之后 `SaveStockExt` 原样写入 high/low，读取时也不修正。修法：写入 SQL 用 `GREATEST(high, open, close)`、`LEAST(low, open, close)`；读取 `StockExt` 时也统一修正；删除各消费方的重复修正代码，或至少保持一致。
  2. `internal/datasource/index_pe.go:89-108` 与 `job/score.go:71-121`：沪深300 PE 的备用源用东财 TTM 按「流通市值」加权估算，中证官网口径按总股本加权；`LoadMetricRange` 合并时不做水平校准，所以 csindex 缺失的日子会用另一种口径参与估值分位。修法：
     - 备用值只用于当日展示，并标记 `degraded`；
     - 计算历史分位时，如果 csindex 只缺最近几天，用重叠日的比值校准备用点，并在 Day 上标记 `degraded`；
     - 在提交说明里写明两源重叠期的实测偏差，用真实副本核对。
  3. `internal/web/custom_strategy.go:111` 回测只读 csindex 一个源，与温度计口径不一致，统一改为合并序列。
  4. `internal/datasource/hub.go:126` `Hub.Fetch` 遇到「成功但结果为空」就提前结束；统一改为空结果也回退到下一个源，然后删除 `syncOne` 里针对 PE 和 TR 的特判。
- **验收**：单测覆盖写入脏 OHLC 后读回已修正、备用 PE 校准、空结果回退；在真实副本上核对沪深300 PE 最近 10 个交易日。

### A9 量化引擎正确性修复（由量化审查结论驱动）
- **Commit**：按问题拆分，例如 `fix(backtest): ...`、`fix(indicator): ...`
- **内容**：见本文 **附录 Q（量化审查清单）**，按 P0 → P1 顺序逐项修复，每项附回归测试（给出构造数据和期望数值）。

### A10 前端 P0/P1：假数据、假成功、请求竞态
- **Commit**：`fix(ui): stop masking missing values and guard async races across workbenches`
- **问题与修法**：
  1. **P0**：`web/src/Overview.tsx:371,375,398-401` 估值雷达用 `erp ?? 3`、`pe ?? 0`、`pePct5Y ?? 0`、`ret60d ?? 0` 填充缺失值，提示框里显示假数字，气泡大小也按假 ERP 计算。改为传 `null`，formatter 显示「—」；ERP 缺失时用固定大小的空心气泡。`:772-776` 用 `(x ?? 0) >= 0` 判断颜色，导致缺失值的「—」被染成红色，一并修复。
  2. `Sim.tsx:59-60`、`Portfolio.tsx:79-80`：删除失败仍提示「已删除」。改为 try/catch，成功才弹 toast 并刷新。
  3. `CustomStrategy.tsx:434-460`：回测请求没有序号保护，A 慢 B 快时会显示 B 的名称配 A 的曲线；`:430` 策略库加载失败被当成「策略不存在」；`:489` 标的搜索没有过期保护。
  4. `Predict.tsx:577-644` 的 4 个 effect（pmEvent、pmPrices、pmBook、pmBooks）都没有过期保护，旧 token 的盘口会覆盖新的显示；`:88` 额外开了一个不带 topics 的 SSE，`:122` 还在每 3 秒轮询一次，SSE 连上后应停止轮询。
  5. `Sim.tsx:44-48`、`Funds.tsx:104`：快速切换账户或基金时，左侧高亮和右侧内容不一致。
  6. `kline/LwcKline.tsx:28`：A 股分时时区取浏览器本地时区。改为 A 股固定 `+28800`，加密货币由 KlineData 的 `tz` 字段决定。
  7. `Overview.tsx:282`：雷达请求出错时页面只有一块空白，没有任何提示；改为显示错误信息和「重试」按钮。
  8. `Overview.tsx:336-356`：首页快速同步的轮询最多 18 秒，超时后即使任务还在跑也会 reloadAll，离开页面后循环继续。加 unmount 标志；超时后提示「仍在后台同步」，并交给 JobStatusPill 继续跟踪。
- **实现建议**：新增 `web/src/hooks/useLatest.ts`（请求序号 + AbortController 的最小封装），以上竞态统一改用它；`api.ts` 的 `request()` 增加可选的 `signal` 参数。
- **验收**：`npm run build` 通过；在真实副本上用 DevTools 把网络限速到 Slow 3G，快速切换策略、账户、事件，界面不错乱。

### A11 确认框与 Toast 可访问性
- **Commit**：`fix(ui): default focus to cancel on destructive confirms and trap focus in dialogs`
- **问题与修法**：
  1. `web/src/ui/Feedback.tsx:100`：危险确认框默认聚焦「确认」，按回车会直接执行删除。改为 danger 时默认聚焦「取消」。
  2. 弹窗没有焦点圈定，Tab 会跳到弹窗后面的页面；改用原生 `<dialog>.showModal()`。
  3. 弹窗打开期间再次调用 confirm，前一个 Promise 永远不会 resolve；新调用到来时先对旧的 `resolve(false)`。
  4. Toast 容器在窄屏会溢出左边界，改为 `left-4 right-4 sm:left-auto`；`aria-live` 区域要常驻渲染，不能按条件渲染。
  5. 选股页 `Screener.tsx:229` 删除收藏方案补上二次确认；`:301` 的 `revokeObjectURL` 用 `setTimeout` 延后执行。
- **验收**：用键盘完成删除流程，默认不会误删；在 390px 宽度下 toast 不溢出。

### A12 加密与看盘配色统一（红涨绿跌 / 绿涨红跌按市场区分）
- **Commit**：`fix(ui): apply market-specific up/down palettes to crypto and kline views`
- **问题**：实测加密页同一行里，`-0.80%` 是红色带下箭头（美股习惯），`2.42% / 24h` 也是红色（A 股习惯）；行情卡片用绿色表示上涨，K 线却是红涨。原因：`Crypto.tsx:388` 用 `us-up`，`:396` 用 `up`；`kline/kline.ts:76-77` 把 `UP=#d8453b / DOWN=#1f8a4c` 写死。
- **修法**：
  1. 新增 `web/src/marketPalette.ts`：`marketPalette('cn' | 'us')` 从 CSS 变量 `--cn-up / --cn-down / --us-up / --us-down` 取色。
  2. KlineProps 增加 `palette` 参数。
  3. 加密模块统一用 `us`；在设置页提供偏好开关「加密货币也使用红涨绿跌」。
  4. 加密页头部的 `-0.80%` 补充说明文字（例如「本根 K 线」），避免与 24 小时涨跌混淆。
- **验收**：在真实副本上截图核对加密页和 A 股 K 线的亮暗两种主题。

---

## Batch B：真实数据闭环与口径一致性

### B1 数据页覆盖统计改为合并序列口径
- **Commit**：`fix(data,ui): report merged metric coverage and per-source breakdown`
- **现象**：数据页「沪深300 收盘价」显示主源为东财，覆盖 `2026-11-20 ~ 2026-12-01`、共 8 天、状态「最新」；标题徽章「8 / 8 项就绪」统计的是指标行（`DataPage.tsx:238`），而同页的健康卡片显示 2 项待回填、3 项部分就绪，两处说法互相矛盾。
- **修法**：
  1. 后端覆盖接口返回合并后的 `first / last / days`（复用 T6.1 的 `loadMetricSeries` 合并逻辑），同时返回 `sources: [{source, first, last, days, priority}]`。
  2. 前端主行显示合并口径，展开后显示各个源的明细。
  3. 当主路由源覆盖天数不足合并序列的 5% 时，显示提示「主源覆盖过短，建议切换来源」。
  4. 标题徽章改为基于 freshness 的各个数据域计算（例如「4/6 数据域就绪」），文案与健康卡片保持一致。
- **验收**：真实副本上沪深300 收盘价显示 2005 年起约 5,300 天；徽章与卡片状态一致。

### B2 缺失数据域的首次回填（财报分红、海外指数）
- **Commit**：`feat(sync): auto-queue first-run backfill for missing fundamentals and global indices`
- **现象**：真实库中财报与分红 `0/5,231`、海外指数 `0/7`。每周任务要到周末才会触发，新用户或新装环境长期没有数据，导致多因子打分里的质量、红利、成长三个维度全部变成中性值，选股页四列都是「—」。
- **修法**：
  1. 数据新鲜度状态为 `missing` 时，在当日快速同步和全市场同步都完成后，自动排队一次低优先级的首次回填。只排一次，记录 `schedule.first_backfill.<domain>.done`；受用户开关控制，默认开启。
  2. 财报按批次拉取，每批 50 只，批间延时遵守东财限流（参考 `docs/handoff.md`），支持取消和断点续传。
  3. 选股页在基本面覆盖率低于 20% 时隐藏这四列，并在表头上方显示提示条「财报数据尚未回填（0/5,231），[立即回填]」；多因子打分面板对数据不足的维度显示「数据不足，已按中性处理」。
- **验收**：在真实副本上（允许联网，但限速）回填至少 300 只股票的财报，选股页 ROE 和股息率列有值，多因子质量和红利维度不再是常数。实际耗时与封禁情况写入 `docs/handoff.md`。

### B3 风格罗盘过期数据与新鲜度检查不一致
- **Commit**：`fix(market): refresh stale compass indices and flag stale pairs`
- **现象**：`/api/market/style-compass` 中 `size`（000300/000852）和 `technology`（000688/000300）的 `asOf=2026-11-19`，但新鲜度页显示境内宽基 `8/8` 都是 12-01。界面没有过期提示，「占优」结论仍按旧数据显示。
- **修法**：
  1. 查清罗盘读取的 `index_bar` 键与新鲜度统计的 `StrategyIndices()` 是否为同一批代码或同一张表（`internal/web/data_freshness.go:194-203` 对比 `style_compass.go`），修正不一致。
  2. 每组比价的两条腿取共同最新日期；如果比全局最新交易日落后超过 2 个交易日，返回 `stale: true`，前端卡片显示「数据截至 11-19」的灰色角标，并降低「占优」结论的视觉权重。
  3. 「占优」目前只看 20 日动量，在卡片上明确写出判断规则；60 日方向相反时显示「分歧」。
- **验收**：真实副本上 5 组全部到 12-01，或正确显示过期标记。

### B4 估值口径与术语统一（首页 / 雷达 / ERP 专题）
- **Commit**：`fix(ui,engine): unify valuation terminology across overview, radar and ERP views`
- **现象**：同一时刻三个地方说法不同：
  - 首页写「估值参考：低估便宜」「估值水位 · 股债利差分位 21」；
  - 雷达里沪深300 的档位是 `fair`（PE 10 年分位 53）；
  - ERP 专题写「5 年分位 61.9%」。

  这三个数值分别来自 V（ERP 10 年分位反向）、PE 分位和 ERP 正向分位，但界面没有说明。读者很容易得出「ERP 分位 21 = 股债性价比低」这种相反的结论。
- **修法**：
  1. 建立统一术语表（写入 `docs/design.md`）：`V 估值水位（0 便宜 ~ 100 昂贵，= 100 − ERP 分位，窗口 10 年）`、`ERP 分位（越高越便宜）`、`PE 分位（越低越便宜）`。
  2. 首页卡片改为「估值水位 V = 21（越低越便宜） · 依据：股债利差 10 年分位 79%」。
  3. 雷达档位旁注明「按 PE 10 年分位」；首页与雷达结论不一致时显示一行说明。
  4. 所有分位值都标注窗口（3 年 / 5 年 / 10 年）。
- **验收**：真实副本截图，三个地方的数字可以互相推导。

### B5 回测口径更贴近真实（成本、现金收益、全收益基准）
- **Commit**：`feat(backtest): realistic defaults for costs, cash yield and total-return benchmark`
- **现象**：大盘温度回测的默认交易费率为 0 bps；基准「沪深300 买入持有」用的是价格指数，不含分红（本地已有 `H00300` 全收益）；空仓部分收益按 0 计算。这些都会系统性扭曲择时与持有之间的对比。
- **修法**：
  1. 前端各回测页的默认 `costBps` 改为 5，显示「单边万 5，含佣金、印花税和滑点的近似」；**后端结构体默认值保持不变**，保证已存参数的哈希和「与线上生效参数一致」的判断不变。
  2. 新增 `cashYield` 选项：`none`（默认，兼容历史结果）、`fixed`（年化 x%）、`bond10y`（用本地 10 年国债收益率的日化值）。空仓部分按日计息。
  3. 新增基准选项 `price`（默认）和 `total_return`（H00300）；KPI 卡片同时显示两种基准。
  4. 回测页顶部固定显示一行口径说明：费率、现金收益、基准、信号与成交时点。
- **验收**：单测覆盖 cashYield 计息和全收益基准对齐；真实副本上记录 2014 年至今在新口径下 5 条策略的结果，写入提交说明。

### B6 核心温度计模型体检（诚实标注 + 研究入口）
- **Commit**：`feat(backtest,ui): add model health scorecard comparing thermometer to its baselines`
- **现象**：真实数据下「估值底仓 + 温度计加减仓」跑输「纯估值档」42.9 个百分点，也跑输「200 日均线」和「买入持有」，但首页仍以 100% 目标仓位作为主结论。
- **前置**：必须在 `A9` 的 Q1–Q3 和 `B5` 完成后再做，否则体检结论建立在有偏差的回测之上。
- **修法**：
  1. 新增 `GET /api/model/health`：最近 1、3、5 年和全样本里，温度计策略相对纯估值档、买入持有、200 日均线的超额收益、最大回撤差、夏普差、样本外表现。结果按日缓存。
  2. 首页目标仓位旁增加「模型体检」徽章（绿 / 黄 / 红）。点开显示上述对比表，并提供「去回测页调参」的入口。
  3. 如果近 3 年和样本外都跑输纯估值基线，首页文案降级为「参考仓位」，并提示「当前参数近 3 年未跑赢估值基线」。
- **验收**：真实副本截图；单测覆盖缓存和分级阈值。

### B7 选股与市场广度首屏性能
- **Commit**：`perf(screener,breadth): materialize daily cross-section and cache breadth detail`
- **现象**：真实副本冷启动时，选股首次筛选耗时 9,890 ms（页面写着「秒级扫描」）；`/api/market/breadth-detail` 首次加载 2,170 ms。
- **修法**：
  1. 全市场同步完成后，生成当日截面物化表 `screener_snapshot(d, code, …全部列)`，DuckDB 单表加列式索引；选股查询直接读这张表，历史日期仍走原路径。
  2. 市场广度明细在同步完成后预计算并缓存（按 `d` 作缓存键）。
  3. 服务启动后在后台预热一次。
- **验收**：真实副本冷启动后，首次筛选 ≤ 1.5 秒，breadth-detail ≤ 300 ms；记录前后对比数值。

### B8 首页与雷达细节打磨
- **Commit**：`style(ui): fix radar label collisions, empty states and duplicate requests`
- **内容**：
  1. 估值雷达里「沪深300」和「沪深300全收益」两个气泡几乎完全重叠，标签互相遮挡。全收益默认隐藏，或用 ECharts `labelLayout: { hideOverlap: true, moveOverlap: 'shiftY' }`。
  2. `/api/overview` 在首页加载时被请求两次（`App.tsx:175` 和 `Overview.tsx:288` 各一次），改为共享同一个请求或用 context。
  3. 模拟盘无账户时，页面只在左上角有一个小卡片，其余整页空白，且有两个功能相同的创建按钮。改为居中的引导空状态，说明模拟盘能做什么，只保留一个主按钮。
  4. 选股页数据加载完成后，副标题变长把按钮挤到下一行，造成布局跳动；给统计信息预留位置或单独放一行。
  5. K 线看盘页内的「选股筛选 / K线看盘 / 场外基金」分段控件与侧栏重复，删除（导航结构调整在 C3 统一处理）。
- **验收**：真实副本截图对比。

### B9 前端数字格式化与配色 token 收敛
- **Commit**：`refactor(ui): centralize number formatting and tighten ink color tokens`
- **内容**：
  1. 新增 `web/src/fmt.ts`：`num / pct / signedPct / price / money / bigNum`，统一处理 `null / undefined / NaN / Infinity`（显示「—」）和小数位；逐个页面替换散落的 `.toFixed` 调用（全仓 246 处，可以分 2–3 次提交）。
  2. 暗色主题下 `--ink-2 #8b95a7` 与 `--ink-3 #818da0` 几乎一样，二、三级文字分不开，需要拉开层级差距。
  3. `History.tsx:26-32` 的指数线用了红绿两色，容易被读成涨跌，改为避开红绿的分类色板。
  4. 买入信号在 `charts.ts` 是冷色蓝，在 K 线标记上却是红色，统一为一种语义色。
- **验收**：`node --test` 覆盖 fmt.ts；亮暗两种主题截图核对。

---

## Batch C：工程与交互地基

### C1 前端异步数据层与任务轮询统一
- **Commit**：`refactor(ui): add useAsync and useJobPoll hooks and migrate pages`
- **内容**：
  1. 在 A10 的 `useLatest` 基础上扩展为 `useAsync(key, fetcher)`：内置请求序号、AbortController、loading / error / retry。
  2. `useJobPoll`：把 DataPage、Funds、Quality、Portfolio、Overview 各自实现的任务轮询收进 JobStatusPill 的全局任务中心，各页面只订阅「任务完成」事件。
  3. `api.ts` 中所有路径参数统一用 `encodeURIComponent`（securityQuote、securityIntraday、fundNAV、unwatchFund、savePlugin、uninstallPlugin 的 kind 和 name）。

### C2 包体积与懒加载
- **Commit**：`perf(ui): lazy-load workbenches and split echarts`
- **内容**：
  1. Backtest 中的 Custom、Rotation、Combo、Diagnostics 改为 `React.lazy` 按需加载。
  2. echarts 按需引入（`echarts/core` + 用到的图表和组件）并单独拆包。
  3. lucide 图标收拢到少数 chunk。
- **目标**：入口 chunk ≤ 200KB（gzip 前），首页不加载 lightweight-charts，构建不再出现大小告警。把前后体积对比写进提交说明。

### C3 信息架构：侧栏收敛到 8 项以内
- **Commit**：`feat(ui): regroup navigation into workspaces`
- **建议结构**（Codex 可以微调，但需要在提交说明里解释理由）：
  - 市场（今日市场 / 历史走势 / 择时信号）
  - 看盘（K 线 / 场外基金）
  - 选股
  - 策略工作台（大盘温度回测 / 自定义 / 轮动 / 多策略组合 / 盯盘信号）
  - 组合与模拟盘（投资组合 / 模拟交易 / 跟单 / 复盘）
  - 全球（加密 / Polymarket）
  - 系统（数据同步 / 健康诊断 / 插件 / 设置）
- **要求**：
  1. 保留旧的 hash 地址并重定向到新位置。
  2. 已关闭的模块不能再通过 hash 或命令面板的历史记录进入（`App.tsx:103`）。
  3. 在同一页面内切换标的或交易对时不要滚回顶部（`App.tsx:151`）。

### C4 通用数据表格组件
- **Commit**：`feat(ui): shared DataTable with keyboard sort, sticky header and virtualization`
- **内容**：
  1. 排序表头用 `<button>` 实现，带 `aria-sort`，支持键盘操作。
  2. 表头吸顶；超过 500 行时启用虚拟滚动（自己实现简单的窗口化，不引入新依赖）。
  3. 支持列显隐和列宽记忆。
  4. 先迁移选股、模拟盘委托、Polymarket 成交三张表。
  5. 选股页收藏方案（`Screener.tsx:417-425`）改为 `<button>`，JSON 解析失败时提示。

### C5 后端路由与错误处理统一
- **Commit**：`refactor(web): authed sub-mux, decodeJSON helper and sanitized error envelope`
- **内容**：
  1. `server.go:139-327` 有 180 行路由注册，每条都手工包一层 `s.auth`。改为「默认需要鉴权的子 mux」加一份显式公开路由清单，并按领域拆成 `registerPM`、`registerSim` 等函数。
  2. 新增统一的 `decodeJSON(w, r, &v, limit)`：负责请求体上限、未知字段、尾随数据和错误码映射。
  3. 统一错误响应结构为 `{code, error}`；500 错误对外只返回通用文案并带 requestId，原文写日志；Runner 忙返回 409，插件不可用返回 503（不再一律返回 400）。
  4. 主 SSE 流（`stream.go:60`）补上写超时；每 60 秒复核一次会话，过期则断开；`PMProposals` 改为共享一次查询再分发，而不是每个客户端每 2.5 秒各查一次。
- **验收**：现有 httptest 全部通过；新增测试：未注册到公开清单的路由必须鉴权。

### C6 cmd/mt 拆分与批量写入复用
- **Commit**：`refactor(cmd,store): split runtime wiring and extract bulkUpsert`
- **内容**：
  1. `cmd/mt/main.go` 的 `applyRuntime`（约 384–512 行）拆成 `runtime_stock.go`、`runtime_crypto.go`、`runtime_pm.go`，每块各自构建配置、做差异比较后应用。
  2. 带分块的多行 `INSERT … ON CONFLICT` 在 `store.go:231`、`breadth.go:139/272/301`、`ext.go:90`、`crypto.go` 里重复了 6 次以上，抽成 `bulkUpsert(tx, table, cols, conflict, rows)`。
  3. tencent 与 stockdb 各有一份 `clipFinal`，统一用 `ds.ClipFinal`。
  4. 修正 `main.go:143` `-tick-db` 的帮助文字（实际迁入的是 `tick.duckdb`）。
- **验收**：纯重构，行为不变；全量 `go test -race` 通过。

### C7 前端大文件拆分
- **Commit**：分多次提交，例如 `refactor(ui): split Backtest into panels`
- **内容**：
  - Backtest 拆为参数面板、净值图、消融实验、信号四块；
  - Quote 拆为行情头、K 线区、估值分位、盘口、成交；
  - Predict 拆为 Home 和 EventDetail；
  - CustomStrategy 把规则编辑器与结果区分开；
  - api.ts 按领域拆成 `api/types/*` 和 `api/endpoints/*`，保留 `api.ts` 统一导出，保证现有 import 不变。
- **要求**：每个文件拆完后单独提交，功能零变化。

### C8 前端测试脚本与关键单测
- **Commit**：`test(ui): add npm test script and cover formatters, storage parsing and live kline merge`
- **内容**：
  1. `package.json` 增加 `"test": "node --test src/**/*.test.mjs"`。直接运行 `node --test src/` 会把整个目录当成一个文件而失败，要用通配符逐个列出文件。
  2. 补充以下测试：`fmt.ts`、`quoteTargets` / `paletteRoutes` 的 localStorage 解析容错、实时 K 线合成逻辑、`marketPalette`。
  3. 在 AGENTS.md 的门禁里加入 `npm test`。

---

## Batch D：投研进阶方向（按剩余额度挑做，建议顺序如下）

### D1 交易日历与数据源健康度面板
- **Commit**：`feat(data): persist trading calendar and add source health dashboard`
- **内容**：
  - 新增交易日历表 `trade_calendar`：用沪深300 历史交易日，加上手工维护的未来交易所休市日（JSON 内置，每年更新）。调度、告警、ETA、回测统一使用这张表，替换 A7 的临时实现。
  - 各数据源的成功率、403 / 501 次数、冷却状态、最近一次延迟写入 `source_health`，数据页新增「数据源健康」标签页。
  - 多源交叉核对：沪深300 收盘价每天用 csindex、tdx、tencent 三个源互相对账，偏差超过 0.1% 时写入 quality 表并告警。

### D2 看盘工作区（三栏布局）
- **Commit**：`feat(ui,quote): three-pane trading workspace with resizable panels`
- **内容**：
  - 左栏：自选和最近浏览列表，支持键盘上下切换标的，显示实时涨跌。
  - 中栏：K 线。
  - 右栏：盘口、成交、告警、笔记，可折叠。
  - 栏宽可以拖动调整，布局记住在 localStorage；窄屏时退化为单栏加抽屉。

### D3 温度计模型研究实验室（承接 B6）
- **Commit**：`feat(backtest): walk-forward parameter search with out-of-sample scorecard`
- **内容**：
  - 参数网格：底仓比例、加减仓步长、阈值、平滑方式等。
  - 用滚动 walk-forward（训练 3 年、测试 1 年）选参，按样本外夏普和回撤综合排序，并做防过拟合惩罚（例如参数稳定性、Deflated Sharpe 近似）。
  - 前端展示参数热力图和样本外曲线，「一键应用为候选参数集」需要经过人工确认后才生效（写入审计日志）。

### D4 因子研究：IC / 分层回测 / 衰减
- **Commit**：`feat(screener): factor IC, quantile backtests and decay analysis`
- **依赖**：B2 完成财报回填。
- **内容**：
  - 对 6 个选股因子（价值、质量、红利、成长、动量、低波）在历史截面上计算月度 Rank IC、IR、5 分位组合净值、换手率和因子衰减（1–12 个月）。
  - 截面数据必须使用 `Published < date` 的财报，避免前视偏差。
  - 结果缓存到 DuckDB，前端在选股页新增「因子研究」标签。

### D5 行业分类与组合归因
- **Commit**：`feat(portfolio): industry classification and Brinson attribution`
- **内容**：
  - 从免费公开源拉取申万或中证一级行业分类，按月快照保存。
  - 组合页新增行业暴露分析和 Brinson 归因（配置效应、选股效应），基准为沪深300。
  - 模拟盘持仓按行业汇总；选股页可以按行业筛选。

### D6 事件日历（财报披露、除权除息、解禁）
- **Commit**：`feat(market): corporate event calendar for watchlist and holdings`
- **内容**：
  - 用东财免费接口（遵守限流）拉取自选和持仓标的未来 30 天的财报披露日、除权除息日、限售解禁。
  - 在首页和 K 线标记上展示，并支持提前 N 天推送。
  - 模拟盘在除权除息日按分红方案自动调整持仓与现金（如果 A9 的审查结论已经覆盖这一点，以那边为准）。

### D7 告警 2.0：复合条件
- **Commit**：`feat(alerts): composite conditions across price, factors and thermometer`
- **内容**：
  - 条件构建器支持 AND / OR 组合：价格、涨跌幅、均线、RSI、估值分位、温度计档位变化、因子排名进出前 N。
  - 告警去重和静默时段；推送内容附上下文（触发值、近 5 日走势迷你图链接）。

### D8 运维：DuckDB 维护与备份策略
- **Commit**：`chore(ops): scheduled duckdb checkpoint, parquet cold backup and retention`
- **内容**：
  - 每周执行一次 `CHECKPOINT`；可选把冷数据导出为 Parquet。
  - `data/backup` 已占用 2.7GB，增加保留策略（例如保留最近 7 个日备份、4 个周备份），并在设置页展示空间占用。
  - 提示用户清理残留文件 `data/mt-tick.db-shm/-wal` 和 `mt-tick.db.migrated.bak`（只提示，不自动删除）。
  - 新增 `/api/metrics`，暴露连接数、重连次数、任务耗时等运行指标。

---

## 附录 Q：量化引擎审查清单（A9 的具体内容）

> 由量化审查代理产出。Q1–Q3 已由 Claude 对照源码复核（`custom.go:812,902`，`backtest.go:297-371`）。Codex 按顺序逐项修复，每项一个 `fix(...)` 提交，并附带用构造数据给出期望数值的回归测试。  
> **兼容原则**：改动会改变历史回测数值时，**先在提交说明里给出真实副本上修复前后 5 条策略的对比**。线上生效参数（engine.Params）的哈希不能变；新的执行口径作为回测选项引入，不写进 engine.Params。

### P1（会改变回测结论）

- **Q1 分批建仓均价按资金占比加权，应按股数加权**（`internal/backtest/custom.go:902`）
  - 现状：`avgCost = (pos*avgCost + add*P) / nextPos`。
  - 例子：先在 10 元买 50% 仓位，再在 5 元买 50%。真实均价是 6.667，代码算出 7.5；价格到 8.1 时，真实收益 +21.5%，代码只算出 +8%，所以 20% 止盈不会触发。止损和 `Trade.Ret` 也一起算错。
  - 修法：`avgCost = nextPos / (pos/avgCost + add/P)`。Q2 改为按份额记账后，直接用「累计成本 / 累计份额」。
  - 测试：上面这个例子，断言均价为 6.667，且止盈在 8.1 触发。
- **Q2 部分仓位相当于每天免费再平衡**（`custom.go:812`、`backtest.go:343`、`target_positions.go:25`）
  - 现状：`eq *= 1 + pos*dayRet` 把仓位当成固定权重，等于每天收盘免费调回目标比例。
  - 例子：仓位 50%，标的先跌 50% 再涨 100%。代码算出净值 1.125，真实持股的净值只有 1.0，凭空多出 12.5%。
  - 修法：新增 `internal/backtest/ledger.go`，按现金和份额记账：`eq = cash + units*P`。仓位只在「信号要求调仓」时变化；展示用的仓位按当日市值计算。三个回测入口共用这个 ledger。
  - 测试：上面的例子断言净值 1.0；满仓与空仓两种情况下，结果与旧实现逐位一致（保证回归安全）。
- **Q3 信号日收盘即成交，过于乐观**（`custom.go:819-916`、`backtest.go:297-371`、`target_positions.go`）
  - 现状：用第 i 日收盘后的仓位吃第 i+1 日的收益，等价于按信号日收盘价成交。但广度、成交额等维度要到 17:30 同步后才有，收盘时根本拿不到。`backtest.go:296` 的注释「第 t+1 日起生效」容易让人误以为是次日成交。只有 `RunRotation` 真正晚一天成交。
  - 另外，`job/custom_strategy.go:111-121` 用的是当日指数 PE，而引擎有意用 T-1 的 PE，两边口径不一致。
  - 修法：
    - 回测配置新增 `execLag`（0 = 信号日收盘成交，即旧口径；1 = 次日收盘成交）。前端新跑的回测默认 1，并在口径说明行里写明；后端零值保持旧口径。
    - PE 改为 Shift 1，与引擎一致。
    - 修正误导性的注释。
  - 测试：构造在第 i 日触发信号的数据，断言 `execLag=1` 时成交价为第 i+1 日收盘价。
- **Q4 模拟盘「先卖后买」整批被风控拒绝**（`internal/sim/risk.go:76`、`internal/job/sim.go:222-227`）
  - 现状：风控检查不计入同一批次里卖单的回款。已复现：满仓从 510300 换到 510500，买单显示「可用 500 元」，整批被拒。跟随策略和轮动转模拟盘因此无法使用（出错方向是安全的）。
  - 修法：在 `NewCheckInput` 中，把同批次待成交卖单的净回款（估算价 ×(1 − 滑点)− 费用）加到可用资金。`Replay` 按 ID 撮合、卖单在前，这样做是安全的。
  - 测试：满仓换仓的批次能全部通过；卖单失败时，买单按实际现金重新检查。
- **Q5 Polymarket 风控并发绕过**：与 `A1` 合并处理，不重复提交。

### P2

- **Q6 止损后冷却期不生效**（`custom.go:883`）：买入冷却只在 `pos > 0` 时检查，止损清仓后，条件型买入规则下一根 K 线就会重新进场。改为空仓时也用 `lastSellIdx` 做冷却判断。
- **Q7 年化与无风险利率口径统一**：
  - `backtest.go:359`、`portfolio.go:252-260`、`optimize.go:114`、`job/sim.go:372` 用 252 天、无风险利率 0；
  - `custom.go:960/992`、`combo.go:285/294` 用 242 天、无风险利率 2%。
  - 新增 `internal/perf` 包（或 `backtest/perf.go`）：A 股使用 242 天，加密使用 365 天；无风险利率默认 2%，可选用本地 10 年国债序列。同时补充 Sortino、Calmar、信息比率和换手率。所有调用方都改用这个包。
- **Q8 组合优化权重上限对两种方法无效**（`portfolio/optimize.go:147-148`）：`inverse_vol` 和 `risk_parity` 不受 cap 约束，例如 cap=30% 时，低波动债券 ETF 仍可能拿到 70%。修法：结果过一遍 `projectWeights`，或对风险平价做带上限的迭代；协方差改用 Ledoit-Wolf 收缩，避免奇异矩阵。
- **Q9 涨跌停规则不全**（`sim/sim.go:206,332`）：
  - 按板块确定涨跌幅：主板 10%、创业板和科创板 20%、北交所 30%、ST 5%；
  - 涨停价按 `round(prev*(1+limit), 2)` 精确计算，不再用 9.8% 近似；
  - `CheckPriceLimit` 默认开启。
- **Q10 个股回测没有交易约束**（`RunCustom`）：收盘涨停时不能买入、跌停时不能卖出（判定条件：High == Close 且涨幅达到涨停限制），顺延到下一个交易日；停牌日（无成交）不成交；按 100 股整手取整（选项，默认开启，需要初始资金参数，默认 100 万）。
- **Q11 轮动基准留着现金**（`rotation.go:158-163`）：起始日还没上市的标的，那 1/N 份额一直以现金留在基准里，导致基准被低估。改为在已上市标的之间等权分配，新标的上市后在下次再平衡时纳入。
- **Q12 指数标的没有高低价，ATR 平滑方式不对**（`custom_strategy.go:130`、`custom.go:451`）：
  - 指数改为从 `index_bar` 读取真实的 OHLC，缺失时才退化为只用收盘价，并在结果里提示；
  - ATR 改为 Wilder 平滑，与 `internal/indicator` 保持一致（如有差异以 indicator 为准，并补测试）。

### P3

- **Q13** 夏普用的是四舍五入到 4 位小数后的净值计算的（`custom.go:919`），改为用原始数值计算，只在输出时取整。
- **Q14** 期末未平仓的交易也计入了胜率（`custom.go:999`），改为单独列为「持仓中」。
- **Q15** 母组合用全区间夏普最高的成员作基准，属于事后选择；再平衡也不计成本（`combo.go:316`）。改为基准由用户指定（默认等权母组合），再平衡按换手扣除 costBps。
- **Q16** 走步检验拼接窗口时，每个窗口之间丢一天收益（`diagnostics.go:133`）。
- **Q17** `pmarb.ScanBinary` 用镜像盘口，两边卖价之和恒 ≥ 1，而调用方只保留 `NetProfit > 0` 的结果（`job/pmarb.go:168`），所以这个检测永远报不出机会。改为分别读取两个 token 的真实盘口。
- **Q18** `KellyFraction` 和 `pmshadow.go:326` 计算手续费时没有使用 `FeeExp`；pmeval 的 maker 模式假设全量成交，至少要在结果里标注「未考虑排队」。
- **Q19** `sim.Checkers` 是导出的可变变量，外部可以改掉风控列表。改为未导出变量加只读访问器，确保风控链不能被插件替换。
- **Q20** 复权乘数 `Mult = 0` 时，`breadth.Feed` 和 `portfolio.HFQ` 会把整条复权链污染下去，防御为 1 并记录告警。
- **Q21** 插件策略能拿到全部行情，核心无法保证它不偷看未来。新增前视抽查：把行情截到第 k 日后重新运行，比较第 k 日之前的信号是否一致；不一致时在结果里标红。

---

## 执行进度追踪表

### Batch A（P0/P1 正确性与安全）
- [x] `A1` 全进程唯一撮合实例 + 风控检查与落库同事务。20 并发下单的现金和日限额两组回归均从成交 200 美元降为 30 美元。人工审批冲突、过期回滚及熔断测试通过。
- [x] `A2` 熔断告警上下文 + PM WS 重连退避。修前现货和盘口连续握手后断开均超过 7,000 次/5 秒，修后两组均在 2–4 次内。测试确认请求结束并取消后告警仍送达。
- [x] `A3` 插件市场信任模型收紧。HTTP、缺少 SHA256、清单 ID 不一致、覆盖内置插件和环境变量继承的回归测试通过。8092 真实副本显示 11 条原安装记录，4 条重名标记为未挂载。安装接口缺口令返回 400，错误口令返回 403，前端构建通过。
- [x] `A4` Web 鉴权与会话加固。四个并发初始化仅一个成功，未配置 Host 返回 403，数据库出错只暴露 degraded。8092 副本改口令后旧会话返回 401、新会话返回 200，静态页返回 DENY，前端构建通过。
- [x] `A5` 快照路径 / 代理口令 / 请求体上限。Windows 上三个全点号名称均返回 400，已有快照仍在。新旧代理审计响应均去除凭据，1,284,915 字节的工作区预览通过，超过 5 MB 仍被拒绝。
- [x] `A6` Runner 运行时配置快照 + 打分原子写入。中途热重载的同步继续用原数据源，注入事件写入失败时旧分数、状态和事件均保留，`-race` 通过。8092 副本重算 5,321 日，最新 2026-12-01，状态缺失 0，信号 94 条，参数版本 `a465e921f38f`。
- [x] `A7` 调度失败重试 / 跨午夜 / 节假日。失败 30 分钟后重排，第四次失败后停止，跨午夜保留原计划，工作日休市不触发收盘回调。旧 Tick 库修复后重启重迁，`-race` 通过。
- [x] `A8` OHLC 写入修正 + 备用 PE 口径隔离 + Hub 空结果回退。脏数据写入后原表高低价为 12 / 10，估算 26 经比例 0.5 校准为 13。8092 副本最近 10 个交易日有 9 个中证正式点，11-30 为 13.37，12-01 两源均缺。同日重叠样本 0，无法实测偏差。
- [x] `A9` 量化引擎正确性（Q1–Q12）。Q13–Q21 按本轮范围延后。
  - [x] `Q1` 两笔各 50% 的买入按股数计算均价 6.6667，8.10 触发 21.5% 止盈。真实副本前后对比见提交说明。
  - [x] `Q2` 三个回测入口的半仓回归净值由 1.125 修正为 1.000，满仓和空仓结果与原数值逐位一致。真实副本的分层策略收益由 68.14% 变为 67.16%。
  - [x] `Q3` 三个入口验证第 T 日信号以 T+1 收盘价 20 成交，沪深300 PE 条件使用上一交易日值。真实副本分层策略由 67.16% 变为 62.66%，完整五策略对比见提交说明。
  - [x] `Q4` 同批卖出净额可用于买单预检，卖单无法成交时买单按实际现金被拒。8092 副本用 11-30 日线完成 510300 卖出 10,000 股、510500 买入 6,100 股。
  - [x] `Q5` 已随 `A1` 修复，并发现金与日限额测试均通过。
  - [x] `Q6` 清仓后空仓仍计冷却期，构造数据在第三个交易日允许重新入场。真实副本五组对比见提交说明。
  - [x] `Q7` 统一 242 / 365 日年化及 2% 无风险利率，提供本地十年期国债选项并补齐风险指标和换手率。真实副本分层策略年化 3.98% → 3.82%，总收益保持 62.66%。
  - [x] `Q8` 四种组合优化均满足 30% 上限，Ledoit–Wolf 收缩通过共线回归。真实副本的 1,431 个共同收益样本中，债券 ETF 511010 两种原越限权重 80.84% / 85.67% 均降至 30.00%。
  - [x] `Q9` 默认检查主板、创业板、科创板、北交所和 ST 的涨跌停。8092 副本用 600519 的 2015-04-21 日线核实昨收 234.03、涨停价 257.43，买单未成交并过期。
  - [x] `Q10` 个股涨跌停与已知零成交日顺延，默认 100 股整手、100 万元起始资金。8092 副本上 600519 买单从 2015-04-21 涨停日顺延到 04-22，实际投入 97.64%。
  - [x] `Q11` 轮动基准首日按可用标的满额等权建仓，到下一次调仓纳入新上市标的。真实副本五组策略收益保持一致，原基准收益 60.38%，新基准为 132.47%–137.04%。
  - [x] `Q12` 指数 OHLC 写入并回读，缺开高低时提示按收盘价估算。Wilder ATR 回归得到 4、3、6.5。8092 副本的沪深300样本 3,138 日均无历史高低价，真实五组前后对比见提交说明。
- [x] `A10` 前端假数据 / 假成功 / 请求竞态。8092 的 Playwright 回归修前复现旧账户覆盖和删除失败误报，修后通过。Slow 3G（400 ms / 400 kbps）验证策略和真实 Polymarket 事件切换，策略库 503 与雷达重试也通过。
- [x] `A11` 确认框与 Toast 可访问性。Playwright 键盘回归确认危险弹窗默认聚焦取消，回车发起删除请求为 0，Tab 始终留在弹窗。390px / 320px 视口 Toast 均无溢出，修前 320px 左侧越界 14px。
- [x] `A12` 加密与看盘配色统一。8092 副本上 BTCUSDT 本根 K 线与 24h 涨幅修前一绿一红，修后同为绿，切换偏好后同为红。BTCUSDT 与 600519 的亮暗主题截图、Lightweight Charts 和 ECharts 图表颜色检查均通过。

### Batch B（真实数据闭环与口径）
- [x] `B1` 数据页合并口径覆盖统计。8092 副本的沪深300从东财单源 8 天改为 2005-01-04 至 2026-12-01 合并 5,321 天，中证单源 5,320 天。标题与健康卡片共用 6 个数据域，当前 1 个就绪。重叠日期只计一次的 API 回归通过。
- [x] `B2` 财报分红 / 海外指数首次回填。8092 副本财报由 0 增至 300/5,231，耗时 37.5 秒，东财未限流，选股前 300 中 268 只有股息率。海外指数 7/7 截至 11-30，直连 13.2 秒。覆盖不足 20% 时列隐藏，多因子质量、红利与成长可产生不同分数。调度与离线 CSV 回归通过。
- [x] `B3` 风格罗盘过期数据。8092 副本的大小盘、科技/核心由 11-19 更新至 12-01，五组共同日期均为 12-01，成长、科技、股债三组的 20 日与 60 日动量方向分歧。回归验证落后 3 个沪深300交易日会标记过期。
- [x] `B4` 估值术语统一。8092 的 Playwright 截图确认首页 V=20.7（展示 21）对应模型 ERP 分位 79.3%，雷达 PE 十年分位 52.5% 为合理；ERP 专题同时显示模型分位和同日自然年分位（五年 61.9%、十年 80.3%）。
- [x] `B5` 回测口径（成本 / 现金收益 / 全收益基准）。前端默认单边 5 bps、次日收盘执行，后端零值仍兼容历史参数。新增 none/fixed/bond10y 现金收益和 price/total_return 基准，真实副本 2025-01-01 至 2026-12-01 请求确认 costBps=5、现金固定年化 2%、全收益基准 463 个交易日完整对齐。
- [x] `B6` 温度计模型体检。新增缓存接口 `/api/model/health` 与首页徽章和对比表。8092 副本按成本 5 bps、次日收盘执行返回最近 1/3/5 年、全样本和样本外，当前状态 green；3 年温度计与估值基线均为 17%，全样本温度计 13% 对估值 112%。
- [x] `B7` 选股与广度首屏性能。新增 DuckDB `screener_snapshot` 日截面物化表，服务启动后台预热，更新行情后由 Runner 回调失效，广度继续使用按交易日缓存。8092 副本预热完成后选股读取 12 ms、广度明细 2 ms；首次构建仍受 DuckDB 全市场聚合影响，预热失败会记录日志。
- [x] `B8` 首页与雷达细节打磨。雷达启用 ECharts 标签避让，首页引导不再额外请求 overview，模拟盘无账户时改为居中引导且只保留一个主按钮，K 线页去掉与侧栏重复的分段控件，选股统计改为独立块避免按钮换行跳动。
- [x] `B9` 数字格式化与配色 token。新增 `fmt.ts` 的 `num / pct / signedPct / price / money / bigNum` 与非有限值兜底，先后替换 200 余处页面格式化调用；深色三级文字改为更低对比度，买入信号使用 `--signal-buy`，History 指数线保留分类色板。`npm run build` 和 9 项前端单测通过，剩余 `.toFixed` 仅保留在格式化工具内部及少量图表计算/表单精度逻辑。

### Batch C（工程与交互地基）
- [x] `C1` useAsync / useJobPoll / 路径编码
- [x] `C2` 懒加载与 echarts 拆包
- [x] `C3` 导航重组（≤ 8 项）
- [x] `C4` 通用 DataTable（选股、A 股模拟委托、Polymarket 委托记录已迁移，列显隐、键盘排序和虚拟窗口保留）
- [x] `C5` 后端路由与错误处理统一（按领域拆分路由注册函数，未知 API 路由兜底鉴权、500 脱敏/requestId、SSE 写超时和会话复核，PMProposals 短缓存共享查询）
- [x] `C6` cmd/mt 拆分 + bulkUpsert（批量写入复用、applyRuntime 按股票/加密/Polymarket 拆分，股票日线统一使用 datasource 截止日期裁剪）
- [x] `C7` 前端大文件拆分（Quote、Predict、CustomStrategy、api.ts 已按文件独立提交，统一导出与功能入口保持不变）
- [x] `C8` 前端测试脚本

### 审核修复记录

| 编号 | 提交 | 结论 |
|---|---|---|
| RA1 | `013ba63` | IP 字面量 Host 放行，新增 `MT_ALLOWED_HOSTS` 与 `-allowed-hosts`，部署文档和启动日志同步。 |
| RA2 | `8105909` | 全市场任务持久化交易日，跨午夜执行后第二天可重新排队。 |
| RA3 | `dc7486f` | 外部插件补齐安全系统环境变量白名单，保留未声明变量隔离。 |
| RA4 | `412a7f6` | 插件清单拒绝申请 `MT_*` 宿主变量，`HTTP_PROXY` 等普通变量仍可声明。 |
| RA5 | `1f75dba` | 回环登录失败只计 IP 限制，不触发全局冷却。 |
| RA6 | `e12f84b` | 跟随模拟盘和策略巡检强制 `ExecLag=0`，顺延目标继续暴露给执行路径。 |
| RA7 | `0f0c590` | 止损优先于挂买单，挂单重新校验条件并支持五根 K 线后作废，原因写入标记。 |
| RA8 | `3c51415` | 涨跌停价格改为整数分/厘计算，覆盖浮点舍入边界。 |
| RA9 | `d0e6d10` | 补充板块优先于 ST 简称的测试与说明。RA9 的核心代码已随 RA8 阶段提交，追加提交保持独立回归覆盖。 |
| RA10 | `aad4059` | inverse-vol 与 risk-parity 按原始风险权重比例迭代封顶。 |
| RA11 | — | 无需迁移：缺失字段加载时已从安全默认 `true`，显式 `false` 视为用户选择，结论记录在 handoff。 |
| RA12 | `236b8fb` | 冷却期按信号日索引计算，`ExecLag=1` 不再多等待一根。 |
| RB1 | `5ea064f` | 模型体检主体改为 layered，夏普/回撤使用差值，阈值和缓存并发行为修正。 |
| RB3 | `cc936a8` | 现金收益国债模式单独加载 `CashBonds`，游标推进并按 14 个自然日回退固定 2%；现金收益率校验 0–20%，补充全收益基准对齐测试。 |
| RB4 | `465041b` | 财报列改为有覆盖即显示，表头标注覆盖范围；收藏方案改为按钮，损坏 JSON 提示错误。前端构建与 13 项单测通过。 |
| RB5 | `92cd1a2` | 日线、扩展字段、财报和分红写入递增截面数据版本，快照读取校验版本与行数，CLI 写入新日期后旧快照不再命中。 |
| RB6 | `0ea942b` | 首次回填仅成功时写 done，失败按日期保留重试计数，取消不计重试。调度回归通过。 |
| RB7 | `dcd0705` | 无法在未启动 stockdb 时进一步核实 `div` 单位，保留每股现金合理性校验（0–30）并记录日志，结论写入 handoff。 |
| RB8 | `177bdca` | 风格罗盘全局截止日取本地沪深300最新日与 `LatestFinalDate` 的较晚者，现有延迟样本回归更新。 |
| RB9 | `ceca299` | 科创50、中证1000改用分类色，History 数值改用数值 round，暗浅主题三级文字对比度均达到 4.5:1。 |
| RB10 | `e5b839d` | 首次引导通过 Overview context 判断，等待数据请求完成，仅在无 last 数据且未标记时弹出，不额外发 overview 请求。 |
| RC1 | `91544e2` | 修复侧栏按旧分组过滤导致完全空白，删除重复导航模板并直接渲染单一工作区数据源；模块关闭时 hash/命令路径回首页，Polymarket 独立开关仍保留全球入口。测试通过，真实副本截图为 `data/scratch/p7/_verify/rc1-desktop-sidebar.png` 与 `rc1-mobile-drawer.png`。 |
| RC2 | `a66b636` | 清除已失效的顺延目标并新增 `HasPending`，允许期末被阻塞的清仓显式传递 0 目标；回归覆盖止损清空、跌停末根清仓和 `ExecLag=1` 经策略计划取最新信号。 |
| RC3 | `a191ed7` | 模型体检的持有/均线差值统一基于 layered，缓存键加入生效参数版本与最新评分日，失效增加 generation 防止旧结果写回；黄色文案带窗口和幅度。 |
| RC4 | `e89ae66` | 止损/卖出优先于挂买单，先取消挂买单并写入“作废：止损/卖出优先”标记；回归覆盖止损前买入条件仍为真和挂单被覆盖场景。 |
| RC5 | `11d1186` | 增加 1.00–200.00 每 0.01 的主板整数分涨跌停边界遍历，并保留跌停边界断言。 |
| RC6 | `69687f1` | 主板 ST 在缺少历史逐日帽子状态时继续采用 5% 幅度，依据当前 `priceLimitRate` 的名称前缀规则；待取得逐日帽子数据后再核实。 |
| RC8 | `544c52c` | `NormalizeHost` 先解析带端口的主机名和 IPv6，再统一规范化；无效环境变量条目写日志并忽略。 |
| RC7 | `de327a6` | DataTable 迁移沿用上一轮已完成部分；修复 `JobStatusPill` 在 StrictMode 下于 setState updater 内发布完成事件的问题，并补充源代码回归测试。 |
| RD1 | `ce65f93` | 国债现金收益在没有新观测的交易日沿用上一条曲线值，超过 14 个自然日仍回退固定 2%；新增共享游标回归。 |
| RD2 | `c847bf9` | 选股 DataTable 恢复自选、因子排名、估值分位、基本面、后验收益、MA200 着色和成交额列；表头排序改为服务端受控排序。 |
| RD3 | `9bc4e0a` | 风格罗盘改用 `LatestFinalDate` 和本地交易日历，盘中未定稿 K 线不再进入计算，沪深300自身滞后也会标记过期。 |
| RD4 | `b8157ba` | 行情流和 PM 流共用会话复核，支持测试注入复核间隔；会话删除后实时行情流关闭。 |
| RE1 | `4768141` | 删除破坏 ECharts 初始化顺序的内部分块，集中注册 `echarts/core`，恢复数据页历史 ECharts 预览；浏览器复现的 `i is not a constructor` 消失。单一 ECharts 分块约 655 kB，构建保留默认警告。 |
| RE2 | `6e69aac` | K 线面板实际位于中栏，左右栏使用 pointer 拖拽分隔条并持久化宽度，1024px 以下改为单栏和移动端抽屉入口。 |
| RE3 | `b6611ae` | 顶部面包屑按新工作区导航显示，例如「看盘 > K 线」，不再显示旧分组名。 |
| RD5 | `6b46fc4` | 人工 5xx 提示保留，原始内部错误通过 `writeInternal` 脱敏并记录 requestId；requestId 改用原子计数器。 |
| RD6 | `fa7a64a` | 首次回填取消按日期记录并跳过当天，30 分钟超时计入失败，跨日累计失败达到 3 次后停止自动排队；新增可注入超时回归。 |
| RD7 | `c09b6ac` | 选股快照在构建前读取数据版本，`InsertMissingBars` 递增版本，扩展字段、财报和分红写入均覆盖快照失效回归。 |
| RD8 | `f5ce456` | `loadModules()` 拆到独立 effect，Overview 刷新不再触发模块配置重复请求。 |
| RD9 | `cf31ab2` | 浅色主题 `--ink-3` 调整为 `#5b6b82`，与 `--ink-2` 分层且小字号对比度达到 4.95:1。 |
| RE5 | `893f2b8` | 沪深300全收益雷达项默认隐藏气泡，只保留可避让标签，避免与价格指数重叠。 |
| RE6 | `cca6285` | 删除 Screener、Sim、PMSim 的隐藏旧表，DataTable 成为唯一可见表格路径。 |
| RE4 | — | 跳过：现有通用策略诊断已有 walk-forward，但温度计专用参数热力图、候选参数集确认和审计仍未形成完整闭环，避免在本轮收口前半成品化。 |
| RG1 | `18841ba` | 修复首次回填真实 `Runner.begin/finish` 超时被误判为取消的问题，30 分钟超时计入累计失败；新增失败计数清理入口，并在数据健康卡片显示连续失败达到上限时的手动重试提示。回归测试覆盖真实超时链路，job/web 常规与 race 门禁通过。 |
| RG2 | `3552a4c` | DataTable 改存隐藏列集合并兼容旧键，新出现列默认显示。浏览器清空 localStorage 后普通历史截面与多因子模式核对通过，截图在 `data/scratch/p7/_verify/round8/`。 |
| RG3 | `a00f9b3` | 后 20/60/120 日收益列标记为不可排序，新增前端回归测试。 |
| RG4 | `ed61de8` | 上游错误与内部错误统一脱敏，缺少本地指标时返回 409 并提示先同步。 |
| RG5 | `462e661` | 风格罗盘改用范围读取，读路径不再填充交易日历，迁移清理旧 builtin 行。 |
| RG6 | `a24e933` | 流测试改订阅本地 `alerts` 主题，不再依赖外部行情源。 |
| RH1 | `339b252` | 温度计实验室按候选参数重新计算得分，网格中的阈值、平滑窗口和信号参数实际生效；候选排序并列时按版本稳定排序。 |
| RH2 | `15b6843` | 实验室内层循环响应取消，前端通过 AbortController 提供取消按钮，并以单实例锁拒绝并发实验。前端门禁需在 `web/` 目录执行。 |
| RH3 | `e34c7fa` | 复合告警按条件 `kind:code` 建立行情订阅并缓存规则与标的快照，跨标的 AND/OR 只在对应条件数据齐备时求值，触发记录落库。 |
| RH4 | `5105d1e` | 因子研究修正财报时点比较、月末截面、样本数、Rank IC 衰减、换手，低波改为 20 日年化波动并增加动量因子，缓存键升至 v3。 |
| RH5 | `d422853` | A 股/ETF 实时行情合并批量轮询，腾讯请求每批不超过 50 只，批次间隔至少 3 秒，补充共享批量采样回归。 |
| RH6 | `594828d` | 候选与生效基线均按滚动样本外整体指标统计，排名并列按版本稳定打破。 |
| RH7 | `b7c9440` | 参数版本冲突时保留已有名称和状态，新增回归覆盖候选保存不会覆盖元数据。 |
| RH8 | `770deea` | 行业归因等权使用浮点除法并补回归。当前 HEAD 原实现已是浮点表达式，本提交固定辅助函数和测试。 |
| RH9 | `898be5c` | 复合告警静默时间严格校验 `HH:MM`，PUT 修改写审计，触发记录继续落库。 |
| RH10 | — | 当前 HEAD 无法复现：`bb190db` 是历史提交，当前分支已包含其后续 handler。违规已记录在 handoff，未改写历史。 |
| RH11 | `c530d86`, `b7de5bc` | `factor_rank` 缺失时返回数据不足并保持不触发，不再回退估值分位；复合告警详情显示该原因。 |
| RI1 | `9e1ad90` | 收盘评估的价格改用原始收盘价，MA20/RSI 使用以最后一根 K 线为锚的前复权序列；补充除权回归测试。 |
| RI2 | `8839849` | 复合告警新增 `last_eval_date` 持久化字段，同一交易日只认领一次收盘评估；补充跨两小时重复评估回归。 |
| RI3 | `bdfa5df` | 上穿/下穿要求前值严格位于阈值另一侧，实时价格/涨跌幅穿越在校验时拒绝；当时因本地排名表尚未落库而限制新建 `factor_rank`，后续 RL2 已补齐每日股票截面排名并统一为股票条件。 |
| RI4 | `1e648aa` | Brinson 基准按行业 ETF 类别累加并归一化，行业收益取类内平均，总基准改为行业 ETF 等权；补齐交互效应、其他类回退和主动收益恒等式测试。 |
| RI5 | 本提交 | 阶段七进度表据实退回 D3、D5、D7，阶段状态保持待审核；roadmap 不提前写完成描述。 |
| RI6 | `e7691a7` | DataTable 保留尚未出现的隐藏列键，异步列和模式切换不会覆盖用户偏好；只在渲染时过滤当前列，仍保证至少一列可见。 |
| RI7 | `2fc3288` | 温度计热力图按坐标取最高分并展示全部坐标，拼接曲线保留重叠窗口首点，步长造成的空档通过断点传给 ECharts。 |
| RI8 | `6694432`, `9c5a3fc` | 复合告警冷却改为受控输入，指数支持温度计档位收盘评估并标注 1/2/3 含义，单条指标错误记录后跳过该规则并继续评估后续规则。 |
| RI9 | `5188688` | CSV 导入返回实际写入行数，拒绝带市场前缀或类别不匹配的代码，日历范围按上海时区格式化。 |
| ECharts | `cb47ccf`, `95d413d` | 沿用单一 `echarts/core` 分块，注册实际图表、组件和 CanvasRenderer；移除由 Tooltip/Legend 内部已覆盖的重复 AxisPointer、LegendScroll 注册，未启用内部 code splitting。 |
| RK1 | 本提交 | 收盘复合告警先完整求值，只有条件值齐全且无错误时才认领交易日；缺失日线可在补齐后重试，错误按告警 ID 与名称包装并继续评估后续规则。 |
| RK2 | 本提交 | 收盘复合告警的 `change_pct` 使用以前复权序列计算，除权日不会把原始收盘价跳变误判为涨跌幅。 |
| RK3 | 本提交 | 穿越判断从同一批日线取倒数第二根交易 K 线，温度计档位从日期区间得分序列取前一条，长假后首个交易日仍可判断穿越。 |
| RK4 | 本提交 | 实时订阅只接收纯价格/涨跌幅复合告警，含 MA20、RSI、估值、温度计档位或因子排名的规则统一留给收盘评估，避免把点位误当收盘指标。 |
| RK5 | 本提交 | 样本外窗口在无长 gap 时从上一窗口最后交易日开始回测，拼接时去掉重复首点并按前一窗口终值衔接，跨 gap 仍保留断点。 |
| RK6 | 本提交 | Brinson 对未持有行业不再产生选股/交互假效应，缺失行业收益回退总基准；零权重组合返回空归因并在界面提示，未映射个股显示降级说明。 |
| RK7 | 本提交 | Sim 与 PMSim 的 DataTable 列定义使用 `useMemo`，DataTable 在用户隐藏全部列时回退显示第一列，同时保留隐藏偏好。 |
| RK8 | 本提交 | 统一 D3、D7 与 roadmap 的审查状态，去除已修复 RI7/RI8 的「待修」旧文案，阶段状态保持待 Claude 最终审核。 |
| RK9 | 本提交 | 前复权序列遇到收盘价为 0 的异常行时跳过该行，保持原始值且不向后传播 NaN 或 Inf。 |
| RL1 | `a5acc2e`, `7c4d23d` | 调参实验室每个候选按自己的 `candidateDays` 跑训练与测试回测；热力图在等价合并前生成；`inertDims` 只有在分组内至少存在两个可比较取值时才判定无影响。 |
| RL2 | `186d56a` | 综合因子分先在股票截面内做平均秩分位 0–100，并与选股器共用 `store.FactorDefinitions()`；ETF 不写入 `factor_rank_daily`，复合告警的 `factor_rank` 仅允许股票。 |
| RL3 | `9d1e5cb` | 个股同步及派生广度失败时不触发当日股票排名回调，`finishDailySync` 改为显式接收 `breadthUpdated`。 |
| RL4 | `83c2aed` | 等价候选合并前先构建热力图，保留每个底仓坐标的最高候选格。 |
| RL5 | `aa79a06` | 温度计实验室展开等价参数时同时显示便宜线、昂贵线、EMA 平滑窗口和底仓参数。 |
| RL6 | `3e369fb` | 因子排名保留窗口测试补充旧日期断言，确认超过 30 个日历日的行已清理。 |
| RM2 | `aa3f0a9` | 复合告警空库列表统一编码为空数组，前端数组响应归一，复合告警面板与告警弹窗增加局部 ErrorBoundary；空库 httptest 和前端回归通过。 |
| RM3 | `1e4196f` | 所有前端数组 GET endpoint 统一走 `requestList`，避免 null 传播到 `.length` / `.map` 调用；静态回归覆盖新增绕过。 |
| RM4 | `2119e00` | PMSim 账户详情的订单列移到组件外，消除早返回后的 Hook 变化；引入 eslint 与 eslint-plugin-react-hooks，rules-of-hooks 无 error，exhaustive-deps 保留既有 warning。 |
| RM5 | `79dd742`, `9550f8e` | Validate 拒绝收盘指标与加密/指数价格混合；旧规则无日线口径按 false 并显示原因，真实数据未到仍不认领并可重试；补充口径与重试回归。 |
| RM6 | `26dbd9c` | Brinson 基准按有收益类别中各类全部 ETF 数量加权，部分 Ret20D 缺失时主动收益恒等式保持成立。 |
| RM7 | `da8b4da` | 温度计实验室 gap 按上一窗口日历 `testTo` 判断，测试起点仍从上一窗口最后交易日衔接，active OOS 使用相同起点。 |
| RM8 | `4660622` | 前复权序列先过滤非正收盘行，并将跨越异常行的复权乘数合并到下一有效行；MA20/RSI 窗口不再被异常行占用。 |
| RM9 | `2824074` | 空组合仅展示行业 ETF 基准时不再提示总权重为 0，有持仓但权重为 0 时继续提示。 |
| RM10 | `66fe6c4` | 复合告警列表和编辑器对 MA20、RSI、估值、温度计档位、因子排名条件显示“收盘评估”。 |
| RO2 | 本轮 | Web 请求使用可选布尔字段区分省略与显式 false，新建复合告警显式 `enabled:false` 会保留禁用状态；补充 API 回归。 |
| RO3 | 本轮 | 当前 HEAD 确认缺失的 5 个复合告警回归测试已恢复，并与现有验证共存。 |
| RO4 | 本轮 | RSI 在收盘价无效或样本不足时返回空值，收盘与实时评估 goroutine 均捕获 panic 并记录后继续运行；补充零收盘和规则 panic 回归。 |
| RO5 | 本轮 | Validate 拒绝 crypto 的所有收盘指标，以及 index 除 `thermo_tier` 外的收盘指标；编辑器同步过滤不可用指标，并保留已有非法条件供修正。 |
| RO6 | 本轮 | 原测试判断方向错误，纯实时 crypto/index 条件不应显示收盘降级说明；由 RQ2 更正实现和回归断言。 |
| RO7 | 本轮 | ErrorBoundary 支持可选关闭回调，告警弹窗各入口传入关闭逻辑，错误兜底面板可关闭并回到宿主弹窗状态；补充前端静态回归。 |
| RO8 | 本轮 | 当前 HEAD 无法复现：RN2 已改为每个窗口独立保存 `bestWindows`，曲线拼接只处理当前窗口最优结果，不再维护跨窗口 `previousTestEnd` 状态。 |
| RO9 | 本轮 | 当前 HEAD 无法复现：已有同日缺数据后补齐重试测试；本轮补充断言首次评估不认领日期、第二次成功评估认领同一日期。 |
| RP1 | `88e5be7` | 样本外沪深300基准按每个测试窗首点归一为 1，再按窗口衔接收益累计，日期、策略和基准长度保持一致；修正回归测试不再把原始指数点位当作预期。数据截至 2026-12-01 时最后一个不足 12 个月的测试窗被完整窗规则排除，界面副标题显示最后一个完整测试窗日期。回归测试覆盖两个测试窗口。 |
| RP2 | `cff01cc` | `normalizeJSONSlices` 保留 `json.Marshaler`、`encoding.TextMarshaler` 和 `[]byte`，非 nil 纯标量切片直接复用，递归深度限制为 64；补充 RawMessage、字节切片、嵌套指针/map/interface 和 TextMarshaler 回归。 |
| RP3 | `e18f907` | 删除只被测试使用的 `temperatureLabTestStart` 及孤立测试；温度计响应回归已使用 nil 嵌套切片验证 Web 层空数组归一。 |
| RP4 | `8eb86da` | 将 `mt sync` 与 Web 的 `OnStocksSyncComplete` 重复注册逻辑抽为 `job.RegisterFactorRankSync`，两条入口共用同一实现并补注册回归。 |
| RQ1 | `a25e889` | PUT 复合告警省略 `enabled` 时先读取原记录并沿用原值；启用和禁用两条路径均有 API 回归。 |
| RQ2 | `0768e91` | `DailyEvaluationNote` 仅在规则含收盘指标时返回；纯实时 crypto/index 规则返回空字符串，收盘指标与旧实时条件组合仍保留降级说明。 |
| RQ3 | `4744478` | 单条股票 RSI 在目标日最新收盘价为 0、NaN 或 Inf 时返回 nil，避免过滤无效行后冒用昨日 RSI；补充单条告警回归。 |
| RQ4 | `a9d1ae6` | watcher panic 通过失败通知清理对应订阅并触发 Reload，规则按当前配置重新订阅；补充一次 panic 后同主题继续评估回归。 |
| RQ5 | `36bce76` | 温度计实验室跳过无最优结果的窗口时插入曲线断点，避免缺失窗口被绘制为连续区间；补充拼接回归。 |
| RQ6 | `681e0e6` | 样本外拼接曲线图例移到图表顶部并增加上边距，避免覆盖 X 轴日期。 |
| RQ7 | `67a6ecd` | 热力图 visualMap 设置两位精度，色阶端点显示真实数值而不显示「-0」。 |
| RQ8 | `7d33a75` | 完整测试窗截至日期放入样本外拼接曲线面板副标题，确保用户在图表区域可见。 |
| RQ9 | `0fde0a6` | 基准缺失窗口按日期补齐 `null`，保证 `dates`、`equity`、`benchmark` 三数组等长并让 ECharts 断线；httptest 回归覆盖 JSON null。 |
| RQ10 | `6d38424` | 先以边界回归确认完整窗口截至 `testTo` 前一日不应被排除，再按实际完整日构建窗口；只有存在部分测试数据但未完成的窗口才返回完整窗日期，边界正好结束时不显示该文案。 |
| RQ11 | 本提交 | 文档将 RP1 验证范围收窄为两个测试窗口的回归测试，删除超出实际测试的离线窗口夹具表述。 |
| RR1 | `afbcd03` | 修复 RQ4 的 panic 热循环。watcher 失败通知携带订阅代次，主循环按 1s、2s、4s… 退避并在连续 5 次失败后隔离 topic，通过 `alerts` 事件提示“该标的告警已暂停：评估异常”；规则变化解除隔离，单条价格告警 `observe` 捕获 panic 后继续评估同主题其他规则。确定性持续 panic 回归确认 3 秒内不超过 3 次并最终隔离，修改规则后恢复评估。 |
| RR2 | `6205ea6` | 复合告警更新改为单条 `UPDATE ... enabled=COALESCE(?, enabled)`，省略 enabled 时不覆盖并发更新；handler 对更新过程的 `sql.ErrNoRows` 统一返回 404。 |
| RR3 | `8bcc56f` | `appendTemperatureCurve` 遇到日期与权益长度不一致时插入曲线断点，避免不完整窗口与前一段连续绘制。 |
| RR4 | 本提交 | 补充 RQ4 的 panic 热循环风险、指数退避、连续失败隔离和规则变化恢复说明，阶段收口记录同步更新。 |
| RS1 | `13bd094` | 失败重试成功重订阅后清零 `retryAt`，按 `failures` 判断规则变化，清理已删除 topic 的健康状态，过期重试不再把主循环等待时间设为零；删除规则和非交易时段回归确认 1 秒内不空转。 |
| RS2 | `df302bb` | 实时复合规则比较忽略系统维护的 `LastEvalDate`，纯实时规则不参与生产收盘评估认领；补充规则快照和收盘认领回归。 |
| RS3 | `5d8b4fb` | 告警暂停状态按 topic 保存，新增鉴权 `GET /api/alerts/watch-status` 快照接口；前端按 topic 合并快照与 SSE，单个 topic 恢复不会清除其它暂停状态。 |
| RS4 | 本提交 | 同步 RS1–RS3 的审核结论、独立提交和阶段收口记录，阶段状态保持「待 Claude 最终审核」。 |
| RT1 | `450dde4` | 将告警 topic 配置集合与交易时段内活动订阅集合分开；午休、收盘和周末暂不订阅 `quote:` topic，但保留其失败次数与隔离状态，交易时段恢复不会重新触发 panic。新增交易时段切换回归。 |
| RT2 | `5f95960` | 新增隔离规则删除回归，确认健康状态和暂停快照同时清理，并发送对应 `alert_watch_resumed` 事件。 |
| RT3 | `b230150` | 失败 1–4 次改规则不再发送“已恢复评估”；补充收盘评估对混合实时/收盘复合规则的认领回归。前端快照只补齐未被 SSE 触碰的 topic，SSE 暂停/恢复事件优先，避免异步 GET 覆盖较新的状态。 |
| RT4 | 本提交 | 修正文档措辞，明确健康表仅按不受交易时段影响的当前规则清理；阶段收口记录同步 RT1–RT3，状态保持「待 Claude 最终审核」。 |

本轮已知遗留项：浏览器真实副本逐页验收仍需由 Claude 完成。当前 `factor_rank_daily` 已由每日股票截面同步落库，综合排名采用股票截面平均秩分位；C7 的 Quote、Predict、CustomStrategy 和 `api.ts` 拆分已在 Round8 完成。告警暂停快照为进程内运行状态，服务重启后由 watcher 重新建立，不写入生产库。阶段七状态保持待 Claude 最终审核，不能因上一轮 `a711fe4` 提前标记完成而提前宣告收口。

### Batch D（投研进阶，按额度挑做）
- [x] `D1` 交易日历 + 数据源健康度（新增 SQLite `trade_calendar` 与 2026/2027 内置休市日，调度改用日历判断；统一 HTTP 请求统计成功率、403/501、延迟并按健康接口访问时持久化到 SQLite）
- [x] `D2` 看盘三栏工作区（自选/最近浏览、当前 K 线工作区、盘口与研究工具三栏；Alt+↑/↓ 切换标的，栏宽写入 localStorage，窄屏自动单栏）
- [~] `D3` 温度计模型研究实验室（参数网格 ≤2,000 组、训练 3 年 / 测试 1 年滚动窗、稳定性惩罚、当前生效参数样本外基线、待确认参数集及 RK5 拼接修复已交付；真实副本最终验收待审核）
- [x] `D4` 因子 IC / 分层回测（月度 Rank IC、IR、五分位组合、换手与 1–12 月衰减，DuckDB 缓存，财报严格 Published < date，选股页因子研究标签）
- [~] `D5` 行业分类与 Brinson 归因（行业 ETF 等权基准、组合权重、配置/选股/交互效应已修复；RI5 文档收口待审核）
- [x] `D6` 事件日历（统一自选与持仓 A 股本地事件、除权除息和 CSV 导入降级页面已交付）
- [~] `D7` 复合条件告警（收盘口径、单日去重、真实穿越、股票 `factor_rank_daily` 及 RK1/RK4 评估边界已修复；真实副本最终验收待审核）
- [x] `D8` DuckDB 维护与备份策略（沿用既有三库状态、快照、备份展示及需确认的手动清理入口，本轮未引入自动删除）

### 批次交付记录（Codex 每批结束时填写，供 Claude 审核）

| 批次 | 提交范围 | 门禁结果 | 真实数据验证 | 跳过项及原因 | 审核结论 |
|---|---|---|---|---|---|
| A | `0db6346` 至 `cc5e23b`（22 个功能提交） | `gofmt -l` 无输出，`go vet ./...`、`go build ./...`、`CGO_ENABLED=1 go test -count=1 ./...`、并发相关包 `-race`、`npm run build` 和 7 项前端单测通过。Vite 报告一个 533.46 kB 的 ECharts 分块。 | `review-1201` 副本复制至 `data/scratch/p7/`，关闭调度、通知和告警，在 8092 验收。核心五策略逐项对比见 A9 提交说明，分层策略收益由 68.14% 经记账修正到 67.16%、经次日收盘执行到 62.66%。A10 慢网切换、A11 危险确认键盘操作、A12 BTCUSDT 与 600519 亮暗主题通过，截图位于 `data/scratch/p7/_verify/output/playwright/`。A8 两源同日 PE 重叠为 0，校准由回归测试覆盖。Q12 抽查的 3,138 个沪深300交易日无历史开高低价，界面提示按收盘价估算。 | Q13–Q21 按本轮范围延后。Q5 随 A1 提交。 | 待审核 |
| B | `950c95e`, `056fb8a`, `2804eeb`, `963d315`, `6e5422d`, `01daf28`, `d065b6d`, `b326570`, `1795662`, `20b9418`, `3f8081e`, `defcef4` | `gofmt -l ./cmd ./internal` 无输出，`go vet ./...`、`CGO_ENABLED=1 go test -count=1 ./...`、`go test -race -count=1 ./internal/job ./internal/web ./internal/store`、`cd web && npm run build` 和 9 项前端单测通过。Vite 仍提示 533.46 kB ECharts 安装分块，留给 C2。 | 8092 副本验证：B1 沪深300合并 5,321 天；B2 财报 300/5,231、前 300 中 268 只股息率、海外 7/7；B3 五组罗盘至 12-01；B4 V=20.7 对应 ERP 79.3%、雷达 PE 分位 52.5%；B5 全收益 463 日对齐；B6 五组模型体检状态 green；B7 预热后选股 12 ms、广度 2 ms；B8 Playwright 首页初始 overview 请求基线为 2 次，改动移除引导重复请求；B9 9 项单测和亮暗主题 token 构建通过。截图位于 `data/scratch/p7/_verify/output/playwright/`。 | B2 StockDB 未启动，未运行其二进制；全球指数先受副本代理影响，临时直连后完成 7/7 并恢复配置。B7 首次全市场物化仍有 DuckDB 冷构建耗时，启动预热仅在嵌入式生产静态服务启用，避免测试竞态。B9 保留格式工具与图表/输入精度计算中的 `.toFixed`。 | 待审核 |
| C | `5454c34`, `6426ba5`, `91544e2`, `de327a6` | C5 完整领域路由注册与 PMProposals 短缓存共享查询，C6 `applyRuntime` 三领域拆分与统一日线截止裁剪，RC1/RC7 补齐导航与任务完成事件；`gofmt`、`go vet`、受影响 Go 测试、前端 `npm run build` 和 20 项 `npm test` 通过。 | 8092 副本确认侧栏桌面/移动抽屉可见，截图 `rc1-desktop-sidebar.png`、`rc1-mobile-drawer.png`；未知 API 仍返回 401。 | 当时 C7 Quote/Predict/CustomStrategy/api.ts 大文件拆分留待下一轮，RC7 仅修复任务完成事件，DataTable 迁移按上一轮结论跳过；C7 后于 Round8 完成。 | 待审核 |
| D | `0021d73`, `0b98aea`, `c7ffee4`, `b7b282a` | D1–D3 受影响 Go 测试、`go vet`、前端 `npm run build` 和 20 项 `npm test` 通过；收口另行通过全量 `go test -count=1 ./...`、指定包 `-race`。 | D1 数据页真实副本截图 `data/scratch/p7/_verify/d1-source-health.png`，显示健康面板与真实副本数据。D2 代码测试通过，浏览器截图 `d2-quote-workspace.png` 仍遇已有 ECharts/行情渲染器 `x is not a constructor`，工作区未完成可见验收。D3 使用已有真实副本回测数据路径的走步/压力测试和参数扫描回归。 | D4–D8 未做：因子 IC、行业归因、事件日历、复合告警、DuckDB 保留策略留待后续；D1 直接绕过统一 `datasource.GetBody` 的插件请求暂不计入健康统计。 | 待审核 |
| Round6 | `4768141`, `ce65f93`, `c847bf9`, `9bc4e0a`, `b8157ba`, `6e69aac`, `b6611ae`, `6b46fc4`, `fa7a64a`, `c09b6ac`, `f5ce456`, `cf31ab2`, `893f2b8`, `cca6285` | RD1–RD9、RE1–RE3、RE5–RE6 受影响包测试、`go vet`、全量 Go 测试、指定包 `-race`、前端构建和 24 项前端单测通过；RE1 后 ECharts 单分块约 655 kB，构建仅保留 Vite 警告。 | 最终 HEAD 在 `review-1201` 副本以 8092 启动，overview/quote/screener/backtest/history/data 六页控制台错误均为 0（仅登录表单无障碍 verbose）。截图为 `overview-final.png`、`quote-final.png`、`screener-final.png`、`backtest-final.png`、`history-final.png`、`data-final.png`，RE2 另有 `quote-desktop-re2.png`、`quote-mobile-re2.png`，均位于 `data/scratch/p7/_verify/round6/`。 | 当时 RE4 跳过，温度计专用 walk-forward 热力图、候选参数集确认和审计未在本轮实现。C7 剩余 Quote/Predict/CustomStrategy/api.ts 拆分及 D4–D8 未做，后续批次已补齐其中相应任务。 | 待审核 |
| Round7 | `d3faf48`, `bb190db`, `5a29c43`, `141eaaf`, `4769ad6`, `31a9838`, `5d73ac9`, `860f214`, `7896f11` | `gofmt -l ./cmd ./internal` 无输出；`go vet ./...`、全量 `go test -count=1 ./...`、`go test -race -count=1 ./internal/job ./internal/web ./internal/store ./internal/backtest ./internal/sim`、`cd web && npm run build && npm test` 全部通过。ECharts 单块约 655 kB 的既有 Vite 警告仍存在。 | `review-1201` 副本 8092 上实验室 64 组、18 个滚动窗真实运行，当前生效版本 `a465e921f38f` 的样本外基线与最高候选均由接口返回，已核实最高候选版本 `64f9ccc43a25` 样本外夏普 `1.92`、收益 `44.95%`、回撤 `-16.87%`、稳定性惩罚 `0.14`、综合分 `1.61`；因子研究 712,522 行样本页面、看盘/选股/实验室及 overview、backtest、history、data、crypto、portfolio、predict 九页最终控制台无 error。截图位于 `data/scratch/p7/_verify/round7/`。 | 当时 C7 Quote/Predict/CustomStrategy/api.ts 大文件拆分、D3 二维热力图和 OOS 拼接曲线、D5 完整 Brinson 页面、D6 统一事件日历、D7 完整条件构建器与收盘指标评估未做；后续批次已补齐 C7 与相应 D 项。StockDB 未启动，未进行全市场联网拉取。 | 待审核 |
| Round8 | `18841ba`, `3552a4c`, `a00f9b3`, `ed61de8`, `462e661`, `a24e933`, `b063d9f`, `056865b`, `06e55f1`, `fb62cf3`, `2e47a70`, `b20520b`, `01c35ea`, `e13bfc3` | RG1–RG6、D3、D5、D6、D7、C7 独立提交；受影响 Go 测试、web/store/job race、前端构建和 27 项单测通过。ECharts 约 655 kB 分块警告仍存在。 | 8092 登录副本逐页访问 overview、quote、screener、backtest、history、data、crypto、portfolio、predict、temperature-lab、calendar，控制台 errors 均为 0，截图位于 `data/scratch/p7/_verify/round8/`。RG2 普通历史截面后 20/60/120 日列与多因子综合得分及六因子列均可见。 | StockDB 未启动，未做全市场联网拉取。全量收口门禁仍在执行。 | 待审核 |
| Round9 | `007a411`, `d612012`, `ff7300c`, `028779d`, `5d231c4`, `ec4e509`, `92f4cfd`, `fc944d8`, `26e4d88` | RK1–RK9 逐项失败回归后独立提交；`gofmt -l ./cmd ./internal` 无输出，`go vet ./...`、全量 `CGO_ENABLED=1 go test -count=1 ./...`、`go test -race -count=1 ./internal/job ./internal/web ./internal/store ./internal/backtest ./internal/sim`、`npm run build` 和 30 项 `npm test` 全部通过。 | 本轮按红线未启动浏览器，也未启动或修改真实副本；合成夹具覆盖收盘认领、除权涨跌幅、长假穿越、实时指标隔离、样本外拼接、Brinson、DataTable 和零收盘价。真实副本逐页验收留给 Claude。 | 当时 C7 拆分和本地因子排名尚未完成，已分别由 Round8 与本轮 RL2 补齐；D3/D5/D7 浏览器收口留待后续审核；未运行 StockDB、未做全市场联网拉取。 | 待 Claude 最终审核 |
| Round10 | `a5acc2e`, `186d56a`, `9d1e5cb`, `83c2aed`, `aa79a06`, `3e369fb`, `7c4d23d` | RL1–RL6 逐项失败回归后独立提交；各提交已分别通过 `gofmt`、`go vet ./...`、受影响包测试，RL5 另通过 `npm run build` 与 `npm test`。最终全量门禁见本轮结束记录。 | 本轮按红线未启动浏览器、未启动真实副本、未运行 StockDB；使用离线合成夹具验证候选回测、排名分位、同步回调、热力图、等价参数展示和排名清理。 | 真实副本逐页验收仍交由 Claude；ECharts 约 655 kB 的既有单分块警告保留。 | 待 Claude 最终审核 |
| Round12 | `aa3f0a9`, `1e4196f`, `2119e00`, `79dd742`, `26dbd9c`, `da8b4da`, `4660622`, `2824074`, `66fe6c4` | RM2–RM10 逐项补失败回归后独立提交；受影响 Go 测试、`gofmt`、`go vet`、前端 `npm test`、`npm run build`、`npm run lint` 通过。lint 保留 35 条 exhaustive-deps warning，无 rules-of-hooks error。 | 本轮未启动浏览器或真实副本，未运行 StockDB，未写生产库，使用离线夹具覆盖列表空数组、Hook 顺序、收盘告警口径、Brinson partial-nil、实验室 gap、前复权异常行和组合空权重。 | 浏览器真实副本验收仍由 Claude 完成；ECharts 约 655 kB 既有分块警告和 lint warning 保留。 | 待 Claude 最终审核 |
| Round13 | `ab66647`, `2c00d24`, `14ea394`, `0b5862d`, `42fc1ca`, `d1fbfce`, `a189cf2`, `82086d3`, `db09545`, `f137172`, `ce6aac2` | RN1/RN2 温度计实验室响应空切片、价格基准曲线和候选单次计算回归通过；RN3 一次排序计算因子分位；RN4 过滤非股票 `factor_rank`；RN5 CLI 同步注册因子排名回调；RO1 将 35 条 Hook warning 清零。受影响 Go 测试、前端 `npm run build`、`npm test`、`npm run lint` 均通过。结束门禁补跑 `gofmt -l`、`go vet ./...`、`CGO_ENABLED=1 go test -count=1 ./...`、指定五包 `go test -race -count=1`、前端三项命令，全部通过。 | 本轮未启动浏览器或真实副本，未运行 StockDB，未写生产库；RN1 的基准曲线回归使用离线 `backtest.Result.Close`，64 组真实副本数值仍待 Claude 复核。 | RN6 仅补文档，RN1/RN2 因同一实验室重构在 `ab66647` 合并提交；浏览器真实副本验收仍由 Claude 完成；ECharts 约 655 kB 既有分块警告保留。 | 待 Claude 最终审核 |
| Round15 | `88e5be7`, `cff01cc`, `e18f907`, `8eb86da` | RP1–RP4 逐项失败回归后独立提交；各项均通过 `gofmt -l ./cmd ./internal`、`go vet ./...`、受影响 Go 测试和 `go build ./...`。RP1 另通过 `npm run build`、`npm test`、`npm run lint`；前端回归确认完整测试窗日期文案。 | 本轮未启动浏览器、真实副本或 StockDB，未写生产库；RP1 回归测试覆盖两个测试窗口的基准首点 1 和逐日收益连乘，RP2 使用离线 JSON 结构验证特殊切片与嵌套空数组，RP4 使用本地 SQLite 调度夹具验证公共回调注册。 | 真实副本浏览器验收仍由 Claude 完成；ECharts 约 655 kB 的既有单分块警告保留。 | 待 Claude 最终审核 |
| Round16 | `a25e889`, `0768e91`, `4744478`, `a9d1ae6`, `36bce76` | RQ1–RQ5 逐项先写失败回归再修复并独立提交；每项均通过 `gofmt -l ./cmd ./internal`、`go vet ./...`、受影响包 `CGO_ENABLED=1 go test -count=1` 和 `go build ./...`。收口门禁通过全量 `CGO_ENABLED=1 go test -count=1 ./...`、`go test -race -count=1 ./internal/job ./internal/web ./internal/store ./internal/backtest ./internal/sim`、`web` 的 `npm run build`、`npm test`、`npm run lint`。`npm run build` 保留既有约 655 kB ECharts 单分块警告。 | 本轮未启动浏览器或真实副本，未运行 StockDB，未写生产库；RQ1–RQ5 使用离线 API、SQLite、行情事件和温度计曲线夹具完成回归。 | 真实副本浏览器验收仍由 Claude 完成；ECharts 既有分块警告保留。 | 待 Claude 最终审核 |
| Round17 | `681e0e6`, `67a6ecd`, `7d33a75`, `0fde0a6`, `6d38424`, `22c0769` | RQ6–RQ11 逐项先写失败回归再修复并独立提交；`gofmt -l ./cmd ./internal` 无输出，`go vet ./...`、全量 `CGO_ENABLED=1 go test -count=1 ./...`、指定五包 `go test -race -count=1 ./internal/job ./internal/web ./internal/store ./internal/backtest ./internal/sim`、`web` 的 `npm run build`、`npm test`、`npm run lint` 全部通过。 | 本轮按红线未启动浏览器或真实副本，未运行 StockDB，未写生产库。 | 真实副本浏览器验收仍由 Claude 完成；ECharts 约 655 kB 的既有单分块警告保留。 | 待 Claude 最终审核 |
| Round20 | `13bd094`, `df302bb`, `5d8b4fb` | RS1–RS3 逐项先写失败回归再修复并独立提交；受影响 Go 包测试、`gofmt`、`go vet`、`go build ./...`、前端 `npm run build`、`npm test`、`npm run lint` 全部通过。 | 本轮按红线未启动浏览器或真实副本，未运行 StockDB，未写生产库；RS1/RS2 使用离线 SQLite 与行情事件夹具，RS3 使用运行时状态快照和 API 空列表 httptest。 | 浏览器真实副本验收仍由 Claude 完成；ECharts 约 655 kB 的既有单分块警告保留。 | 待 Claude 最终审核 |
| Round21 | `450dde4`, `5f95960`, `b230150` 及本次文档提交 | RT1–RT3 逐项补失败回归后完成；RT1/RT2/RT3 的受影响 Go 测试、`gofmt`、`go vet`、`go build ./...`、前端 `npm run build`、`npm test`、`npm run lint` 已通过。 | 本轮未启动浏览器或真实副本，未运行 StockDB，未写生产库；交易时段切换、删除隔离规则、未隔离规则改动、收盘混合规则和 SSE/快照合并均使用离线夹具。 | 真实副本浏览器验收仍由 Claude 完成；最终全量 `-race` 门禁在本轮结束前执行。 | 待 Claude 最终审核 |

### 阶段七收口记录（待 Claude 最终审核）

- 必须修 RK1–RK5 已完成。收盘复合告警在数据齐全后才认领交易日，`change_pct` 使用前复权，穿越取前一交易 K 线，实时路径不再把收盘指标当价格，样本外曲线按窗口衔接日收益拼接。
- 建议修 RK6–RK9 已完成。Brinson、DataTable、阶段文档状态和前复权零值边界均有回归覆盖。
- RP1–RP4 已完成。样本外基准首点归一、JSON 特殊切片保护、温度计实验室死代码清理和因子排名回调去重均有离线回归覆盖。
- 本轮提交 `88e5be7`、`cff01cc`、`e18f907`、`8eb86da` 均已本地提交，未 push，未启动浏览器，未写生产库，未结束 `mt-t41.exe`，未运行 StockDB。
- RQ1–RQ5 已完成。PUT 启用状态继承、收盘说明口径、单条 RSI 无效收盘保护、实时 watcher panic 重订阅和温度计跳过窗口断点均有失败回归覆盖。
- 本轮提交 `a25e889`、`0768e91`、`4744478`、`a9d1ae6`、`36bce76` 均已本地提交，未 push，未启动浏览器，未写生产库，未结束 `mt-t41.exe`，未运行 StockDB。
- RQ6–RQ11 已完成。拼接曲线图例和完整窗日期披露位置、热力图色阶精度、基准缺失 null 对齐、完整窗口边界判断及文档措辞均已修正，并分别补充回归测试。
- 本轮提交 `681e0e6`、`67a6ecd`、`7d33a75`、`0fde0a6`、`6d38424`、`22c0769` 及本次门禁记录提交均已本地提交，未 push，未启动浏览器，未写生产库，未结束 `mt-t41.exe`，未运行 StockDB。
- 阶段状态为「待 Claude 最终审核」。RL1–RL6、RP1–RP4 与 RQ1–RQ11 已完成，当前遗留为 D3/D5/D7 的真实副本浏览器收口和 Claude 最终审核；factor rank 本地排名与 C7 文件拆分已据代码完成。
- RR1–RR3 已完成。告警 watcher 的 panic 热循环已采用带订阅代次的指数退避和连续五次隔离，复合告警更新已改为单条保留省略状态的 SQL，温度计曲线长度异常会插入断点。
- 本轮提交 `afbcd03`、`6205ea6`、`8bcc56f` 及本次文档提交均已本地提交，未 push，未启动浏览器，未写生产库，未结束 `mt-t41.exe`，未运行 StockDB。阶段状态仍为「待 Claude 最终审核」，真实副本浏览器验收仍由 Claude 完成。
- RS1–RS3 已完成。过期重试不再空转，删除规则和非交易时段均有回归；纯实时复合规则不会因 `LastEvalDate` 变化而重建订阅，也不会被收盘评估认领；告警面板按 topic 保存暂停快照并提供鉴权 GET 接口。
- 本轮提交 `13bd094`、`df302bb`、`5d8b4fb` 已本地提交，未 push，未启动浏览器，未写生产库，未结束 `mt-t41.exe`，未运行 StockDB。RS4 文档提交完成后阶段状态仍为「待 Claude 最终审核」，真实副本浏览器验收仍由 Claude 完成。
- RT1–RT3 已完成。交易时段切换不会解除隔离，删除规则会清理暂停快照，未达到隔离阈值的规则变更不会发送恢复事件；收盘混合规则和前端 SSE/快照合并均有离线回归。
- 本轮提交 `450dde4`、`5f95960`、`b230150` 及本次 RT4 文档提交均已本地提交，未 push，未启动浏览器，未写生产库，未结束 `mt-t41.exe`，未运行 StockDB。阶段状态保持「待 Claude 最终审核」，真实副本浏览器验收仍由 Claude 完成。


### 阶段七最终审核结论（Claude，2026-12-03，基线 `0da99de`）

**结论：阶段七通过最终审核，收口。**

- 门禁（审核工作树独立复跑）：`gofmt -l ./cmd ./internal` 无输出，`go vet ./...`、全量 `CGO_ENABLED=1 go test -count=1 ./...`、`./internal/job ./internal/web ./internal/store ./internal/backtest ./internal/sim` 的 `-race` 全部通过；前端 `npm run build`、`npm test`（37 项）、`npm run lint`（0 error 0 warning）通过。
- 浏览器（真实数据副本 `data/scratch/review-1201/`，`-schedule=false`）：今日市场、历史、K 线看盘、选股、策略工作台、数据同步、加密、Polymarket、温度计实验室 9 页及复合告警标签均正常渲染、控制台零 error，每页 4 秒内接口请求 0–6 次，无重复请求循环。温度计实验室 64 组网格约 6 秒出结果，64 种不同样本外结果，拼接曲线策略与沪深300 基准同为首点 1。复合告警的新建、禁用保持、PUT 省略 enabled、校验拒绝、404 均经 API 实测。
- 告警 watch 主循环（最后一次审核实测）：退避中删除规则、非交易时段、隔离后主循环 1 秒内 0–2 轮；确定性 panic 上限 5 次；隔离后 5 轮交易时段切换、50 次 Reload、50 次 publish 与新订阅者均不拉起；暂停事件不走 webhook；无数据竞争与泄漏。
- 全过程 22 轮 Codex 开发、每轮由 Claude 审核；审核意见编号 RA–RT，文件位于 `data/scratch/p7-logs/review*-fixes.md`（不入 Git）。

**已知遗留（不阻断，留给后续阶段）**

1. 非交易时段修改已隔离 `quote:` 规则时，「已恢复」提示要到下一个交易时段才推送（`alerts.go:228-238` 应遍历 configured 而非 desired）。
2. 加密行情源配置变化会被视为规则删除并清除隔离，改回原配置后会重新经历 5 次失败与一次暂停提示（属于用户操作，可接受）。
3. SSE 断线重连后不会重新拉取告警暂停快照，断线期间漏掉的暂停/恢复事件需刷新页面（阶段七之前即存在）。
4. 告警暂停状态为进程内状态，服务重启后重新建立。
5. 财报在线回填仅覆盖自选、持仓与前 300 只；全市场需 CSV 导入或用户启动 stockdb 后补齐；stockdb `div` 单位未核实（已加 30% 合理性校验）。
6. 个股行业映射与 A 股事件日历依赖 CSV 导入，未映射个股在 Brinson 中计入「其他」。
7. 主板 ST 涨跌幅暂按 5%，缺逐日帽子数据，待核实。
8. ECharts 单分块约 655 kB（按需注册后的实际体积；禁止内部切分，见 RE1），构建告警阈值设为 700 kB。
9. 本期多处提交边界与「一项一提交」规则有偏差（已记录于 handoff），历史未改写。

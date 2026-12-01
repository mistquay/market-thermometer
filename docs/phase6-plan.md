# Market Thermometer 阶段六长周期实施方案（核心缺陷根治 + 界面重塑 + 高级投研进阶）

> **编制日期**：2026-12-01  
> **基线 Commit**：`899a7e9`（阶段一～五可执行项已完成，全仓库 `go test -race` 与前端构建全绿）  
> **适用对象**：Codex 等后续编码 Agent  
> **提交与验证纪律**：严格遵守根目录 [AGENTS.md](../AGENTS.md) —— **每完成一个带编号的独立子任务（`T6.1`–`T6.18`），必须跑通门禁（`gofmt` / `go vet` / 受影响包 `go test -race` / 前端 `npm run build`），立即按建议标题做一次独立本地 Commit，并顺手勾选底部进度表；未经明确要求严禁 `git push`。**

---

## 0. 本期规划总览

本期基于 `2026-12-01` 实盘启动与页面实测暴露出的 **5 大真实痛点**（回测区间异常缩水到 10 天、17:30 后启动立即全量同步 7,800+ 只股票拖慢首页、股债利差缺历史曲线且强绑定底层公式、回测表格过大且 10 项图例压住 Y 轴、K 线看盘打开为空白），结合专业量化终端演进方向，规划为 **4 个批次、共 18 个原子任务（`T6.1`–`T6.18`）**：

```mermaid
flowchart LR
  B1["Batch 1 (T6.1-T6.5)<br/>P0缺陷根治 + 首页5秒极速同步 + ERP曲线 + 看盘秒开 + 回测排版修复"] --> B2["Batch 2 (T6.6-T6.8)<br/>回测可视化Pro(月度热力/滚动超额) + 策略画布瘦身 + 整体UI重构"]
  B2 --> B3["Batch 3 (T6.9-T6.14)<br/>多因子评分 + 组合优化/压力测试 + 复盘归因 + 风格罗盘 + 加密Pro + 策略母组合"]
  B3 --> B4["Batch 4 (T6.15-T6.18)<br/>批量同步可取消 + Ctrl+K超级工作流 + 窄屏/PDF报告 + 性能基准与重编"]
```

---

## Batch 1：P0 缺陷根治、极速首页同步与核心体验修复（最高优先级）

### T6.1 根治多数据源合并缺陷（修复回测区间缩水至 10 天 & 备用源尾部不生效）
- **建议 Commit**：`fix(job): merge metric history across primary and fallback sources by priority`
- **现象与根因（实测截图复现）**：
  - 用户在「策略回测」设了 `回测起点 2014-01-01`，但回测区间实际变成了 `2026-11-20 ~ 2026-12-01`（仅 8 个交易日，年化被放大成 `+214%`）。
  - 根因在 `internal/job/score.go` L52–L73 & L131–L141：
    1. `syncOne` 在 `csindex` 触发 403 时通过 `fallbackMetric` 把最近 ~10 天尾部写入了 `raw_metric`（`source="tencent"` 或 `"tdx"`）；
    2. `job.Run` 的 `pickSource` 只读取**单一来源** `src`，仅对 `CNHS300PE` 调用了 `fillMissingPoints`，却没有合并 `CNHS300Close`、`CNCSIAllAmount` 等核心指标的多源数据；
    3. 一旦主源未命中路由或落入 `for s := range have`（Go map 随机遍历）选到仅有 8 天尾部记录的备用源，整个 `days` 交易日历直接从 5,300+ 天缩水为 8 天！反之选到 `csindex` 时又丢弃了备用源补齐的最新交易日。
- **实施方案**：
  1. 在 `internal/job/score.go` 实现统一的确定性多源合并函数 `loadMetricSeries(ctx, st, metric, route, cov)`：
     - 收集该 `metric` 在 `raw_metric` 中所有可用来源及其覆盖条数/起止日期；
     - 确定优先级顺序：先按 `hub.Route(metric)` 排，再按固定兜底顺序追加已存在来源（如 `csindex` > `eastmoney` > `tencent` > `tdx` > `eastmoney_constituents` > `estimated`，其余按字典序排序，**彻底消灭随机 map 遍历**）；
     - 将所有来源按“低优先级打底、高优先级同日覆盖”的规则合并为一条连续完整时间序列（长历史由完整源提供，最新缺失交易日由备用源无缝补齐），同时返回主来源标签供展示。
  2. 为 `store.Coverage` 或 `job.Run` 增加断言：若某备用源仅有极短尾部，绝不会遮蔽长历史主源。
- **验收标准**：
  - 在 `internal/job` 新增单元测试：构造 `csindex` 含 `2014-01-01 ~ 2026-11-27` 与 `tencent` 含 `2026-11-20 ~ 2026-12-01`（分别测试 `csindex` 在路由、不在路由、或路由只有备用源三种场景），验证 `LoadDays` 始终产出 `2014-01-01 ~ 2026-12-01` 完整序列且同日高优先级源值胜出。

---

### T6.2 两级优先级同步架构（启动 5 秒刷新首页/自选/热门ETF，解耦全市场 7,800+ 个股）
- **建议 Commit**：`feat(sync,schedule): prioritize fast homepage & watchlist sync and decouple full-market stock backfill`
- **现象与根因**：
  - `internal/job/schedule.go` L52–L58 & L70：服务启动若正值 17:30–22:00，`Scheduler.Run` 立刻同步调用 `r.RunSync(ctx, false)`，直接开始同步全市场 7,800+ 只股票，锁死 `Runner` 单任务队列十几分钟，导致刚打开首页时长时间卡顿/迟迟看不到最新数据。
- **实施方案**：
  1. **定义 Tier 1「首页极速同步」（`StartSyncFast` / `RunSyncFast`，目标 < 8 秒）**：
     - 同步 7 项核心大盘指标 → 立即执行 `Score` 打分（首页温度、ERP、信号瞬间最新）；
     - 同步**用户自选股/自选 ETF（`stock_watch`）+ 模拟盘当前持仓标的 + 14 只核心主题 ETF（`coreThemeETFs`）**（合计通常仅 15–50 只，走并发池 2–3 秒完成）；
     - 触发 `invalidateScreenerCache`、`invalidateMarketBreadth` 与低延迟估值雷达预热。
  2. **解耦 Tier 2「全市场个股日线同步」（`StartSyncStocks` / 后台独立调度）**：
     - `Scheduler` 每日交易日到点（或重启进入窗口时）**第一步先跑 Tier 1**（几秒内让首页完全就绪并可做策略/告警评估）；
     - 新增数据库配置 `schedule.full_stocks_mode`（默认 `delayed`：Tier 1 完成后延迟 90 秒在后台低优先级跑全市场增量同步，仅补齐今日未同步标的；可选 `manual`：彻底关闭自动全市场同步，仅用户手动点击时运行）；
     - 保持 `Runner` 允许记录当前阶段（`core` / `watchlist` / `stocks`），并在 `DataPage.tsx` 与 `Overview.tsx` 把「刷新首页与自选（极速）」作为默认主按钮，把「同步全市场 7,800+ 个股」明确标为后台慢任务。
- **验收标准**：
  - 单元测试验证：调度器在 19:00 启动时先执行 Tier 1（不阻塞在全市场个股），自选与核心 ETF 几秒内即更新；`manual` 模式下绝不自动触发全市场 7,800 只股票拉取；`go test -race ./internal/job/...` 全绿。

---

### T6.3 股债利差（ERP）独立历史曲线专题 & 估值锚解耦（不再强绑底层单一公式）
- **建议 Commit**：`feat(erp,engine,ui): add standalone ERP historical band chart and configurable valuation anchor`
- **用户反馈与设计目标**：
  - 目前 ERP 仅作为底层数学公式里的一个裸数字，既没有历史走势图，又强行绑定为估值分位 `V` 的唯一计算口径。
- **实施方案**：
  1. **后端独立 ERP 历史接口（`GET /api/erp/history?code=000300`）**：
     - 支持 `000300`（主历史，自 2011 年起）以及估值雷达已落盘 PE 历史的宽基（`000905`、`000852`、`000922`、`000688`）；
     - 按交易日对齐指数 `PE(TTM)`、中国 `10Y 国债收益率` 与指数收盘价，返回 `dates`、`erp`（百分点形式如 `5.82`）、`pe`、`bondY10`、`close`，以及统计参考线：`mean`、`plus1Std`、`plus2Std`、`minus1Std`、`minus2Std`、当前值在 `3Y / 5Y / 10Y / 全部` 窗口的历史分位。
  2. **引擎估值参考锚可选解耦（`internal/engine`）**：
     - 为 `engine.Params` 新增向后兼容字段 `ValuationMode string`（JSON `valuationMode,omitempty`，空值默认 `"erp"`，确保已有参数哈希/回测完全零变化！）：
       - `"erp"`：股债利差 ERP 滚动分位（默认，兼容历史）；
       - `"pe"`：纯指数 PE(TTM) 滚动分位（不引入国债利率公式）；
       - `"blend"`：ERP 分位与 PE 分位 50/50 融合；
       - `"neutral"`：关闭估值档对仓位的底层强制绑定（估值档恒定 `"fair"`，ERP 与 PE 仅作为宏观参考指标独立展示，策略纯按择时温度运行）。
     - 在 `Backtest.tsx` 左侧参数栏提供「估值参考锚」下拉选择，在 `Overview.tsx` 文案中弱化“唯一数学公式”表述，改为清晰的「宏观参考指标 · 股债性价比」。
  3. **前端独立 ERP 专题图组件（`web/src/ERPChart.tsx`）**：
     - ECharts 双轴图：左轴绘制 ERP(%) 历史折线 + 浅绿高性价比机会带（`≥ 均值+1σ`）+ 浅红低性价比警戒带（`≤ 均值-1σ`）+ 均值虚线；右轴可一键切换叠加「指数收盘价」或「10Y 国债收益率」；
     - 支持 `3年 / 5年 / 10年 / 全部` 区间与宽基下拉切换；
     - 同时挂载到「历史走势（独立专题面板）」与「今日市场（点击估值卡片/ERP 徽章直接展开查看完整曲线）」。
- **验收标准**：
  - `internal/engine` 单测验证 `ValuationMode == ""` 与旧默认结果逐位一致，验证 `"pe"`、`"blend"`、`"neutral"` 计算与验证规则无误；
  - `internal/web` `httptest` 覆盖 `/api/erp/history`；前端构建与浏览器验收通过。

---

### T6.4 K 线看盘开屏即用（智能默认标的 + 顶部自选/最近/热门ETF 快捷切换栏）
- **建议 Commit**：`feat(ui,quote): auto-load default security and add quick-switch bar in Kline view`
- **现象与根因**：
  - `web/src/Quote.tsx` L84：点击左侧导航「K线看盘」（`#/quote`）时 `fromHash()` 返回 `null`，页面呈现空白搜索占位，用户每次都得手动搜代码。
- **实施方案**：
  1. **智能默认加载顺序**（仅当 `#/quote` URL 无指定标的时触发）：
     - ① 读取 `localStorage` 最近浏览列表 `mt-recent-securities` 的首条；
     - ② 若为空，读取自选列表 `api.stockWatch()` 第一条（优先 `stock`/`fund`）；
     - ③ 若仍为空，默认加载 `fund:510300`（沪深300ETF，或本地已有数据的首只核心 ETF），并同步 `history.replaceState` 更新 URL hash，保证刷新页面不丢当前标的。
  2. **紧凑快捷看盘条（Quick Switcher Bar）**：
     - 置于 `Quote.tsx` 顶部搜索栏紧下方（单行横向可滚动胶囊条，高度 ≤ 40px）：
       - 分组切换：`自选` | `最近浏览` | `核心 ETF`（`510300`、`588000`、`159915`、`515080`、`513180`、`513100`、`518880`、`511010`）| `宽基指数`（`000300`、`000001`、`399006`、`000688`）；
       - 当前选中标的胶囊高亮，点击任意胶囊毫秒切换 K 线与盘口；
       - 若自选为空则优雅降级不显示空白区块。
- **验收标准**：
  - 直接访问 `#/quote` 无需任何搜索操作，1 秒内渲染出完整 K 线、报价与技术指标；切不同分组胶囊均正常加载且无竞态错乱。

---

### T6.5 根治策略回测图例与坐标轴重叠 & 收紧策略对比表空间
- **建议 Commit**：`fix(ui,backtest): prevent chart legend overlap with y-axis and compact strategy comparison layout`
- **现象与根因（实测截图复现）**：
  - `web/src/Backtest.tsx` L329 & L414：5 条策略 × 2（净值 + `${s.label}回撤`）= **10 个图例**全部渲染在 `legend: { top: 0 }`，两行折行后直接压在 `grid[0]` (`top: 38`) 的 `净值` Y 轴标题与刻度 `1.05` 上；
  - 上方「策略收益对比」表格每行都有双行文字 + 宽 padding，5 行占掉近半屏，把净值/回撤主图挤出首屏。
- **实施方案**：
  1. **彻底消除 ECharts 图例冗余与重叠**：
     - `equityOption` 中 `legend.data` 只绑定净值曲线（或直接设置 `legend: { show: false }`，因为上方策略对比表本身就带颜色圆点和复选框！），或者提供紧凑单行横向可滚动 `legend: { type: 'scroll', top: 2, data: shownStrategies.map(s => s.label) }`，且 `grid[0].top` 设为 `48`、`yAxis[0].nameGap = 10`；
     - 隐藏回撤副图系列在图例中的重复出现，改为与主净值系列共享同名显隐联动，tooltip 仍清晰区分 `净值` 与 `回撤%`。
  2. **策略收益对比表极致瘦身**：
     - 改为高密度单行紧凑表（`py-1.5`，策略说明移至名称旁的 `?` / `title` hover 提示，不再占第二行）；
     - 表格右侧加「收起对比表 / 展开」轻按钮，让「4 张 KPI 卡片 + 紧凑对比表 + 完整双联净值/回撤图」在 1080p 屏幕内**首屏完整同屏可见**。
  3. **同步巡检 `CustomStrategy.tsx` 与 `RotationStrategy.tsx` 的 ECharts 图例边距**，确保无任何重叠。
- **验收标准**：
  - 浏览器（1280×720 与 1920×1080）实测勾选全部 5 条策略时，图例与 `净值` / `1.05` 零重叠、首屏直接完整看到净值曲线与回撤曲线。

---

## Batch 2：回测可视化全面升级 & 整体 UI 专业终端重塑

### T6.6 专业级回测可视化套件 Pro（月度收益热力矩阵 + 超额曲线 + 仓位三联图 + 交易分布）
- **建议 Commit**：`feat(ui,backtest): add monthly return heatmap, alpha curve, position pane & trade distribution visuals`
- **目标**：让三大回测模式（大盘温度回测 / 单标的自定义策略 / 多标的轮动策略）拥有机构投研级图表分析能力。
- **实施方案**：
  1. 新建通用可视化组件 `web/src/BacktestVisuals.tsx`（纯前端确定性计算，基于 `dates`、`equity`、`benchEquity`、`position`、`trades`）：
     - **主图模式切换**：`净值曲线` | `对数坐标` | `相对基准超额净值 (Alpha = Strategy / Bench)`；
     - **三联联动图**：上方净值/Alpha + 中间水下回撤面积图（`%`）+ 底部仓位阶梯图（`0–100%`），共享 `dataZoom` 与 `axisPointer` 联动十字线；
     - **月度收益热力矩阵（年 × 1月..12月 + 全年）**：按自然年月计算各月复合收益率，红涨绿跌渐变色块（遵循 A 股红涨绿跌语义变量 `--cn-up` / `--cn-down`），一眼识别季节性与熊市回撤月份；
     - **滚动 250 日指标图**：滚动 1 年策略收益 vs 基准收益 + 滚动超额，识别策略是否只在某一年碰巧有效；
     - **交易盈亏分布图**（单标的策略）：按收益率分桶的盈亏直方图 + 持仓天数 vs 单笔收益率散点图。
  2. 将该套件以清晰的子标签页接入 `Backtest.tsx`、`CustomStrategy.tsx` 和 `RotationStrategy.tsx`。
- **验收标准**：
  - 为月度收益聚合与滚动指标计算补充 `node --test` 单元测试（跨年边界、不足 250 日、空交易）；前端 `npm run build` 通过并在浏览器核验三套回测页渲染无错位。

---

### T6.7 自定义策略 & 轮动工作台交互瘦身（可折叠条件区 + 交易明细筛选与 CSV 导出）
- **建议 Commit**：`feat(ui,backtest): collapsible strategy builder bar, trade filter & CSV export`
- **实施方案**：
  1. `CustomStrategy.tsx` 与 `RotationStrategy.tsx`：
     - 把顶部模板库、已保存策略列表和新建/保存栏整合为紧凑两行工具条，减少约 180px 垂直占用；
     - 规则构建区增加「收起规则，全屏看回测结果」切换按钮：收起后在顶部显示一行高可读性的策略自然语言摘要（如 `标的: 513180 · 买入(AND): RSI14≤30 & 价格<MA60 · 分批 33% · 止损 8%`），点击随时展开修改；
     - 交易明细表增加过滤胶囊（`全部` / `盈利` / `亏损` / `持仓中`）、按收益率/持仓天数排序，以及 UTF-8 BOM CSV 一键下载。
- **验收标准**：
  - 前端构建通过；折叠/展开状态切换不丢失编辑中的规则草稿；导出 CSV 用 Excel 打开中文无乱码。

---

### T6.8 整体界面视觉与信息架构深度优化（首页模块化 + 顶栏进度条 + 双主题图表巡检）
- **建议 Commit**：`feat(ui): overhaul Overview hierarchy, global sync status pill & dark/light visual polish`
- **实施方案**：
  1. **首页「今日市场（`Overview.tsx`）」信息架构重构**：
     - **首屏核心区**（打开即看全局）：精简顶部行动结论横幅（今日温度 + 估值参考 + 目标仓位 + 一键极速刷新按钮）→ 中部双列仪表盘（情绪温度计 | 宏观估值与 ERP 迷你趋势预览，点击展开 `ERPChart`）→ 紧凑 4 维体检横条；
     - **次屏模块化标签区**（告别 3000px 无限滚动）：采用清晰分组 Tab / 折叠模块承载「宽基估值雷达」「市场广度与核心 ETF 热度」「盘后投研简报」「算法白盒推导」，默认首屏展开最常用的「宽基雷达 + 广度热度」，其余一键秒切。
  2. **全局顶部导航栏实时任务胶囊（`App.tsx`）**：
     - 当后台有同步任务在跑时，右上角显示紧凑动态胶囊（如 `同步核心指标 5/7` 或 `后台个股 1200/7823`），悬浮/点击弹出当前日志与「取消任务」按钮，无需离开当前页面就能掌控全局。
  3. **全站 UI 细节一致性巡检**：
     - 统一所有数值列使用 `tabular-nums` 等宽数字对齐；统一卡片圆角、边框层级、间距与表格吸顶表头；
     - 全面检查暗色/亮色主题下 `EChart` 网格线、文字对比度、tooltip 背景与所有 `grid` 留白。
- **验收标准**：
  - 前端构建零错误；亮/暗双主题在首页、历史、看盘、回测、模拟盘页面均无溢出、遮挡或低对比度文字。

---

## Batch 3：高级量化投研功能扩展（打造专业个人投研终端）

### T6.9 多因子横截面综合打分选股引擎（Multi-Factor Rank Scoring）
- **建议 Commit**：`feat(screener,ui): add multi-factor cross-sectional percentile scoring and top-N export`
- **业务价值**：硬阈值筛选经常“要么 0 只、要么 500 只”；横截面百分位加权打分是专业量化的标准选股方式。
- **实施方案**：
  1. 后端扩展 `GET /api/screener`（或新增 `POST /api/screener/score`），支持传入 6 组因子权重（`0–100`，自动归一化）：
     - 价值（低 PE 分位 + 低 PB 分位）
     - 质量（高 ROE + 低资产负债率）
     - 红利（高股息率 TTM）
     - 成长（高净利润同比）
     - 动量（20D/60D 趋势强度）
     - 低波（低 20D 年化波动率）
  2. 对通过基础过滤（如排除退市、最小市值/成交额）的股票计算各维度横截面百分位（0–100），输出综合得分 `compositeScore` 与各维度子得分 `factorScores`，支持内置 4 套一键权重模板（红利低波、GARP 成长价值、质量白马、动量趋势）。
  3. 前端 `Screener.tsx` 新增「综合打分模式」滑块面板、行内因子得分条，以及「将前 N 只导入投资组合 / 加入自选」快捷操作。
- **验收标准**：
  - 后端单测验证缺失因子中性填充（或按可用因子重归一化）、权重全 0 校验、排序确定性；前端交互与构建通过。

---

### T6.10 投资组合高级分析 Pro（风险平价/最小方差/有效前沿 + 历史极端危机压力测试）
- **建议 Commit**：`feat(portfolio,ui): add risk-parity/min-var/frontier optimizer and historical crisis stress tests`
- **业务价值**：让「投资组合」从被动事后复盘升级为主动资产配置优化工具。
- **实施方案**：
  1. 纯 Go 在 `internal/portfolio/optimize.go` 实现（零外部依赖）：
     - **逆波动率 / 迭代风险平价（ERC Risk Parity）**权重求解（使各资产风险贡献相等）；
     - **最小方差（Min Variance）**与**最大夏普（Max Sharpe）**约束优化（权重非负、和为 1，支持单资产上限，用确定性投影梯度下降 + 随机有效前沿 300 组采样点）；
     - 输出建议权重、各资产风险贡献占比（Risk Contribution %）与有效前沿散点坐标 `(vol, ret, sharpe)`。
  2. 在 `internal/portfolio/stress.go` 实现 **历史极端情景压力测试**：
     - 内置 6 个 A 股/全球经典压力窗口（2015 股灾、2018 熊市、2020 疫情冲击、2022 深度回撤、2024 年初小微盘流动性危机、最近 1 年最大回撤期），自动计算当前组合 vs 等权/沪深300 在各窗口的区间收益、最大回撤与回撤修复天数。
  3. 前端 `Portfolio.tsx` 新增「权重优化与有效前沿」「压力情景回测」及彩色相关性热力图面板，支持一键应用「风险平价 / 最大夏普」权重到当前组合试算。
- **验收标准**：
  - 单测验证风险平价权重和为 1、各资产边际风险贡献收敛一致、权重边界非负、压力测试窗口切片无越界；`go test -race ./internal/portfolio/...` 全绿。

---

### T6.11 模拟盘交易复盘日志与行为统计分析（Trade Journal & Behavioral Lab）
- **建议 Commit**：`feat(sim,ui): add structured trade review tags and behavioral performance analytics`
- **业务价值**：把「模拟盘成交记录」与「交易纪律复盘」打通，量化识别哪些交易习惯赚钱、哪些亏钱。
- **实施方案**：
  1. SQLite `sim_order` 增量迁移新增字段：`review_tags TEXT NOT NULL DEFAULT ''`（逗号分隔标签，如 `按计划执行,信号触发,追高,恐慌止损,过早止盈`）、`review_note TEXT NOT NULL DEFAULT ''`；提供 `PATCH /api/sim/accounts/{id}/orders/{oid}/review` 接口。
  2. 新增 `GET /api/sim/accounts/{id}/journal-stats`：按复盘标签统计成交笔数、平均盈亏与胜率；按持有天数分桶（`1–5日` / `6–20日` / `21–60日` / `>60日`）统计胜率与收益；按自然月统计月度盈亏柱状图。
  3. 前端 `Sim.tsx` 成交记录表支持行内快捷打标与写心得，并新增「行为复盘统计」可视化卡片。
- **验收标准**：
  - 后端单测覆盖标签更新权限与长度限制、归因统计边界；前端构建通过。

---

### T6.12 市场风格轮动罗盘（大小盘 / 成长红利 / 股债金相对强度全景）
- **建议 Commit**：`feat(market,ui): add market style rotation compass (size, growth/value, equity/bond/gold)`
- **业务价值**：纯本地零外网成本，一眼看懂当前 A 股与大类资产的主导风格，直连轮动回测。
- **实施方案**：
  1. 后端新增 `GET /api/market/style-compass`（基于本地 DuckDB `index_bar` + `stock_bar`）：计算 5 组经典风格比价序列：
     - 大盘 vs 小盘（`000300 / 000852`）
     - 成长 vs 红利（`399006 / 515080` 或 `159915 / 510880`）
     - 科技 vs 核心（`000688 / 000300`）
     - 股票 vs 国债（`510300 / 511010`）
     - 股票 vs 黄金（`510300 / 518880`）
     输出每组比价近 1 年走势、20D/60D 相对动量、相对 5 年历史分位与当前占优风格标签。
  2. 前端新增 `web/src/StyleCompass.tsx` 挂入「历史走势」，展示 5 张紧凑相对强度趋势卡片，点击可一键跳转至「多标的轮动回测」带入对应 ETF 池。
- **验收标准**：
  - 单测验证缺失某只标的时优雅跳过不报错、分位与动量计算准确；前端构建通过。

---

### T6.13 加密看盘 Pro（多币种实时卡片条 + 多周期共振条 + 免费资金费率情绪）
- **建议 Commit**：`feat(crypto,ui): add multi-symbol live ticker strip, multi-timeframe resonance & funding rate monitor`
- **实施方案**：
  1. **多币种实时行情卡片条**：`Crypto.tsx` 顶部复用 `useLiveStream` 单 SSE 连接同时订阅全部已配置交易对（如 `crypto:BTCUSDT,crypto:ETHUSDT,crypto:SOLUSDT,crypto:XRPUSDT`），每张卡片展示实时价、24h 涨跌与 24h 迷你 Sparkline，点击秒切主图。
  2. **多周期共振状态条（`GET /api/crypto/resonance?symbol=BTCUSDT`）**：纯本地 DuckDB 计算 `15m / 1h / 4h / 1d` 四个周期的均线趋势（多/空/震荡）、RSI(14) 与 MACD 方向，汇总“多周期共振强度”，无需频繁切周期来回看。
  3. **永续合约资金费率（Funding Rate）**：接入 OKX / Binance 免费公开 REST（严格尊重 `crypto.proxy` 配置、5 分钟缓存、失败静默降级不影响主行情），展示当前资金费率与年化费率，作为加密杠杆过热/冰点情绪参考。
- **验收标准**：
  - 单测验证共振计算（含 4h 从 1h 聚合逻辑）、资金费率缓存与失败降级；前端多币种 SSE 单连接不翻倍请求。

---

### T6.14 多策略组合引擎（Strategy-of-Strategies 母组合回测）
- **建议 Commit**：`feat(backtest,ui): add multi-strategy portfolio combiner with correlation matrix and rebalancing`
- **业务价值**：单策略难以适应所有市场环境；将 2–6 条低相关性策略（如「大盘温度计 + 红利低波 + 股债金动量轮动」）按权重合成母组合，显著提升夏普、压缩回撤。
- **实施方案**：
  1. 在 `internal/backtest/combo.go` 实现 `RunStrategyCombo(members []ComboMember, weights []float64, rebalance string)`：
     - 对齐多条子策略净值曲线（支持单标的自定义策略 + 轮动策略 + 大盘温度策略混合）；
     - 支持 `fixed`（月/季定期再平衡）与 `inverse_vol`（按子策略历史波动率自动风险平价配权）；
     - 输出母组合净值、回撤、分年度收益、样本内外指标、子策略日收益相关性矩阵，以及相对最佳单策略的夏普/回撤改善对比。
  2. 新增 `POST /api/backtest/combo` 接口；前端在「策略回测 → 策略稳健性/对比」区增加「一键合成策略母组合」入口（或第 4 个顶栏标签「多策略组合」）。
- **验收标准**：
  - 单测验证权重归一化、定期再平衡、子策略起止日期交集对齐、相关矩阵对称性（对角线恒为 1）；前端构建与浏览器验证通过。

---

## Batch 4：性能压榨、键盘工作流与工程自动化收口

### T6.15 可取消同步任务、全市场批量 TDX 提速与进度 ETA
- **建议 Commit**：`perf(job,plugin): add cancellable sync jobs, batch TDX stock fetch & ETA progress`
- **实施方案**：
  1. 为 `job.Runner` 增加安全取消机制（保存当前运行任务的 `cancel context.CancelFunc`）及 `POST /api/jobs/cancel`（需鉴权 + 审计日志），取消后当前事务干净回滚、状态标记为 `canceled` 且立即释放队列锁。
  2. 为外部 `tdx` 插件与 `internal/plugin/ext/adapters.go` 扩展可选批量方法 `stocks.barsBatch`（每批 30–50 只代码一次 RPC 往返；不支持该方法的旧插件自动无缝降级单只 `stocks.bars`），显著降低进程间序列化开销与同步耗时。
  3. `job.Status` 增加 `Phase` 与 `StartedAt` / 估算剩余时间 `EtaSec`，前端数据页与顶栏进度胶囊实时展示。
- **验收标准**：
  - 单测验证取消正在运行的任务能及时退出且不损坏 DB、批量接口回退单只接口兼容、`go test -race ./internal/job/... ./internal/plugin/ext/...` 全绿。

---

### T6.16 `Ctrl+K` 超级命令面板工作流升级
- **建议 Commit**：`feat(ui): upgrade CommandPalette with quick security jump, strategy launch & system actions`
- **实施方案**：
  - 升级 `web/src/CommandPalette.tsx` 支持 4 类统一快速检索：
    1. 实时检索全部证券（股票/ETF/指数/加密）→ 回车直达 K 线看盘；
    2. 检索已保存的自定义/轮动策略 → 回车直达策略工作台并载入；
    3. 快捷指令动作：「极速刷新首页与自选」「新建盯盘告警」「生成今日盘后简报」「导出投研工作区 JSON」「切换暗/亮主题」；
    4. 页面导航与最近访问记录置顶，全程键盘上下键 + 回车流畅操控。
- **验收标准**：
  - 前端 `npm run build` 通过；键盘焦点陷阱、ESC 关闭、无内存泄漏。

---

### T6.17 移动端/窄屏响应优化 & 投研报告打印/Markdown 导出
- **建议 Commit**：`feat(ui): polish responsive narrow-screen layout and add printable/Markdown research reports`
- **实施方案**：
  1. 排查 `< 768px` 窄屏（手机/平板局域网访问 `mt serve`）的侧边栏抽屉、顶栏换行、图表高度与表单列宽，保证核心页面（今日市场、K 线看盘、选股、回测、模拟盘）均可流畅操作；
  2. 为「盘后投研简报」「回测报告」「组合分析报告」新增「导出 Markdown」按钮与专用 `@media print` 打印样式（隐藏导航/操作栏、保留核心指标与表格），支持浏览器直接另存为干净 PDF。
- **验收标准**：
  - `npm run build` 通过；在窄屏（390×844）与打印预览模式检查无截断/重叠。

---

### T6.18 阶段六全量回归门禁、性能基准与本地 `mt.exe` 收口
- **建议 Commit**：`test(bench,docs): add core backtest/breadth benchmarks, update roadmap & verify Phase 6 release`
- **实施方案**：
  1. 新增 Go 性能基准测试：`BenchmarkRunCustom`、`BenchmarkRunRotation`、`BenchmarkRunStrategyCombo`、`BenchmarkMarketBreadth`；
  2. 执行全量门禁：`gofmt -l ./cmd ./internal`、`go vet ./...`、`go test -race -count=1 ./...`、`node --test web/src/kline/indicators.test.mjs`、`cd web && npm run build`；
  3. 同步更新 `docs/roadmap.md` 阶段六完成记录；
  4. 确认无占用进程后以 `CGO_ENABLED=1 go build -o mt.exe ./cmd/mt` 重新编译最新本地二进制（`mt.exe` 不入 Git），实测启动服务在 5 秒内完成首页核心更新。

---

## 执行进度追踪表（供 Codex 逐项勾选）

### Batch 1（P0 缺陷根治与核心体验修复 · 优先清零）
- [x] `T6.1` 多数据源按优先级合并（根治回测区间缩水至 10 天 & 备用源尾部生效）
- [x] `T6.2` 两级优先级同步（极速更新首页/自选/热门 ETF，全市场延迟 90 秒或仅手动）
  - 19:00 模拟启动验证了优先标的先落库、重启保留延迟任务、全市场跳过已更新标的，以及仅手动模式。真实数据源实测见 `T6.18`。
- [x] `T6.3` 股债利差（ERP）独立历史曲线专题 & 估值参考锚解耦（`erp/pe/blend/neutral`）
  - 本地 API 测试覆盖日期对齐、优先级、缺数及区间分位；Chrome 用合成行情在 1440×900 深色、390×844 浅色验证区间与右轴切换、首页展开和回测锚参数提交。
- [x] `T6.4` K 线看盘开屏即用（智能默认标的 + 顶部自选/最近/热门 ETF 快捷切换栏）
  - Chrome 合成行情从导航到默认 ETF 的 K 线、报价与技术控件耗时 807 ms。验证了默认顺序、显式地址优先、延迟旧响应隔离及 390 px 下约 35 px 的单行快捷栏。
- [x] `T6.5` 根治策略回测图例与坐标轴重叠 & 策略对比表紧凑瘦身
  - Chrome 合成回测数据下五条策略全部可见，1920×1080 展开表格与 1280×720 默认折叠时均完整显示双联图。核对了双轴提示及自定义、轮动图例。

### Batch 2（回测可视化升级与整体 UI 重塑）
- [x] `T6.6` 回测可视化 Pro（月度收益热力矩阵 + Alpha 曲线 + 仓位三联图 + 交易分布）
  - Node 验证跨年复利、滚动窗口不足及交易分桶边界；Chrome 用合成数据验证三个工作台、对数与相对净值模式、单标的交易图和轮动图 390 px 排版。
- [x] `T6.7` 自定义策略 & 轮动工作台交互瘦身（可折叠条件区 + 交易筛选与 CSV 导出）
  - Chrome 验证两个工作台折叠后保留草稿、按收益和持有天数排序及四类筛选。Excel 只读打开两份浏览器导出的 UTF-8 BOM CSV，中文及筛选行数一致。
- [x] `T6.8` 整体 UI 信息架构优化（首页模块化 Tab + 全局同步进度胶囊 + 双主题巡检）
  - Chrome 用合成数据核对首页、历史、看盘、回测与模拟盘的明暗双主题，并在 390 px 验证顶栏任务日志。取消按钮根据服务能力显示，已验证浏览器请求，真实取消与审计在 `T6.15` 接通。

### Batch 3（高级量化投研功能扩展）
- [x] `T6.9` 多因子横截面百分位打分选股引擎（6 维权重 + 模板 + 导入组合）
  - 用本地测试库验证缺失值中性、权重校验、限量前排序与同分次序；Chrome 验证模板、滑块、前 N 只批量自选和等权组合跳转。
- [x] `T6.10` 投资组合优化 Pro（风险平价 / 最小方差 / 有效前沿 + 历史极端危机压力测试）
  - 组合测试覆盖风险贡献收敛、权重边界、300 点可复现采样、压力窗口缺数和修复天数。API 与 Chrome 验证两种临时权重试算及恢复原组合。
- [x] `T6.11` 模拟盘交易复盘标签与行为统计分析（Trade Journal & Behavioral Lab）
  - 已验证登录及账户范围、字段长度与部分更新。统计按已成交数据回放，标签包含买卖成交数，盈亏与胜率标出卖出样本，持有期按交易日分桶。
- [x] `T6.12` 市场风格轮动罗盘（大小盘 / 成长红利 / 股债金相对强度全景）
  - 已验证本地日线缺失跳过、成长红利备用组合、ETF 除权、未定稿日排除及动量和并列分位。历史页可把相应 ETF 池带入轮动工作台。
- [x] `T6.13` 加密看盘 Pro（多币种 SSE 实时卡片条 + 多周期共振条 + 资金费率情绪）
  - 单测覆盖本地 4 小时聚合与缺口、OKX/Binance 费率解析、5 分钟成功及失败缓存、代理配置。Chrome 用合成行情切换四个交易对，观察到一条行情 SSE、一次迷你图快照、零次现价轮询。
- [x] `T6.14` 多策略母组合回测引擎（Strategy-of-Strategies + 相关性矩阵 + 再平衡）
  - 单测验证日期交集、权重归一、月季再平衡、逆波动率无前视及矩阵对称。API 测试用本地数据混合三类子策略。Chrome 验证配置提交、两张曲线图、样本表及相关矩阵。

### Batch 4（性能压榨、工作流与工程收口）
- [x] `T6.15` 可取消同步任务（`/api/jobs/cancel`）+ 批量 TDX 提速 + 进度 ETA
  - 已验证取消传到工作协程、未提交批次清理、任务历史和鉴权审计。40 只近期证券测试由 40 次单查缩为 1 次批查，缺失单只结果独立重试。官方插件仓配套本地提交 `0b5ceae`（TDX 1.1.0），原安装版本可继续逐只同步。
- [x] `T6.16` `Ctrl+K` 超级命令面板工作流升级
  - Chrome 用隔离样本验证四类证券跳转、两类已保存策略载入、五种快捷指令、上下键、Tab 循环、Esc 与焦点恢复、过期搜索结果隔离和 JSON 下载。
- [x] `T6.17` 移动端/窄屏响应优化 & 投研报告打印/Markdown 导出
  - Chrome 用 390×844 复验今日市场、K 线、选股、回测和模拟盘，五页均无页面级横向溢出。检查了导航抽屉，以及三类 Markdown 下载和深色主题下一页 A4 PDF 的成稿。
- [x] `T6.18` 阶段六性能基准测试、全量 `-race` 门禁、文档同步与重编 `mt.exe`
  - Go 格式检查、`go vet ./...`、`go build ./...`、全量普通测试与 `go test -race -count=1 ./...`、K 线与回测图表的 6 项 Node 回归及前端构建全部通过。
  - Windows amd64、Ryzen 7 5800H、Go 1.27.3，`-benchmem -benchtime=5x`。单标的回测 1.34 ms，8 只标的加避险资产的轮动回测 10.56 ms，6 条策略母组合 3.03 ms，5,000 只股票 × 250 日的市场广度 318.28 ms。
  - 隔离库仅导入截至 11 月 30 日的无凭证历史行情。12 月 1 日晚从启动进程开始计时，0.821 秒首次读取首页，1.758 秒首次读取 12 月 1 日沪深300 与温度得分，3.502 秒完成自选和核心 ETF 共 15 个标的更新。该次得分标记为降级，融资买入额与流通市值源仍只提供至 11 月 30 日。真实数据源为中证、东财和 TDX。

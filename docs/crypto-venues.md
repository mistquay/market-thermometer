# 加密交易所端点实测（S3）

实测日期为 2026-12-03。REST 结果位于 `data/scratch/p8/s3/rest-go-results.json`，WebSocket 结果位于 `data/scratch/p8/s3/ws-results.json`。WebSocket 使用仓库已有的 `internal/ws`，每个订阅运行约 75 秒到 90 秒，没有引入第三方依赖。

## 币安现货

- `data-api.binance.vision` 的 K 线、`ticker/price` 和 `ticker/24hr` 均返回 200，K 线单次请求返回 3 根，字段为开盘时间、开高低收、成交量、收盘时间、成交额和成交笔数等。公共 REST 镜像可直连。
- `api.binance.com` 三个对应端点均返回 451 地区限制，未把 451 响应写入缓存。Vision 镜像价格为 59525.81，OKX 现货/永续同一时间的价格在 0.1% 以内，满足交叉检查条件。
- 官方 Spot REST 按 IP 计权重，默认总权重上限为每分钟 6000。`klines` 单页最多 1000 根，时间窗口可用 `startTime`、`endTime` 逐页回溯，历史长度受交易对上市时间限制。
- `data-stream.binance.vision` 现货 WS 成功握手并连续收到 `btcusdt@kline_1m` 消息。单订阅样本含 `e`、`E`、`s` 和完整 `k` 对象，镜像可作为现货实时源。

## 币安合约 WS

- RA5 初测使用旧路径，`/ws/` 与 `/stream` 没有业务消息。2026-12-03 复测确认行情已拆分到 `wss://fstream.binance.com/market/ws/<stream>`、`/market/stream?streams=...`，盘口类使用 `/public/ws/<stream>`。`markPrice@1s`、`aggTrade`、`!forceOrder@arr` 均能持续收到业务消息。
- 币安合约 WS 按运行时健康状态处理，不能根据一次网络结果写死不可用。官方合约 WS 连接 24 小时需重连，服务端消息和客户端控制消息受每秒 5 条限制，强平流为事件驱动。

## OKX 永续 REST

- `market/candles?instId=BTC-USDT-SWAP&bar=1D` 成功，返回 3 根成交价 K 线。`public/mark-price-candles` 成功，返回 3 根标记价 K 线。两组数据均为倒序时间戳，字段可完整解析。
- `public/funding-rate-history` 成功，返回资金费率、结算时间、合约标识和 realized rate。`rubik/stat/contracts/open-interest-volume` 与 `long-short-account-ratio` 成功，返回连续日序列。
- OKX 公共 REST 文档对行情接口按产品和 IP/接口组限频，单页常用上限为 100 或 300。实测请求使用 `limit=3`，未触发限频。`history-candles` 和 Rubik 序列用时间/分页参数向历史回溯，实际长度以服务端保留窗口为准。

## OKX 永续 WS

- `wss://ws.okx.com:8443/ws/v5/public` 的 `liquidation-orders` 成功订阅。收到订阅确认和强平事件，样本字段含 `instId`、`instType`、方向、数量、价格和时间。
- 服务端同时发出 8443 端口即将退役的通知，后续实现应优先支持 443 端口并保留 8443 兼容回退。

## 本机现有地址结论

- 端点可达性随网络和地区策略变化，同一主机在不同时间可能返回 451 或 200。
- 将币安现货地址配置为主站与 `data-stream.binance.vision` 候选列表，遇到 451/403 时短路并在健康状态恢复后重试。Polymarket 现货仍需保持“币安现货”语义，不能改为合约或 OKX 价格。

## X1 复测（2026-12-04）

X1 实现当日温和复测（本机直连、未设代理、顺序请求，每地址一次 `/api/v3/time` 与一次 BTCUSDT 1d K 线 `limit=5`）：

| 地址 | /api/v3/time | klines limit=5 |
|---|---|---|
| `api.binance.com` | 200 | 200 |
| `data-api.binance.vision` | 200 | 200（响应体确认为真实 K 线数组，另做一次确认请求） |

- 主站 2026-12-03 返回 451、2026-12-04 返回 200，印证可达性随网络与地区策略变化；X1 因此采用运行时候选列表 + 451/403 短路 30 分钟，不在配置中写死地址。
- 代码口径：现货 REST 候选 `api.binance.com` → `data-api.binance.vision`；现货 WS 候选 `stream.binance.com` → `data-stream.binance.vision`（`livehub` 与 `pmws` 共用口径）；`fapi`/`fstream` 无公共镜像，只做 451/403 短路与源健康记录。全部候选短路时 REST 报错、WS 等待最早到期时刻再探测；插件配置固定地址时不切换。

## X2 永续接口实测（2026-12-04）

温和顺序采样（本机直连、未设代理、每地址最多 3 次请求、K 线 limit=5）：六个端点全部 200，未触发 403/451/429。原始响应存 `data/scratch/p8/x2/probe-results.txt`（不入 Git）。

| 端点 | 状态 | 字段样例 |
|---|---|---|
| OKX `/api/v5/market/history-candles?instId=BTC-USDT-SWAP&bar=1H&limit=5` | 200 | 数组 `[ts,o,h,l,c,vol,volCcy,volCcyQuote,confirm]` 倒序，如 `["1796324400000","51834.1","52067.4","51732.2","51780.7",...,"0"]`（末根 confirm=0 未收盘） |
| OKX `/api/v5/public/funding-rate-history?instId=BTC-USDT-SWAP&limit=5` | 200 | 对象行 `{fundingRate,fundingTime,instId,instType,method,realizedRate,formulaType}`，按 fundingTime 倒序，8 小时一条 |
| OKX `/api/v5/rubik/stat/contracts/open-interest-volume?ccy=BTC&period=1H&begin=&end=` | 200 | 数组 `[ts,oi(USD),vol(USD)]` 倒序，如 `["1796324400000","2933157039.3258","1585395919.25"]`；**不提供币本位持仓量**，X2 存 OIUSD=oi、OI=0 |
| 币安 `fapi.binance.com/fapi/v1/klines?symbol=BTCUSDT&interval=1h&limit=5` | 200 | 与现货 klines 同构（价格字符串、时间升序） |
| 币安 `fapi.binance.com/fapi/v1/fundingRate?symbol=BTCUSDT&limit=5` | 200 | `{symbol,fundingTime(数字),fundingRate(字符串),markPrice,rateType}` 升序 |
| 币安 `fapi.binance.com/futures/data/openInterestHist?symbol=BTCUSDT&period=1h&limit=5` | 200 | `{symbol,sumOpenInterest(字符串,币本位),sumOpenInterestValue(字符串,USD),CMCCirculatingSupply,timestamp}` 升序 |

结论与实现口径：

- fapi 2026-12-03 曾 451、2026-12-04 返回 200，与 X1 一致按运行时健康状态处理：fapi 无公共镜像，451/403 用 `VenueGate` 短路 30 分钟并记入源健康，全部短路直接报错不重试；请求用 `GetBodyOnce` 单次不重试（429 立即失败，避免延长封禁）。
- OKX rubik 粒度限制：5m 最多查 2 天、1H 最多 30 天、1D 最多 180 天；限速 5 次/2 秒（IP），实现用 500ms 间隔。OKX 其余公共接口请求间隔统一 200ms（原 120ms，满足 X2 页间 ≥200ms）。
- 符号映射：统一 `BTCUSDT` → OKX `BTC-USDT-SWAP`、币安 U 本位 `BTCUSDT`。
- 翻页：OKX K 线与资金费率按 `after` 向前翻页（每页 100），rubik 按 `begin/end` 窗口向前翻页；币安按 `startTime/endTime` 向前翻页（klines/fundingRate 每页 1000、openInterestHist 每页 500）。单次调用最多 20 页（`datasource.PerpMaxPages`）。
- 后续项（本轮不做）：`MarkKlines`（OKX `public/mark-price-candles` 已验证可用）与 `LongShortRatio`（OKX `rubik/stat/contracts/long-short-account-ratio` 已验证可用）；币安永续 WS（`fstream` `/market/`、`/public/` 路径）与前端切换、指标面板属 X3/X4。

## RO0/RO1 实时 WS 夹具实测（2026-12-04）

温和抓取（公共行情、无密钥、每地址只连一次、每次 5 秒、未设代理）：

| 地址 | 握手 | 5 秒消息数 | 夹具 |
|---|---|---|---|
| `wss://stream.binance.com:9443/stream?streams=btcusdt@bookTicker` | 101 | 3224 | `internal/job/testdata/binance_book_ticker.json` |
| `wss://stream.binance.com:443/ws`（订阅 `btcusdt@ticker`、`btcusdt@kline_1m`） | 101 | 8 | `internal/job/testdata/binance_spot_ticker.json`、`binance_spot_kline.json` |
| `wss://fstream.binance.com/market/ws/btcusdt@ticker` | 101 | 3 | `internal/job/testdata/binance_perp_ticker.json` |

未触发 451/403/429，未连接镜像候选。夹具为完整原始消息，未删减字段。

**大小写冲突坑（RO0/RO1 根因）**：Go `encoding/json` 匹配字段名不区分大小写，币安消息里大量仅大小写不同的键会互相覆盖或造成类型错误：

- `bookTicker`：`b`/`a` 是买一/卖一价，`B`/`A` 是挂单量。只声明 `b`/`a` 时后出现的 `B`/`A` 覆盖价格，`pm_spot` 中间价被记成挂单量均值（实测 BTC mid=4.2441 而非 52867.365）。
- `24hrTicker`：`C`（收盘时间，数字）撞字符串字段 `c`（收盘价），整条消息 `json.Unmarshal` 报 `cannot unmarshal number into Go struct field .c of type string`，币安现货/永续实时事件从来为 0；`p`（涨跌额）与 `P`（涨跌幅）也仅大小写不同。
- `kline`：`L`（最后成交 id，数字）撞字符串 `l`（最低价）同样整条失败；`T`（收盘时间）覆盖 `t`（开盘时间）、`V`/`Q`（主动买入量）覆盖 `v`/`q`（成交量/成交额）。

修法：解码结构体显式声明全部冲突键（精确匹配优先于大小写不敏感匹配）。仓库内其余币安 JSON 解析点已排查：现货/永续 REST K 线为数组按下标取值，`ticker/price`、`fundingRate`、`openInterestHist`、`premiumIndex`、`fundingInfo` 均为多字符键且响应无仅大小写不同的冲突键；`pmws` 的 Polymarket CLOB 盘口与 OKX 解码同样无冲突。币安 `markPriceUpdate`（`p`/`P` 冲突）当前无订阅与解析代码，X4 接入强平/标记价流时必须按同一口径显式声明。

## X4 多空账户比实测（2026-12-04）

温和顺序采样（本机直连、未设代理、每地址一次请求，未触发 403/451/429）。原始响应存 `data/scratch/p8/x4/`（不入 Git），脱敏夹具入 Git。

| 端点 | 状态 | 字段样例 | 夹具 |
|---|---|---|---|
| OKX `/api/v5/rubik/stat/contracts/long-short-account-ratio?ccy=BTC&period=1H` | 200 | 数组 `[ts, ratio]` 倒序，如 `["1796349600000","3.78"]`；ratio=多头账户数/空头账户数，**不提供多/空占比** | `internal/datasource/okx/testdata/long_short_account_ratio.json` |
| 币安 `fapi.binance.com/futures/data/globalLongShortAccountRatio?symbol=BTCUSDT&period=1h&limit=3` | 200 | `{symbol,longAccount(0–1 占比),shortAccount(0–1 占比),longShortRatio(比值),timestamp}` 升序，如 `longAccount=0.8078,shortAccount=0.1922,longShortRatio=4.2029` | `internal/datasource/binance/testdata/global_long_short_account_ratio.json` |

实现口径：

- `LongShortRatio` 为 `PerpSource` 之上的**可选能力**（`LongShortRatioSource` 类型断言），结构 `{T, Ratio, LongPct, ShortPct *float64}`；OKX 仅比值，`LongPct/ShortPct` 置 nil（入库 NULL，不用 0 冒充，同 RN2）；币安占比按原始 0–1 小数存储。
- OKX 沿用 rubik 500ms 间隔与粒度窗口（5m≤2 天、1H≤30 天、1D≤180 天），按 `begin/end` 向前翻页；币安沿用 fapi 451/403 `VenueGate` 短路 30 分钟、429 单次不重试，按 `startTime/endTime` 翻页（每页 500）。
- 两接口响应键均为多字符且无仅大小写不同的冲突键，仍全部显式声明。
- 存储 `crypto_lsr(venue,symbol,period,t,ratio,long_pct,short_pct)`，`long_pct/short_pct` 可空，随 duckSchema 幂等建表；同步并入永续同步，粒度/天数复用 `oiPeriod/oiDays`，永续关闭不发请求；`mt crypto perp-reset` 一并清空。

## X4 强平流实测（2026-12-04）

温和抓取（公共行情、无密钥、每地址只连一次、未设代理）：

| 地址 | 握手 | 结果 | 夹具 |
|---|---|---|---|
| `wss://ws.okx.com:8443/ws/v5/public`（订阅 `liquidation-orders` instType=SWAP） | 101 | 25 秒内抓到真实强平消息 | `internal/job/testdata/okx_liquidation.json`（真实消息） |
| `wss://fstream.binance.com/market/ws/btcusdt@forceOrder` | 101 | 订阅窗口内无强平消息（事件驱动、单品种稀疏，链路正常） | `internal/job/testdata/binance_force_order.json`（文档版夹具，保留） |
| `wss://fstream.binance.com/market/ws/!forceOrder@arr` | 101 | 2026-12-04 抓到真实强平消息（RQ5） | `internal/job/testdata/binance_force_order_real.json`（**真实消息**，ETHUSDT S=BUY、ap=1590.50、q=1.735，比文档版多 `ps`/`st` 字段） |

消息口径与大小写冲突键：

- OKX `liquidation-orders`：`arg` 只有 `{channel,instType}`，`instId` 在 `data[]` 内；`data[].details[]` 含 `bkPx`（破产价）、`posSide`（long/short，被强平持仓方向；单向持仓为 `net`）、`side`（buy/sell，平仓方向）、`sz`（**张数/合约**）、`ts`。side 取 `posSide`，`net` 时按 `side` 映射（sell→long、buy→short）。**OKX sz 为张数，RQ1 起用 `public/instruments` 的 `ctVal` 换算币数：`qty=sz×ctVal`、`qtyUsd=qty×price`；取不到 ctVal 时 `qty`/`qtyUsd` 置 null，不推送错误数值**。真实样本：ETH-USDT-SWAP posSide=short、bkPx=1501.12、sz=6.82。
- 币安 `forceOrder`：顶层 `e`/`E`（事件类型字符串/事件时间数字）冲突；`o` 对象 `s`/`S`（品种/方向）冲突，只声明 `s` 会被 `S` 覆盖成方向。解码结构体显式声明 `e/E/s/S/o/f/q/p/ap/X/l/z/T` 全部键。side 映射：`S=SELL`→long（卖出平多，多头被强平）、`S=BUY`→short（买入平空，空头被强平）；价格取均价 `ap`（缺失退回 `p`），数量取原始量 `q`（币本位），qtyUsd=q×ap。真实消息（RQ5）另含 `ps`（positionSide）/`st` 等字段，均为多字符键无大小写冲突，解码忽略。订阅仍用单品种流 `<sym>@forceOrder`（不改订阅方式）。
- 推送：SSE 主题 `crypto:liq:VENUE:SYM`，事件 `crypto_liquidation {venue,symbol,side,price,qty,qtyUsd,time}`（`qty`/`qtyUsd` 可空，OKX 取不到 ctVal 时为 null）；每主题每秒最多 20 条逐条，超出合并为一条 `crypto_liquidation_summary {venue,symbol,count,qtyUsd,qtyUsdMissing,from,to}`（计数守恒，`qtyUsd` 只累加非空金额，`qtyUsdMissing` 为被跳过的条数，定时滚窗保证消息停止后不丢）。只推送不入库。事件时间早于当前 60 秒以上的旧强平直接丢弃（RQ2），不推送、不计入汇总，每连接只记一次日志。
- 连接：OKX 在现有永续公共连接上加订 `liquidation-orders`（decode 按已配置品种过滤）；币安每品种一条 `@forceOrder` 连接（`liq` feed 订阅成功即视为可用，无强平属正常，不触发 RO2 解析 watchdog）。连接失败/451/403 短路推送 `crypto_unavailable`（永续不可用同时通知 liq 主题），不换其他交易所。永续未启用不建立任何强平连接。

## RQ1 OKX 合约面值 ctVal 实测（2026-12-04）

温和单次请求（公共行情、无密钥、未设代理）：`GET https://www.okx.com/api/v5/public/instruments?instType=SWAP&instId=BTC-USDT-SWAP` 返回 200，`code=0`，`data[0]` 关键字段：

| 字段 | 值 | 含义 |
|---|---|---|
| `ctVal` | `0.01` | 每张合约对应 0.01 BTC |
| `ctValCcy` | `BTC` | 面值币种 |
| `ctMult` | `1` | 合约乘数 |
| `ctType` | `linear` | 线性（U 本位）合约 |
| `lotSz` | `0.01` | 下单最小张数 |

实现口径（RQ1）：建立 OKX 永续强平订阅时对每个已配置品种温和取一次 `ctVal` 并缓存在 hub（配置不变不重取）；`ContractValue` 用 `GetBodyOnce` 单次不重试，遇到 403/451/429 立即停止该地址并按「取不到 ctVal」处理（`qty`/`qtyUsd` 置 null、日志记一次）。`qty=sz×ctVal`、`qtyUsd=qty×price`。例：BTC sz=0.17、ctVal=0.01、bkPx=51913.4 → qty=0.0017 BTC、qtyUsd≈88.25 美元（修复前误按张数推送 0.17、8825，放大 100 倍）。ETH 每张 0.1 ETH（放大 10 倍）。

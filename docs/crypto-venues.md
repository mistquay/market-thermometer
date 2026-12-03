# 加密交易所端点实测（S3）

实测日期为 2026-12-03。REST 结果位于 `data/scratch/p8/s3/rest-go-results.json`，WebSocket 结果位于 `data/scratch/p8/s3/ws-results.json`。WebSocket 使用仓库已有的 `internal/ws`，每个订阅运行约 75 秒到 90 秒，没有引入第三方依赖。

## 币安现货

- `data-api.binance.vision` 的 K 线、`ticker/price` 和 `ticker/24hr` 均返回 200，K 线单次请求返回 3 根，字段为开盘时间、开高低收、成交量、收盘时间、成交额和成交笔数等。公共 REST 镜像可直连。
- `api.binance.com` 三个对应端点均返回 451 地区限制，未把 451 响应写入缓存。Vision 镜像价格为 59525.81，OKX 现货/永续同一时间的价格在 0.1% 以内，满足交叉检查条件。
- 官方 Spot REST 按 IP 计权重，默认总权重上限为每分钟 6000。`klines` 单页最多 1000 根，时间窗口可用 `startTime`、`endTime` 逐页回溯，历史长度受交易对上市时间限制。
- `data-stream.binance.vision` 现货 WS 成功握手并连续收到 `btcusdt@kline_1m` 消息。单订阅样本含 `e`、`E`、`s` 和完整 `k` 对象，镜像可作为现货实时源。

## 币安合约 WS

- RA5 按 Binance 文档分别核对了单流 URL `wss://fstream.binance.com/ws/<stream>`、组合流 URL `wss://fstream.binance.com/stream?streams=<stream>` 和连接后 `SUBSCRIBE` 帧。`markPrice@1s` 单流在 10 秒内无数据并超时，`aggTrade` 单流握手后 EOF，`!forceOrder@arr` 组合流在 10 秒内无数据；三条订阅帧均只收到 `{"result":null,"id":1}` 确认，之后 10 秒没有业务消息。
- 本机结论是“握手或订阅确认可达，但数据流不可用”，不能把 fstream 作为可用的币安合约源。X2 改为只实现 OKX 永续，币安合约整体标记为地区/链路不可用。官方合约 WS 连接 24 小时需重连，服务端消息和客户端控制消息受每秒 5 条限制，强平流为事件驱动。

## OKX 永续 REST

- `market/candles?instId=BTC-USDT-SWAP&bar=1D` 成功，返回 3 根成交价 K 线。`public/mark-price-candles` 成功，返回 3 根标记价 K 线。两组数据均为倒序时间戳，字段可完整解析。
- `public/funding-rate-history` 成功，返回资金费率、结算时间、合约标识和 realized rate。`rubik/stat/contracts/open-interest-volume` 与 `long-short-account-ratio` 成功，返回连续日序列。
- OKX 公共 REST 文档对行情接口按产品和 IP/接口组限频，单页常用上限为 100 或 300。实测请求使用 `limit=3`，未触发限频。`history-candles` 和 Rubik 序列用时间/分页参数向历史回溯，实际长度以服务端保留窗口为准。

## OKX 永续 WS

- `wss://ws.okx.com:8443/ws/v5/public` 的 `liquidation-orders` 成功订阅。收到订阅确认和强平事件，样本字段含 `instId`、`instType`、方向、数量、价格和时间。
- 服务端同时发出 8443 端口即将退役的通知，后续实现应优先支持 443 端口并保留 8443 兼容回退。

## 本机现有地址结论

- `internal/job/pmws.go` 使用 `wss://stream.binance.com:9443/stream`，本机握手返回 451。
- `internal/job/liveexchange.go` 使用 `wss://stream.binance.com:443/ws`，本机握手同样返回 451。
- 将两处币安现货地址改为 `data-stream.binance.vision` 是 X1 的必要条件。Polymarket 现货仍需保持“币安现货”语义，不能改为合约或 OKX 价格。

# 新闻源实测记录（S1）

实测日期为 2026-12-03。采样脚本位于 `data/scratch/p8/s1/`，每个源使用独立 HTTP 客户端并发采样 30 分钟。东财、新浪、华尔街见闻、东财公告、OKX 公告和两个 RSS 源间隔 20 秒，同花顺与金十间隔 30 秒。脚本保存首个成功原始响应到 `data/scratch/p8/s1/samples/`，统计 HTTP 状态、失败次数、单页解析条数、标题去重后的新增数和请求耗时。临时原始样本不入 Git。

## 东财 7×24（eastmoney_724）

- 请求方式：`GET https://np-weblist.eastmoney.com/comm/web/getFastNewsList?biz=web_724&client=web&fastColumn=101|102&sortEnd=0&pageSize=20&req_trace=...`。`client`、`sortEnd`、`pageSize` 和 `req_trace` 都是必需参数，不传 `fastColumn` 会返回“Required String parameter fastColumn is not present”。
- 请求头：普通浏览器 `User-Agent` 和 `Accept: application/json` 即可。
- 分页与游标：响应携带 `data.sortEnd` 和每条记录的 `realSort`，下一页把上一页的 `data.sortEnd` 传回并保持 `biz`、`client`、`fastColumn` 不变。采样脚本按这个游标连续请求，未把页码参数当作游标。
- 字段：标题、正文、发布时间、`titleColor`、`stockList`。`stockList` 形如 `1.600028`，点号前的 `1` 是市场标识，点号后的六位数是证券代码。入库时应转换为 `sh600028`。
- 重要度：本轮样本的 `titleColor` 出现 0 和 3 两个值，它是展示颜色值而非稳定的等级枚举，需按出现值统计后再做规则映射。`fastColumn=101` 返回宏观、海外和政策快讯，`102` 返回个股和板块异动，必须作为两个源标识。`stockList` 的点号前缀是市场或品种类别代码，`1.600028` 中的 `1` 表示上海，`0.000877` 表示深圳，`90.*`、`105.*` 等是板块或海外品种类别，不能全部按 A 股交易所代码解析。
- 实测：101、102 各 91 次请求，全部 200，解析条数各 1820，标题去重后分别 1791 和 1816。两栏共享标题 121 条，Jaccard 为 3.47%。不传 `fastColumn` 的 91 次请求均为 200 但业务错误，不能启用。异常响应不写入缓存。原始统计在 `data/scratch/p8/s1/summary.json`。

## 新浪 7×24（sina_724）

- 请求方式：`GET https://zhibo.sina.com.cn/api/zhibo/feed?zhibo_id=152`。
- 请求头：浏览器 `User-Agent`，返回 JSON。
- 分页：以接口返回的 feed 游标为准，首轮只取最新页。
- 字段：`rich_text` 为正文，`tag` 是新浪自有标签，采样记录其取值分布。时间字段为带时区的时间文本，统一解析为 UTC。
- 个股关联：正文没有稳定的代码数组，需要后续用代码正则和证券名称词典补充。
- 实测：91 次请求，90 次 200、1 次连接失败，解析 1155 条，标题去重后 7 条。发布时间延迟统计包含源返回的历史列表，不能直接视为实时新鲜度。原始统计在 `data/scratch/p8/s1/summary.json`。

## 华尔街见闻（wallstreetcn）

- 请求方式：`GET https://api-one-wscn.awtmt.com/apiv1/content/lives?channel=global-channel`。
- 请求头：浏览器 `User-Agent` 即可。
- 分页与频率：返回最新 live 列表，按服务端游标向前翻页。当前频道适合 20 秒轮询。
- 字段：`content_text` 为纯文本，存在时间字段。抽查没有稳定的 `score` 或 `importance` 数值字段，重要度采用本地规则。
- 个股关联：以正文识别为主，全球频道关联 A 股代码的覆盖有限。
- 实测：91 次请求全部 200，解析 3620 条，标题去重后 36 条。与东财 102 共享 10 条标题，Jaccard 0.54%。

## 同花顺 7×24（ths_724）

- 请求方式：`GET https://news.10jqka.com.cn/tapp/news/push/stock/`。
- 请求头：浏览器 `User-Agent` 和 JSON `Accept`。
- 字段：标题、摘要、正文和 `color`、`tags`。`color` 是展示颜色，不能直接当作重要度等级。没有稳定的跨页游标时只保留服务端最新页。
- 个股关联：响应中的股票字段可转为统一代码，缺失时从标题和摘要识别。
- 实测：61 次请求全部 200，解析 10107 条，标题去重后 155 条。与东财 102 共享 8 条标题，Jaccard 0.41%。

## 金十快讯（jin10）

- 请求方式：`GET https://flash-api.jin10.com/get_flash_list`。
- 必需请求头：网页内置的 `x-app-id: web`，另带普通浏览器 `User-Agent`。该值来自网页公开代码，可能随时失效。
- 字段：`important` 是源侧重要度标记，可映射为本地规则的加分项。时间为 Unix 秒或毫秒，按长度判断后统一为 UTC。
- 实测：61 次请求全部返回 502，未得到有效字段。默认关闭，只有用户显式开启且请求头重新验证后才轮询。

## 东财公告（eastmoney_notice）

- 请求方式：`GET https://np-anotice-stock.eastmoney.com/api/security/ann`，常用参数为 `sr`、`st`、`ps`、`p`、`sty`、`source`、`client`。
- 分页：`p` 是页码，`ps` 是单页条数。响应带公告时间游标，翻页时同时保留栏目过滤参数。
- 字段：公告标题、公告日期、栏目字段、证券代码字段和公告链接。代码字段可直接转换为 `sh` / `sz` 前缀。
- 实测：91 次请求中 90 次 400、1 次连接失败，当前参数组合无法取到公告。公告默认保留 365 天，启用前需要重新确认接口参数并单独计入新闻源健康状态。

## OKX 公告（okx_announce）

- 请求方式：`GET https://www.okx.com/api/v5/support/announcements?locale=zh-CN&page=1&limit=20`。
- 分页与字段：`page`、`limit` 分页，返回公告类型、标题、发布时间、链接和语言。没有个股代码字段，按交易所事件归入 `global` 或 `crypto`。
- 实测：91 次请求中 90 次 200、1 次连接失败，去重后 20 个标题。源稳定时默认 90 秒轮询，交易时段不需要 20 秒高频刷新。

## CoinDesk RSS（coindesk_rss）

- 请求方式：`GET https://www.coindesk.com/arc/outboundfeeds/rss/`。
- 请求头：普通 `User-Agent` 和 `Accept: application/rss+xml,application/xml`。
- 字段：RSS `item/title`、`description`、`link`、`pubDate`。`pubDate` 是 RFC 822 格式，带 GMT 时区信息。
- 分页：RSS 只返回最近一页，没有稳定的数字分页。按 `guid` 或链接去重。
- 实测：91 次请求全部 200，解析 2457 个 RSS 标题，去重后 26 个。默认 60 秒轮询。

## Cointelegraph RSS（cointelegraph_rss）

- 请求方式：`GET https://cointelegraph.com/rss`。
- 字段与时间：`item/title`、`description`、`link`、`pubDate`，时间为 RFC 822 文本，统一为 UTC。
- 分页与关联：没有稳定页码和证券代码字段，按链接去重并归入 `crypto`。
- 实测：91 次请求全部 200，解析 2912 个 RSS 标题，去重后 31 个。默认 60 秒轮询。

## 跨源统计与默认决定

采样结束后，脚本按去标点、去空白、去来源前缀后的标题计算跨源重复率。有效标题集合的跨源重复主要出现在东财 101/102，共 121 条，另有东财 102 与华尔街见闻 10 条、与同花顺 8 条，按各源集合并集计算约 3.6%。默认启用东财 101、东财 102、新浪 7×24、华尔街见闻、同花顺和 OKX 公告。东财公告本轮参数返回 400，金十返回 502，均默认关闭并接入源健康。A 股源交易时段 20 秒轮询，非交易时段 90 秒轮询，公告 90 秒，RSS 和加密公告 60 秒。财联社因签名错误不启用。

30 分钟样本的实际条数、新增条数、重复率和平均请求耗时以 `data/scratch/p8/s1/*.go.json` 为准。Windows PowerShell 的 TLS 栈无法完成本轮直连请求，Go `net/http` 采样器作为最终统计来源。

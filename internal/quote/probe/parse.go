package probe

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Shanghai 是 A 股交易所时区（固定 UTC+8，不依赖系统时区库）。
var Shanghai = time.FixedZone("CST", 8*3600)

// TencentRow 是腾讯批量报价（qt.gtimg.cn/q=）中的一行：只取实测要用的字段。
type TencentRow struct {
	Key   string  `json:"key"`   // 例如 sh600519
	Price float64 `json:"price"` // 现价
	Vol   float64 `json:"vol"`   // 成交量（原始单位：科创板为股，其余为手）
	Stamp string  `json:"stamp"` // 字段 30：快照时间 YYYYMMDDHHMMSS（北京时间）
}

// ParseTencentBatch 解析腾讯批量报价响应（多行 v_sh600519="1~名称~600519~现价~…";）。
// 字段不足或为空的行跳过（停牌或不存在的代码腾讯会返回 v_xxx="";）。
func ParseTencentBatch(body string) []TencentRow {
	var out []TencentRow
	for line := range strings.SplitSeq(body, ";") {
		start := strings.IndexByte(line, '"')
		end := strings.LastIndexByte(line, '"')
		if start < 0 || end <= start+1 {
			continue
		}
		key := strings.TrimPrefix(strings.TrimSpace(line[:start]), "v_")
		key = strings.TrimSuffix(key, "=")
		f := strings.Split(line[start+1:end], "~")
		if len(f) < 38 {
			continue
		}
		price, _ := strconv.ParseFloat(strings.TrimSpace(f[3]), 64)
		vol, _ := strconv.ParseFloat(strings.TrimSpace(f[6]), 64)
		out = append(out, TencentRow{Key: key, Price: price, Vol: vol, Stamp: strings.TrimSpace(f[30])})
	}
	return out
}

// TencentStampTime 把腾讯字段 30（YYYYMMDDHHMMSS，北京时间）解析成时间。
func TencentStampTime(stamp string) (time.Time, bool) {
	t, err := time.ParseInLocation("20060102150405", stamp, Shanghai)
	return t, err == nil
}

// TDXServerTime 把通达信报价的 ServerTime（HH:MM:SS.mmm，北京时间）放到 now 所在的北京日期上。
// 无效值（00:00:00.000 或格式不对）返回 false。
func TDXServerTime(serverTime string, now time.Time) (time.Time, bool) {
	if serverTime == "" || strings.HasPrefix(serverTime, "00:00:00") {
		return time.Time{}, false
	}
	clock, err := time.Parse("15:04:05.000", serverTime)
	if err != nil {
		if clock, err = time.Parse("15:04:05", serverTime); err != nil {
			return time.Time{}, false
		}
	}
	d := now.In(Shanghai)
	return time.Date(d.Year(), d.Month(), d.Day(), clock.Hour(), clock.Minute(), clock.Second(), clock.Nanosecond(), Shanghai), true
}

// TradingMinutesElapsed 返回到 now 为止已经开始的连续竞价分钟数（9:30–11:30、13:00–15:00，共 240 分钟），
// 当前正在进行的这一分钟也算一分钟；用于对照 GetMinuteTimeData 的点数。
func TradingMinutesElapsed(now time.Time) int {
	t := now.In(Shanghai)
	m := t.Hour()*60 + t.Minute()
	switch {
	case m < 9*60+30:
		return 0
	case m < 11*60+30:
		return m - (9*60 + 30) + 1
	case m < 13*60:
		return 120
	case m < 15*60:
		return 120 + m - 13*60 + 1
	default:
		return 240
	}
}

// Tick 是逐笔成交的比较键（通达信逐笔时间只到分钟，同一分钟内靠价、量、笔数区分）。
type Tick struct {
	Time   string  `json:"time"`
	Price  float64 `json:"price"`
	Vol    int     `json:"vol"`
	Num    int     `json:"num"`
	Action string  `json:"action"`
}

// NewTicks 返回 cur 相对 prev 新增的逐笔条数：在 cur 中找 prev 末尾 k 条（k≤3）按顺序出现的最后位置，
// 其后的都是新增。prev 为空时全部算新增；找不到对齐位置说明两次请求之间新增超过一页（漏数），返回 -1。
func NewTicks(prev, cur []Tick) int {
	if len(prev) == 0 {
		return len(cur)
	}
	k := min(3, len(prev))
	tail := prev[len(prev)-k:]
	for i := len(cur) - k; i >= 0; i-- {
		match := true
		for j := range k {
			if cur[i+j] != tail[j] {
				match = false
				break
			}
		}
		if match {
			return len(cur) - (i + k)
		}
	}
	return -1
}

// Order 判断一列时间标签（HH:MM 或 HH:MM:SS，同格式可按字符串比较）的顺序：
// "asc" 非递减、"desc" 非递增、"mixed" 都不是、"flat" 全相同或少于 2 条。
func Order(labels []string) string {
	asc, desc, diff := true, true, false
	for i := 1; i < len(labels); i++ {
		switch {
		case labels[i] > labels[i-1]:
			desc, diff = false, true
		case labels[i] < labels[i-1]:
			asc, diff = false, true
		}
	}
	switch {
	case !diff:
		return "flat"
	case asc:
		return "asc"
	case desc:
		return "desc"
	}
	return "mixed"
}

// reAddr 匹配 IPv4 地址（可带端口）。
var reAddr = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}(:\d+)?\b`)

// errText 返回隐去网络地址的错误文本（报告可能被摘录进文档，不能带服务器或本机地址）。
func errText(err error) string {
	if err == nil {
		return ""
	}
	return reAddr.ReplaceAllString(err.Error(), "<addr>")
}

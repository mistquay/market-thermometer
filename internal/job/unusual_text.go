package job

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"market-thermometer/internal/datasource/tdx"
)

// V2：把通达信盘中异动的协议数值（gotdx 按类型格式化的 Value 串）翻成白话。
//
// 单位口径（2026-12-10 收盘后在测试机实测核对）：
//   - 0x03 主力买入/卖出 "价/量"：量为股（002354 事件 3259000 ↔ 逐笔 14:55 一笔 32590 手）。
//   - 0x10 大单托盘、0x11 大单压盘 "价/量"：量为股（600023 托盘 1124100 ↔ 收盘五档 5.30 元 11015 手；
//     600221 压盘 98187008 ↔ 收盘卖一 926842 手）。
//   - 0x14 封涨停/封跌停 "价/量"：量为手（603360 封单 5452 ↔ 收盘买一 3796 手；另有 69 这类不足一手的值，
//     不可能是股）。
//
// 没有旁证的数值（0x13 竞价试买的量、0x14 封单大减与逼近/打开时的量、0x15 尾盘第二个数）不写单位，
// 只保留价格或百分比；未知类型保留协议原文。原文始终另外返回（desc/value），前端放进悬停提示。

// 异动方向：1 偏多、-1 偏空、0 中性或未知。
const (
	unusualDirUp   = 1
	unusualDirDown = -1
)

// UnusualText 返回一条异动的白话描述与方向。
func UnusualText(u tdx.Unusual) (string, int) {
	desc := strings.TrimSpace(u.Desc)
	value := strings.TrimSpace(u.Value)
	raw := strings.TrimSpace(desc + " " + value)
	if raw == "" {
		raw = fmt.Sprintf("未识别的异动（类型 %d）", u.Type)
	}
	switch u.Type {
	case 0x03: // 主力买入 / 主力卖出：价/股
		price, shares, ok := splitPair(value)
		if !ok {
			break
		}
		if strings.Contains(desc, "卖") {
			return fmt.Sprintf("%s 元大单卖出 %s", fmtPrice(price), fmtLots(shares/100)), unusualDirDown
		}
		return fmt.Sprintf("%s 元大单买入 %s", fmtPrice(price), fmtLots(shares/100)), unusualDirUp
	case 0x10: // 大单托盘：价/股
		if price, shares, ok := splitPair(value); ok {
			return fmt.Sprintf("%s 元挂出 %s大买单", fmtPrice(price), fmtLots(shares/100)), unusualDirUp
		}
	case 0x11: // 大单压盘：价/股
		if price, shares, ok := splitPair(value); ok {
			return fmt.Sprintf("%s 元挂出 %s大卖单", fmtPrice(price), fmtLots(shares/100)), unusualDirDown
		}
	case 0x12:
		return "大单锁住盘口", 0
	case 0x13: // 竞价试买：量的单位未核实，只给价格
		if price, _, ok := splitPair(value); ok {
			return fmt.Sprintf("集合竞价试探买入（%s 元）", fmtPrice(price)), unusualDirUp
		}
		return "集合竞价试探买入", unusualDirUp
	case 0x14: // 涨跌停：价/手
		return limitText(desc, value, raw)
	case 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x1d, 0x1e:
		return moveText(u.Type, desc, value, raw)
	case 0x0b: // 区间放量：N倍[涨跌幅]
		return volumeText(desc, value, raw)
	case 0x0c:
		return "成交明显缩量", 0
	case 0x15: // 尾盘异动：涨跌幅/未核实数值
		pctPart, _, _ := strings.Cut(value, "/")
		pct, ok := parsePct(pctPart)
		switch {
		case strings.Contains(desc, "拉升"):
			if ok {
				return fmt.Sprintf("尾盘拉升，%s", pctWord(pct)), unusualDirUp
			}
			return "尾盘拉升", unusualDirUp
		case strings.Contains(desc, "打压"):
			if ok {
				return fmt.Sprintf("尾盘打压，%s", pctWord(pct)), unusualDirDown
			}
			return "尾盘打压", unusualDirDown
		case strings.Contains(desc, "对倒"):
			return "尾盘对倒（同一价位大量自买自卖）", 0
		}
	case 0x16: // 盘中强势 / 弱势：当日涨跌幅
		if pct, ok := parsePct(value); ok {
			if pct < 0 {
				return fmt.Sprintf("盘中走弱，%s", pctWord(pct)), unusualDirDown
			}
			return fmt.Sprintf("盘中走强，%s", pctWord(pct)), unusualDirUp
		}
	}
	return raw, 0
}

// limitText 处理 0x14 涨跌停类：封板给封单手数，其余只给价格（量的含义未核实）。
func limitText(desc, value, raw string) (string, int) {
	price, lots, ok := splitPair(value)
	up := strings.Contains(desc, "涨")
	word := "跌停"
	dir := unusualDirDown
	if up {
		word, dir = "涨停", unusualDirUp
	}
	switch {
	case strings.HasPrefix(desc, "封") && strings.HasSuffix(desc, "停板"):
		if ok {
			return fmt.Sprintf("%s 元封%s，封单 %s", fmtPrice(price), word, fmtLots(lots)), dir
		}
		return "封" + word, dir
	case strings.HasPrefix(desc, "逼近"):
		if ok {
			return fmt.Sprintf("逼近%s（%s 元）", word, fmtPrice(price)), dir
		}
		return "逼近" + word, dir
	case strings.HasPrefix(desc, "打开"):
		// 涨停被打开偏空，跌停被打开偏多。
		if ok {
			return fmt.Sprintf("%s被打开（%s 元）", word, fmtPrice(price)), -dir
		}
		return word + "被打开", -dir
	case strings.Contains(desc, "大减"):
		if ok {
			return fmt.Sprintf("%s封单大幅减少（%s 元）", word, fmtPrice(price)), -dir
		}
		return word + "封单大幅减少", -dir
	}
	return raw, 0
}

// moveText 处理以涨跌幅表示的价格异动。
func moveText(typ uint8, desc, value, raw string) (string, int) {
	label := map[uint8]string{
		0x04: "加速拉升", 0x05: "加速下跌", 0x06: "低位反弹", 0x07: "高位回落",
		0x08: "横盘后快速拉升", 0x09: "横盘后快速跳水", 0x1d: "急速拉升", 0x1e: "急速下跌",
	}[typ]
	if typ == 0x0a {
		label = "一笔大单推高股价"
		if strings.Contains(desc, "跌") {
			label = "一笔大单砸低股价"
		}
	}
	pct, ok := parsePct(value)
	dir := unusualDirUp
	if strings.Contains(label, "跌") || strings.Contains(label, "回落") || strings.Contains(label, "跳水") || strings.Contains(label, "砸低") {
		dir = unusualDirDown
	}
	if !ok {
		if value == "" {
			return label, dir
		}
		return raw, 0
	}
	return fmt.Sprintf("%s，%s", label, pctWord(pct)), dir
}

// volumeText 处理 0x0b 区间放量："10.5倍" / "6.5倍1.70%" / "6.5倍-1.70%"。
func volumeText(desc, value, raw string) (string, int) {
	ratioPart, rest, found := strings.Cut(value, "倍")
	ratio, err := strconv.ParseFloat(strings.TrimSpace(ratioPart), 64)
	if !found || err != nil {
		return raw, 0
	}
	head := fmt.Sprintf("短时成交放大 %s 倍", strconv.FormatFloat(ratio, 'f', 1, 64))
	pct, ok := parsePct(rest)
	switch {
	case !ok || pct == 0 || strings.Contains(desc, "平"):
		return head + "，价格持平", 0
	case pct < 0:
		return fmt.Sprintf("%s，%s", head, pctWord(pct)), unusualDirDown
	default:
		return fmt.Sprintf("%s，%s", head, pctWord(pct)), unusualDirUp
	}
}

// splitPair 解析 "a/b" 两个数字。
func splitPair(value string) (float64, float64, bool) {
	left, right, found := strings.Cut(value, "/")
	if !found {
		return 0, 0, false
	}
	a, err1 := strconv.ParseFloat(strings.TrimSpace(left), 64)
	b, err2 := strconv.ParseFloat(strings.TrimSpace(right), 64)
	if err1 != nil || err2 != nil || math.IsNaN(a) || math.IsNaN(b) || math.IsInf(a, 0) || math.IsInf(b, 0) || a <= 0 || b < 0 {
		return 0, 0, false
	}
	return a, b, true
}

// parsePct 解析 "1.61%" / "-2.05%"。
func parsePct(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasSuffix(s, "%") {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func pctWord(pct float64) string {
	if pct < 0 {
		return fmt.Sprintf("跌 %.2f%%", -pct)
	}
	return fmt.Sprintf("涨 %.2f%%", pct)
}

func fmtPrice(p float64) string { return strconv.FormatFloat(p, 'f', 2, 64) }

// fmtLots 把手数写成 "6103 手" / "23.4 万手"。
func fmtLots(lots float64) string {
	if lots >= 10000 {
		return strconv.FormatFloat(lots/10000, 'f', 1, 64) + " 万手"
	}
	return strconv.FormatFloat(math.Round(lots), 'f', 0, 64) + " 手"
}

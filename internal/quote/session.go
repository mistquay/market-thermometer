package quote

import "time"

// 连续竞价共 240 分钟：上午 9:30–11:30（第 0–119 分钟），下午 13:00–15:00（第 120–239 分钟）。
const sessionMinutes = 240

// InSession 判断是否交易时段（工作日 09:15–11:32、12:58–15:05，含集合竞价与收盘缓冲；
// 与 datasource.InCNTradingSession 同口径，节假日由调用方注入的判断覆盖）。
func InSession(now time.Time) bool {
	t := now.In(Shanghai)
	if wd := t.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return false
	}
	hm := t.Hour()*100 + t.Minute()
	return (hm >= 915 && hm <= 1132) || (hm >= 1258 && hm <= 1505)
}

// MinuteIndex 返回 t 所在的交易分钟序号（0–239）：
//   - 9:30 之前（集合竞价）归入第 0 分钟（成交计入 9:31 那根，与通达信 K 线一致）；
//   - 11:30–13:00 午休归入第 119 分钟（11:30 那根），不产生午休的 K；
//   - 15:00 之后（收盘集合竞价的成交时间戳是 15:00）归入第 239 分钟。
func MinuteIndex(t time.Time) int {
	s := t.In(Shanghai)
	sec := s.Hour()*3600 + s.Minute()*60 + s.Second()
	switch {
	case sec < 9*3600+30*60:
		return 0
	case sec < 11*3600+30*60:
		return (sec - (9*3600 + 30*60)) / 60
	case sec < 13*3600:
		return 119
	case sec < 15*3600:
		return 120 + (sec-13*3600)/60
	}
	return sessionMinutes - 1
}

// minuteEnd 返回第 n 个交易分钟结束时的北京时间（n 取 1–240）：n≤120 在上午，其余在下午。
func minuteEnd(date time.Time, n int) time.Time {
	d := date.In(Shanghai)
	base := time.Date(d.Year(), d.Month(), d.Day(), 9, 30, 0, 0, Shanghai)
	if n > 120 {
		base = time.Date(d.Year(), d.Month(), d.Day(), 13, 0, 0, 0, Shanghai)
		n -= 120
	}
	return base.Add(time.Duration(n) * time.Minute)
}

// BarEnd 返回 t 所在的 period 周期 K 线的结束时刻（与通达信分钟 K 的时间标签一致：
// 1 分钟第一根 9:31；60 分钟为 10:30、11:30、14:00、15:00）。日线返回当日 15:00。
func BarEnd(t time.Time, period string) time.Time {
	if period == "1d" {
		return minuteEnd(t, sessionMinutes)
	}
	p := periodMinutes[period]
	if p <= 0 {
		p = 1
	}
	idx := MinuteIndex(t)
	return minuteEnd(t, (idx/p+1)*p)
}

// barLabel 与 web.IntradayBar.Label 同口径；日线只到日期。
func barLabel(end time.Time, period string) string {
	if period == "1d" {
		return end.In(Shanghai).Format("2006-01-02")
	}
	return end.In(Shanghai).Format("2006-01-02 15:04")
}

// minuteRange 返回 period 周期中结束于 end 的那根 K 覆盖的交易分钟序号区间 [from, to)。
func minuteRange(end time.Time, period string) (int, int) {
	if period == "1d" {
		return 0, sessionMinutes
	}
	p := periodMinutes[period]
	e := end.In(Shanghai)
	sec := e.Hour()*3600 + e.Minute()*60
	var n int
	if sec <= 11*3600+30*60 {
		n = (sec - (9*3600 + 30*60)) / 60
	} else {
		n = 120 + (sec-13*3600)/60
	}
	return max(0, n-p), n
}

// tradingDate 返回北京时间日期串。
func tradingDate(t time.Time) string { return t.In(Shanghai).Format("2006-01-02") }

// beforeAuctionMatch 判断是否在 9:25 集合竞价撮合之前（9:15–9:25 是虚拟撮合价，不能进 K 线）。
func beforeAuctionMatch(t time.Time) bool {
	s := t.In(Shanghai)
	return s.Hour()*60+s.Minute() < 9*60+25
}

package quote

import (
	"testing"
	"time"
)

func sh(hhmmss string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", "2026-12-11 "+hhmmss, Shanghai)
	if err != nil {
		panic(err)
	}
	return t
}

func TestMinuteIndexBoundaries(t *testing.T) {
	cases := map[string]int{
		"09:15:00": 0, "09:25:03": 0, "09:30:00": 0, "09:30:59": 0, "09:31:00": 1,
		"11:29:59": 119, "11:30:00": 119, "11:31:05": 119, "12:30:00": 119,
		"13:00:00": 120, "13:00:59": 120, "14:59:59": 239, "15:00:00": 239, "15:00:03": 239, "15:30:00": 239,
	}
	for at, want := range cases {
		if got := MinuteIndex(sh(at)); got != want {
			t.Errorf("MinuteIndex(%s)=%d want %d", at, got, want)
		}
	}
}

// 与通达信分钟 K 的时间标签一致：K 线时间是这一根结束的时刻；午休不产生 K；收盘集合竞价并入 15:00。
func TestBarEndMatchesTDXLabels(t *testing.T) {
	cases := []struct {
		at, period, want string
	}{
		{"09:25:03", "1m", "09:31"}, {"09:30:00", "1m", "09:31"}, {"10:04:23", "1m", "10:05"},
		{"10:04:23", "5m", "10:05"}, {"10:05:00", "5m", "10:10"}, {"11:29:58", "1m", "11:30"},
		{"11:30:02", "1m", "11:30"}, {"12:10:00", "5m", "11:30"}, {"13:00:03", "1m", "13:01"},
		{"14:59:59", "1m", "15:00"}, {"15:00:03", "1m", "15:00"},
		{"09:45:00", "15m", "10:00"}, {"09:44:59", "15m", "09:45"}, {"11:10:00", "30m", "11:30"},
		{"10:29:59", "60m", "10:30"}, {"11:00:00", "60m", "11:30"}, {"13:20:00", "60m", "14:00"}, {"14:30:00", "60m", "15:00"},
	}
	for _, c := range cases {
		got := BarEnd(sh(c.at), c.period).Format("15:04")
		if got != c.want {
			t.Errorf("BarEnd(%s,%s)=%s want %s", c.at, c.period, got, c.want)
		}
	}
	if got := BarEnd(sh("10:00:00"), "1d"); got.Format("15:04") != "15:00" || barLabel(got, "1d") != "2026-12-11" {
		t.Errorf("daily bar end %v", got)
	}
}

func TestMinuteRange(t *testing.T) {
	cases := []struct {
		end, period string
		from, to    int
	}{
		{"09:31", "1m", 0, 1}, {"11:30", "1m", 119, 120}, {"13:01", "1m", 120, 121}, {"15:00", "1m", 239, 240},
		{"10:30", "60m", 0, 60}, {"14:00", "60m", 120, 180}, {"09:35", "5m", 0, 5},
	}
	for _, c := range cases {
		from, to := minuteRange(sh(c.end+":00"), c.period)
		if from != c.from || to != c.to {
			t.Errorf("minuteRange(%s,%s)=[%d,%d) want [%d,%d)", c.end, c.period, from, to, c.from, c.to)
		}
	}
}

func TestInSession(t *testing.T) {
	for at, want := range map[string]bool{"09:14:00": false, "09:15:00": true, "11:32:00": true, "11:33:00": false, "12:58:00": true, "15:05:00": true, "15:06:00": false} {
		if got := InSession(sh(at)); got != want {
			t.Errorf("InSession(%s)=%v", at, got)
		}
	}
	if InSession(sh("10:00:00").AddDate(0, 0, 1)) { // 2026-12-12 周六
		t.Error("weekend must not be trading")
	}
}

func TestParseKeyAndTopic(t *testing.T) {
	sz, ok := ParseKey(KindStock, "000001")
	if !ok || sz.Market() != MarketSZ || sz.Prefixed() != "sz000001" {
		t.Fatalf("000001 stock: %+v %v", sz, ok)
	}
	idx, ok := ParseKey(KindIndex, "SH000001")
	if !ok || idx.Market() != MarketSH || idx.Symbol() != "000001" || idx.Prefixed() != "sh000001" {
		t.Fatalf("sh000001 index: %+v", idx)
	}
	if sz == idx {
		t.Fatal("上证指数与平安银行必须是不同的 Key")
	}
	bj, _ := ParseKey(KindStock, "920118")
	if bj.Market() != MarketBJ || bj.Prefixed() != "bj920118" {
		t.Fatalf("北交所 920 代码: %+v", bj)
	}
	if k, _ := ParseKey(KindStock, "430047"); k.Market() != MarketBJ {
		t.Fatal("北交所 43 代码")
	}
	if k, _ := ParseKey(KindFund, "510300"); k.Market() != MarketSH {
		t.Fatal("沪市 ETF")
	}
	if k, _ := ParseKey(KindStock, "688981"); !k.STAR() {
		t.Fatal("科创板")
	}
	for _, bad := range [][2]string{{"stock", "60051"}, {"index", "000001"}, {"crypto", "600519"}, {"index", "hk000001"}} {
		if _, ok := ParseKey(bad[0], bad[1]); ok {
			t.Errorf("ParseKey(%v) should fail", bad)
		}
	}
	topic, ok := ParseTopic("bar:stock:600519:5m")
	if !ok || topic.Name != TopicBar || topic.Period != "5m" || !topic.Focus() || topic.String() != "bar:stock:600519:5m" {
		t.Fatalf("bar topic: %+v", topic)
	}
	if topic, ok := ParseTopic("quote:index:sz399006"); !ok || topic.Focus() {
		t.Fatalf("index quote topic: %+v", topic)
	}
	for _, bad := range []string{"bar:stock:600519", "bar:stock:600519:2m", "minute:stock:600519:1m", "crypto:BTCUSDT", "quote:stock:600519:x", "news"} {
		if _, ok := ParseTopic(bad); ok {
			t.Errorf("ParseTopic(%s) should fail", bad)
		}
	}
}

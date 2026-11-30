package datasource

import (
	"fmt"
	"testing"
	"time"
)

func TestYahooGlobalBarsUseExchangeDate(t *testing.T) {
	const fixture = `{"chart":{"result":[{"meta":{"exchangeTimezoneName":"Asia/Hong_Kong","gmtoffset":28800},"timestamp":[%d,%d,%d],"indicators":{"quote":[{"close":[4000,null,4100]}]}}]}}`
	day := time.Date(2026, 11, 26, 17, 0, 0, 0, time.UTC)
	from, to := day.AddDate(0, 0, 1), day.AddDate(0, 0, 2)
	input := fmt.Sprintf(fixture, day.Unix(), from.Unix(), to.Unix())
	bars, err := parseYahooMarket([]byte(input), from, to)
	if err != nil || len(bars) != 1 || bars[0].Date != "2026-11-27" || bars[0].Close != 4000 {
		t.Fatalf("exchange dates: %+v %v", bars, err)
	}
}

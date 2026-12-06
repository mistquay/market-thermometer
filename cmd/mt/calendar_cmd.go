package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"market-thermometer/internal/datasource/szse"
	"market-thermometer/internal/job"
	"market-thermometer/internal/plugin/ext"
)

// directHTTP 是访问境内官方源（深交所、通达信官网）的直连客户端（不走代理）。
func directHTTP(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: nil}}
}

// cmdCalendar：mt calendar sync -db <path> [-months 2026-12,2027-01]（P10-A1）。
// 拉取深交所官方交易日历写入 trade_calendar；校验失败整月拒写，未发布月份跳过。
func cmdCalendar(args []string) error {
	if len(args) == 0 || args[0] != "sync" {
		return errors.New("用法：mt calendar sync -db <path> [-months 2026-12,2027-01]")
	}
	fs := flag.NewFlagSet("calendar", flag.ExitOnError)
	monthsFlag := fs.String("months", "", "逗号分隔的月份 YYYY-MM；留空为当月与下月")
	a, err := setup(fs, args[1:])
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	months := job.DefaultCalendarMonths(time.Now())
	if strings.TrimSpace(*monthsFlag) != "" {
		months = months[:0]
		for _, part := range strings.Split(*monthsFlag, ",") {
			m, err := time.Parse("2006-01", strings.TrimSpace(part))
			if err != nil {
				return fmt.Errorf("非法月份 %q（应为 YYYY-MM）", part)
			}
			months = append(months, m)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	syncer := job.NewCalendarSyncer(a.store, szse.New(directHTTP(40*time.Second)))
	results, err := syncer.SyncMonths(ctx, months)
	for _, r := range results {
		switch {
		case r.Error != "":
			fmt.Printf("%s 失败（已拒写，保留既有日历）：%s\n", r.Month, r.Error)
		case !r.Published:
			fmt.Printf("%s 深交所尚未发布，跳过\n", r.Month)
		default:
			fmt.Printf("%s 已同步：%d 天，交易日 %d，变更 %d 天\n", r.Month, r.Days, r.OpenDays, r.Changed)
		}
	}
	return err
}

// startServeCalendar 只在 -schedule=true 时启动深交所日历每日低频同步（当月 + 下月）。
func (a *app) startServeCalendar(ctx context.Context, scheduleOn bool) {
	if !scheduleOn {
		return
	}
	go job.NewCalendarSyncer(a.store, szse.New(directHTTP(40*time.Second))).Run(ctx)
	log.Printf("深交所交易日历同步已启用：每天一次（当月 + 下月）")
}

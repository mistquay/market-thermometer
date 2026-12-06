package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/tdxpack"
	"market-thermometer/internal/job"
	"market-thermometer/internal/plugin/ext"
)

// cmdTDXPackSync：mt tdx pack-sync -db <path> -date YYYY-MM-DD [-dry-run]（P10-A1）。
func cmdTDXPackSync(args []string) error {
	fs := flag.NewFlagSet("tdx pack-sync", flag.ExitOnError)
	date := fs.String("date", "", "交易日 YYYY-MM-DD（默认最新已定稿日）")
	dryRun := fs.Bool("dry-run", false, "只下载解析并打印统计，不写库")
	file := fs.String("file", "", "可选：改为解析本地已下载的盘后包 zip（离线复核用）")
	a, err := setup(fs, args)
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	day := strings.TrimSpace(*date)
	if day == "" {
		day = ds.LatestFinalDate(time.Now())
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fetch := tdxpack.New(directHTTP(120 * time.Second)).Fetch
	if *file != "" {
		fetch = func(_ context.Context, d string) ([]tdxpack.Row, error) {
			content, err := os.ReadFile(*file)
			if err != nil {
				return nil, err
			}
			return tdxpack.Parse(content, strings.ReplaceAll(d, "-", ""), tdxpack.Options{})
		}
	}
	syncer := job.NewTDXPackSyncer(a.store, fetch)
	rep, err := syncer.SyncDate(ctx, day, *dryRun)
	if err != nil {
		return err
	}
	fmt.Printf("通达信盘后包 %s：包内有价 %d，匹配本地 %d，停牌 %d，已有日线保留 %d，新增日线 %d（除权 %d），扩展行 %d，跳过无历史 %d，跳过缺口 %d，dryRun=%v\n",
		rep.Date, rep.PackRows, rep.Matched, rep.Suspended, rep.BarsKept, rep.BarsInserted, rep.ExRights, rep.ExtSaved, rep.SkippedNoHistory, rep.SkippedGap, rep.DryRun)
	for _, hit := range rep.ExRightsSample {
		line := fmt.Sprintf("  除权样本 %s：本地 %s 收 %.4f / 包内昨收 %.4f → mult %.6f", hit.Code, hit.PrevDate, hit.PrevClose, hit.RefClose, hit.Mult)
		if divs, derr := a.store.CashDividendsForStock(ctx, hit.Code); derr == nil {
			for _, d := range divs {
				if d.ExDate == rep.Date {
					line += fmt.Sprintf("（本地分红表：除息日 %s 每股派 %.4f）", d.ExDate, d.CashPerShare)
				}
			}
		}
		fmt.Println(line)
	}
	return nil
}

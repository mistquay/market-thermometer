package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"

	"market-thermometer/internal/job"
	"market-thermometer/internal/plugin/ext"
)

// startServeTDXBoards 只在 -schedule=true 时启动 TDX 板块每日同步（T1：schedule=false 不对外请求）。
func (a *app) startServeTDXBoards(scheduleOn bool) {
	if !scheduleOn || a.tdxBoards == nil {
		return
	}
	a.runner.Go(a.tdxBoards.Run)
	log.Printf("TDX 板块同步已启用：每天一次（MAC 行业/概念，单轮 ≤3000 次调用）")
}

// tdxBoardsIfScheduled：-schedule=false 时不对外请求（T1），数据健康中心也就不提供板块的一键修复。
func (a *app) tdxBoardsIfScheduled(scheduleOn bool) *job.TDXBoardSyncer {
	if !scheduleOn {
		return nil
	}
	return a.tdxBoards
}

// cmdTDX 通达信一次性命令（T1）：mt tdx boards-sync -db <path> 手动同步行业/概念板块（副本验证用）。
func cmdTDX(args []string) error {
	if len(args) > 0 && args[0] == "pack-sync" {
		return cmdTDXPackSync(args[1:])
	}
	if len(args) == 0 || args[0] != "boards-sync" {
		return errors.New("用法：mt tdx boards-sync -db <path> | mt tdx pack-sync -db <path> -date YYYY-MM-DD [-dry-run]")
	}
	fs := flag.NewFlagSet("tdx", flag.ExitOnError)
	a, err := setup(fs, args[1:])
	if err != nil {
		return err
	}
	defer a.store.Close()
	defer ext.CloseAll()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	stats, err := a.tdxBoards.SyncOnce(ctx)
	fmt.Printf("TDX 板块同步：行业板块 %d、概念板块 %d、成员 %d 行、调用 %d 次、失败板块 %d、耗时 %dms、截断=%v、落库=%v\n",
		stats.IndustryBoards, stats.ConceptBoards, stats.MemberRows, stats.Calls, stats.FailedBoards, stats.DurationMS, stats.Truncated, stats.Persisted)
	return err
}

package main

import (
	"context"
	"log"
	"time"
)

// backgroundShutdownTimeout 是关停时等待后台任务退出的上限。收到信号后它与 HTTP 排空（5 秒）并行，
// 留在 docker 默认 10 秒宽限期内；超时后照常关库（与改动前的行为相同），只记日志。
var backgroundShutdownTimeout = 8 * time.Second

// shutdownBackground 取消并等待 Runner 生命周期内的全部后台任务（调度器、新闻、加密、Polymarket、
// 盘口、套利扫描、事件、通达信板块、交易日历、Web 触发的同步与正在运行的任务），以及加密回填。
// 幂等：信号处理与 defer 都会调用，并发调用方会等第一次调用完成。
func (a *app) shutdownBackground() {
	a.shutdownOnce.Do(func() {
		if a.runner == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), backgroundShutdownTimeout)
		defer cancel()
		if err := a.runner.Shutdown(ctx); err != nil {
			log.Printf("关停：后台任务未在 %v 内全部退出，继续关停：%v", backgroundShutdownTimeout, err)
		}
		if a.crypto == nil {
			return
		}
		backfill := make(chan struct{})
		go func() {
			a.crypto.WaitBackfill() // 回填 ctx 派生自生命周期，Shutdown 已取消
			close(backfill)
		}()
		select {
		case <-backfill:
		case <-ctx.Done():
			log.Printf("关停：加密回填未在 %v 内退出，继续关停", backgroundShutdownTimeout)
		}
	})
}

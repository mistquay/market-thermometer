package job

import (
	"context"
	"log"
	"time"

	"market-thermometer/internal/store"
)

// RegisterFactorRankSync registers the derived full-market factor ranking job
// after stock synchronization has completed.
func RegisterFactorRankSync(runner *Runner, st *store.Store) {
	if runner == nil || st == nil {
		return
	}
	runner.OnStocksSyncComplete(func(date string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		count, err := st.BuildFactorRanks(ctx, date)
		if err != nil {
			log.Printf("全市场因子排名生成失败 %s: %v", date, err)
			return
		}
		log.Printf("全市场因子排名已生成 %s：%d 只", date, count)
	})
}

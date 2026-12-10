package job

import (
	"context"
	"log"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

// SourceHealthFlushInterval 是数据源健康增量写库的周期。
const SourceHealthFlushInterval = time.Minute

// FlushSourceHealth 把进程内尚未写库的数据源健康增量累加进 mt.db；写库失败时把增量放回，下次再写。
func FlushSourceHealth(ctx context.Context, st *store.Store) error {
	deltas := ds.DrainSourceHealth()
	if len(deltas) == 0 {
		return nil
	}
	if err := st.AccumulateSourceHealth(ctx, deltas); err != nil {
		ds.RestoreSourceHealth(deltas)
		return err
	}
	return nil
}

// RunSourceHealthFlush 定时把数据源健康写库（L7），ctx 取消时用独立的短超时再写最后一次，
// 保证关停前产生的统计不丢。应经 Runner.Go 启动，这样关库前一定已经退出。
func RunSourceHealthFlush(ctx context.Context, st *store.Store, every time.Duration) {
	if every <= 0 {
		every = SourceHealthFlushInterval
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			final, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			if err := FlushSourceHealth(final, st); err != nil {
				log.Printf("数据源健康写库失败（关停前）：%v", err)
			}
			cancel()
			return
		case <-t.C:
			if err := FlushSourceHealth(ctx, st); err != nil && ctx.Err() == nil {
				log.Printf("数据源健康写库失败（下次重试）：%v", err)
			}
		}
	}
}

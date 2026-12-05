package web

import (
	"context"
	"time"

	"golang.org/x/sync/singleflight"
)

// sharedLoad 让同一 key 的并发请求只执行一次 fn（singleflight），并且：
//   - fn 运行在与调用方解耦的上下文（WithoutCancel + timeout）中，首个请求被浏览器取消不会中断共享构建；
//   - 每个等待方都能通过自己的 ctx.Done() 提前返回，不再像持互斥锁扫库那样死等。
func sharedLoad[T any](ctx context.Context, g *singleflight.Group, key string, timeout time.Duration, fn func(context.Context) (T, error)) (T, error) {
	ch := g.DoChan(key, func() (any, error) {
		buildCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
		defer cancel()
		return fn(buildCtx)
	})
	var zero T
	select {
	case res := <-ch:
		if res.Err != nil {
			return zero, res.Err
		}
		return res.Val.(T), nil
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

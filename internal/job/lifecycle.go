package job

import (
	"context"
	"errors"
	"sync"
)

// ErrShuttingDown 表示服务正在关停，不再接受新的后台任务。
var ErrShuttingDown = errors.New("服务正在关停，不再接受新任务")

// Lifecycle 统一登记进程级后台 goroutine：Go 启动并计数，Shutdown 取消生命周期 ctx 并等待全部退出，
// 调用方在 Shutdown 返回后才能安全关闭数据库。
//
// nil *Lifecycle 可以直接使用：Go 退化为普通 goroutine（ctx 为 Background），便于测试与 CLI 场景。
type Lifecycle struct {
	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.Mutex // closed 检查与 wg.Add 必须原子，避免与 Wait 竞争
	closed bool
	wg     sync.WaitGroup
}

func NewLifecycle() *Lifecycle {
	ctx, cancel := context.WithCancel(context.Background())
	return &Lifecycle{ctx: ctx, cancel: cancel}
}

// Context 返回生命周期 ctx：Shutdown 开始时取消。
func (l *Lifecycle) Context() context.Context {
	if l == nil {
		return context.Background()
	}
	return l.ctx
}

// Go 在生命周期内启动 fn；已开始关停时不启动并返回 false。
func (l *Lifecycle) Go(fn func(ctx context.Context)) bool {
	if l == nil {
		go fn(context.Background())
		return true
	}
	if !l.acquire() {
		return false
	}
	go func() {
		defer l.release()
		fn(l.ctx)
	}()
	return true
}

// acquire 登记一个由调用方自行结束的后台工作（配对调用 release）。
func (l *Lifecycle) acquire() bool {
	if l == nil {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return false
	}
	l.wg.Add(1)
	return true
}

func (l *Lifecycle) release() {
	if l != nil {
		l.wg.Done()
	}
}

// Closing 报告是否已开始关停。
func (l *Lifecycle) Closing() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closed
}

// Shutdown 拒绝新任务、取消生命周期 ctx，并等待已登记的 goroutine 全部退出；可重复调用。
// ctx 到期仍未退出时返回 ctx.Err()（goroutine 仍在后台，调用方自行决定是否继续关库）。
func (l *Lifecycle) Shutdown(ctx context.Context) error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	l.closed = true
	l.mu.Unlock()
	l.cancel()
	done := make(chan struct{})
	go func() {
		l.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Do 在调用方 goroutine 里同步执行 fn，并登记到生命周期（Shutdown 会等它结束）；
// 用于由第三方机制（如 singleflight.DoChan）派生、但会写库的后台工作。已开始关停时不执行并返回 false。
func (l *Lifecycle) Do(fn func(ctx context.Context)) bool {
	if l == nil {
		fn(context.Background())
		return true
	}
	if !l.acquire() {
		return false
	}
	defer l.release()
	fn(l.ctx)
	return true
}

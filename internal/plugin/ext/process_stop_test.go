package ext

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// 调用方取消不计入熔断：撤销本次调用自己拉起进程时的启动记录，取消导致的下一次重启也不计数；
// 但不能抹掉此前的启动（含崩溃重启）。
func TestCancelOnlyRefundsLaunchOfSameCall(t *testing.T) {
	p, err := Load(helperSpec(t, `{"name":"refund","kind":"metric_source","version":"1","metrics":[{"id":"ext.refund","name":"r"}]}`, 10*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if err := p.Call(t.Context(), "probe", 0, nil); err != nil {
		t.Fatal(err)
	}
	if st := p.Status(); st.Starts != 1 || !st.Running {
		t.Fatalf("after first call: %+v", st)
	}

	// 进程已在运行：取消会结束进程，但这次调用没有拉起进程，启动计数保持不变。
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if err := p.Call(ctx, "probe", 5*time.Second, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancelled call on running process: %v", err)
	}
	if st := p.Status(); st.Starts != 1 || st.Running {
		t.Fatalf("cancel on running process changed history: %+v", st)
	}

	// 本次调用刚拉起进程即被取消：这次启动不计入熔断。
	ctx2, cancel2 := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel2()
	if err := p.Call(ctx2, "probe", 5*time.Second, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancelled call that launched the process: %v", err)
	}
	if st := p.Status(); st.Starts != 1 {
		t.Fatalf("launch of cancelled call was counted: %+v", st)
	}

	if err := p.Call(t.Context(), "probe", 0, nil); err != nil {
		t.Fatal(err)
	}
	// 重启是因为上一次取消时宿主结束了进程，不计数；但此前的启动记录（1 次）保持不变。
	if st := p.Status(); st.Starts != 1 || !st.Running {
		t.Fatalf("restart after cancellations: %+v", st)
	}
}

// 进程回收信号迟迟不到（例如孙子进程继承输出管道、管道读不到 EOF）时，stop 不能永久等待，
// 迟到的回收协程也不能清掉替代进程的 PID。
func TestStopGivesUpWaitingAfterTimeout(t *testing.T) {
	old := stopWaitTimeout
	stopWaitTimeout = 300 * time.Millisecond
	t.Cleanup(func() { stopWaitTimeout = old })

	p, err := Load(helperSpec(t, `{"name":"stuck","kind":"metric_source","version":"1","metrics":[{"id":"ext.stuck","name":"s"}]}`, 10*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if err := p.Call(t.Context(), "probe", 0, nil); err != nil {
		t.Fatal(err)
	}
	w := p.workers[0]
	oldPID := p.Status().PID
	w.exited = make(chan struct{}) // 模拟永远等不到回收

	began := time.Now()
	p.SetConfig(map[string]string{"mode": "next"})
	if elapsed := time.Since(began); elapsed < stopWaitTimeout || elapsed > 3*time.Second {
		t.Fatalf("stop returned after %v, want about %v", elapsed, stopWaitTimeout)
	}
	if st := p.Status(); st.Running || st.PID != 0 || !strings.Contains(strings.Join(st.Stderr, " | "), "不再等待") {
		t.Fatalf("status after timed-out stop: %+v", st)
	}

	var probe struct {
		PID  int    `json:"pid"`
		Mode string `json:"mode"`
	}
	if err := p.Call(t.Context(), "probe", 0, &probe); err != nil || probe.Mode != "next" || probe.PID == oldPID {
		t.Fatalf("replacement process: %v %+v", err, probe)
	}
	w.clearPID(oldPID) // 旧进程的回收协程迟到
	if st := p.Status(); st.PID != probe.PID {
		t.Fatalf("late reaper cleared replacement pid: %+v (want %d)", st, probe.PID)
	}
}

// 真实场景：插件派生的子进程继承了 stdout/stderr 并继续存活，结束插件后进程池必须能立即换新进程。
func TestStopWithOrphanGrandchildHoldingPipes(t *testing.T) {
	p, err := Load(helperSpec(t, `{"name":"orphan","kind":"metric_source","version":"1","metrics":[{"id":"ext.orphan","name":"o"}]}`, 10*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	var spawned struct {
		PID int `json:"pid"`
	}
	if err := p.Call(t.Context(), "spawn", nil, &spawned); err != nil || spawned.PID == 0 {
		t.Fatalf("spawn: %v %+v", err, spawned)
	}
	if grandchild, err := os.FindProcess(spawned.PID); err == nil {
		t.Cleanup(func() { _ = grandchild.Kill() })
	}
	began := time.Now()
	p.SetConfig(map[string]string{"mode": "next"})
	if elapsed := time.Since(began); elapsed > stopWaitTimeout+time.Second {
		t.Fatalf("stop took %v with an orphan holding the pipes", elapsed)
	}
	var probe struct {
		Mode string `json:"mode"`
	}
	if err := p.Call(t.Context(), "probe", 0, &probe); err != nil || probe.Mode != "next" {
		t.Fatalf("replacement process: %v %+v", err, probe)
	}
}

// L5：反复的调用方取消（例如浏览器频繁切换页面）不能把插件推进“10 分钟内启动 5 次”熔断。
func TestRepeatedCallerCancelsDoNotTripRestartLimit(t *testing.T) {
	p, err := Load(helperSpec(t, `{"name":"cancels","kind":"metric_source","version":"1","metrics":[{"id":"ext.cancels","name":"c"}]}`, 10*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if err := p.Call(t.Context(), "probe", 0, nil); err != nil {
		t.Fatal(err)
	}
	for i := range restartLimit + 3 {
		ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
		err := p.Call(ctx, "probe", 5*time.Second, nil)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("cancel #%d: %v", i+1, err)
		}
	}
	if err := p.Call(t.Context(), "probe", 0, nil); err != nil {
		t.Fatalf("plugin paused after caller cancellations: %v", err)
	}
	if st := p.Status(); st.Starts != 1 {
		t.Fatalf("cancellations were counted as restarts: %+v", st)
	}
}

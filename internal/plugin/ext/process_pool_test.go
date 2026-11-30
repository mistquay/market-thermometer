package ext

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestProcessPool(t *testing.T) {
	spec := helperSpec(t, `{"name":"pool","kind":"stock_source","version":"1"}`, 2*time.Second)
	spec.PoolSize = 4
	p, err := Load(spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if st := p.Status(); st.PoolSize != 4 || st.Workers != 0 {
		t.Fatalf("initial status: %+v", st)
	}
	type result struct {
		PID  int    `json:"pid"`
		Mode string `json:"mode"`
		Err  error  `json:"-"`
	}
	probe := func(delay time.Duration) <-chan result {
		out := make(chan result, 4)
		for range 4 {
			go func() {
				var r result
				r.Err = p.Call(t.Context(), "probe", delay, &r)
				out <- r
			}()
		}
		return out
	}
	collect := func(out <-chan result, mode string) map[int]bool {
		t.Helper()
		pids := map[int]bool{}
		for range 4 {
			r := <-out
			if r.Err != nil || r.Mode != mode || r.PID == 0 {
				t.Fatalf("probe: %+v, expected config %q", r, mode)
			}
			pids[r.PID] = true
		}
		return pids
	}
	collect(probe(200*time.Millisecond), "") // 冷启动与并发计时分开，以免测试受进程启动耗时影响。
	start := time.Now()
	if got := len(collect(probe(100*time.Millisecond), "")); got != 4 {
		t.Fatalf("four calls reached %d processes", got)
	}
	elapsed := time.Since(start)
	t.Logf("four concurrent 100ms RPCs completed in %v", elapsed)
	if elapsed >= 250*time.Millisecond {
		t.Fatalf("concurrent RPCs took %v", elapsed)
	}
	if st := p.Status(); st.Workers != 4 || st.PID == 0 || st.Starts != 4 {
		t.Fatalf("running status: %+v", st)
	}

	// 四个繁忙 worker 同时持有配置快照，排队者的取消也必须立即生效。
	inFlight := probe(300 * time.Millisecond)
	waitForProbeStarts(t, p, 300*time.Millisecond, 4)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := p.Call(ctx, "probe", 0, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("queued call: %v", err)
	}
	p.SetConfig(map[string]string{"mode": "reloaded"})
	collect(inFlight, "")
	if st := p.Status(); st.Workers != 0 || st.Starts != 0 {
		t.Fatalf("reconfigured status: %+v", st)
	}
	collect(probe(150*time.Millisecond), "reloaded")

	p.SetEnabled(false)
	if st := p.Status(); st.Workers != 0 || !st.Disabled {
		t.Fatalf("disabled status: %+v", st)
	}
	if err := p.Call(t.Context(), "probe", 0, nil); !errors.Is(err, ErrDisabled) {
		t.Fatalf("disabled call: %v", err)
	}
	p.SetEnabled(true)
	collect(probe(150*time.Millisecond), "reloaded")

	slow := make(chan error, 1)
	go func() { slow <- p.Call(t.Context(), "probe", 5*time.Second, nil) }()
	waitForProbeStarts(t, p, 5*time.Second, 1)
	if err := p.Call(t.Context(), "probe", 0, nil); err != nil {
		t.Fatalf("other workers should still serve: %v", err)
	}
	if err := <-slow; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("slow worker: %v", err)
	}
	if st := p.Status(); st.Workers != 3 || st.LastError == "" {
		t.Fatalf("timed out status: %+v", st)
	}
	collect(probe(150*time.Millisecond), "reloaded")
	if st := p.Status(); st.Workers != 4 || st.Starts != 9 {
		t.Fatalf("restarted status: %+v", st)
	}

	inFlight = probe(180 * time.Millisecond)
	waitForProbeStarts(t, p, 180*time.Millisecond, 4)
	p.Close()
	collect(inFlight, "reloaded")
	if st := p.Status(); st.Workers != 0 || st.Running || st.PID != 0 {
		t.Fatalf("closed status: %+v", st)
	}
}

func waitForProbeStarts(t *testing.T, p *Process, delay time.Duration, expected int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Count(strings.Join(p.Status().Stderr, "\n"), "probe started "+delay.String()) >= expected {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("expected %d probes to have started: %+v", expected, p.Status())
}

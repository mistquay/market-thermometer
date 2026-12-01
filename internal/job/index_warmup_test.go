package job

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestWeeklyFundamentalsPreventOverlapAndPersistCompletion(t *testing.T) {
	clock := at("2026-12-05", "10:10")
	scheduler, probe := newTestScheduler(t, &clock)
	var runs atomic.Int32
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	scheduler.weeklyFundamentals = func(context.Context) error {
		runs.Add(1)
		close(entered)
		<-release
		return nil
	}
	go func() { defer close(done); scheduler.tick(t.Context()) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("weekly maintenance did not start")
	}
	scheduler.tick(t.Context())
	close(release)
	<-done
	scheduler.tick(t.Context())
	restarted := NewScheduler(scheduler.runner, nil)
	restarted.now = scheduler.now
	restarted.weeklyFundamentals = func(context.Context) error { runs.Add(1); return nil }
	restarted.tick(t.Context())
	if runs.Load() != 1 || probe.syncs != 0 {
		t.Fatalf("weekly work repeated or started daily sync: %d, %v", runs.Load(), probe)
	}
	clock = clock.AddDate(0, 0, 7)
	if err := scheduler.runner.store.SetSetting(t.Context(), SettingWeeklyFundamentals, "off"); err != nil {
		t.Fatal(err)
	}
	restarted.tick(t.Context())
	if runs.Load() != 1 {
		t.Fatal("disabled weekly work ran")
	}
}

func TestIndexPrewarmFailureDoesNotChangeCompletedCoreSync(t *testing.T) {
	clock := at("2026-12-01", "18:00")
	scheduler, _ := newTestScheduler(t, &clock)
	runner := scheduler.runner
	runner.now = scheduler.now
	ctx := t.Context()
	const day = "2026-12-01"
	if _, err := runner.store.UpsertPoints(ctx, ds.CNHS300Close, "fixture", []ds.Point{{Date: day, Value: 4200}}, clock); err != nil {
		t.Fatal(err)
	}
	_, id, err := runner.begin(t.Context(), "sync-core")
	if err != nil {
		t.Fatal(err)
	}
	runner.finish(id, "done", "核心同步成功")
	var radar, calls atomic.Int32
	warm := NewIndexWarmup(runner, func(context.Context) error { radar.Add(1); return errors.New("fixture radar is offline") })
	entered, release := make(chan struct{}), make(chan struct{})
	warm.load = func(_ context.Context, code, _, date string, refresh bool) ([]ds.IndexDailyBar, error) {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
		}
		if !refresh || date != day || code == "000300" {
			return nil, errors.New("fixture index is offline")
		}
		return []ds.IndexDailyBar{{Date: date, Close: 100}}, nil
	}
	result := make(chan error, 1)
	go func() { result <- warm.afterClose(ctx, day) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("prewarm did not start")
	}
	if _, err := warm.Start(false); !errors.Is(err, ErrBusy) {
		t.Fatalf("overlapping warmup: %v", err)
	}
	close(release)
	if err := <-result; err == nil {
		t.Fatal("warmup failure not reported")
	}
	if err := warm.afterClose(ctx, day); err != nil {
		t.Fatal(err)
	}
	status := runner.Current()
	if calls.Load() != int32(len(ds.MajorIndices)) || radar.Load() != 1 || status.ID != id || status.State != "done" {
		t.Fatalf("warmup affected daily sync or repeated: %+v, %d index and %d radar calls", status, calls.Load(), radar.Load())
	}
}

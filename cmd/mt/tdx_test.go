package main

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"market-thermometer/internal/datasource/tdx"
	"market-thermometer/internal/job"
	"market-thermometer/internal/store"
)

// countingMAC 只计数并返回错误（列表失败），不真连网络。
type countingMAC struct{ calls atomic.Int64 }

func (c *countingMAC) BoardListPage(uint16, uint16, uint16) ([]tdx.MACBoard, error) {
	c.calls.Add(1)
	return nil, errors.New("测试假源")
}
func (c *countingMAC) BoardMembersPage(string, uint32, uint8) ([]tdx.MACMember, error) {
	c.calls.Add(1)
	return nil, errors.New("测试假源")
}
func (c *countingMAC) Close() error { return nil }

// T1：-schedule=false 不启动 TDX 板块同步（不对外请求）；true 时启动并请求。
func TestServeTDXBoardsFollowsSchedule(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "tdx-serve.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f := &countingMAC{}
	syncer := job.NewTDXBoardSyncer(st)
	syncer.SetNewClient(func() (tdx.MACBoardClient, error) { return f, nil })
	a := &app{store: st, tdxBoards: syncer}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.startServeTDXBoards(ctx, false)
	time.Sleep(80 * time.Millisecond)
	if got := f.calls.Load(); got != 0 {
		t.Fatalf("-schedule=false 不应请求 MAC：%d 次", got)
	}

	a.startServeTDXBoards(ctx, true)
	deadline := time.Now().Add(3 * time.Second)
	for f.calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if f.calls.Load() == 0 {
		t.Fatal("-schedule=true 应启动每日同步并请求")
	}
}

package store

import (
	"context"
	"testing"
	"time"
)

// P9-A4：长写事务进行中，ValidSession 走只读连接池（WAL 并发读）立即返回，不被写连接阻塞。
func TestValidSessionNotBlockedByLongWriteTx(t *testing.T) {
	st := openTemp(t)
	ctx := context.Background()
	now := time.Now()
	if err := st.CreateSession(ctx, "tok", now, time.Hour); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.ValidSession(ctx, "tok", now); err != nil || !ok {
		t.Fatalf("提交后读池应立即可见: ok=%v err=%v", ok, err)
	}
	tx, err := st.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES('p9-long-tx','1')`); err != nil {
		t.Fatal(err)
	}
	readCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	began := time.Now()
	ok, err := st.ValidSession(readCtx, "tok", now)
	if err != nil || !ok {
		t.Fatalf("写事务进行中 ValidSession 应立即成功: ok=%v err=%v（耗时 %v）", ok, err, time.Since(began))
	}
	if d := time.Since(began); d > 500*time.Millisecond {
		t.Fatalf("ValidSession 被写事务阻塞 %v", d)
	}
}

// :memory: 模式下只读池降级为共享单连接，行为不变。
func TestReadPoolInMemoryFallback(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Skipf("内存库不可用: %v", err)
	}
	defer st.Close()
	ctx := context.Background()
	now := time.Now()
	if err := st.CreateSession(ctx, "mem", now, time.Hour); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.ValidSession(ctx, "mem", now); err != nil || !ok {
		t.Fatalf("内存库 ValidSession: ok=%v err=%v", ok, err)
	}
}

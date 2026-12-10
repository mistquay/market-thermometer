//go:build unix || windows

package ext

import (
	"os"
	"strings"
	"testing"
	"time"
)

// L5：结束插件时连同它派生的子孙进程一起结束（Unix 进程组 / Windows Job Object）。
// 孙子进程继承了插件的 stdout/stderr；它被结束后管道立即 EOF，stop 不必等到 stopWaitTimeout，
// 也不会留下“不再等待”的日志。仅杀主进程时，孙子进程会持有管道 30 秒。
func TestStopKillsPluginProcessTree(t *testing.T) {
	p, err := Load(helperSpec(t, `{"name":"tree","kind":"metric_source","version":"1","metrics":[{"id":"ext.tree","name":"t"}]}`, 10*time.Second))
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
		t.Cleanup(func() { _ = grandchild.Kill() }) // 兜底：断言失败时也不留下孤儿
	}
	began := time.Now()
	p.SetConfig(map[string]string{"mode": "next"}) // 触发 stop
	if elapsed := time.Since(began); elapsed >= stopWaitTimeout {
		t.Fatalf("stop waited %v: grandchild still holds the pipes", elapsed)
	}
	if st := p.Status(); strings.Contains(strings.Join(st.Stderr, " | "), "不再等待") {
		t.Fatalf("grandchild survived the stop: %+v", st.Stderr)
	}
}

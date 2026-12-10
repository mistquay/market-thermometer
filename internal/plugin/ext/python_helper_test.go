package ext

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

// requirePython 返回一个真正可用的 Python 解释器路径，否则跳过测试。
// 依次尝试 python、python3，并要求 "--version" 能成功执行：Windows 上
// LookPath 可能找到微软商店的占位程序，它存在但无法运行。
func requirePython(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"python", "python3"} {
		py, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = exec.CommandContext(ctx, py, "--version").Run()
		cancel()
		if err == nil {
			return py
		}
	}
	t.Skip("no runnable python/python3 found")
	return ""
}

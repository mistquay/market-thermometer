package store

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// DuckDB 默认按“本机总内存的 80%”设内存上限，看不到容器的内存限制：测试机 23GB 内存、容器限 4GB 时，
// 因子研究（11 年全市场日线的窗口计算）实测把容器顶到 4GB 被系统杀掉（2026-12-11）。
// 有容器内存限制时把 DuckDB 上限设为限制的 45%（其余留给 Go 进程与 SQLite），超出时 DuckDB 落盘到临时目录而不是撑爆容器。
// MT_DUCKDB_MEMORY_LIMIT 可以直接指定（如 2GB）。

// duckMemoryLimitPct 是容器内存限制里分给 DuckDB 的比例。
const duckMemoryLimitPct = 45

// cgroupLimitFiles：cgroup v2 与 v1 的内存限制文件。
var cgroupLimitFiles = []string{"/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory/memory.limit_in_bytes"}

// duckMemoryLimit 返回要设置的 DuckDB memory_limit（空串表示沿用 DuckDB 默认）。
func duckMemoryLimit() string {
	if v := strings.TrimSpace(os.Getenv("MT_DUCKDB_MEMORY_LIMIT")); v != "" {
		return v
	}
	for _, path := range cgroupLimitFiles {
		if raw, err := os.ReadFile(path); err == nil {
			if limit := parseCgroupMemoryLimit(string(raw)); limit > 0 {
				return memoryLimitFor(limit)
			}
		}
	}
	return ""
}

// parseCgroupMemoryLimit 解析 cgroup 内存限制（字节）；"max" 或大得离谱（v1 不限时约 2^63）返回 0。
func parseCgroupMemoryLimit(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "max" {
		return 0
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 || n >= 1<<50 {
		return 0
	}
	return n
}

// memoryLimitFor 把容器内存限制换算成 DuckDB 的 memory_limit（MB，至少 256MB）。
func memoryLimitFor(limit int64) string {
	mb := limit * duckMemoryLimitPct / 100 / (1 << 20)
	return fmt.Sprintf("%dMB", max(mb, 256))
}

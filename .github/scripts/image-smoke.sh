#!/usr/bin/env bash
# 镜像冒烟测试（image.yml 在推送前对每个架构执行）：
#   1. 空数据目录启动 serve，/healthz 在 120 秒内返回 200；
#   2. 日志里的分析引擎与期望一致（防止 CGO 悄悄没生效而退回 sqlite-fallback）；
#   3. 生成了 WP-3 的一次性初始化令牌文件 setup-token；
#   4. 容器内 mt healthcheck 成功；
#   5. 另一个独立数据目录上 mt mcp 的 tools/list 返回非空工具列表
#      （CGO=1 下 mcp 与 serve 争 DuckDB 文件锁，所以不能共用数据目录）。
# 用法：image-smoke.sh <image> [expected-engine，默认 duckdb]
set -euo pipefail

image="${1:?用法：$0 <image> [engine]}"
engine="${2:-duckdb}"
port="${SMOKE_PORT:-18080}"
name="mt-smoke-$$"
work="$(mktemp -d)"
mkdir -p "$work/serve" "$work/mcp"
# 容器以 65532 运行，临时目录放开写权限。
chmod 777 "$work/serve" "$work/mcp"

cleanup() {
	docker rm -f "$name" >/dev/null 2>&1 || true
	# 容器写出的文件归属 65532，用容器内同一用户无法删除挂载点本身，交给 sudo（runner 免密）或忽略。
	sudo rm -rf "$work" 2>/dev/null || rm -rf "$work" 2>/dev/null || true
}
trap cleanup EXIT

echo "==> 启动 $image serve"
docker run -d --name "$name" -p "127.0.0.1:$port:8080" -v "$work/serve:/app/data" "$image" serve >/dev/null

ok=0
for _ in $(seq 1 60); do
	if curl -fsS --max-time 5 "http://127.0.0.1:$port/healthz" >"$work/healthz.json" 2>/dev/null; then
		ok=1
		break
	fi
	if [[ "$(docker inspect -f '{{.State.Running}}' "$name" 2>/dev/null)" != "true" ]]; then
		break
	fi
	sleep 2
done
docker logs "$name" >"$work/serve.log" 2>&1 || true
if [[ $ok != 1 ]]; then
	echo "::error::/healthz 未就绪"
	cat "$work/serve.log"
	exit 1
fi
echo "healthz: $(cat "$work/healthz.json")"

if ! grep -q "分析引擎: $engine" "$work/serve.log"; then
	echo "::error::启动日志里没有「分析引擎: $engine」"
	cat "$work/serve.log"
	exit 1
fi
echo "分析引擎: $engine ✓"

if [[ ! -e "$work/serve/setup-token" ]]; then
	echo "::error::数据目录里没有生成 setup-token"
	ls -la "$work/serve"
	exit 1
fi
echo "setup-token ✓"

docker exec "$name" /usr/local/bin/mt healthcheck
echo "mt healthcheck ✓"

echo "==> mt mcp tools/list"
printf '%s\n' \
	'{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"image-smoke","version":"0"}}}' \
	'{"jsonrpc":"2.0","method":"notifications/initialized"}' \
	'{"jsonrpc":"2.0","id":2,"method":"tools/list"}' |
	timeout 120 docker run --rm -i -v "$work/mcp:/app/data" "$image" mcp >"$work/mcp.out" 2>"$work/mcp.err" || {
	echo "::error::mt mcp 运行失败"
	cat "$work/mcp.err" "$work/mcp.out"
	exit 1
}
tools="$(jq -r 'select(.id == 2) | .result.tools | length' "$work/mcp.out")"
if [[ -z "$tools" || "$tools" -lt 1 ]]; then
	echo "::error::tools/list 没有返回工具"
	cat "$work/mcp.err" "$work/mcp.out"
	exit 1
fi
echo "tools/list: $tools 个工具 ✓"
jq -r 'select(.id == 2) | .result.tools[].name' "$work/mcp.out" | sed 's/^/  - /'

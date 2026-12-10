#!/usr/bin/env bash
# deploy/ 脚本的离线测试（CI 的 deploy-scripts job 执行，不需要 docker 和 root）：
#   - deploy-wrapper.sh 只放行本仓库镜像的 digest，其余（空、tag、别的仓库、拼接命令、换行、大写）一律拒绝；
#   - 放行时把原样的引用作为唯一参数交给 sudo -n /srv/mt/deploy.sh（用 PATH 里的假 sudo 捕获）；
#   - deploy.sh / backup.sh / restore.sh 在参数错误时以 64 退出，且不需要 root 就能判定。
set -uo pipefail

here="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

mkdir -p "$tmp/bin"
cat >"$tmp/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$FAKE_SUDO_LOG"
EOF
cat >"$tmp/bin/logger" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
chmod +x "$tmp/bin/sudo" "$tmp/bin/logger"
export FAKE_SUDO_LOG="$tmp/sudo.log"

fail=0
pass=0
check() {
	local desc="$1" want="$2" got="$3"
	if [[ "$got" == "$want" ]]; then
		pass=$((pass + 1))
	else
		fail=$((fail + 1))
		printf 'FAIL: %s：期望 %s，实际 %s\n' "$desc" "$want" "$got"
	fi
}

digest="sha256:$(printf 'a%.0s' {1..64})"
good="ghcr.io/mistquay/market-thermometer@$digest"

run_wrapper() {
	rm -f "$FAKE_SUDO_LOG"
	SSH_ORIGINAL_COMMAND="$1" PATH="$tmp/bin:$PATH" bash "$here/deploy-wrapper.sh" >/dev/null 2>&1
	echo $?
}

# 放行
check "合法 digest 退出码" 0 "$(run_wrapper "$good")"
check "合法 digest 原样传给 sudo" "$(printf '%s\n' -n /srv/mt/deploy.sh "$good")" "$(cat "$FAKE_SUDO_LOG" 2>/dev/null)"

# 拒绝
rejects=(
	""
	"ghcr.io/mistquay/market-thermometer:main"
	"ghcr.io/mistquay/market-thermometer:sha-1234567"
	"ghcr.io/mistquay/market-thermometer@sha256:abc"
	"ghcr.io/mistquay/market-thermometer@sha256:$(printf 'A%.0s' {1..64})"
	"ghcr.io/mistquay/market-thermometer@$digest "
	" ghcr.io/mistquay/market-thermometer@$digest"
	"ghcr.io/mistquay/market-thermometer@$digest; id"
	"ghcr.io/mistquay/market-thermometer@$digest && id"
	"ghcr.io/mistquay/market-thermometer@$digest"$'\n'"id"
	"ghcr.io/mistquay/market-thermometer@${digest}0"
	"ghcr.io/someone/market-thermometer@$digest"
	"ghcr.io/mistquay/market-thermometer-evil@$digest"
	"docker.io/mistquay/market-thermometer@$digest"
	"ghcrXio/mistquay/market-thermometer@$digest"
	"\$(id)"
	"/bin/sh"
	"$good $good"
)
for r in "${rejects[@]}"; do
	check "拒绝 [${r//$'\n'/\\n}]" 64 "$(run_wrapper "$r")"
	check "拒绝 [${r//$'\n'/\\n}] 未调用 sudo" "no" "$([[ -e "$FAKE_SUDO_LOG" ]] && echo yes || echo no)"
done

# 未设置 SSH_ORIGINAL_COMMAND（交互登录）也拒绝
rm -f "$FAKE_SUDO_LOG"
(unset SSH_ORIGINAL_COMMAND; PATH="$tmp/bin:$PATH" bash "$here/deploy-wrapper.sh" >/dev/null 2>&1)
check "无 SSH_ORIGINAL_COMMAND" 64 "$?"

# 各脚本参数校验
for args in "" "ghcr.io/mistquay/market-thermometer:main" "ghcr.io/mistquay/market-thermometer@sha256:abc" "$good extra"; do
	# shellcheck disable=SC2086  # 故意按空格拆分成多个参数
	bash "$here/deploy.sh" $args >/dev/null 2>&1
	check "deploy.sh 拒绝 [$args]" 64 "$?"
done
bash "$here/backup.sh" weekly >/dev/null 2>&1
check "backup.sh 拒绝未知类型" 64 "$?"
bash "$here/restore.sh" >/dev/null 2>&1
check "restore.sh 缺少参数" 64 "$?"

printf '%d passed, %d failed\n' "$pass" "$fail"
[[ $fail -eq 0 ]]

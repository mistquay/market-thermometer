#!/usr/bin/env bash
# SSH 强制命令：部署密钥在 authorized_keys 里被限定为只能执行本脚本，例如
#   command="/srv/mt/deploy-wrapper.sh",restrict,no-pty,no-port-forwarding,no-agent-forwarding,no-X11-forwarding ssh-ed25519 AAAA… mt-deploy
# 客户端传来的命令行（SSH_ORIGINAL_COMMAND）必须恰好是一个本仓库镜像的 digest 引用，其余一律拒绝；
# 通过校验后以 sudo 调用 root 所有、部署用户不可写的 /srv/mt/deploy.sh。
set -euo pipefail
export LC_ALL=C

readonly DEPLOY_SCRIPT="/srv/mt/deploy.sh"
readonly ALLOWED='^ghcr\.io/mistquay/market-thermometer@sha256:[0-9a-f]{64}$'

req="${SSH_ORIGINAL_COMMAND-}"
if [[ ! "$req" =~ $ALLOWED ]]; then
	logger -t mt-deploy "rejected deploy request" 2>/dev/null || true
	echo "deploy-wrapper: 只接受 ghcr.io/mistquay/market-thermometer@sha256:<64 位十六进制>" >&2
	exit 64
fi

logger -t mt-deploy "deploy $req" 2>/dev/null || true
exec sudo -n "$DEPLOY_SCRIPT" "$req"

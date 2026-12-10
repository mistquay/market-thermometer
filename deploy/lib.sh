# shellcheck shell=bash
# deploy.sh / backup.sh / restore.sh 共用的路径与小工具。由脚本 source，不单独执行。
# 约定：调用方先设置 MT_HOME（脚本所在目录，测试机上为 /srv/mt）。
# shellcheck disable=SC2034  # 这里定义的变量由各脚本使用

: "${MT_HOME:?MT_HOME 未设置}"

DATA_DIR="$MT_HOME/data"
BACKUP_DIR="$MT_HOME/backup"
STATE_DIR="$MT_HOME/deploy"
ENV_FILE="$MT_HOME/.env"
LOCK_FILE="$MT_HOME/.lock"
# 与 compose.yaml 的 container_name 保持一致。
CONTAINER="market-thermometer"
# 镜像以 distroless nonroot 运行，数据目录必须归属 65532。
APP_UID=65532
APP_GID=65532

log() {
	printf '%s [%s] %s\n' "$(date '+%F %T %z')" "${0##*/}" "$*" >&2
}

# die <消息> [退出码，默认 1]
die() {
	log "ERROR: $1"
	exit "${2:-1}"
}

require_root() {
	[[ ${EUID:-$(id -u)} -eq 0 ]] || die "需要 root 权限运行（sudo $0 …）"
}

# 部署、备份、恢复互斥。子脚本通过 MT_LOCK_HELD 继承父脚本已持有的锁，避免自锁。
acquire_lock() {
	if [[ ${MT_LOCK_HELD:-} == 1 ]]; then
		return 0
	fi
	exec 9>"$LOCK_FILE"
	if ! flock -w "${MT_LOCK_WAIT:-900}" 9; then
		die "等待锁 $LOCK_FILE 超时：另一个部署 / 备份 / 恢复正在运行"
	fi
	export MT_LOCK_HELD=1
}

compose() {
	docker compose --project-directory "$MT_HOME" -f "$MT_HOME/compose.yaml" --env-file "$ENV_FILE" "$@"
}

container_exists() {
	docker inspect "$CONTAINER" >/dev/null 2>&1
}

container_running() {
	[[ "$(docker inspect -f '{{.State.Running}}' "$CONTAINER" 2>/dev/null)" == "true" ]]
}

stop_container() {
	if container_running; then
		log "停止容器 $CONTAINER"
		docker stop -t 60 "$CONTAINER" >/dev/null
	fi
}

# env_get <KEY>：读取 .env 中的值（去掉首尾引号），不存在时输出空串。
env_get() {
	local v
	v="$(sed -n "s/^$1=//p" "$ENV_FILE" 2>/dev/null | tail -n 1)"
	v="${v%\"}"
	v="${v#\"}"
	v="${v%\'}"
	v="${v#\'}"
	printf '%s' "$v"
}

# env_set <KEY> <VALUE>：原子地替换 .env 中的一行，其余行保持不变。
env_set() {
	local tmp
	tmp="$(mktemp "$ENV_FILE.XXXXXX")"
	grep -v "^$1=" "$ENV_FILE" >"$tmp" 2>/dev/null || true
	printf '%s=%s\n' "$1" "$2" >>"$tmp"
	chmod 600 "$tmp"
	mv -f "$tmp" "$ENV_FILE"
}

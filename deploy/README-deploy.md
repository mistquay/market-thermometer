# 测试机自动部署（DuckDB 镜像 + docker compose）

本目录是测试机上 `/srv/mt` 的内容。合入 main 后的流程：

```
push main → image.yml（原生构建 arm64/amd64 → 冒烟 → GHCR :main、:sha-<7位>）
          → deploy.yml（workflow_run）→ SSH 部署密钥 → deploy-wrapper.sh → sudo deploy.sh <digest>
                                        部署前快照 → compose up -d → /healthz 轮询 → 失败自动回滚
```

> 本文只写通用步骤，**不要**把服务器地址、SSH 端口、密钥或 token 写进仓库。

## 文件

| 文件 | 放到 | 说明 |
|---|---|---|
| `compose.yaml` | `/srv/mt/compose.yaml` | 镜像、端口、内存都从 `.env` 读取；只绑 `127.0.0.1` |
| `env.example` | `/srv/mt/.env` | 复制后按机器填写，`root:root 600` |
| `lib.sh` | `/srv/mt/lib.sh` | 三个脚本共用的路径与函数 |
| `deploy.sh` | `/srv/mt/deploy.sh` | `deploy.sh <ghcr.io/…@sha256:…>`，部署 + 自动回滚 |
| `backup.sh` | `/srv/mt/backup.sh` | `backup.sh [daily\|predeploy]`，冷备 + zstd 压缩 |
| `restore.sh` | `/srv/mt/restore.sh` | `restore.sh <归档> [--no-start]` |
| `deploy-wrapper.sh` | `/srv/mt/deploy-wrapper.sh` | SSH 强制命令，只放行本仓库镜像的 digest |
| `systemd/mt-backup.*` | `/etc/systemd/system/` | 每日 23:30（Asia/Shanghai）备份 |

服务器上的目录结构：

```
/srv/mt/                    root:root 755
├── compose.yaml lib.sh deploy.sh backup.sh restore.sh deploy-wrapper.sh   root:root 755（部署用户不可写）
├── .env                    root:root 600
├── data/                   65532:65532 750（挂载到容器 /app/data）
├── backup/                 root:root 700（daily-*.tar.zst、predeploy-*.tar.zst）
└── deploy/                 current、previous、history.log
```

## 一、服务器初始化（一次性，用有 sudo 的管理账号执行）

1. **准备软件**：需要 docker（含 compose 插件）、curl、`sqlite3`、`zstd`。

   ```bash
   sudo apt-get update && sudo apt-get install -y sqlite3 zstd
   ```

2. **选端口和内存**：

   ```bash
   sudo ss -ltnp          # 选一个没被占用的端口，只绑 127.0.0.1
   free -h                # 按“可用内存”给 MT_MEM_LIMIT，给机器上其他服务留足余量
   ```

3. **放置文件**（在仓库根目录把 `deploy/` 拷到服务器，例如 `scp -r deploy <管理账号>@<服务器>:/tmp/mt-deploy`）：

   ```bash
   sudo install -d -m 755 -o root -g root /srv/mt /srv/mt/deploy
   sudo install -d -m 700 -o root -g root /srv/mt/backup
   sudo install -d -m 750 -o 65532 -g 65532 /srv/mt/data
   cd /tmp/mt-deploy
   sudo install -m 644 -o root -g root compose.yaml lib.sh /srv/mt/
   sudo install -m 755 -o root -g root deploy.sh backup.sh restore.sh deploy-wrapper.sh /srv/mt/
   sudo install -m 600 -o root -g root env.example /srv/mt/.env
   sudoedit /srv/mt/.env   # 填 MT_HOST_PORT、MT_MEM_LIMIT
   ```

4. **每日备份**（服务器时区一般是 UTC，timer 里显式写了 `Asia/Shanghai`）：

   ```bash
   sudo install -m 644 systemd/mt-backup.service systemd/mt-backup.timer /etc/systemd/system/
   sudo systemctl daemon-reload && sudo systemctl enable --now mt-backup.timer
   systemctl list-timers mt-backup.timer
   ```

5. **部署用户与受限密钥**：

   ```bash
   sudo useradd --create-home --shell /bin/bash mtdeploy     # 不设密码，只允许密钥登录
   # 只允许以 root 执行 deploy.sh 这一个脚本（deploy.sh 自己再校验参数）
   echo 'mtdeploy ALL=(root) NOPASSWD: /srv/mt/deploy.sh' | sudo tee /etc/sudoers.d/mtdeploy
   sudo chmod 440 /etc/sudoers.d/mtdeploy && sudo visudo -cf /etc/sudoers.d/mtdeploy
   ```

   在**自己电脑的临时目录**生成专用密钥（不要复用个人密钥）：

   ```bash
   ssh-keygen -t ed25519 -N '' -C mt-deploy@github-actions -f ./mt_deploy_key
   ```

   把公钥加到服务器 `/home/mtdeploy/.ssh/authorized_keys`（目录 700、文件 600、属主 mtdeploy），整行写成：

   ```
   command="/srv/mt/deploy-wrapper.sh",restrict,no-pty,no-port-forwarding,no-agent-forwarding,no-X11-forwarding ssh-ed25519 AAAA… mt-deploy@github-actions
   ```

   `mtdeploy` **不加入 docker 组**：它唯一能做的事就是经 wrapper 以 sudo 调用 `deploy.sh <digest>`。

6. **GitHub Secrets**（仓库 Settings → Secrets and variables → Actions，或 `gh secret set <名字> < 文件`，不要用 `--body` 把值留在 shell 历史里）：

   | Secret | 内容 |
   |---|---|
   | `DEPLOY_SSH_KEY` | 上一步生成的私钥全文 |
   | `DEPLOY_HOST` | 服务器地址 |
   | `DEPLOY_PORT` | SSH 端口 |
   | `DEPLOY_USER` | `mtdeploy` |
   | `DEPLOY_KNOWN_HOSTS` | `ssh-keyscan -p <端口> <服务器>` 的输出，先和自己 `~/.ssh/known_hosts` 里的指纹核对 |

   写完 secret 后删除本地私钥文件。

7. **GHCR**：镜像包是公开的，服务器不用登录。若改成私有，在服务器上用只有 `read:packages` 权限的 token 执行 `sudo docker login ghcr.io`（root 的 docker 凭据，token 不进仓库）。

## 二、部署

- **自动**：合入 main → image.yml 成功 → deploy.yml 部署该次构建的 manifest digest。
- **手动（GitHub）**：Actions → *Deploy (test server)* → Run workflow，填 `sha256:<digest>`（从 image.yml 的运行摘要复制）。
- **手动（服务器）**：

  ```bash
  sudo /srv/mt/deploy.sh ghcr.io/<owner>/market-thermometer@sha256:<digest>
  cat /srv/mt/deploy/history.log
  ```

健康检查失败时，`deploy.sh` 只在输出（也就是公开的 Actions 日志）里打印容器状态和日志文件路径，完整容器日志保存在服务器 `/srv/mt/deploy/logs/failed-<时间>-<digest 前 12 位>.log`（root 600，保留最近 20 份）。

`deploy.sh` 的退出码：`0` 成功；`1` 失败，已回到原版本（首次部署失败则服务停止）；`2` 回滚时旧版本也起不来，已恢复部署前快照（或仍未恢复），**需要人工检查**；`64` 参数错误。

健康检查默认等 180 秒，手动执行时可用 `sudo MT_HEALTH_TIMEOUT=300 /srv/mt/deploy.sh …` 调整。

## 三、访问与首次初始化

端口只绑在服务器回环地址，从自己电脑用 SSH 隧道访问（用自己的管理账号，不是 mtdeploy）：

```bash
ssh -N -L 8080:127.0.0.1:<MT_HOST_PORT> <管理账号>@<服务器> -p <SSH端口>
# 浏览器打开 http://127.0.0.1:8080
```

首次打开要设置管理员口令，需要一次性初始化令牌：

```bash
sudo cat /srv/mt/data/setup-token
```

口令设置成功后文件自动删除、令牌失效。设置口令之前，部署和每晚备份重启容器都会沿用同一个令牌，不用每次重新读取；要作废它，停容器后删掉该文件再启动即可换新令牌。

## 四、备份与恢复

- `backup.sh daily`：每天 23:30（北京时间）由 `mt-backup.timer` 执行，保留 14 天。
- `backup.sh predeploy`：`deploy.sh` 每次切换前自动执行，保留最近 5 份。
- DuckDB 文件在进程打开时不能直接复制，所以备份是**冷备**：容器先停，复制到暂存目录后立刻重启（停机只有复制耗时），再在容器外检查 `mt.db` 完整性、压缩。
- **备份里有 AI 密钥、Webhook、管理员口令哈希**，归档权限 600；拷到异地前先加密（`age`、`rclone crypt` 等）。

恢复：

```bash
ls -lt /srv/mt/backup/
sudo /srv/mt/restore.sh /srv/mt/backup/daily-YYYYmmdd-HHMMSS.tar.zst
curl -fsS http://127.0.0.1:<MT_HOST_PORT>/healthz
```

原数据目录会保留为 `/srv/mt/data.replaced-<时间>`，确认无误后手动删除。

## 五、排查

```bash
sudo docker compose --project-directory /srv/mt logs --tail 200 mt
cat /srv/mt/deploy/current /srv/mt/deploy/previous
sudo ls -lt /srv/mt/deploy/logs/                # 部署失败时保存的容器日志
journalctl -t mt-deploy --since today          # wrapper 收到的请求
journalctl -u mt-backup.service --since today  # 每日备份
```

- 只清理本项目的旧镜像（`deploy.sh` 保留 current 和 previous），不要在共享服务器上执行 `docker system prune` / `docker image prune -a`。
- DuckDB 镜像写出的 `market.duckdb` / `tick.duckdb` 与 CGO=0 镜像（`:nightly`、`:latest`）互不兼容，不要把同一个数据目录交给两种镜像。

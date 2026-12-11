# 部署说明

> 推荐方式是 **Docker Compose**（第 1 节）。老的“二进制 + systemd”方式保留为备选（第 7 节）。
>
> 部署产物的存储是三个文件：`mt.db`（SQLite 主库）、`market.duckdb`（分析库）、`tick.duckdb`（高频盘口库），都在数据目录下。
> 发布的二进制和 `:latest` / `:vX.Y.Z` / `:nightly` 镜像都是 `CGO_ENABLED=0` 构建，分析库走纯 Go SQLite 回退（启动日志显示 `分析引擎: sqlite-fallback`），
> 部分分析功能在此模式下不可用，能力差异见 [README](../README.md#分析引擎与发布产物)。需要 DuckDB 引擎时用 `:main` / `:sha-<7位>` 镜像（`Dockerfile.duckdb`，`CGO_ENABLED=1`，见第 6.1 节），或用 `CGO_ENABLED=1` 从源码构建。

> ⚠️ **首次初始化管理员口令前，不要把端口暴露到公网。** 新实例在设置口令之前，谁先访问谁就能设置口令。

## 1. Docker Compose（推荐）

仓库根目录的 `docker-compose.yml` 是完整示例：

- 镜像：`ghcr.io/<owner>/market-thermometer:latest`（`<owner>` 换成 GitHub 用户名，全部小写；开发版可用 `:nightly`）。
- 端口：`"127.0.0.1:8080:8080"`，**只绑定宿主机回环地址**。容器内仍监听 `0.0.0.0:8080`（`MT_LISTEN`），否则端口映射无法转发。
- 数据：`./data` 挂载到 `/app/data`。镜像以 distroless nonroot（UID/GID `65532`）运行，宿主机目录无写权限时执行 `chown -R 65532:65532 ./data`。
- 首次启动不需要 `config.yaml`，全部配置在 Web 设置页里完成并保存在 `mt.db`。

```bash
mkdir -p data && sudo chown -R 65532:65532 data
docker compose up -d
docker compose logs -f mt        # 确认“分析引擎: …”和监听地址
```

**初始化口令**：端口只绑在服务器本机，从自己电脑上通过 SSH 隧道或 Tailscale 等内网通道访问：

```bash
ssh -L 8080:127.0.0.1:8080 <user>@<server>
# 然后在本机浏览器打开 http://127.0.0.1:8080 设置管理员口令
```

**初始化令牌（setup token）**：尚未设置口令时，`mt serve` 启动时在数据目录生成一次性令牌文件 `setup-token`（权限 0600），日志只提示文件路径，不打印令牌本身。Docker 部署时在宿主机直接读挂载卷里的文件：`sudo cat data/setup-token`，把内容填进初始化页面。设置成功后文件自动删除、令牌失效。口令设置前重启会沿用已有令牌（文件必须是普通文件、权限不对组和其他用户开放、内容格式正确，否则重新生成）；想作废令牌时，停服务后删除该文件再启动。只有本机回环直连（未经反向代理、未开 `-trust-proxy`）的请求可以免令牌，`mt serve -setup-loopback=false` 可关闭这项放行。Docker 的端口映射到容器内时来源不是回环，因此始终需要令牌。

口令设置完成后，再按第 2 节配置反代，对外提供 HTTPS。

常用参数（写在 compose 的 `command` 里，例如 `command: ["serve", "-trust-proxy", "-log", "/app/data/serve.log"]`）：

- `-trust-proxy`（或环境变量 `MT_TRUST_PROXY=true`）：登录限速按访客 IP 计数，必须在反代之后才开。只有来源属于 `-trusted-proxies` 的请求，才按 `Cf-Connecting-IP` → `X-Real-IP` 的顺序取访客 IP，并采信 `X-Forwarded-Proto`；`X-Forwarded-For` 一律不采信。反代要设置 `X-Real-IP`（见第 2 节）或是 Cloudflare Tunnel（见第 2.1 节）。直接暴露端口时不要开，否则客户端可以伪造 IP 绕过限速。
- `-trusted-proxies`（或环境变量 `MT_TRUSTED_PROXIES`）：可信反代的来源网段，逗号分隔的 CIDR 或 IP，默认 `127.0.0.1/32,::1/128`（只认同机直接监听回环的反代）。Docker 端口映射进容器的请求来源是 docker 网关，需要填该网络的网段，见第 2.1 节。命令行参数优先于环境变量，环境变量为空视为未设置。
- `-schedule=false`：关闭内置的每日任务（交易日 17:30 同步，不完整时每 30 分钟重试，22:00 截止，完成后推送）。只有在别处负责同步时才关。
- `-news=auto|on|off`：新闻采集默认跟随 `-schedule`。副本或开发服务使用 `-schedule=false -news=on` 才会轮询新闻源，`-news=off` 强制关闭新闻请求。
- `-log <path>`：日志写入文件（按 20MB 轮转，保留 5 份），为空时输出到容器标准错误。
- `MT_ALLOWED_HOSTS`：反代域名，逗号分隔。IP 字面量与 `localhost` 自动允许；域名必须加入，否则同源校验会拒绝请求。

## 2. Caddy 反代（自动 HTTPS）

Caddy 装在宿主机上，反代到回环地址：

```caddy
mt.example.com {
	encode gzip
	reverse_proxy 127.0.0.1:8080 {
		header_up X-Real-IP {remote_host}
		header_up -Cf-Connecting-IP
	}
}
```

- `header_up -Cf-Connecting-IP` 删掉客户端自带的同名头：程序在可信代理下优先采信它，不经 Cloudflare 的反代不删就能被客户端伪造。Nginx 对应写 `proxy_set_header Cf-Connecting-IP "";` 与 `proxy_set_header X-Real-IP $remote_addr;`。
- 必须把域名加入允许的 Host：compose 中设置 `MT_ALLOWED_HOSTS: mt.example.com`，并在 `command` 里加 `-trust-proxy`；二进制方式用 `-allowed-hosts mt.example.com -trust-proxy`（见第 7.3 节）。
- 大陆服务器的域名需要 ICP 备案，80 / 443 端口才能正常访问。
- 安全组只开放 22、80、443，不要开放 8080。
- Caddy 默认透传 `Host`，程序的同源校验（写接口检查 `Origin` 与 `Host` 一致）不需要额外配置。
- 只在内网使用时，也可以不配反代，直接通过 Tailscale 等通道访问 `127.0.0.1:8080` 所在主机。

### 2.1 经 Cloudflare Tunnel 暴露

`cloudflared` 跑在宿主机、转发到回环端口时，程序看到的来源都是 docker 网关，不配置的话所有公网访客共用一个登录限速桶，别人输错口令会把管理员一起锁住。步骤（测试机的完整版本见 `deploy/README-deploy.md` 第七节）：

1. 先经 SSH 隧道或本机设好管理员口令，再开隧道。
2. cloudflared ingress 的 `service` 指向 `http://127.0.0.1:<宿主机端口>`，不要改写 Host（不设 `httpHostHeader`）。
3. `MT_ALLOWED_HOSTS=<你的域名>`。
4. 查出容器所在 docker 网络的网段：`docker network ls` 找到网络名，再 `docker network inspect <网络名> --format '{{range .IPAM.Config}}{{.Subnet}} gw={{.Gateway}}{{"\n"}}{{end}}'`。
5. compose 环境变量设 `MT_TRUST_PROXY=true`、`MT_TRUSTED_PROXIES=<该网段或网关 IP>`（`deploy/compose.yaml` 已从 `.env` 透传这两项，留空时行为不变），重建容器生效。
6. 建议在 Cloudflare Zero Trust 给该域名加 Access 应用，只放行自己；若同一域名给远程 MCP 用，`/api/mcp` 需要 Service Token 或单独的放行策略。

Cloudflare 边缘会覆盖 `Cf-Connecting-IP`，所以经隧道到达的值可信；宿主机上能直接连该端口的进程则可以伪造，只在可信的机器上这样配置。网段填错或网络重建后变化时，只是退回到共用一个桶，不会放宽安全性。

### 2.2 首页与静态分块的缓存（v4 P1）

- `assets/` 下的分块文件名带内容哈希，返回 `Cache-Control: public, max-age=31536000, immutable`，Cloudflare 默认按扩展名缓存。
- 首页 `index.html` 返回 `Cache-Control: public, max-age=0, must-revalidate` 与内容哈希 `ETag`：浏览器每次带 `If-None-Match` 再校验，未变时 304。另带 `Cloudflare-CDN-Cache-Control: public, max-age=0, stale-while-revalidate=60`，只对 Cloudflare 生效。Cloudflare 默认不缓存 HTML，想让边缘先回首页、后台再校验，要为该域名的 `/`（URI 路径等于 `/`）加一条 Cache Rule：Eligible for cache，Edge TTL 选“Use cache-control header if present”。不加这条规则也能正常使用，只是首页每次回源（有 304 时很小）。
- 首页里没有任何个人数据（登录状态、配置都由 `/api/*` 取，`/api/*` 一律 `no-store`），可以被边缘共享缓存。
- 部署切换时边缘可能在 60 秒内仍回旧首页，而新二进制里已经没有旧分块：缺失的 `assets/*` 返回 404（不再回落为首页 HTML），前端 boot 脚本捕获分块加载失败后带 `?r=` 参数整页刷新一次（换一个边缘缓存键），拿到新首页后去掉这个参数；30 秒内只自动刷新一次，不会循环。

## 3. 数据备份

数据目录下有三个库：

| 文件 | 内容 | 备份方式 |
|---|---|---|
| `mt.db`（SQLite WAL） | 配置、AI 密钥、推送渠道、策略、模拟盘、新闻、会话等 | 在线 `sqlite3 .backup` |
| `market.duckdb` | 全市场日线、估值、财报分红、加密 K 线、因子截面 | CGO=0 镜像下实际是 SQLite 文件，可同样 `.backup`；DuckDB 构建下进程打开期间不能直接复制，需先停服务 |
| `tick.duckdb` | Polymarket 高频盘口与现货快照 | 同上 |

**不要直接 `cp` 正在使用的数据库文件**（可能拷到不一致的状态）。镜像是 distroless，容器里没有 shell，备份在宿主机上执行：

```bash
sudo apt install sqlite3
cd /srv/mt   # compose 所在目录，按实际调整
mkdir -p backup
for f in mt market tick; do
  src=data/$f.db; [ "$f" != mt ] && src=data/$f.duckdb
  sudo sqlite3 "$src" ".backup 'backup/$f-$(date +%F).db'"   # 数据目录属于 65532，需要 sudo
done
```

- 每天 23:30 备份（在 22:00 调度截止之后），保留 14 天，异地保存前用 `zstd -T0` 压缩。
- **备份文件含敏感数据**：`mt.db` 中有 AI 密钥、推送渠道的 Webhook 与 Secret、管理员口令哈希。异地备份必须先加密（例如 `age` 或 `rclone crypt`）。
- Web 设置页的「备份个人配置与笔记」需要再次输入管理员口令，默认剔除 AI 密钥、推送渠道、登录会话、代理凭据与插件配置中的密钥字段；勾选「包含密钥」并二次确认后才导出完整库。
- 恢复：`docker compose stop`，用备份文件替换对应库，删除旧的 `*-wal`、`*-shm`，再 `docker compose start`。
- 升级前先备份一次：启动时会自动执行表结构迁移，只换回旧镜像不一定能回滚成功。
- 两种引擎的数据文件互不兼容：从 CGO=0 镜像换成 DuckDB 构建（或反过来）前，必须先备份并转换数据，不能直接复用同一个数据目录。

## 4. 首次启动自动初始化（V3）

空库启动（`-schedule=true`，默认）后不需要点任何同步按钮：服务发现核心指标历史为空或不全，就自动分七个阶段补齐数据，每完成一个阶段解锁对应功能，首页显示进度。

| 阶段 | 内容 | 解锁 |
|---|---|---|
| 1 核心指标 | 7 项指标完整历史（不套极速同步的预算） | 温度、估值、仓位建议 |
| 2 证券清单与名称 | 通达信三市场清单 | 证券名称、搜索 |
| 3 自选、持仓与核心 ETF | 这些标的的日线 | 看盘、我的今天 |
| 4 全市场日线 | 按 5 分钟分片回填，并发不超过 4，可暂停、可续传 | 选股、市场广度、因子 |
| 5 个股估值 | 通达信股本与专业财务数据按本地日线推算市值、PE(TTM)、PB，同时写入 2013 年以来的财报历史（见 [valuation.md](valuation.md)） | 选股市值与估值、财务因子、预设回测 |
| 6 财报与分红（东财） | 重点股票（市值前 300 只与自选、持仓）最近几期财报与确认的现金分红 | 财报类预设的最近几期 |
| 7 广度与因子快照 | 覆盖率 ≥95% 后计算广度、重算温度、生成因子排名 | 温度第四维、选股方案 |

- 状态落在 `mt.db`，重启后接着做；阶段失败按 1/5/15/30/60 分钟退避重试（全市场阶段只数连续无进展的失败），不挡住后面的阶段。
- 接口：`GET /api/init` 查看进度，`POST /api/init/start|pause|resume` 开始、暂停、继续。`-schedule=false` 时不自动开始，只响应手动开始（首页与新手向导会给出“开始初始化”按钮）。
- 初始化进行中，调度器不再启动整段的全市场同步（交给初始化分片），每日同步到点时分片让路。
- 升级：已完成初始化的实例换到加了新阶段的版本后，启动时只补做新阶段（不重跑已完成的），不需要手动触发。
- 内存：DuckDB 默认按本机内存的 80% 设上限，看不到容器限制；有 cgroup 内存限制时自动设为限制的 45%（超出时落盘），
  也可以用环境变量 `MT_DUCKDB_MEMORY_LIMIT`（如 `2GB`）指定。4GB 的容器实测：全市场因子研究峰值约 1.7GB。
- 实测（2026-12-10，境外测试机）：核心指标 1–2 分钟；全市场日线 3.5–5 秒/只，7,800 只约 7–10 小时（瓶颈是通达信往返延迟，不是 CPU 或内存；容器约 1GB 内存）。境内服务器的通达信延迟低得多（见下一节的 9 分钟实测）。
- 中证官网对部分出口 IP 会整段 403（WAF）。长历史按 2 年一段、同一时刻只发一个请求，已拿到的分段先落库、下次续拉；全市场成交额另有东财中证全指日 K 作备用源。沪深300 PE 目前没有可用的免费日频历史备用源，中证官网不可达时首页显示“缺沪深300 市盈率 → 补齐”，不给仓位建议。

## 5. 服务器上的个股数据源（2026-11-26 改为通达信）

服务器上没有 stockdb，个股和场内基金用通达信行情插件 `tdx`。它是纯 Go 实现，免注册，首次启动可以自己回填。内置默认配置的 `stocks.sources` 已是 `[tdx, stockdb, tencent]`（按顺序回退），一般不用改。需要调整时，用 `mt config show` 查看当前配置，用 `mt config import -file <yaml>` 导入 YAML（字段同 `config.example.yaml`），例如：

```yaml
stocks:
  sources: [tdx, tencent]
  fund_sources: [tdx]
  skip_funds: false
  options:
    tdx: {connections: 4}
```

- 实测（2026-11-26）：全量同步 7,820 只股票和场内基金用时约 9 分钟，没有被断开；与 stockdb 重叠的日线收盘价和除权乘数一致。
- 服务器上**没有已退市股票的历史**，也没有 PE / PB（tdx 能提供扩展字段中的开高低收，但不含估值）。要让市场广度不带幸存者偏差，第一次部署时从本机拷一份库上去，之后只做增量。注意本机库与服务器的引擎必须一致（见第 3 节）。
- 通达信协议是逆向得来的，数据没有使用授权，服务器地址也可能变化。自用没问题；对外商用应换成有授权的付费源。
- `http_proxy` 只给 Telegram 用，大陆服务器直连不了 `api.telegram.org`。可以填海外 HTTP 代理，或者不用 Telegram 渠道。A 股数据源一律直连。

## 6. 升级

```bash
docker compose pull && docker compose up -d
```

启动时会自动迁移表结构，并按生效参数重算得分。升级前先备份（第 3 节）。生产环境建议在 compose 里固定镜像 digest（或版本标签），而不是 `:latest`，便于回滚。

## 7. GitHub Actions 多架构构建发布

项目内置分阶段 CI/CD 流水线（`.github/workflows/build-release.yml`）与多架构容器封装（`Dockerfile.runtime` + 完整多阶段 `Dockerfile` + `docker-compose.yml`）：

1. **四阶段流水线**
   - `Stage 1 · build-web`：Node 24 + pnpm 构建前端，上传 `internal/webui/dist` 产物。
   - `Stage 2 · build-binaries`：下载前端产物并嵌入 Go，执行 `gofmt` / `go vet` / `go test`，以 `CGO_ENABLED=0` 交叉编译 `linux/amd64`、`linux/arm64`、`windows/amd64`、`darwin/arm64` 单文件二进制并生成 `SHA256SUMS.txt`。
   - `Stage 3 · build-docker`：直接复用 Stage 2 产出的 `linux/amd64` 与 `linux/arm64` 二进制，通过 `Dockerfile.runtime` 封装推送 `linux/amd64,linux/arm64` 多架构镜像至 GHCR（`ghcr.io/<owner>/<repo>`）。
   - `Stage 4 · release`：将 Stage 2 的独立二进制包与校验和发布到 GitHub Release。

2. **版本触发规则**
   - **默认推送 `master` / `main`**：仅打 `nightly` 滚动版本（Docker 标签 `:nightly`；GitHub Release 滚动覆盖 `nightly` Pre-release）。
   - **手动运行 Action（`workflow_dispatch`）**：
     - `version` 留空：基于仓库最新正式 SemVer tag（`vX.Y.Z`）按 `bump`（`patch` / `minor` / `major`，无历史 tag 时默认 `v0.1.0`）自动递增，自动打 tag、发正式 Release 并推送 `:vX.Y.Z`、`:X.Y.Z`、`:X.Y`、`:latest` 镜像；
     - `version` 填写指定版本号（如 `v1.2.0` 或 `1.2.0`）：校验格式与去重后直接按指定版本发布。

3. **镜像说明**
   - 基于 `gcr.io/distroless/static-debian12:nonroot`（无 shell、自带 CA 证书、Go 二进制内嵌 `time/tzdata` 与 `mt healthcheck`），内置 `MT_DB=/app/data/mt.db`、`MT_LISTEN=0.0.0.0:8080`、`TZ=Asia/Shanghai`，以非 root 用户（UID/GID `65532`）运行。
   - 因为是 `CGO_ENABLED=0` 静态二进制，分析库走 SQLite 回退。

### 6.1 DuckDB 镜像与测试机自动部署

| Workflow | 触发 | 作用 |
|---|---|---|
| `image.yml`（*Image (DuckDB)*） | push main、PR、手动 | 用 `Dockerfile.duckdb` 在 `ubuntu-24.04-arm` / `ubuntu-latest` 上原生构建 `CGO_ENABLED=1` 镜像（运行时 `distroless/cc-debian12:nonroot`），每个架构先冒烟（`/healthz`、启动日志 `分析引擎: duckdb`、`setup-token`、`mt healthcheck`、`mt mcp` 的 `tools/list`），通过后才推送。main 推 `:main` 和 `:sha-<7位>`，同仓库 PR 推 `:pr-<编号>`，fork PR 只构建不推送 |
| `deploy.yml`（*Deploy (test server)*） | `image.yml` 在 main push 上成功后（`workflow_run`）；手动指定 digest | 按 `image.yml` 产出的 manifest digest（不按标签）SSH 到测试机执行 `deploy.sh` |
| `preview.yml`（*Preview (test server)*） | 同仓库 PR 打上 / 去掉 `preview` 标签、关闭 PR | 打标签时部署该 PR 头提交的镜像为 `mt-pr-<编号>`，去标签或关闭时销毁；之后的 push 由 `image.yml` 的 preview job 更新 |

- 部署脚本、compose 文件、服务器初始化和恢复步骤见 [`deploy/README-deploy.md`](../deploy/README-deploy.md)。`deploy.sh` 部署前先冷备，`/healthz` 180 秒内不通就切回上一个 digest，旧版本也起不来时恢复部署前快照。
- 部署密钥在服务器上被 `authorized_keys` 的强制命令限定为只能执行 `deploy-wrapper.sh`，wrapper 只接受 `deploy <ref>`、`preview-up <PR> <ref>`、`preview-down <PR>` 三种严格格式，`<ref>` 必须是 `ghcr.io/<owner>/market-thermometer@sha256:<64 位十六进制>`。
- `deploy.sh` 部署成功后会从新镜像的 `/app/deploy` 校验并原子替换服务器上的脚本与 compose 文件（失败只告警，不影响部署），服务器脚本不用再手动更新。
- PR 预览：同仓库 PR 打上 `preview` 标签后，`preview.yml` / `image.yml` 在测试机上部署 `mt-pr-<编号>`（127.0.0.1 独立端口、空库、`-schedule=false -news=off`、最多 2 个），去掉标签或关闭 PR 时销毁。
- 需要在仓库 **Settings → Secrets and variables → Actions** 配置的 Secrets（只列名字）：`DEPLOY_SSH_KEY`、`DEPLOY_HOST`、`DEPLOY_PORT`、`DEPLOY_USER`、`DEPLOY_KNOWN_HOSTS`。没有 Variables，也不使用 Environment 审批（无人值守部署）。
- `:sha-<7位>` 和 `:main` 只属于 DuckDB 镜像；nightly 只推 `:nightly`。DuckDB 镜像的数据文件与 CGO=0 镜像互不兼容（见第 3 节）。

## 8. 备选：二进制 + systemd

不使用 Docker 时，可以直接运行单个二进制。

### 7.1 获取二进制

从 GitHub Release 下载（`CGO_ENABLED=0`，SQLite 回退引擎），或从源码构建：

```bash
pnpm --dir web install && pnpm --dir web build     # 前端产物输出到 internal/webui/dist，嵌入二进制
# 纯 Go（SQLite 回退），可以交叉编译：
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o mt ./cmd/mt
# DuckDB 引擎：需要目标平台的 C 编译器，建议在目标架构上原生构建：
CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o mt ./cmd/mt
```

PowerShell 下设置环境变量：`$env:CGO_ENABLED='0'; $env:GOOS='linux'; $env:GOARCH='amd64'; go build ...`，构建完记得 `Remove-Item Env:CGO_ENABLED, Env:GOOS, Env:GOARCH`。

### 7.2 目录与用户

```
/opt/mt/
├── mt                      # 二进制
└── data/                   # mt.db、market.duckdb、tick.duckdb（及 WAL 文件）、日志
```

```bash
sudo useradd --system --home /opt/mt --shell /usr/sbin/nologin mt
sudo mkdir -p /opt/mt/data && sudo chown -R mt:mt /opt/mt
```

不需要 `config.yaml`：全部配置保存在 `mt.db`，首次访问 Web 时设置管理员口令。旧版 `config.yaml` 可以通过 `mt serve -c config.yaml` 在库内尚无配置时一次性导入。

### 7.3 systemd

`/etc/systemd/system/mt.service`：

```ini
[Unit]
Description=market thermometer
After=network-online.target
Wants=network-online.target

[Service]
User=mt
Group=mt
WorkingDirectory=/opt/mt
ExecStart=/opt/mt/mt serve -db /opt/mt/data/mt.db -listen 127.0.0.1:8080 -trust-proxy -allowed-hosts mt.example.com
Restart=on-failure
RestartSec=5
# 加固
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/opt/mt/data
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload && sudo systemctl enable --now mt
journalctl -u mt -f        # 调度、推送的日志都在这里（“调度：…”开头）
```

- 监听 `127.0.0.1:8080`，由第 2 节的 Caddy 对外提供 HTTPS。初始化口令同样通过 SSH 隧道完成（见第 1 节）。
- 参数说明见第 1 节；`-trust-proxy` 只在反代之后开启。
- 首次部署可以先在本机跑完回填，再把数据目录拷上去（见第 3、4 节），不用在服务器上从零回填。

### 7.4 备份与升级

- 备份同第 3 节，把路径换成 `/opt/mt/data`，用 `sudo -u mt sqlite3 ...` 执行；可以写成 `/etc/cron.d/mt-backup` 每天 23:30 运行。恢复时用 `systemctl stop mt` / `start mt`。
- 升级：

```bash
scp mt server:/tmp/mt.new
ssh server 'sudo install -o mt -g mt -m 755 /tmp/mt.new /opt/mt/mt && sudo systemctl restart mt'
```

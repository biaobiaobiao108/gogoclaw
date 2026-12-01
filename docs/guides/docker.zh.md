# Docker 部署

> 返回 [README](../../README.md)

GoGoClaw 生产环境只使用容器镜像。原生二进制和源码构建仅用于开发与测试。本文覆盖 Compose、NAS 直接运行镜像、首次配置、更新备份和实际部署中容易踩到的坑。

## 镜像与端口

发布镜像：

```text
ghcr.io/biaobiaobiao108/gogoclaw:latest
```

支持 Linux `amd64` 和 `arm64`。镜像同时包含：

- `gogoclaw`：CLI 与 gateway
- `gogoclaw-launcher`：Web 控制台，并负责启动和管理 gateway

Compose 示例默认使用 `latest`，便于快速体验。生产部署建议将 `GOGOCLAW_IMAGE` 固定到明确的发布标签；需要严格复现时固定到镜像摘要（digest）。在项目根目录的 `.env` 中设置，例如：

```dotenv
GOGOCLAW_IMAGE=ghcr.io/biaobiaobiao108/gogoclaw:vX.Y.Z
```

升级时先备份 `/data`，再有意更新这个版本并重新创建容器。记录使用的镜像引用，方便回滚到同一构建。

端口：

| 端口 | 用途 |
|---|---|
| `18800` | Web 控制台 |
| `18790` | gateway 健康检查和频道服务 |

Telegram、微信、Discord、飞书和 QQ 都是主动连接外部平台，常规部署只需发布 `18800`。

## 环境要求

- Docker Engine
- Docker Compose v2，可选
- 64 位 Linux：`amd64` 或 `arm64`
- `/data` 持久化存储
- 访问模型 API 和目标平台的网络；受限网络需要代理
- 暴露到不可信网络时使用 TLS 反向代理

## Docker Compose

```bash
git clone https://github.com/biaobiaobiao108/gogoclaw.git
cd gogoclaw

docker compose -f docker/docker-compose.yml --profile launcher pull
docker compose -f docker/docker-compose.yml --profile launcher up -d
```

默认地址为 `http://127.0.0.1:18800`。在 NAS 上需要从其他设备访问时：

```bash
GOGOCLAW_LAUNCHER_BIND=0.0.0.0 \
  docker compose -f docker/docker-compose.yml --profile launcher up -d
```

Compose 使用命名卷 `gogoclaw-data`，推荐作为首次部署方式。

## 同一数据目录只运行一个实例

Launcher 会启动并管理自己的 gateway。对同一个数据卷，只选择 `launcher` 或独立的 `gateway` profile，不要同时启动两者。`agent` profile 用于一次性任务；如果它使用同一数据卷，也不能与上述服务同时运行。

Launcher 与 gateway 会在同一个 home 中持有各自的操作系统级锁。Launcher 在整个生命周期内持有 `.gogoclaw.launcher.lock`，由它管理的 gateway 持有 `.gogoclaw.instance.lock`。两把锁可以同时存在，因此推荐的 Launcher 加 gateway 部署属于正常状态。第二个 Launcher 使用同一 home 时会在管理 gateway 之前退出。已经有进程持有 runtime 锁时，再启动共用 home 的独立 gateway 或 CLI Agent，会立即报“另一个 GoGoClaw runtime 正在使用此数据目录”并退出。若先启动了独立 gateway 或 Agent，再启动 Launcher，Launcher 仍可使用，但它管理的 gateway 会在锁释放前启动失败。进程退出或崩溃时系统会自动释放对应锁；锁文件可能保留，请勿在对应进程运行期间删除。

`GOGOCLAW_HOME` 为 Launcher、gateway 和 CLI 指定共同的 GoGoClaw home。`GOGOCLAW_CONFIG` 只更换配置文件路径，不会更换锁使用的 home。workspace 路径不会单独加锁。如果不同安装使用不同 home，却把 `agents.defaults.workspace` 指向同一个外部目录，home 锁无法检测这种共享；请避免同时运行这些安装。

## NAS 直接运行镜像

### 1. 创建数据目录

镜像内的运行用户是 UID/GID `10001`。bind mount 目录也必须归该身份所有：

```bash
sudo mkdir -p /vol1/1000/docker/gogoclaw
sudo chown -R 10001:10001 /vol1/1000/docker/gogoclaw
sudo chmod 750 /vol1/1000/docker/gogoclaw
```

### 2. 启动容器

```bash
sudo docker run -d \
  --name gogoclaw \
  --restart unless-stopped \
  --user 10001:10001 \
  --read-only \
  --cap-drop ALL \
  --security-opt no-new-privileges:true \
  --tmpfs /tmp:rw,nosuid,nodev,noexec,size=256m \
  -e TZ=Asia/Shanghai \
  -e GOGOCLAW_GATEWAY_HOST=0.0.0.0 \
  -p 18800:18800 \
  -v /vol1/1000/docker/gogoclaw:/data \
  --health-cmd 'curl -fsS http://127.0.0.1:18800/api/auth/status >/dev/null || exit 1' \
  --health-interval 30s \
  --health-timeout 3s \
  --health-retries 3 \
  ghcr.io/biaobiaobiao108/gogoclaw:latest \
  gogoclaw-launcher -public -no-browser
```

打开 `http://<NAS IP>:18800`。

### 3. 首次配置

1. 创建控制台密码。空 `/data` 不存在默认密码；复用旧 `/data` 时使用旧密码。
2. 添加至少一个模型并设为默认模型。
3. 配置频道。
4. 检查 gateway 和频道状态。
5. 从 Web 或聊天平台发送测试消息。

launcher 会自动管理 gateway。不要同时用同一个 `/data` 启动独立的 `gogoclaw-gateway` 容器。

## 凭据与加密口令

敏感字段最终写入 `/data/.gogoclaw/.security.yml`。如果启用凭据加密，需要提供 `GOGOCLAW_KEY_PASSPHRASE`：

```bash
-e GOGOCLAW_KEY_PASSPHRASE='your-strong-passphrase'
```

口令不要写进镜像、仓库或公开的 Compose 文件。启用后必须妥善备份该口令；丢失后加密凭据无法恢复。

## 模型配置

Web 控制台提供四个通用协议：

| Provider | 协议 |
|---|---|
| `openai` | OpenAI Chat Completions |
| `openai-responses` | OpenAI Responses API |
| `anthropic-messages` | Anthropic Messages API |
| `gemini` | Google Gemini generateContent API |

OpenAI Chat Completions 兼容服务选择 `openai` 并填写自己的 `api_base`。容器访问宿主机上的模型代理时，Linux 通常使用 `http://172.17.0.1:<port>`，不要写 `localhost`，因为容器内的 `localhost` 指容器自身。

模型必须设置成默认模型后，普通频道消息才会进入 Agent。

## 常见部署坑

### 容器启动但无法保存配置

检查宿主机目录所有权：

```bash
sudo chown -R 10001:10001 /vol1/1000/docker/gogoclaw
```

### 局域网无法打开控制台

- 启动参数必须包含 `-public`。
- Docker 必须发布 `18800:18800`。
- 检查 NAS 防火墙和反向代理。
- 如果前面有反向代理，确认它允许 WebSocket 升级，Pico 对话依赖 WebSocket。

反向代理相关配置只使用环境变量。代理不能保留外部端口或协议时，显式配置浏览器访问地址；代理转发标准请求头时，把代理来源 IP 加入可信代理网段：

```yaml
environment:
  GOGOCLAW_LAUNCHER_PUBLIC_URL: "http://gogoclaw.example.com:666"
  GOGOCLAW_LAUNCHER_TRUSTED_PROXY_CIDRS: "192.168.31.228/32"
```

可信代理请求会把 `public_url` 用于同源校验、WebSocket/SSE 地址、登录 Cookie和 HSTS；直接通过局域网或本机访问时仍使用当前地址。多个可信代理 CIDR 使用英文逗号分隔。修改环境变量后重启容器。

### 页面要求密码但从未设置

控制台密码保存在 `/data` 中，不是环境变量。通常是因为挂载了之前使用过的目录或命名卷。保留旧数据时请使用旧密码；需要全新部署时使用空 `/data`。

### Telegram 没有回复

代理必须放在 `settings.proxy`：

```json
{
  "settings": {
    "base_url": "https://api.telegram.org",
    "proxy": "http://user:password@192.168.1.10:7890"
  }
}
```

如果把代理 URL 填进 `base_url`，日志会出现 `decode json: unexpected end of JSON input`，bot 永远不会收到消息。

### 微信绑定成功但没有回复

`allow_from` 必须是 iLink 的真实 `from_user_id`，不能使用微信昵称。新版 Web 扫码绑定会自动写入该 ID；升级前已绑定的账号建议重新扫码一次。

把 `gateway.log_level` 临时设为 `debug`，然后发送一条新消息。拒绝日志示例：

```text
Message rejected by allowlist  from_user_id=o9cq...@im.wechat
```

将精确值写入 `allow_from` 后重启 gateway，完成后恢复 `warn`。

### ARM NAS 拉取缓慢或失败

确认主机架构：

```bash
uname -m
```

`aarch64` 使用 `arm64` 镜像。首次拉取可能需要下载多架构镜像层；如果 GHCR 访问不稳定，配置可靠的容器镜像加速或网络代理。

## 日志与健康检查

```bash
sudo docker logs --tail 200 -f gogoclaw
sudo docker exec gogoclaw tail -n 200 /data/.gogoclaw/logs/gateway.log

curl -fsS http://127.0.0.1:18800/api/auth/status
sudo docker exec gogoclaw curl -fsS http://127.0.0.1:18790/health
sudo docker exec gogoclaw curl -fsS http://127.0.0.1:18790/ready
```

## 更新

```bash
sudo docker pull ghcr.io/biaobiaobiao108/gogoclaw:latest
sudo docker rm -f gogoclaw
# 用与原部署相同的 docker run 参数重新创建，/data 会保留
```

Compose：

```bash
docker compose -f docker/docker-compose.yml --profile launcher pull
docker compose -f docker/docker-compose.yml --profile launcher up -d
```

Web 聊天历史列表显示 `sessions.db` 中的会话。仅以旧 JSON 或 JSONL 文件保存的会话仍可通过聊天历史搜索或已有会话链接打开。升级会保留 `/data` 中的这些文件。

## 备份与恢复

备份前先停止所有写入同一数据卷的容器，包括 Launcher 启动的网关、独立网关和一次性 Agent。Compose 部署可执行：

```bash
docker compose -f docker/docker-compose.yml --profile gateway --profile launcher --profile agent stop
```

直接使用 Docker 或 NAS 界面部署的实例也必须停止。只读挂载不能阻止其他容器写入；运行中直接打包 SQLite、WAL 和 JSONL 文件不能保证一致性。以下是停机备份，完成后按原来的部署方式启动服务。在线备份应使用 SQLite Backup API 或一致性快照，不能只复制 `.db` 文件。

命名卷备份：

```bash
docker run --rm \
  -v gogoclaw-data:/data:ro \
  -v "${PWD}:/backup" \
  alpine tar czf /backup/gogoclaw-data.tgz -C /data .
```

宿主机目录备份：

```bash
sudo tar czf gogoclaw-data-$(date +%F).tar.gz \
  -C /vol1/1000/docker/gogoclaw .
```

恢复前确认容器已停止，目标数据目录为空。恢复后把目录所有权重新设为 `10001:10001`。

## 内存与历史保留

Compose 默认容器内存上限为 `2g`，每个 Go 进程的 `GOMEMLIMIT` 为 `512MiB`，Docker 日志按 `10m × 3` 轮转。可通过 `GOGOCLAW_MEMORY_LIMIT` 和 `GOGOCLAW_GO_MEMORY_LIMIT` 调整。Launcher 和它启动的网关共享容器上限，但各自有 Go 内存预算；MCP、模型 CLI、Python、Bun 子进程以及 `/tmp` 还需要额外空间。Go 的软限制不是整个容器的硬限制。较重的工具任务应提高容器上限，依据实际峰值留出余量。

默认 `sessions.db` 保留完整聊天记录，摘要只移动模型上下文的起点，网页历史和搜索仍可访问原消息。删除会话会把页归还给 SQLite freelist 供后续写入复用，但数据库文件不会立即缩小；GoGoClaw 刻意避免反复执行 `VACUUM`。备份时必须包含 SQLite 的 WAL 文件集合；不再需要的历史可通过删除会话清理。

超长工具结果和历史工具输出可能会写入 `workspace/state/tool_outputs`，供模型通过 `read_file` 分页读取。GoGoClaw 会把该目录限制为最近 100 个文件，并删除超过 7 天的文件；MCP 大文本产物使用相同的保留限制。

长期记忆注入默认限制为约 `2048` 个估算 token，且最多使用当前模型可用上下文的八分之一。可用 `agents.defaults.memory_context_tokens` 或 `GOGOCLAW_AGENTS_DEFAULTS_MEMORY_CONTEXT_TOKENS` 配置；`MEMORY.md` 和最近三天日记的原文件不受截取影响，Agent 可用文件工具读取完整内容。Seahorse 在首次使用会话时核对历史，不再启动时全量加载。

## 安全边界

Compose 和本文的直接运行命令都使用：

- UID/GID `10001`
- 只读根文件系统
- 删除全部 Linux capabilities
- `no-new-privileges`
- 有大小限制的可写 `/tmp`

容器提供宿主机隔离边界，但 Agent 仍可访问容器内启用的工具和挂载到 `/data` 的持久文件。命令执行、技能安装和子 Agent 等工具权限较强；如果外部消息或网页内容影响了 Agent 决策，可能导致工作区数据被修改。保持频道 `allow_from` 为明确用户 ID，不要为方便设为 `"*"`，并避免把控制台或频道端点暴露给不可信来源。

`tools.approval` 默认关闭，以便个人实例直接使用。需要人工确认高风险操作时，可在工具配置中启用审批；同时不要挂载 Docker socket 或无关的宿主机目录。容器限制能降低影响范围，但不能替代访问控制和可信输入管理。

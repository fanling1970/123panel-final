# 123Panel

轻量级 Docker 管理面板。单个二进制文件 + 内嵌前端，无数据库依赖，专为**内网 / 路由器（ARM64）**环境设计。

## 功能

- 📊 **仪表盘**：CPU / 内存 / 磁盘占用，容器与镜像统计
- 🐳 **容器管理**：列表（含实时 CPU / 内存用量）、创建（自动拉取镜像）、启动 / 停止 / 重启 / 暂停 / 杀死 / 删除
- 📦 **镜像管理**：列表、拉取、删除
- 🌐 **网络 / 存储卷**：查看、删除
- 📜 **实时日志**：WebSocket 推送，自动区分 TTY / 非 TTY 容器
- 💻 **网页终端**：WebSocket + 容器内交互式 shell，支持调整窗口大小
- 🔐 **单密码认证**：首次启动随机生成密码并打印到日志，可随时在设置页修改

## 快速开始（Docker，推荐）

镜像由 GitHub Actions 自动构建（`linux/amd64` + `linux/arm64`，推送至 GHCR），路由器上直接拉取即可：

```bash
# 方式一：docker compose（推荐）
curl -O https://raw.githubusercontent.com/fanling1970/123panel-final/main/docker-compose.yml
docker compose pull && docker compose up -d

# 方式二：docker run
docker run -d --name 123panel --restart unless-stopped \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v /opt/123panel:/data \
  -p 18312:18312 \
  ghcr.io/fanling1970/123panel-final:latest
```

打开 `http://<机器IP>:18312`，首次启动时终端会打印随机密码：

```
123Panel 启动，监听 :18312
初始密码: ab12cd34ef56   ← 请用此密码登录，登录后请尽快修改
```

> 镜像地址：`ghcr.io/fanling1970/123panel-final:latest`（每次推送 main 分支自动更新；打 `v*` 标签会额外生成版本号 tag）。
> 国内路由器拉取 GHCR 慢的话，可在有梯子的机器上 `docker pull` + `docker save` 后导入，或自建镜像加速。

## 裸二进制运行

```bash
# 交叉编译（在开发机上）
make arm64        # Linux ARM64（路由器）
make amd64        # Linux x86_64

# 上传到目标机器后
./123panel-linux-arm64
```

## 环境变量

| 变量 | 默认值 | 说明 |
|---|---|---|
| `PANEL_PORT` | `18312` | 监听端口 |
| `PANEL_DATA_DIR` | `~/.123panel` | 配置存放目录 |
| `PANEL_PASSWORD` | 随机生成 | 初始密码（仅首次生效） |
| `PANEL_LISTEN` | 空（所有网卡） | 指定监听地址，如 `127.0.0.1` |

## 修改密码

登录后进入「设置」页修改；或直接改 `$PANEL_DATA_DIR/config.json` 后重启。

## API 概览

所有 `/api` 接口除登录外均需会话 Cookie（登录后签发，12 小时有效）。

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/login` | 登录 `{password}` |
| POST | `/api/logout` | 登出 |
| POST | `/api/password` | 修改密码 `{oldPassword,newPassword}` |
| GET | `/api/system/info` | Docker 系统信息 |
| GET | `/api/system/stats` | 主机 CPU / 内存 / 磁盘 |
| GET | `/api/containers` | 容器列表（含实时用量） |
| POST | `/api/containers` | 创建并启动容器 |
| GET | `/api/containers/:id` | 容器详情（inspect） |
| POST | `/api/containers/:id/:action` | `start/stop/restart/pause/unpause/kill` |
| DELETE | `/api/containers/:id?force=1` | 删除容器 |
| GET | `/api/images` | 镜像列表 |
| POST | `/api/images/pull` | 拉取镜像 `{image}` |
| DELETE | `/api/images/:id` | 删除镜像 |
| GET | `/api/networks` | 网络列表 |
| GET | `/api/volumes` | 存储卷列表 |
| DELETE | `/api/volumes/:name` | 删除存储卷 |
| WS | `/api/ws/logs/:id?tail=200` | 实时日志 |
| WS | `/api/ws/terminal/:id` | 容器终端（二进制=PTY 数据，JSON=`{type:"resize"\|"stdin"}`） |

## 安全说明

- 面板本身**无 HTTPS、无多用户**，设计上仅用于**内网 / 可信网络**。不要直接暴露到公网。
- 需要挂载 `/var/run/docker.sock`，等于授予 Docker 完全控制权，请确保面板所在网络可信。
- 如需限制来源，可用防火墙只放行内网网段，或设置 `PANEL_LISTEN=127.0.0.1` 后经反向代理访问。

## 开发

```bash
make tidy     # go mod tidy
make run      # 本地运行（需要本机 Docker）
make image    # 本地构建 Docker 镜像
```

> CI：`.github/workflows/docker.yml` 在推送 main / 打 `v*` 标签时自动构建多架构镜像并推送到 GHCR（使用内置 `GITHUB_TOKEN`，无需额外配置 secrets）。

技术栈：Go 1.23+ / Gin / Docker SDK v28 / gorilla-websocket / 原生 JS 前端（无框架，`web/` 目录经 `go:embed` 内嵌）。
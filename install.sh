#!/bin/sh
# 123Panel 路由器一键部署脚本（需已安装 Docker）
# 用法：sudo sh install.sh
set -e

PORT="${PANEL_PORT:-18312}"
DIR="$(cd "$(dirname "$0")" && pwd)"

if ! command -v docker >/dev/null 2>&1; then
  echo "错误：未找到 docker，请先安装 Docker。"
  exit 1
fi

if [ ! -S /var/run/docker.sock ]; then
  echo "错误：未找到 /var/run/docker.sock，Docker 未运行？"
  exit 1
fi

echo "==> 构建 123Panel 镜像（arm64 本机自动适配）…"
docker build -t 123panel:latest "$DIR"

echo "==> 启动容器…"
docker rm -f 123panel >/dev/null 2>&1 || true
docker run -d --name 123panel --restart=always \
  -p "$PORT:18312" \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v "$DIR/data:/data" \
  -e TZ=Asia/Shanghai \
  123panel:latest

IP=$(hostname -I 2>/dev/null | awk '{print $1}')
echo ""
echo "部署完成！访问： http://${IP:-<本机IP>}:$PORT"
echo "首次登录密码见容器日志： docker logs 123panel"
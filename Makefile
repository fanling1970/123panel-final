# 123Panel 构建脚本
# 用法：
#   make            编译当前平台
#   make arm64      交叉编译 linux/arm64（路由器）
#   make all        编译 linux/arm64 + linux/amd64 + windows
#   make image      构建 arm64 Docker 镜像
#   make run        本机运行

VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
LDFLAGS  := -s -w -X main.Version=$(VERSION)
OUT      := dist

.PHONY: all arm64 amd64 windows run image tidy clean

all: arm64 amd64 windows

arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(OUT)/123panel-linux-arm64 .

amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(OUT)/123panel-linux-amd64 .

windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(OUT)/123panel-windows-amd64.exe .

run:
	go run .

image:
	docker build --platform linux/arm64 -t 123panel:latest .

tidy:
	go mod tidy

clean:
	rm -rf $(OUT)
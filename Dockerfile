# ---------- 构建阶段（交叉编译，支持 arm64/amd64） ----------
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src

# 先复制依赖清单，利用构建缓存
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-arm64} \
    go build -trimpath -ldflags "-s -w" -o /out/123panel .

# ---------- 运行阶段 ----------
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai PANEL_DATA_DIR=/data PANEL_PORT=18312
WORKDIR /app
COPY --from=builder /out/123panel /app/123panel

# 说明：需要访问宿主机 /var/run/docker.sock，故以 root 运行（与主流面板一致）
VOLUME /data
EXPOSE 18312
ENTRYPOINT ["/app/123panel"]
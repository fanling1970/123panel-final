// Package api 提供面板 REST 接口与 WebSocket（日志 / 终端）。
package api

import (
	"context"
	"time"

	"github.com/docker/docker/client"
)

type DockerService struct {
	cli *client.Client
	ctx context.Context
}

func NewDockerService() (*DockerService, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, err
	}
	// 默认套接字（容器内挂载 /var/run/docker.sock）
	if _, err := cli.Ping(context.Background()); err != nil {
		// 尝试默认 unix 套接字
		cli2, err2 := client.NewClientWithOpts(
			client.WithHost("unix:///var/run/docker.sock"),
			client.WithAPIVersionNegotiation(),
		)
		if err2 != nil {
			return nil, err
		}
		cli = cli2
		if _, err := cli.Ping(context.Background()); err != nil {
			return nil, err
		}
	}
	return &DockerService{cli: cli, ctx: context.Background()}, nil
}

func (s *DockerService) timeoutCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(s.ctx, 30*time.Second)
}
package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	container "github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 8192,
	CheckOrigin:     func(r *http.Request) bool { return true }, // 内网面板
}

// wsLogs 实时容器日志（WebSocket，文本消息）
func wsLogs(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		tail := "200"
		if v := c.Query("tail"); v != "" {
			if n, err := strconv.ParseInt(v, 10, 32); err == nil && n > 0 {
				tail = strconv.FormatInt(n, 10)
			}
		}
		ctx, cancel := context.WithCancel(d.ctx) // 长连接，客户端断开时取消
		defer cancel()

		opts := container.LogsOptions{
			ShowStdout: true, ShowStderr: true,
			Tail: tail, Follow: true, Timestamps: false,
		}
		logs, err := d.cli.ContainerLogs(ctx, id, opts)
		if err != nil {
			sendJSON(conn, map[string]any{"error": err.Error()})
			return
		}
		defer logs.Close()

		// 是否 TTY 决定是否需要解复用
		isTTY := false
		if info, err := d.cli.ContainerInspect(d.ctx, id); err == nil {
			isTTY = info.Config != nil && info.Config.Tty
		}

		done := make(chan struct{})
		go func() {
			defer close(done)
			if isTTY {
				_, _ = io.Copy(wsWriter(conn), logs)
			} else {
				_, _ = stdcopy.StdCopy(wsWriter(conn), wsWriter(conn), logs)
			}
		}()

		// 客户端断开时关闭
		go func() {
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					cancel()
					return
				}
			}
		}()
		<-done
	}
}

type wsWriteCloser struct{ conn *websocket.Conn }

func wsWriter(conn *websocket.Conn) *wsWriteCloser { return &wsWriteCloser{conn} }

func (w *wsWriteCloser) Write(p []byte) (int, error) {
	if err := w.conn.WriteMessage(websocket.TextMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func sendJSON(conn *websocket.Conn, v any) {
	b, _ := json.Marshal(v)
	_ = conn.WriteMessage(websocket.TextMessage, b)
}

// wsTerminal 容器终端（WebSocket，二进制 = stdin/stdout，JSON = 控制消息）
func wsTerminal(d *DockerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		// 创建 exec 实例
		execCfg := container.ExecOptions{
			AttachStdin:  true,
			AttachStdout: true,
			AttachStderr: true,
			Tty:          true,
			Cmd:          []string{"/bin/sh", "-c", "exec /bin/sh -i || exec /bin/bash -i || exec /bin/ash -i"},
		}
		exec, err := d.cli.ContainerExecCreate(d.ctx, id, execCfg)
		if err != nil {
			sendJSON(conn, map[string]any{"error": "创建终端失败: " + err.Error()})
			return
		}
		attach, err := d.cli.ContainerExecAttach(d.ctx, exec.ID, container.ExecAttachOptions{Tty: true})
		if err != nil {
			sendJSON(conn, map[string]any{"error": "连接终端失败: " + err.Error()})
			return
		}
		defer attach.Close()

		// 输出 -> 前端
		outDone := make(chan struct{})
		go func() {
			defer close(outDone)
			buf := make([]byte, 4096)
			for {
				n, err := attach.Conn.Read(buf)
				if n > 0 {
					if werr := conn.WriteMessage(websocket.BinaryMessage, buf[:n]); werr != nil {
						return
					}
				}
				if err != nil {
					return
				}
			}
		}()

		// 前端 -> stdin / 控制消息
		go func() {
			defer func() { _ = attach.Conn.Close() }()
			for {
				mt, msg, err := conn.ReadMessage()
				if err != nil {
					return
				}
				switch mt {
				case websocket.BinaryMessage:
					_, _ = attach.Conn.Write(msg)
				case websocket.TextMessage:
					var ctl struct {
						Type  string `json:"type"`
						Cols  int    `json:"cols"`
						Rows  int    `json:"rows"`
						Data  string `json:"data"`
					}
					if json.Unmarshal(msg, &ctl) == nil {
						switch ctl.Type {
						case "resize":
							if cols, rows := ctl.Cols, ctl.Rows; cols > 0 && rows > 0 {
								_ = d.cli.ContainerExecResize(d.ctx, exec.ID, container.ResizeOptions{Height: uint(rows), Width: uint(cols)})
							}
						case "stdin":
							_, _ = attach.Conn.Write([]byte(ctl.Data))
						}
					}
				}
			}
		}()

		<-outDone
	}
}


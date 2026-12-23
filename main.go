// 123Panel —— 轻量级 Docker 管理面板（路由器 / 内网 / arm64）
package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"github.com/fanling1970/123panel/internal/api"
	"github.com/fanling1970/123panel/internal/auth"
	"github.com/fanling1970/123panel/internal/config"
	"github.com/gin-gonic/gin"
)

//go:embed web
var webFS embed.FS

var Version = "dev"

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	authSvc, err := auth.New(cfg)
	if err != nil {
		log.Fatalf("初始化认证失败: %v", err)
	}

	dockerSvc, err := api.NewDockerService()
	if err != nil {
		log.Fatalf("连接 Docker 失败: %v（请确认已挂载 /var/run/docker.sock）", err)
	}

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	// 记录 5xx 错误到日志，便于在路由器上排查
	r.Use(func(c *gin.Context) {
		w := &statusWriter{ResponseWriter: c.Writer, status: http.StatusOK}
		c.Writer = w
		c.Next()
		if w.status >= 500 {
			log.Printf("API 错误 %s %s -> %d", c.Request.Method, c.Request.URL.Path, w.status)
		}
	})
	r.Use(gin.Recovery())

	api.Register(r, dockerSvc, authSvc, cfg)

	// 前端静态资源（嵌入二进制）
	static, _ := fs.Sub(webFS, "web")
	r.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if p == "/" {
			p = "/index.html"
		}
		data, err := fs.ReadFile(static, p[1:])
		if err != nil {
			// SPA 回退
			data, err = fs.ReadFile(static, "index.html")
			if err != nil {
				c.String(http.StatusNotFound, "not found")
				return
			}
			c.Data(http.StatusOK, "text/html; charset=utf-8", data)
			return
		}
		ct := "text/plain; charset=utf-8"
		switch {
		case hasSuffix(p, ".html"):
			ct = "text/html; charset=utf-8"
		case hasSuffix(p, ".js"):
			ct = "application/javascript; charset=utf-8"
		case hasSuffix(p, ".css"):
			ct = "text/css; charset=utf-8"
		case hasSuffix(p, ".svg"):
			ct = "image/svg+xml"
		case hasSuffix(p, ".png"):
			ct = "image/png"
		}
		c.Data(http.StatusOK, ct, data)
	})

	addr := ":" + cfg.Port
	log.Printf("123Panel %s 启动，监听 %s", Version, addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("服务启动失败: %v", err)
	}
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

type statusWriter struct {
	gin.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func init() {
	// 数据目录
	if dir := os.Getenv("PANEL_DATA_DIR"); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
}
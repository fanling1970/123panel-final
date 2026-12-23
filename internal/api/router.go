package api

import (
	"net/http"
	"path/filepath"

	"github.com/fanling1970/123panel/internal/auth"
	"github.com/fanling1970/123panel/internal/config"
	"github.com/gin-gonic/gin"
)

func Register(r *gin.Engine, d *DockerService, a *auth.Service, cfg *config.Config) {
	// 公开接口：登录页需要主题（含登录背景图）；上传的背景图静态服务
	r.GET("/api/theme", getTheme(cfg))
	r.Static("/theme", filepath.Join(cfg.DataDir, "theme"))

	api := r.Group("/api")
	api.Use(a.Middleware())
	{
		// 认证
		api.POST("/login", func(c *gin.Context) {
			var body struct{ Password string `json:"password"` }
			if err := c.ShouldBindJSON(&body); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
				return
			}
			token, ok := a.Login(body.Password)
			if !ok {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "密码错误"})
				return
			}
			a.SetCookie(c, token)
			c.JSON(http.StatusOK, gin.H{"ok": true})
		})
		api.POST("/logout", func(c *gin.Context) {
			if cookie, err := c.Cookie(auth.CookieName); err == nil {
				a.Logout(cookie)
			}
			c.SetCookie(auth.CookieName, "", -1, "/", "", false, true)
			c.JSON(http.StatusOK, gin.H{"ok": true})
		})
		api.POST("/password", func(c *gin.Context) {
			var body struct {
				OldPassword string `json:"oldPassword"`
				NewPassword string `json:"newPassword"`
			}
			if err := c.ShouldBindJSON(&body); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
				return
			}
			if _, ok := a.Login(body.OldPassword); !ok {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "原密码错误"})
				return
			}
			if len(body.NewPassword) < 4 {
				c.JSON(http.StatusBadRequest, gin.H{"error": "新密码至少 4 位"})
				return
			}
			if err := cfg.UpdatePassword(body.NewPassword); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败"})
				return
			}
			c.JSON(http.StatusOK, gin.H{"ok": true})
		})

		// 系统
		api.GET("/system/info", systemInfo(d))
		api.GET("/system/stats", systemStats(d))

		// 主题
		api.PUT("/theme", saveTheme(cfg))
		api.POST("/theme/login-bg", uploadLoginBg(cfg))

		// 容器
		api.GET("/containers", listContainers(d))
		api.POST("/containers", createContainer(d))
		api.GET("/containers/:id", inspectContainer(d))
		api.GET("/containers/:id/stats", containerStatsHandler(d))
		api.POST("/containers/:id/:action", containerAction(d)) // start|stop|restart|pause|unpause|kill
		api.DELETE("/containers/:id", removeContainer(d))

		// 镜像
		api.GET("/images", listImages(d))
		api.POST("/images/pull", pullImage(d))
		api.DELETE("/images/:id", removeImage(d))

		// 网络 / 卷
		api.GET("/networks", listNetworks(d))
		api.GET("/volumes", listVolumes(d))
		api.DELETE("/volumes/:name", removeVolume(d))

		// WebSocket
		api.GET("/ws/logs/:id", wsLogs(d))
		api.GET("/ws/terminal/:id", wsTerminal(d))
	}
}
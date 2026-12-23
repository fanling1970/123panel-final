// Package config 负责面板配置：端口、数据目录、管理员密码。
// 首次启动时若未设置密码，自动生成随机密码并打印到日志。
package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Port       string `json:"port"`
	DataDir    string `json:"data_dir"`
	Password   string `json:"password"`
	ListenAddr string `json:"listen_addr"` // 可限制监听地址，如 192.168.1.10
}

func dataDir() string {
	if v := os.Getenv("PANEL_DATA_DIR"); v != "" {
		return v
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".123panel")
	}
	return ".123panel"
}

func Load() (*Config, error) {
	cfg := &Config{
		Port:    "18312",
		DataDir: dataDir(),
	}
	if v := os.Getenv("PANEL_PORT"); v != "" {
		cfg.Port = v
	}
	if v := os.Getenv("PANEL_LISTEN"); v != "" {
		cfg.ListenAddr = v
	}
	if v := os.Getenv("PANEL_PASSWORD"); v != "" {
		cfg.Password = v
	}

	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录 %s: %w", cfg.DataDir, err)
	}

	file := filepath.Join(cfg.DataDir, "config.json")
	if b, err := os.ReadFile(file); err == nil {
		var saved Config
		if json.Unmarshal(b, &saved) == nil {
			if saved.Port != "" {
				cfg.Port = saved.Port
			}
			if saved.Password != "" {
				cfg.Password = saved.Password
			}
			if saved.ListenAddr != "" {
				cfg.ListenAddr = saved.ListenAddr
			}
		}
	}

	if cfg.Password == "" {
		cfg.Password = randomPassword()
		log.Printf("========================================")
		log.Printf("  首次启动，已生成随机登录密码:")
		log.Printf("  密码: %s", cfg.Password)
		log.Printf("  可在 %s 中修改，或设置环境变量 PANEL_PASSWORD", file)
		log.Printf("========================================")
	}

	// 持久化
	b, _ := json.MarshalIndent(cfg, "", "  ")
	_ = os.WriteFile(file, b, 0o600)
	return cfg, nil
}

func randomPassword() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b) // 12 位
}

// UpdatePassword 修改密码并持久化
func (c *Config) UpdatePassword(newPass string) error {
	c.Password = strings.TrimSpace(newPass)
	file := filepath.Join(c.DataDir, "config.json")
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(file, b, 0o600)
}
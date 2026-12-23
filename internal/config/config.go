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
	"regexp"
	"strings"
)

// Theme 全局主题配置，随 config.json 持久化。
// 颜色字段为空时按皮肤默认值补齐（Normalize）。
type Theme struct {
	Skin     string `json:"skin"`     // dark | light
	FontSize string `json:"fontSize"` // sm | md | lg | xl
	Accent   string `json:"accent"`   // 主题色
	BgMain   string `json:"bgMain"`   // 主窗口背景色
	BgPanel  string `json:"bgPanel"`  // 卡片 / 弹窗背景色
	BgPanel2 string `json:"bgPanel2"` // 次级背景色（悬停、代码块等）
	Border   string `json:"border"`   // 表格边框色
	Text     string `json:"text"`     // 基础文本色
	Muted    string `json:"muted"`    // 次要文本色
	Link     string `json:"link"`     // 链接文本色
	LoginBg  string `json:"loginBg"`  // 登录页背景图（远程 URL 或 /theme/ 路径）
}

// DarkTheme 暗色皮肤默认值
var DarkTheme = Theme{
	Skin: "dark", FontSize: "md",
	Accent: "#2f9dde", BgMain: "#0f1419", BgPanel: "#171d24", BgPanel2: "#1e2630",
	Border: "#2a3441", Text: "#d7dee6", Muted: "#7c8b9d", Link: "#4ea1e0",
}

// LightTheme 亮色皮肤默认值
var LightTheme = Theme{
	Skin: "light", FontSize: "md",
	Accent: "#2f9dde", BgMain: "#f2f4f7", BgPanel: "#ffffff", BgPanel2: "#e9edf2",
	Border: "#d5dbe3", Text: "#1c2530", Muted: "#66717e", Link: "#1a6fb5",
}

var hexRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Normalize 校验并补齐字段：非法颜色/字号回落到皮肤默认值。
func (t Theme) Normalize() Theme {
	switch t.Skin {
	case "dark", "light":
	default:
		t.Skin = "dark"
	}
	def := DarkTheme
	if t.Skin == "light" {
		def = LightTheme
	}
	fix := func(v, d string) string {
		if hexRe.MatchString(v) {
			return v
		}
		return d
	}
	t.Accent = fix(t.Accent, def.Accent)
	t.BgMain = fix(t.BgMain, def.BgMain)
	t.BgPanel = fix(t.BgPanel, def.BgPanel)
	t.BgPanel2 = fix(t.BgPanel2, def.BgPanel2)
	t.Border = fix(t.Border, def.Border)
	t.Text = fix(t.Text, def.Text)
	t.Muted = fix(t.Muted, def.Muted)
	t.Link = fix(t.Link, def.Link)
	switch t.FontSize {
	case "sm", "md", "lg", "xl":
	default:
		t.FontSize = "md"
	}
	return t
}

type Config struct {
	Port       string `json:"port"`
	DataDir    string `json:"data_dir"`
	Password   string `json:"password"`
	ListenAddr string `json:"listen_addr"` // 可限制监听地址，如 192.168.1.10
	Theme      Theme  `json:"theme"`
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
			if saved.Theme.Skin != "" {
				cfg.Theme = saved.Theme
			}
		}
	}
	cfg.Theme = cfg.Theme.Normalize()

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

// GetTheme 返回规范化后的主题配置
func (c *Config) GetTheme() Theme {
	return c.Theme.Normalize()
}

// UpdateTheme 保存主题配置并持久化
func (c *Config) UpdateTheme(t Theme) error {
	c.Theme = t.Normalize()
	file := filepath.Join(c.DataDir, "config.json")
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(file, b, 0o600)
}
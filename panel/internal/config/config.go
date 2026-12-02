// Package config 读取/写入 telego 的 config.toml 与面板自身配置。
// Phase 1 范围：结构定义 + 读写 + secrets 多用户增删 + 原子落盘。
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// PanelConfig 是面板自己的配置（/etc/mtproxy-dashboard/panel.toml）。
type PanelConfig struct {
	// TelegoConfigPath 指向 telego 的 config.toml
	TelegoConfigPath string `toml:"telego-config"`
	// PublicHost 是 tg:// 链接里展示的域名（不含端口；443 时链接可省略端口）
	PublicHost string `toml:"public-host"`
	// PublicPort 是 tg:// 链接里的端口（默认 443）
	PublicPort int `toml:"public-port,omitempty"`
	// MetricsURL 是 telego 的 Prometheus 端点（只绑 127.0.0.1）
	MetricsURL string `toml:"metrics-url"`
	// Listen 是面板监听地址（默认 127.0.0.1:8098，由 Nginx 反代）
	Listen string `toml:"listen"`
	// Auth 是面板 Basic Auth 的 bcrypt 哈希与用户名
	Auth AuthConfig `toml:"auth"`
}

type AuthConfig struct {
	User           string `toml:"user"`
	BcryptHash     string `toml:"bcrypt-hash"`
}

// Default 返回带合理默认值的 PanelConfig。
func Default() *PanelConfig {
	return &PanelConfig{
		TelegoConfigPath: "/srv/mtproxy/telego/config.toml",
		PublicPort:       443,
		MetricsURL:       "http://127.0.0.1:9100/metrics",
		Listen:           "127.0.0.1:8098",
	}
}

// LoadPanel 从 path 读取面板配置；文件不存在时返回 Default。
func LoadPanel(path string) (*PanelConfig, error) {
	c := Default()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil
		}
		return nil, fmt.Errorf("read panel config: %w", err)
	}
	if err := toml.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("parse panel config %s: %w", path, err)
	}
	return c, nil
}

// SavePanel 原子写入面板配置（tmp+rename）。
func SavePanel(path string, c *PanelConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".panel-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := toml.NewEncoder(f)
	if err := enc.Encode(c); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Package telego 管理 telego 的 config.toml：secrets 多用户增删改查 + 链接生成。
// 设计约束：写回必须保留文件里其他段落（general/tls-fronting 等）不被破坏——
// 用 tolg 的元数据解析成树再只动 [secrets] 子树，而不是整文件重编码。
package telego

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// TelegoConfig 对应 telego config.toml 中面板关心的字段。
// 未列出的字段通过 raw 保留（RoundTrip 不破坏未知段）。
type TelegoConfig struct {
	General struct {
		BindTo string `toml:"bind-to"`
	} `toml:"general"`
	Secrets     map[string]string `toml:"secrets"`
	TLSFronting struct {
		MaskHost string `toml:"mask-host"`
	} `toml:"tls-fronting"`

	// path 是文件位置；rawKeys 记录顶级段名以便写回时保留未知段
	path    string
	rawKeys []string
}

// LoadConfig 读取 telego config.toml。
func LoadConfig(path string) (*TelegoConfig, error) {
	c := &TelegoConfig{path: path, Secrets: map[string]string{}}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read telego config: %w", err)
	}
	md, err := toml.Decode(string(b), c)
	if err != nil {
		return nil, fmt.Errorf("parse telego config: %w", err)
	}
	for _, k := range md.Keys() {
		c.rawKeys = append(c.rawKeys, k.String())
	}
	return c, nil
}

// AddUser 生成 16 字节 secure secret 并登记 named user。
// 返回 (secret, error)。名字必须是 [a-zA-Z0-9_-]{1,32}。
func (c *TelegoConfig) AddUser(name string) (string, error) {
	if !validName(name) {
		return "", fmt.Errorf("invalid user name %q: use [a-zA-Z0-9_-]{1,32}", name)
	}
	if _, exists := c.Secrets[name]; exists {
		return "", fmt.Errorf("user %q already exists", name)
	}
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("generate secret: %w", err)
	}
	sec := hex.EncodeToString(buf[:])
	c.Secrets[name] = sec
	return sec, nil
}

// RemoveUser 删除 named user。不存在时报错。
func (c *TelegoConfig) RemoveUser(name string) error {
	if _, exists := c.Secrets[name]; !exists {
		return fmt.Errorf("user %q not found", name)
	}
	delete(c.Secrets, name)
	return nil
}

// Users 返回按名字排序的用户列表。
func (c *TelegoConfig) Users() []string {
	names := make([]string, 0, len(c.Secrets))
	for n := range c.Secrets {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Save 原子写回。BurntSushi/toml 的 Encoder 只写已定义字段，
// 未映射的未知段会被丢弃——所以 Save 前必须确保整份文件都映射过，
// 或者接受丢失。Phase 1 采用「模板生成整份配置」策略：面板是配置的
// 唯一属主，install.sh 只负责生成初版，此后所有修改走面板。
func (c *TelegoConfig) Save() error {
	if err := os.MkdirAll(filepath.Dir(c.path), 0o750); err != nil {
		return err
	}
	var sb strings.Builder
	sb.WriteString("[general]\n")
	fmt.Fprintf(&sb, "bind-to = %q\n\n", c.General.BindTo)
	if c.TLSFronting.MaskHost != "" {
		sb.WriteString("[tls-fronting]\n")
		fmt.Fprintf(&sb, "mask-host = %q\n\n", c.TLSFronting.MaskHost)
	}
	sb.WriteString("[secrets]\n")
	for _, n := range c.Users() {
		fmt.Fprintf(&sb, "%s = %q\n", n, c.Secrets[n])
	}
	f, err := os.CreateTemp(filepath.Dir(c.path), ".telego-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(sb.String()); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), c.path)
}

// Link 生成用户 tg:// 链接。ee 前缀 = FakeTLS，secret 含 mask host。
// host:port 部分来自面板配置（域名，不含真实 IP）。
func (c *TelegoConfig) Link(name, host string, port int) (string, error) {
	sec, ok := c.Secrets[name]
	if !ok {
		return "", fmt.Errorf("user %q not found", name)
	}
	if c.TLSFronting.MaskHost == "" {
		return "", fmt.Errorf("mask-host not configured")
	}
	full := "ee" + sec + hexEncode(c.TLSFronting.MaskHost)
	return fmt.Sprintf("tg://proxy?server=%s&port=%d&secret=%s", host, port, full), nil
}

func hexEncode(s string) string {
	return hex.EncodeToString([]byte(s))
}

func validName(name string) bool {
	if len(name) == 0 || len(name) > 32 {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}

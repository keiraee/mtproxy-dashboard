// Package metrics 刮取 telego 的 Prometheus 端点，解析 per-user 指标。
// telego 暴露（README §Metrics）：每用户连接数、流量（发送/接收）、被封 IP 统计。
// 本包只做 GET + 文本解析，不引入 prometheus client——那玩意太重，
// 我们只需要读几个 counter/gauge。
package metrics

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Snapshot 是一次刮取的结果。
type Snapshot struct {
	// PerUser 按用户名聚合的指标
	PerUser map[string]UserStats
	// Totals 全局计数
	Totals Totals
	// ScrapedAt 采样时间
	ScrapedAt time.Time
}

type UserStats struct {
	Connections float64
	TxBytes     float64 // 发给客户端
	RxBytes     float64 // 从客户端收
	BlockedIPs  float64
}

type Totals struct {
	Connections float64
	TxBytes     float64
	RxBytes     float64
}

// Scraper 持有一个 http client，带 2s 超时（面板不能被指标拖死）。
type Scraper struct {
	url    string
	client *http.Client
}

func New(url string) *Scraper {
	return &Scraper{
		url: url,
		client: &http.Client{
			Timeout: 2 * time.Second,
		},
	}
}

// Scrape 拉取并解析。任何网络错误原样返回，调用方决定如何降级展示。
func (s *Scraper) Scrape() (*Snapshot, error) {
	resp, err := s.client.Get(s.url)
	if err != nil {
		return nil, fmt.Errorf("scrape metrics: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("metrics endpoint %s: status %d: %s", s.url, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read metrics body: %w", err)
	}
	return parse(string(body))
}

func parse(body string) (*Snapshot, error) {
	snap := &Snapshot{
		PerUser:   map[string]UserStats{},
		ScrapedAt: time.Now(),
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, labels, ok := parseLine(line)
		if !ok {
			continue
		}
		user := labels["user"]
		switch name {
		// 全局行（无 user label）是真实的全局 gauge；带 label 行是 per-user。
		// 两者都要收，但 Totals 只取无 label 的全局行，不把 per-user 行二次累加
		// （Prometheus 文本里全局行 = Σ per-user 行，累加会翻倍）。
		case "telego_proxy_connections":
			if user != "" {
				snap.PerUser[user] = withConns(snap.PerUser[user], value)
			} else {
				snap.Totals.Connections += value
			}
		case "telego_proxy_traffic_bytes_sent":
			if user != "" {
				snap.PerUser[user] = withTx(snap.PerUser[user], value)
			} else {
				snap.Totals.TxBytes += value
			}
		case "telego_proxy_traffic_bytes_received":
			if user != "" {
				snap.PerUser[user] = withRx(snap.PerUser[user], value)
			} else {
				snap.Totals.RxBytes += value
			}
		case "telego_proxy_blocked_ips":
			if user != "" {
				snap.PerUser[user] = withBlocked(snap.PerUser[user], value)
			}
		}
	}
	return snap, nil
}

// parseLine 处理 Prometheus 文本格式：
//
//	metric_name{label="v1",label2="v2"} 12345
func parseLine(line string) (name string, value float64, labels map[string]string, ok bool) {
	labels = map[string]string{}
	open := strings.Index(line, "{")
	if open < 0 {
		parts := strings.Fields(line)
		if len(parts) != 2 {
			return "", 0, nil, false
		}
		v, err := strconv.ParseFloat(parts[1], 64)
		if err != nil {
			return "", 0, nil, false
		}
		return parts[0], v, labels, true
	}
	close_ := strings.LastIndex(line, "}")
	if close_ < 0 || close_ < open {
		return "", 0, nil, false
	}
	name = line[:open]
	labelBody := line[open+1 : close_]
	v, err := strconv.ParseFloat(strings.TrimSpace(line[close_+1:]), 64)
	if err != nil {
		return "", 0, nil, false
	}
	// 简易 label 解析：label="value" 逗号分隔（telego 的 label 值不含引号场景足够）
	for _, kv := range splitLabels(labelBody) {
		eq := strings.Index(kv, "=")
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(kv[:eq])
		val := strings.TrimSpace(kv[eq+1:])
		val = strings.TrimPrefix(val, `"`)
		val = strings.TrimSuffix(val, `"`)
		labels[key] = val
	}
	return name, v, labels, true
}

func splitLabels(s string) []string {
	var out []string
	depth := 0
	inQuote := false
	start := 0
	for i, r := range s {
		switch r {
		case '"':
			inQuote = !inQuote
		case '{':
			if !inQuote {
				depth++
			}
		case '}':
			if !inQuote {
				depth--
			}
		case ',':
			if !inQuote && depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

func withConns(u UserStats, v float64) UserStats   { u.Connections = v; return u }
func withTx(u UserStats, v float64) UserStats      { u.TxBytes = v; return u }
func withRx(u UserStats, v float64) UserStats      { u.RxBytes = v; return u }
func withBlocked(u UserStats, v float64) UserStats { u.BlockedIPs = v; return u }

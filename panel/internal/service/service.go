// Package service 查询 telego systemd 服务状态（systemctl show 的轻量封装）。
// 只读操作，不启停服务——启停由 install.sh 的 mtp 命令负责，面板只展示。
package service

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// Status 是 systemctl show 的关键字段。
type Status struct {
	Active   string // active / inactive / failed
	Sub      string // running / dead / ...
	Since    string // 进入当前状态的时间
	PID      string
}

const unitName = "telego.service"

// Query 返回 telego 服务状态。systemd 不可用（如非 Linux、非 root 环境）
// 返回 err，由 HTTP 层降级为「未知」。
func Query() (*Status, error) {
	cmd := exec.Command("systemctl", "show", unitName,
		"--property=ActiveState,SubState,ActiveEnterTimestamp,MainPID", "--no-pager")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("systemctl show: %w", err)
	}
	st := &Status{}
	for _, line := range strings.Split(out.String(), "\n") {
		k, v, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		switch k {
		case "ActiveState":
			st.Active = v
		case "SubState":
			st.Sub = v
		case "ActiveEnterTimestamp":
			st.Since = v
		case "MainPID":
			st.PID = v
		}
	}
	return st, nil
}

// IsActive 便捷判断。
func (s *Status) IsActive() bool { return s != nil && s.Active == "active" }

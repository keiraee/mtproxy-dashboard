package server

import (
	"fmt"
	"os/exec"
	"strings"
)

// reloadTelego 触发 telego 配置热重载（SIGHUP）。
// telego 支持 SIGHUP 与文件监听两种热重载；SIGHUP 是显式即时信号。
// 面板通常以 root 跑（要读写 /srv/mtproxy 与 systemctl），systemctl reload 也可用，
// 但直接 SIGHUP 依赖更少、更快。
func reloadTelego() error {
	pid, err := telegoMainPID()
	if err != nil {
		return err
	}
	// kill -HUP <pid>：用 exec.Command 而非 syscall.Kill，避免引入 syscall 信号常量的平台差异
	out, err := exec.Command("kill", "-HUP", pid).CombinedOutput()
	if err != nil {
		return fmt.Errorf("SIGHUP telego pid %s: %v: %s", pid, err, string(out))
	}
	return nil
}

func telegoMainPID() (string, error) {
	out, err := exec.Command("systemctl", "show", "telego.service", "--property=MainPID", "--value").Output()
	if err != nil {
		return "", fmt.Errorf("systemctl show MainPID: %w", err)
	}
	pid := strings.TrimSpace(string(out))
	if pid == "" || pid == "0" {
		return "", fmt.Errorf("telego.service not running")
	}
	return pid, nil
}

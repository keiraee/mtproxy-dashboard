// mtproxy-dashboard 面板主入口。
//
// 用法：
//
//	panel -config /etc/mtproxy-dashboard/panel.toml   # 服务模式
//	panel -hash                                       # 生成面板密码 bcrypt 哈希（stdout）
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/keiraee/mtproxy-dashboard/panel/internal/config"
	"github.com/keiraee/mtproxy-dashboard/panel/internal/server"
)

func main() {
	cfgPath := flag.String("config", "/etc/mtproxy-dashboard/panel.toml", "panel config path")
	hashMode := flag.Bool("hash", false, "read password from stdin, print bcrypt hash")
	flag.Parse()

	if *hashMode {
		pw := os.Getenv("PANEL_PASSWORD")
		if pw == "" {
			fmt.Fprintln(os.Stderr, "set PANEL_PASSWORD env")
			os.Exit(2)
		}
		h, err := server.HashPassword(pw)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(h)
		return
	}

	cfg, err := config.LoadPanel(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if cfg.Auth.BcryptHash == "" || cfg.Auth.User == "" {
		log.Fatal("panel config missing auth.user / auth.bcrypt-hash; run `panel -hash` to generate")
	}
	if cfg.PublicHost == "" {
		log.Fatal("panel config missing public-host (the domain shown in tg:// links)")
	}

	srv := server.New(cfg)
	if err := srv.Run(); err != nil {
		log.Fatal(err)
	}
}

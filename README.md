# mtproxy-dashboard

Telegram MTProxy 一键部署 + Web 管理面板。基于 [telego](https://github.com/Scratch-net/telego)（已源码审计），纯 Go 单二进制面板，MiMo 视觉风格。

> 状态：**Phase 1 完成** — 面板核心/安装件/预编译二进制就绪，WSL 冒烟通过，待真机部署验证

## 已完成（Phase 1）

- Go 面板：登录会话 + Basic 双通道认证、用户增删（telego 配置写回 + SIGHUP 热重载）、tg:// 链接生成、Prometheus 指标刮取解析、MiMo 深浅主题 UI（登录页/状态卡/用户表/添加表单）
- 预编译二进制：telego + panel，linux amd64/arm64 四件，gzip + SHA256SUMS（telego 出自已审计源码 telego-audit/）
- 安装件：菜单式 install.sh（安装/状态/卸载）+ 核心安装逻辑 + systemd 单元（带硬化参数）+ Nginx 站点模板（追加式）
- 验证：go test 全绿 + WSL 实测 telego 启动/面板全链路 + 浏览器实测登录/加用户/暗色主题

## 架构

```
手机 Telegram ──tg://proxy?server=域名&port=443&secret=ee...──▶ 443 (telego FakeTLS)
浏览器 ──面板/伪装站点──▶ Nginx (443) ──▶ Go 面板 (127.0.0.1:8098)
                                          └─ 刮 telego Prometheus 指标 (127.0.0.1)
```

- **telego**：MTProxy 内核，FakeTLS(ee) + 探测转发，配置热重载（加用户不掉线）
- **Go 面板**：net/http + embed，零运行时依赖，~10MB 内存；用户管理 / tg:// 链接一键复制 / 流量统计
- **Nginx + certbot**：域名真证书自动申请续期；telego 未识别连接转发到此，探测者看到真实站点

## 目录

```
panel/          Go 面板（单二进制，UI 内嵌）
  web/          内嵌静态资源（tokens.css 等自托管，无 CDN 依赖）
install/        systemd 单元 + 安装脚本
bin/            预编译 telego（amd64/arm64，SHA256SUMS 校验）
fonts/          自托管 woff2 字体
tests/          安装脚本冒烟测试
```

## 部署目标

Debian/Ubuntu，512MB 内存可跑（全栈常驻 ~50MB）。国内服务器走 gh-proxy 镜像兜底。

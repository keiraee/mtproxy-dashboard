# mtproxy-dashboard

Telegram MTProxy 一键部署 + Web 管理面板。基于 [telego](https://github.com/Scratch-net/telego)（已源码审计），纯 Go 单二进制面板，MiMo 视觉风格。

> 状态：施工中（Phase 1）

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

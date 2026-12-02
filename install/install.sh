#!/bin/bash
# mtproxy-dashboard 安装器（Debian/Ubuntu）
# 用法：sudo bash install.sh install
# 交互菜单见根目录 install.sh（本文件是被它调用的核心安装逻辑）。
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=dns.sh
. "$REPO_ROOT/install/dns.sh"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64)  TG=telego-linux-amd64;  PN=panel-linux-amd64 ;;
  aarch64) TG=telego-linux-arm64;  PN=panel-linux-arm64 ;;
  *) echo "不支持的架构: $ARCH"; exit 1 ;;
esac

TELEGODIR=/srv/mtproxy/telego
PANELDIR=/srv/mtproxy/panel
PANELPORT=8098

log()  { echo -e "\033[1;32m[+]\033[0m $*"; }
warn() { echo -e "\033[1;33m[!]\033[0m $*"; }
die()  { echo -e "\033[1;31m[x]\033[0m $*"; exit 1; }

verify_hashes() {
  ( cd "$REPO_ROOT/bin" && sha256sum -c SHA256SUMS --quiet ) \
    || die "SHA256 校验失败，安装包损坏或被篡改，停止安装"
  log "二进制 SHA256 校验通过"
}

install_packages() {
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt-get install -y -qq nginx certbot python3-certbot-nginx python3-bcrypt >/dev/null
  log "nginx / certbot 依赖就绪"
}

install_telego() {
  mkdir -p "$TELEGODIR"
  gzip -dc "$REPO_ROOT/bin/$TG.gz" > "$TELEGODIR/telego"
  chmod 750 "$TELEGODIR/telego"
  # 生成 telego 初始配置（幂等：已有配置不动）
  if [ ! -f "$TELEGODIR/config.toml" ]; then
    MASK_HOST="${MASK_HOST:-www.microsoft.com}"
    BIND="${BIND_PORT:-443}"
    SECRET="$(head -c 16 /dev/urandom | xxd -p)"
    {
      echo "[general]"
      echo "bind-to = \"0.0.0.0:$BIND\""
      echo
      echo "[tls-fronting]"
      echo "mask-host = \"$MASK_HOST\""
      echo
      echo "[secrets]"
      echo "admin = \"$SECRET\""
    } > "$TELEGODIR/config.toml"
    chmod 600 "$TELEGODIR/config.toml"
    log "telego 配置已生成（初始用户 admin，mask=$MASK_HOST）"
  fi
  # systemd
  sed "s|ExecStart=.*|ExecStart=$TELEGODIR/telego run -c $TELEGODIR/config.toml|" \
      "$REPO_ROOT/install/telego.service" > /etc/systemd/system/telego.service
  systemctl daemon-reload
  systemctl enable --now telego.service
  log "telego 服务已启动"
}

install_panel() {
  mkdir -p "$PANELDIR" /etc/mtproxy-dashboard
  gzip -dc "$REPO_ROOT/bin/$PN.gz" > "$PANELDIR/panel"
  chmod 750 "$PANELDIR/panel"

  # 面板密码：已配置则复用，否则随机生成
  if [ -f /etc/mtproxy-dashboard/panel.toml ]; then
    log "面板配置已存在，跳过生成"
    return
  fi
  PANEL_USER="${PANEL_USER:-admin}"
  PANEL_PASS="$(head -c 15 /dev/urandom | base64 | tr -d '/+=' | head -c 20)"
  HASH="$("$PANELDIR/panel" -hash <<< "$PANEL_PASS")"
  DOMAIN="$DOMAIN"
  [ -n "$DOMAIN" ] || die "DOMAIN 未设置"
  cat > /etc/mtproxy-dashboard/panel.toml <<EOF
telego-config = "$TELEGODIR/config.toml"
public-host = "$DOMAIN"
public-port = 443
metrics-url = "http://127.0.0.1:9100/metrics"
listen = "127.0.0.1:$PANELPORT"

[auth]
user = "$PANEL_USER"
bcrypt-hash = "$HASH"
EOF
  chmod 600 /etc/mtproxy-dashboard/panel.toml
  sed "s|ExecStart=.*|ExecStart=$PANELDIR/panel -config /etc/mtproxy-dashboard/panel.toml|" \
      "$REPO_ROOT/install/mtproxy-dashboard.service" > /etc/systemd/system/mtproxy-dashboard.service
  systemctl daemon-reload
  systemctl enable --now mtproxy-dashboard.service
  log "面板已启动（用户 $PANEL_USER，密码 $PANEL_PASS，已写入 /root/.mtproxy-panel-credentials）"
  install -m 600 /dev/null /root/.mtproxy-panel-credentials
  echo "panel_url=https://$DOMAIN/" > /root/.mtproxy-panel-credentials
  echo "user=$PANEL_USER" >> /root/.mtproxy-panel-credentials
  echo "password=$PANEL_PASS" >> /root/.mtproxy-panel-credentials
}

install_nginx() {
  # 追加式站点：不覆盖已有配置
  CONF=/etc/nginx/sites-available/mtproxy.conf
  if [ -f "$CONF" ]; then
    log "nginx 站点已存在，跳过"
  else
    sed -e "s|__DOMAIN__|$DOMAIN|g" -e "s|__PANEL_PORT__|$PANELPORT|g" \
        "$REPO_ROOT/install/nginx-site.conf" > "$CONF"
    ln -sf "$CONF" /etc/nginx/sites-enabled/mtproxy.conf
  fi
  nginx -t || die "nginx 配置校验失败"

  # 证书：certbot --nginx 自动签发+续期；已有证书则跳过
  if [ ! -d "/etc/letsencrypt/live/$DOMAIN" ]; then
    certbot --nginx -d "$DOMAIN" --non-interactive --agree-tos \
      --register-unsafely-without-email -n \
      || certbot --nginx -d "$DOMAIN" --non-interactive --agree-tos -n -m "admin@$DOMAIN" \
      || die "certbot 签发失败（检查域名解析与 80 端口可达性）"
    log "Let's Encrypt 证书已签发（自动续期已挂 systemd timer）"
  else
    log "证书已存在，跳过签发"
  fi
  systemctl reload nginx
  log "nginx 已配置并重载"
}

open_firewall() {
  # ufw 仅在启用时管理；iptables 由云厂商安全组兜底（脚本不越权改）
  if command -v ufw >/dev/null && [ "$(ufw status | awk '{print $1}')" = "Status:" ]; then
    ufw allow 443/tcp >/dev/null 2>&1 || true
    ufw allow 80/tcp  >/dev/null 2>&1 || true
    log "ufw 已放行 80/443"
  fi
}

smoke() {
  sleep 1
  systemctl is-active --quiet telego.service          || die "telego 未启动"
  systemctl is-active --quiet mtproxy-dashboard.service || die "panel 未启动"
  curl -fsS "http://127.0.0.1:$PANELPORT/healthz" >/dev/null 2>&1 \
    || curl -fsS "http://127.0.0.1:$PANELPORT/" -o /dev/null || die "面板 HTTP 探活失败"
  log "冒烟通过"
  echo
  echo "================ 安装完成 ================"
  echo "面板地址 : https://$DOMAIN/   （凭据: /root/.mtproxy-panel-credentials）"
  echo "telego   : $TELEGODIR  (systemctl status telego)"
  echo "下一步   : 登录面板 → 添加用户 → 复制 tg:// 链接发给朋友"
  echo "=========================================="
}

case "${1:-help}" in
  install)
    verify_hashes
    install_packages
    setup_dns          # ← DNS 全自动（DuckDNS/Cloudflare/手动三档）
    install_telego
    install_panel
    install_nginx
    open_firewall
    smoke
    ;;
  *) die "用法: install.sh install";;
esac

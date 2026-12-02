#!/bin/bash
# mtproxy-dashboard 一键安装入口（菜单 + 非交互）
# 服务器上直接执行：
#   bash <(curl -fsSL https://github.com/keiraee/mtproxy-dashboard/releases/latest/download/install.sh) install
# 国内：
#   bash <(curl -fsSL https://gh-proxy.com/https://github.com/keiraee/mtproxy-dashboard/releases/latest/download/install.sh) install
set -euo pipefail

REPO_URL="https://github.com/keiraee/mtproxy-dashboard"
SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# 走 curl 管道执行时 SELF_DIR 是 /tmp，需要先落盘仓库
if [ ! -f "$SELF_DIR/install/install.sh" ]; then
  WORK="$(mktemp -d)"
  trap 'rm -rf "$WORK"' EXIT
  REF="${REPO_REF:-main}"
  URL="$REPO_URL/archive/refs/tags/$REF.tar.gz"
  # gh-proxy 兜底（国内）
  fetch() { curl -fsSL "$1" -o "$WORK/src.tgz"; }
  fetch "$URL" || fetch "https://gh-proxy.com/$URL" || {
    echo "[x] 源码下载失败（检查网络或 REPO_REF 版本号）"; exit 1;
  }
  tar -xzf "$WORK/src.tgz" -C "$WORK"
  SELF_DIR="$(echo "$WORK"/*)"
fi

log()  { echo -e "\033[1;32m[+]\033[0m $*"; }
warn() { echo -e "\033[1;33m[!]\033[0m $*"; }

menu() {
  cat <<'BANNER'
===========================================
   MTProxy Dashboard — Telegram 代理一键部署
===========================================
 1) 一键安装（telego + 面板 + nginx/证书）
 2) 状态查看
 3) 卸载
 q) 退出
BANNER
  read -rp "选择: " choice
  case "$choice" in
    1) do_install ;;
    2) do_status ;;
    3) do_uninstall ;;
    *) echo "bye" ;;
  esac
}

require_root() { [ "$(id -u)" = "0" ] || { echo "[x] 需要 root（sudo bash install.sh）"; exit 1; }; }

ask_domain() {
  if [ -n "${DOMAIN:-}" ]; then return; fi
  read -rp "面板/代理域名（须已解析到本机，如 proxy.example.com）: " DOMAIN
  [ -n "$DOMAIN" ] || { echo "[x] 域名必填"; exit 1; }
  # 简单校验：必须能解析回本机公网 IP（宽松：只查解析存在）
  if ! getent hosts "$DOMAIN" >/dev/null; then
    warn "$DOMAIN 无法解析，继续可能导致证书签发失败"
    read -rp "仍要继续? [y/N] " yn
    [ "${yn:-n}" = "y" ] || exit 1
  fi
}

do_install() {
  require_root
  ask_domain
  MASK_HOST="${MASK_HOST:-www.microsoft.com}" \
  BIND_PORT="${BIND_PORT:-443}" \
  PANEL_USER="${PANEL_USER:-admin}" \
  DOMAIN="$DOMAIN" \
    bash "$SELF_DIR/install/install.sh" install
}

do_status() {
  systemctl status telego --no-pager -l 2>/dev/null | head -5 || true
  systemctl status mtproxy-dashboard --no-pager -l 2>/dev/null | head -5 || true
  [ -f /root/.mtproxy-panel-credentials ] && cat /root/.mtproxy-panel-credentials
}

do_uninstall() {
  require_root
  systemctl disable --now telego mtproxy-dashboard 2>/dev/null || true
  rm -f /etc/systemd/system/telego.service /etc/systemd/system/mtproxy-dashboard.service
  rm -rf /srv/mtproxy /etc/mtproxy-dashboard /root/.mtproxy-panel-credentials
  rm -f /etc/nginx/sites-enabled/mtproxy.conf /etc/nginx/sites-available/mtproxy.conf
  nginx -t && systemctl reload nginx || true
  echo "[+] 已卸载（证书保留在 /etc/letsencrypt，如需清理手动删）"
}

case "${1:-menu}" in
  install) do_install ;;
  status)  do_status ;;
  uninstall) do_uninstall ;;
  menu) menu ;;
  *) menu ;;
esac

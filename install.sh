#!/bin/bash
# mtproxy-dashboard 一键安装入口（菜单 + 非交互）
# 服务器上直接执行：
#   bash <(curl -fsSL https://github.com/keiraee/mtproxy-dashboard/releases/latest/download/install.sh) install
# 国内：
#   bash <(curl -fsSL https://gh-proxy.com/https://github.com/keiraee/mtproxy-dashboard/releases/latest/download/install.sh) install
#
# 域名三档（全自动 DNS）：
#   1) DuckDNS 免费子域（默认）：只问子域前缀 + token，DNS/A 记录/证书全自动
#   2) 自有域名 + Cloudflare API Token：自动创建/更新 A 记录
#   3) 自有域名已手动解析：直接用
set -euo pipefail

REPO_URL="https://github.com/keiraee/mtproxy-dashboard"
DIST_ASSET="mtproxy-dist.tar.gz"
SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# 走 curl 管道执行时 SELF_DIR 是 /tmp：下载发行包（单一 tarball 资产）+ 哈希校验 + 解包
# 不再依赖 archive/refs 下载源码（分支改名/版本号都会炸），发行包跟着 release 走。
if [ ! -f "$SELF_DIR/install/install.sh" ]; then
  WORK="$(mktemp -d)"
  trap 'rm -rf "$WORK"' EXIT
  REF="${REPO_REF:-latest}"
  if [ "$REF" = "latest" ]; then
    BASE="$REPO_URL/releases/latest/download"
  else
    BASE="$REPO_URL/releases/download/$REF"
  fi
  fetch() { curl -fsSL "$1" -o "$2"; }
  fetch "$BASE/$DIST_ASSET" "$WORK/dist.tgz"     || fetch "https://gh-proxy.com/$BASE/$DIST_ASSET" "$WORK/dist.tgz"     || { echo "[x] 发行包下载失败（检查网络；国内确认 gh-proxy.com 可达）"; exit 1; }
  fetch "$BASE/$DIST_ASSET.sha256" "$WORK/dist.tgz.sha256"     || fetch "https://gh-proxy.com/$BASE/$DIST_ASSET.sha256" "$WORK/dist.tgz.sha256"     || { echo "[x] 校验文件下载失败"; exit 1; }
  # 哈希校验（sha256 文件格式：<hex>  <filename>）
  echo "$(awk '{print $1}' "$WORK/dist.tgz.sha256")  $WORK/dist.tgz" | sha256sum -c --quiet     || { echo "[x] 发行包 SHA256 校验失败，拒绝安装"; exit 1; }
  mkdir -p "$WORK/dist"
  tar -xzf "$WORK/dist.tgz" -C "$WORK/dist"
  SELF_DIR="$WORK/dist"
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
  # 已用环境变量给全的非交互路径直接放行
  if [ -n "${DOMAIN_MODE:-}" ]; then return; fi
  echo
  echo "域名来源（DNS 全自动，三选一）："
  echo "  1) DuckDNS 免费子域 【推荐】—— 只要一个 token，其余全自动"
  echo "  2) 自己的域名 + Cloudflare API Token —— 自动建/改 A 记录"
  echo "  3) 自己的域名，我已手动把 A 记录指向本机"
  read -rp "选择 [1/2/3，回车默认 1]: " dm
  case "${dm:-1}" in
    1)
      export DOMAIN_MODE=duckdns
      echo "  （没有 token？浏览器打开 duckdns.org 用 GitHub/Google 登录，首页就是 token）"
      read -rp "  子域前缀（如 myproxy，最终 = myproxy.duckdns.org）: " DD_SUB
      read -rp "  DuckDNS token: " DD_TOKEN
      [ -n "$DD_SUB" ] && [ -n "$DD_TOKEN" ] || { echo "[x] 子域和 token 必填"; exit 1; }
      export DD_SUB DD_TOKEN
      ;;
    2)
      export DOMAIN_MODE=cloudflare
      read -rp "  完整域名（如 proxy.example.com）: " DOMAIN
      read -rp "  Cloudflare Zone ID（该域名概览页右下角）: " CF_ZONE
      read -rp "  Cloudflare API Token（权限：Zone.DNS Edit）: " CF_TOKEN
      [ -n "$DOMAIN" ] && [ -n "$CF_ZONE" ] && [ -n "$CF_TOKEN" ] || { echo "[x] 三项必填"; exit 1; }
      export DOMAIN CF_ZONE CF_TOKEN
      ;;
    3)
      export DOMAIN_MODE=manual
      read -rp "  完整域名: " DOMAIN
      [ -n "$DOMAIN" ] || { echo "[x] 域名必填"; exit 1; }
      export DOMAIN
      ;;
    *) echo "[x] 无效选择"; exit 1 ;;
  esac
}

do_install() {
  require_root
  ask_domain
  MASK_HOST="${MASK_HOST:-www.microsoft.com}" \
  BIND_PORT="${BIND_PORT:-443}" \
  PANEL_USER="${PANEL_USER:-admin}" \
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

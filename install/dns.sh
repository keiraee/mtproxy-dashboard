#!/bin/bash
# dns.sh — DNS 自动配置（被 install/install.sh source）
# 依赖的环境变量由入口 install.sh 收集：
#   DOMAIN_MODE = duckdns | cloudflare | manual
#   duckdns    : DD_SUB + DD_TOKEN
#   cloudflare : DOMAIN + CF_ZONE + CF_TOKEN
#   manual     : DOMAIN
# 产出：DOMAIN（完整域名）、公网 IP 探测、A 记录就绪、DNS 传播确认。

log()  { printf '\033[1;36m[%s]\033[0m %s\n' "$(date '+%H:%M:%S')" "$*"; }
warn() { printf '\033[1;33m[WARN]\033[0m %s\n' "$*" >&2; }
die()  { printf '\033[1;31m[ERROR]\033[0m %s\n' "$*" >&2; exit 1; }

# detect_public_ip 探测本机公网 IPv4：多源交叉验证，两个源不一致就拒绝
detect_public_ip() {
  local ip1 ip2 ip3
  ip1="$(curl -fsS4 --max-time 8 https://api.ipify.org 2>/dev/null || true)"
  ip2="$(curl -fsS4 --max-time 8 https://ifconfig.me/ip 2>/dev/null || true)"
  ip3="$(curl -fsS4 --max-time 8 https://ipv4.icanhazip.com 2>/dev/null | tr -d '[:space:]' || true)"
  # 至少两个源可用且一致才采纳
  local count=0 ref=""
  for ip in "$ip1" "$ip2" "$ip3"; do
    [ -n "$ip" ] || continue
    if [ -z "$ref" ]; then ref="$ip"; fi
    [ "$ip" = "$ref" ] && count=$((count+1)) || true
  done
  [ "$count" -ge 2 ] || die "公网 IP 探测失败或多源不一致（$ip1 / $ip2 / $ip3），手动设 PUBLIC_IP 后重试"
  echo "$ref"
}

# wait_dns_propagation 等 DNS 解析到本机 IP（最多 90s，DuckDNS/CF 都秒级生效）
wait_dns_propagation() {
  local domain="$1" expect_ip="$2" tries=0
  while [ $tries -lt 18 ]; do
    local got
    got="$(getent ahostsv4 "$domain" 2>/dev/null | awk '{print $1; exit}')"
    if [ "$got" = "$expect_ip" ]; then
      log "DNS 已生效：$domain → $expect_ip"
      return 0
    fi
    tries=$((tries+1))
    sleep 5
  done
  warn "DNS 90s 内未生效（当前解析：${got:-无}）。可能影响证书签发，继续尝试…"
  return 0
}

# setup_dns_duckdns：DuckDNS 更新 + 完整域名产出
setup_dns_duckdns() {
  DOMAIN="${DD_SUB}.duckdns.org"
  log "DuckDNS 模式：$DOMAIN"
  PUBLIC_IP="${PUBLIC_IP:-$(detect_public_ip)}"
  log "公网 IP：$PUBLIC_IP"
  # DuckDNS update API：返回 OK 即成功
  local resp
  resp="$(curl -fsS --max-time 15 "https://www.duckdns.org/update?domains=${DD_SUB}&token=${DD_TOKEN}&ip=${PUBLIC_IP}" 2>/dev/null || true)"
  [ "$resp" = "OK" ] || die "DuckDNS 更新失败（检查子域/token；token 见 duckdns.org 首页）"
  log "DuckDNS A 记录已指向 $PUBLIC_IP"
  wait_dns_propagation "$DOMAIN" "$PUBLIC_IP"
}

# setup_dns_cloudflare：CF API v4 建/改 A 记录（proxied=false，MTProxy 是裸 TCP 必须 DNS only）
setup_dns_cloudflare() {
  log "Cloudflare 模式：$DOMAIN"
  PUBLIC_IP="${PUBLIC_IP:-$(detect_public_ip)}"
  log "公网 IP：$PUBLIC_IP"
  local auth=("Authorization: Bearer ${CF_TOKEN}" "Content-Type: application/json")
  # 已有记录则 PATCH，没有则 POST（幂等）
  local rec_id
  rec_id="$(curl -fsS --max-time 15 -H "${auth[0]}" -H "${auth[1]}" \
    "https://api.cloudflare.com/client/v4/zones/${CF_ZONE}/dns_records?type=A&name=${DOMAIN}" \
    | sed -n 's/.*"id":"\([a-f0-9]\{32\}\)".*/\1/p' | head -1)"
  local payload="{\"type\":\"A\",\"name\":\"${DOMAIN}\",\"content\":\"${PUBLIC_IP}\",\"ttl\":120,\"proxied\":false}"
  if [ -n "$rec_id" ]; then
    curl -fsS -X PUT --max-time 15 -H "${auth[0]}" -H "${auth[1]}" \
      -d "$payload" "https://api.cloudflare.com/client/v4/zones/${CF_ZONE}/dns_records/${rec_id}" >/dev/null \
      || die "CF A 记录更新失败（检查 token 权限 Zone.DNS Edit）"
    log "CF 已有 A 记录已更新（DNS only）"
  else
    curl -fsS -X POST --max-time 15 -H "${auth[0]}" -H "${auth[1]}" \
      -d "$payload" "https://api.cloudflare.com/client/v4/zones/${CF_ZONE}/dns_records" >/dev/null \
      || die "CF A 记录创建失败（检查 token 权限 Zone.DNS Edit）"
    log "CF A 记录已创建（DNS only）"
  fi
  wait_dns_propagation "$DOMAIN" "$PUBLIC_IP"
}

# setup_dns_manual：只验证解析已就位
setup_dns_manual() {
  log "手动模式：$DOMAIN"
  PUBLIC_IP="${PUBLIC_IP:-$(detect_public_ip)}"
  local got
  got="$(getent ahostsv4 "$DOMAIN" 2>/dev/null | awk '{print $1; exit}')"
  if [ "$got" = "$PUBLIC_IP" ]; then
    log "解析已生效：$DOMAIN → $got"
  else
    warn "$DOMAIN 当前解析到 ${got:-无}，与本机 $PUBLIC_IP 不一致"
    warn "证书签发可能失败。先去 DNS 服务商把 A 记录指好，回车继续 / Ctrl+C 中止"
    read -rp "继续? [y/N] " yn
    [ "${yn:-n}" = "y" ] || exit 1
  fi
}

# setup_dns 主入口
setup_dns() {
  case "$DOMAIN_MODE" in
    duckdns)    setup_dns_duckdns ;;
    cloudflare) setup_dns_cloudflare ;;
    manual)     setup_dns_manual ;;
    *) die "DOMAIN_MODE 未设置" ;;
  esac
  # 凭据留存（续期/重装用）
  mkdir -p /etc/mtproxy-dashboard
  cat > /etc/mtproxy-dashboard/dns.env <<EOF
DOMAIN_MODE=$DOMAIN_MODE
DOMAIN=$DOMAIN
DD_SUB=${DD_SUB:-}
DD_TOKEN=${DD_TOKEN:-}
CF_ZONE=${CF_ZONE:-}
CF_TOKEN=${CF_TOKEN:-}
EOF
  chmod 600 /etc/mtproxy-dashboard/dns.env
  log "DNS 凭据已存 /etc/mtproxy-dashboard/dns.env（600）"
}

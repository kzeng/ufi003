#!/bin/bash
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
cd "$(dirname "$0")"
sha256sum -c SHA256SUMS
[[ $EUID == 0 ]] || { echo 'Run with sudo'; exit 1; }
base=/usr/local/lib/ufi003-panel
umask 077
case "$1" in
check)
  uname -m
  ss -lnt '( sport = :80 or sport = :443 or sport = :18082 or sport = :2019 )'
  ./frpc -v
  ./caddy validate --config ./Caddyfile --adapter caddyfile
  systemctl is-active frps nginx caddy || true
  if command -v frps >/dev/null; then frps -v;fi
  ;;
visitor)
  if ! id ufi-tunnel >/dev/null 2>&1;then useradd -r -U -M -d /nonexistent -s /usr/sbin/nologin ufi-tunnel;fi
  [[ $(id -gn ufi-tunnel) == ufi-tunnel && $(getent passwd ufi-tunnel | cut -d: -f7) == /usr/sbin/nologin ]]
  ./frpc -v
  install -d -m 755 "$base"
  install -m 755 frpc "$base/frpc.new"
  mv -f "$base/frpc.new" "$base/frpc"
  install -m 755 tunnel.sh "$base/tunnel.sh"
  install -m 644 ufi003-frpc.service /etc/systemd/system/ufi003-frpc.service
  systemctl daemon-reload
  echo "Next: sudo $base/tunnel.sh cloud"
  ;;
https)
  command -v ss >/dev/null
  busy=$(ss -H -lnt '( sport = :80 or sport = :443 or sport = :2019 )')
  [[ -z $busy ]] || { echo 'Port already occupied. Keep your existing web server. See docs/07-panel.md.'; exit 1; }
  test -s /etc/ssl/certs/ca-certificates.crt
  systemctl is-active --quiet ufi003-frpc
  ss -H -lnt 'sport = :18082' | grep -q '127.0.0.1:18082'
  getent ahostsv4 ufi003.mitoto.cn
  ./caddy validate --config ./Caddyfile --adapter caddyfile
  read -rp 'Check the DNS result above, ports 80/443, account password and access policy. Type HTTPS to activate: ' go
  [[ $go == HTTPS ]] || exit 1
  if ! id ufi-caddy >/dev/null 2>&1;then useradd -r -U -M -d /var/lib/ufi003-caddy -s /usr/sbin/nologin ufi-caddy;fi
  [[ $(id -gn ufi-caddy) == ufi-caddy && $(getent passwd ufi-caddy | cut -d: -f7) == /usr/sbin/nologin ]]
  install -m 755 caddy "$base/caddy"
  install -m 644 Caddyfile "$base/Caddyfile"
  install -m 644 ufi003-caddy.service /etc/systemd/system/ufi003-caddy.service
  systemctl daemon-reload
  systemctl enable --now ufi003-caddy
  ;;
*) echo "Usage: sudo bash cloud.sh check|visitor|https"; exit 1;;
esac

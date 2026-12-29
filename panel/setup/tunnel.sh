#!/bin/bash
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
umask 077

# Render only the non-secret proxy definition. Used by the installer and tests.
proxy() {
 printf '[[proxies]]\nname = "ufi003-panel-https"\n'
 case "$1" in
  tcp) printf 'type = "tcp"\nremotePort = 443\n';;
  sni) printf 'type = "https"\ncustomDomains = ["ufi003.mitoto.cn"]\n';;
  *) return 1;;
 esac
 printf 'localIP = "127.0.0.1"\nlocalPort = 18443\n'
}
if [[ ${1:-} == --example ]]; then proxy "${2:-tcp}"; exit; fi
[[ $EUID == 0 && ${1:-} == board ]] || { echo 'Usage: sudo bash tunnel.sh board'; exit 1; }
base=/usr/local/lib/ufi003-panel
dir=/etc/ufi003-tunnel
test -s "$base/cacert.pem"
SSL_CERT_FILE="$base/cacert.pem" "$base/caddy" validate --config "$base/Caddyfile" --adapter caddyfile
read -rp 'Public 443 via frps [tcp=dedicated port / sni=vhostHTTPSPort]: ' mode
[[ $mode == tcp || $mode == sni ]] || exit 1
read -rp 'frps host (IP or DNS, no protocol): ' server
read -rp 'frps bindPort: ' port
[[ $server =~ ^[A-Za-z0-9.-]+$ && $port =~ ^[1-9][0-9]{0,4}$ && $port -lt 65536 ]] || exit 1
[[ $mode != tcp || $port != 443 ]] || { echo 'Dedicated TCP 443 must be free on frps.'; exit 1; }
read -rsp 'frps token (hidden): ' token;echo
[[ $token != *"'"* && $token =~ ^[[:graph:]]+$ ]] || { echo 'Use a nonempty token without whitespace or single quotes'; exit 1; }
read -rp 'Trusted frps CA file, or blank for unverified frps TLS: ' pem
if [[ -z $pem ]];then
 echo 'Without a trusted CA the frps identity is not verified.'
 read -rp 'Type ACCEPT to continue with unverified frps TLS: ' ans
 [[ $ans == ACCEPT ]] || exit 1
else
 test -s "$pem"
fi
install -d -m 750 -g ufi-tunnel "$dir"
tmp=$(mktemp "$dir/candidate.XXXXXXXX.toml")
trap 'rm -f "$tmp"' EXIT
{
 printf 'serverAddr = "%s"\nserverPort = %s\n' "$server" "$port"
 printf "auth.method = \"token\"\nauth.token = '%s'\n" "$token"
 echo 'loginFailExit = false'
 echo 'transport.tls.enable = true'
 if [[ -n $pem ]];then
  printf 'transport.tls.trustedCaFile = "%s/ca.pem"\ntransport.tls.serverName = "%s"\n' "$dir" "$server"
 fi
 proxy "$mode"
} > "$tmp"
unset token
"$base/frpc" verify -c "$tmp"
read -rp 'Confirm strong SSH password, DNS, 443 routing and public access (type ENABLE): ' ans
[[ $ans == ENABLE ]] || exit 1
if [[ -n $pem ]];then install -m 640 -g ufi-tunnel "$pem" "$dir/ca.pem.new"; mv -f "$dir/ca.pem.new" "$dir/ca.pem";fi
chgrp ufi-tunnel "$tmp"
chmod 640 "$tmp"
mv -f "$tmp" "$dir/frpc.toml"
touch "$dir/board-https"
systemctl enable ufi003-frpc
systemctl restart ufi003-frpc
echo 'Check the tunnel and certificate logs. HTTPS waits for clock synchronization.'

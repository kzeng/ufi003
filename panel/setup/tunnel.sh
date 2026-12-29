#!/bin/bash
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
umask 077
[[ $EUID == 0 && ( $1 == board || $1 == cloud ) ]] || { echo 'Usage: sudo bash tunnel.sh board|cloud'; exit 1; }
base=/usr/local/lib/ufi003-panel
dir=/etc/ufi003-tunnel
install -d -m 750 -g ufi-tunnel "$dir"
read -rp "frps host (IP or DNS, no protocol): " server
read -rp "frps bindPort: " port
[[ $server =~ ^[A-Za-z0-9.-]+$ && $port =~ ^[1-9][0-9]{0,4}$ && $port -lt 65536 ]] || exit 1
read -rsp "frps token (hidden): " token;echo
read -rsp "Shared STCP secret, same 64 hex characters on both sides: " secret;echo
[[ $secret =~ ^[0-9a-f]{64}$ && -n $token && $token != *"'"* && $token =~ ^[[:graph:]]+$ ]] || { echo 'Invalid secret or unsupported token (no whitespace or single quote)'; exit 1; }
read -rp "Path to trusted frps CA PEM, or leave blank for default frps TLS: " pem
if [[ -z $pem ]];then
 echo 'CA not supplied. The server certificate will not be verified. Use a private CA for production.'
 read -rp 'Type ACCEPT to continue without server verification: ' ans
 [[ $ans == ACCEPT ]] || exit 1
else
 test -s "$pem"
 install -m 640 -g ufi-tunnel "$pem" "$dir/ca.pem"
fi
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
 if [[ $1 == board ]];then
  cat <<'EOF'
[[proxies]]
type = "stcp"
name = "ufi003-panel"
localIP = "127.0.0.1"
localPort = 18081
EOF
 else
  cat <<'EOF'
[[visitors]]
type = "stcp"
name = "ufi003-visitor"
serverName = "ufi003-panel"
bindAddr = "127.0.0.1"
bindPort = 18082
EOF
 fi
 printf 'secretKey = "%s"\ntransport.useEncryption = true\n' "$secret"
} > "$tmp"
unset token secret
"$base/frpc" verify -c "$tmp"
read -rp "Confirm SSH password has been changed and enable this tunnel (type ENABLE): " ans
[[ $ans == ENABLE ]] || exit 1
chgrp ufi-tunnel "$tmp"
chmod 640 "$tmp"
mv -f "$tmp" "$dir/frpc.toml"
systemctl enable ufi003-frpc
systemctl restart ufi003-frpc

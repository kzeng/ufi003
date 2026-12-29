#!/bin/bash
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
cd "$(dirname "$0")"
[[ $EUID == 0 && $(uname -m) == aarch64 ]] || { echo 'Run as root on ARM64 Linux'; exit 1; }
sha256sum -c SHA256SUMS
for cmd in useradd ssh visudo sudo sha256sum systemctl;do command -v "$cmd" >/dev/null; done
test -s /etc/ssh/ssh_host_ed25519_key.pub
test -f /usr/share/zoneinfo/Asia/Shanghai
umask 077
base=/usr/local/lib/ufi003-panel
cfg=/etc/ufi003-panel
[[ $# == 0 || ( $# == 1 && ${1:-} == --https-only ) ]] || exit 1
if [[ ${1:-} == --https-only ]]; then
 test -x "$base/ufi003-panel"
 test -s "$cfg/admin.key"
fi
if systemctl is-active --quiet ufi003-frpc && [[ ! -f /etc/ufi003-tunnel/board-https ]];then
 echo 'Legacy tunnel active. Stop it before migrating.'
 exit 1
fi
SSL_CERT_FILE="$PWD/cacert.pem" ./caddy validate --config "$PWD/Caddyfile" --adapter caddyfile
for u in ufi-panel ufi-tunnel ufi-caddy;do
 if ! id "$u" >/dev/null 2>&1;then useradd -r -U -M -d /nonexistent -s /usr/sbin/nologin "$u";fi
 [[ $(id -gn "$u") == "$u" && $(getent passwd "$u" | cut -d: -f7) == /usr/sbin/nologin ]] || exit 1
done
install -d -m 755 "$base"
install -d -m 750 -g ufi-panel "$cfg"
for bin in frpc caddy;do
 install -m 755 "$bin" "$base/$bin.new"
 mv -f "$base/$bin.new" "$base/$bin"
done
install -m 644 Caddyfile cacert.pem "$base/"
install -m 755 tunnel.sh start-https.sh set-admin-key.sh "$base/"
install -m 644 ufi003-caddy.service ufi003-frpc.service /etc/systemd/system/
systemctl daemon-reload
"$base/frpc" -v
"$base/caddy" version
if [[ ${1:-} == --https-only ]]; then
 echo 'HTTPS components installed. Run tunnel.sh board after checking frps and DNS.'
 exit 0
fi
for bin in ufi003-panel ttyd;do
 install -m 755 "$bin" "$base/$bin.new"
 mv -f "$base/$bin.new" "$base/$bin"
done
"$base/ttyd" --version
if [[ ! -e $cfg/admin.key ]];then
 "$base/ufi003-panel" -keygen > "$cfg/admin.key"
fi
[[ $(wc -c < "$cfg/admin.key") -ge 13 && $(wc -c < "$cfg/admin.key") -le 129 ]]
tr -d '\n' < "$cfg/admin.key" | sha256sum | cut -d' ' -f1 > "$cfg/key.sha256"
awk '{print "127.0.0.1",$1,$2}' /etc/ssh/ssh_host_ed25519_key.pub > "$cfg/ssh_hosts"
chgrp ufi-panel "$cfg/key.sha256" "$cfg/ssh_hosts"
chmod 640 "$cfg/key.sha256" "$cfg/ssh_hosts"
chmod 600 "$cfg/admin.key"
printf '%s\n' 'ufi-panel ALL=(root) NOPASSWD: /usr/bin/systemctl --no-block reboot, /usr/bin/cat /run/ufi003/state' > "$cfg/policy"
visudo -cf "$cfg/policy"
install -m 440 "$cfg/policy" /etc/sudoers.d/ufi003-panel
for unit in ufi003-panel ufi003-console;do
 install -m 644 "$unit.service" "/etc/systemd/system/$unit.service"
done
systemctl daemon-reload
if dpkg-query -W -f='${db:Status-Status}' python3-venv 2>/dev/null | grep -qx installed; then
 bash python.sh
else
 echo "Python scripts unavailable until python3-venv is installed and python.sh is run."
fi
systemctl enable ufi003-panel
systemctl restart ufi003-console ufi003-panel
sleep 2
systemctl is-active ufi003-console ufi003-panel
echo 'Panel installed on loopback. Tunnel activation is a separate action.'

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
for u in ufi-panel ufi-tunnel;do
 if ! id "$u" >/dev/null 2>&1;then useradd -r -U -M -d /nonexistent -s /usr/sbin/nologin "$u";fi
 [[ $(id -gn "$u") == "$u" && $(getent passwd "$u" | cut -d: -f7) == /usr/sbin/nologin ]] || exit 1
done
install -d -m 755 "$base"
install -d -m 750 -g ufi-panel "$cfg"
for bin in ufi003-panel ttyd frpc;do
 install -m 755 "$bin" "$base/$bin.new"
 mv -f "$base/$bin.new" "$base/$bin"
done
"$base/ttyd" --version
"$base/frpc" -v
if [[ ! -e $cfg/admin.key ]];then
 "$base/ufi003-panel" -keygen > "$cfg/admin.key"
fi
[[ $(wc -c < "$cfg/admin.key") == 65 ]]
tr -d '\n' < "$cfg/admin.key" | sha256sum | cut -d' ' -f1 > "$cfg/key.sha256"
awk '{print "127.0.0.1",$1,$2}' /etc/ssh/ssh_host_ed25519_key.pub > "$cfg/ssh_hosts"
chgrp ufi-panel "$cfg/key.sha256" "$cfg/ssh_hosts"
chmod 640 "$cfg/key.sha256" "$cfg/ssh_hosts"
chmod 600 "$cfg/admin.key"
printf '%s\n' 'ufi-panel ALL=(root) NOPASSWD: /usr/bin/systemctl --no-block reboot, /usr/bin/cat /run/ufi003/state' > "$cfg/policy"
visudo -cf "$cfg/policy"
install -m 440 "$cfg/policy" /etc/sudoers.d/ufi003-panel
for unit in ufi003-panel ufi003-console ufi003-frpc;do
 install -m 644 "$unit.service" "/etc/systemd/system/$unit.service"
done
install -m 755 tunnel.sh "$base/tunnel.sh"
systemctl daemon-reload
systemctl enable ufi003-panel
systemctl restart ufi003-console ufi003-panel
sleep 2
systemctl is-active ufi003-console ufi003-panel
echo 'Panel installed on loopback. Tunnel activation is a separate action.'

#!/bin/bash
# Run after installing the panel and Debian's python3-venv.
set -euo pipefail
cd "$(dirname "$0")"
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
[[ $EUID == 0 ]]
id ufi-panel >/dev/null
umask 022
if ! id ufi-python >/dev/null 2>&1; then
 useradd -r -U -M -d /var/lib/ufi003-python -s /usr/sbin/nologin ufi-python
fi
[[ $(id -Gn ufi-python) == ufi-python && $(getent passwd ufi-python | cut -d: -f7) == /usr/sbin/nologin ]]
envdir=/opt/ufi003-python
if [[ ! -x $envdir/bin/pip ]]; then
 python3 -I -m venv --system-site-packages "$envdir"
fi
"$envdir/bin/python" -I -V
install -d -o ufi-panel -g ufi-python -m 2750 /var/lib/ufi003-scripts
printf '%s\n' 'd /run/ufi003-python 0750 root ufi-panel -' 'f /run/ufi003-python/output.log 0640 root ufi-panel -' > /etc/tmpfiles.d/ufi003-python.conf
systemd-tmpfiles --create /etc/tmpfiles.d/ufi003-python.conf
install -m 644 ufi003-python.service /etc/systemd/system/
policy=/etc/ufi003-panel/python-policy
printf '%s\n' 'ufi-panel ALL=(root) NOPASSWD: /usr/bin/systemctl start ufi003-python.service, /usr/bin/systemctl stop ufi003-python.service' > "$policy"
visudo -cf "$policy"
install -m 440 "$policy" /etc/sudoers.d/ufi003-python
systemctl daemon-reload
echo 'Python worker ready.'

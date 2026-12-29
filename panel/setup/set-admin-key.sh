#!/bin/bash
set -euo pipefail
export LC_ALL=C
[[ $EUID == 0 ]] || { echo 'Run with sudo.' >&2; exit 1; }
cfg=/etc/ufi003-panel
[[ -d $cfg && -f $cfg/key.sha256 ]] || { echo 'Panel is not installed.' >&2; exit 1; }
IFS= read -r -s -p 'New panel password: ' key </dev/tty
printf '\n' >/dev/tty
IFS= read -r -s -p 'Confirm password: ' confirm </dev/tty
printf '\n' >/dev/tty
if [[ $key != "$confirm" || ${#key} -lt 12 || ${#key} -gt 128 ]]; then
  unset key confirm
  echo 'Passwords must match and contain 12 to 128 bytes.' >&2
  exit 1
fi
umask 077
printf '%s\n' "$key" > "$cfg/admin.key.new"
printf '%s' "$key" | sha256sum | cut -d' ' -f1 > "$cfg/key.sha256.new"
unset key confirm
chown root:root "$cfg/admin.key.new"
chown root:ufi-panel "$cfg/key.sha256.new"
chmod 600 "$cfg/admin.key.new"
chmod 640 "$cfg/key.sha256.new"
mv -f "$cfg/admin.key.new" "$cfg/admin.key"
mv -f "$cfg/key.sha256.new" "$cfg/key.sha256"
systemctl restart ufi003-panel
echo 'Panel password updated.'

#!/bin/bash
set -euo pipefail
export PATH=/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C.UTF-8
umask 077
unit=ufi003-portal.service
bin=/usr/local/sbin/ufi003-portal
cfg=/etc/ufi003
unitfile=/etc/systemd/system/$unit
die() { echo "$*" >&2; exit 1; }
[[ $EUID == 0 ]] || die 'Run with sudo on the board.'
case "${1:-}" in
status)
    systemctl is-enabled "$unit" || true
    systemctl is-active "$unit" || true
    if [[ -r /run/ufi003/state ]]; then cat /run/ufi003/state; fi
    ip -br -4 addr
    ip -4 route show default
    nmcli -f DEVICE,TYPE,STATE,CONNECTION device status
    ls -1 /sys/class/leds || true
    journalctl -u "$unit" --no-pager -n 15 || true
    exit 0 ;;
install|remove|led-test|password|pause|resume) ;;
*) die "Usage: $0 install|status|remove|led-test|password|pause|resume" ;;
esac
[[ $(uname -m) == aarch64 ]] || die 'Requires Linux ARM64.'
ip -4 -o addr show dev usb0 | grep -q ' 192\.168\.5\.1/24 ' || die 'Check USB maintenance network first.'
exec 9>/run/ufi003-wifi.lock
flock -n 9 || die 'WiFi maintenance in progress.'
if [[ $1 == install ]]; then
    for cmd in dnsmasq nmcli systemctl sha256sum install; do command -v "$cmd" >/dev/null || die "Missing $cmd"; done
    [[ $(nmcli -g connection.interface-name con show id hotspot) == wlan0 ]] || die 'Check original hotspot.'
    [[ $(nmcli -g 802-11-wireless.mode con show id hotspot) == ap ]] || die 'Not an AP.'
    [[ -d /etc/NetworkManager/system-connections ]] || die 'Missing NetworkManager keyfiles.'
    cd "$(dirname "$0")"
    sha256sum -c SHA256SUMS
    install -d -m 700 "$cfg"
    if [[ ! -f $cfg/original-auto ]]; then
        auto=$(nmcli -g connection.autoconnect con show id hotspot)
        [[ $auto == yes || $auto == no ]] || die 'Invalid autoconnect value.'
        printf '%s\n' "$auto" > "$cfg/original-auto"
    fi
    install -d -m 755 /usr/local/sbin
    install -m 755 ufi003-portal "$bin.new"
    mv -f "$bin.new" "$bin"
    install -m 644 "$unit" "$unitfile"
    install -m 755 manage.sh /usr/local/sbin/ufi003-manage
    systemctl daemon-reload
    nmcli con modify id hotspot connection.autoconnect no
    if ! systemctl enable "$unit" || ! systemctl restart "$unit"; then
        systemctl disable --now "$unit" || true
        nmcli con modify id hotspot connection.autoconnect "$(cat "$cfg/original-auto")"
        nmcli con up id hotspot ifname wlan0 || true
        die 'Could not start service.'
    fi
    echo 'Service started. Check status in about one minute.'
    exit 0
fi
[[ -f $cfg/original-auto && -e $unitfile ]] || die 'Install the service first.'
case "$1" in
pause) systemctl stop "$unit" ;;
resume) systemctl restart "$unit" ;;
led-test)
    active=$(systemctl is-active "$unit" || true)
    systemctl stop "$unit"
    if [[ $active == active ]]; then trap 'systemctl start "$unit"' EXIT; fi
    "$bin" -led-test ;;
password)
    read -r -s -p 'New setup AP password (8-63 ASCII, no spaces): ' pass </dev/tty
    echo
    read -r -s -p 'Repeat: ' again </dev/tty
    echo
    export LC_ALL=C
    [[ $pass == "$again" && $pass =~ ^[[:graph:]]{8,63}$ ]] || die 'Use 8-63 ASCII characters without spaces, matching twice.'
    printf '%s\n' "$pass" > "$cfg/ap-password.new"
    mv -f "$cfg/ap-password.new" "$cfg/ap-password"
    unset pass again
    systemctl restart "$unit" ;;
remove)
    auto=$(cat "$cfg/original-auto")
    [[ $auto == yes || $auto == no ]] || die 'Invalid saved state.'
    systemctl disable --now "$unit"
    nmcli con modify id hotspot connection.autoconnect "$auto"
    if [[ $auto == yes ]]; then nmcli con up id hotspot ifname wlan0; fi
    rm -f "$unitfile" "$bin" /usr/local/sbin/ufi003-manage "$cfg/original-auto"
    systemctl daemon-reload
    echo 'Removed. Retained saved WiFi profiles and local settings under /etc/ufi003.' ;;
esac

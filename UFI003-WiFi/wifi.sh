#!/bin/bash
# Executed in an SSH terminal with sudo. No Wi-Fi secrets in arguments or logs.
set -euo pipefail
export LC_ALL=C.UTF-8 PATH=/usr/sbin:/usr/bin:/sbin:/bin
export PAGER=cat
die() { echo "$*" >&2; exit 1; }
nm() { nmcli --colors no "$@"; }
home=ufi003-home
[[ $EUID == 0 ]] || die '需要 sudo 权限。'
if systemctl is-active --quiet ufi003-portal.service; then
    die '手机配网服务正在管理 wlan0。请先通过 USB 执行 sudo ufi003-manage pause，维护结束后运行 sudo ufi003-manage resume。'
fi
umask 077
exec 9>/run/ufi003-wifi.lock
flock -n 9 || die '已有一个配置窗口正在运行。'
ip -4 -o addr show dev usb0 | grep -q ' 192\.168\.5\.1/24 ' || die '未识别到预期 USB 网络，停止操作。'
ap=$(nm -g connection.uuid con show id hotspot) || die '没有找到原热点配置 hotspot。'
[[ $ap =~ ^[a-f0-9-]{36}$ ]] || die '热点配置不唯一。'
[[ $(nm -g connection.interface-name con show uuid "$ap") == wlan0 ]] || die '热点接口不匹配。'
[[ $(nm -g 802-11-wireless.mode con show uuid "$ap") == ap ]] || die 'hotspot 不是热点模式。'
saved=$(nm -g connection.uuid con show id "$home" 2>/dev/null || true)
if [[ -n $saved ]]; then
    [[ $saved =~ ^[a-f0-9-]{36}$ ]] || die '家庭配置不唯一。'
    [[ $(nm -g connection.interface-name con show uuid "$saved") == wlan0 ]] || die '家庭配置接口不匹配。'
fi
current() { nm -t -f DEVICE,UUID con show --active | awk -F: '$1=="wlan0" {print $2}'; }
status() {
    echo '当前网络'
    nm -f DEVICE,TYPE,STATE,CONNECTION device status
    ip -br -4 addr show dev wlan0
    ip -4 route show default
    if [[ $(current) == "$ap" ]]; then
        echo '当前为热点模式。USB 登录地址为 192.168.5.1。'
        return 0
    fi
    local addr route
    addr=$(ip -4 -o addr show dev wlan0 scope global | awk 'NR==1 {split($4,a,"/"); print a[1]}')
    if [[ -z $addr ]]; then echo 'wlan0 尚未获得 IPv4 地址。'; return 0; fi
    echo "同一局域网的 SSH 命令为 ssh user@$addr"
    route=$(ip -4 route get 1.1.1.1 2>/dev/null || true)
    if [[ " $route " != *' dev wlan0 '* ]]; then
        echo '未检测到经 wlan0 的外网路由。'
    elif ! timeout 8 getent ahostsv4 deb.debian.org >/dev/null; then
        echo '已获得无线地址，但 DNS 查询失败。'
    elif timeout 8 bash -c 'exec 3<>/dev/tcp/deb.debian.org/443'; then
        echo '通过。IPv4 出口是 wlan0，DNS 与 deb.debian.org 的 TCP 443 端口可用。'
    else
        echo 'DNS 正常，但未能连接 deb.debian.org 的 TCP 443 端口。'
    fi
}
activate_ap() {
    nm con mod uuid "$ap" connection.autoconnect yes
    nm -w 35 con up uuid "$ap" ifname wlan0
    if [[ -n $saved ]]; then nm con mod uuid "$saved" connection.autoconnect no; fi
    echo '已恢复原热点及其开机自启，USB 连接保持不变。'
}
echo 'UFI003 家庭网络   |   USB 维护地址 192.168.5.1'
echo '1  连接家庭 WiFi 并开机自动连接（已保存时直接重新连接）'
echo '2  查看当前地址和联网状态'
echo '3  恢复原热点，保留家庭配置'
echo '4  忘记本工具保存的家庭网络并恢复热点'
echo '0  退出'
read -r -p '请选择 [0-4]  ' op
case "$op" in
    0) exit 0 ;;
    2) status; exit 0 ;;
    3) activate_ap; exit 0 ;;
    4)
        [[ -n $saved ]] || die '没有保存过家庭网络。'
        read -r -p '确认删除家庭配置并切回热点？请输入 YES  ' answer
        [[ $answer == YES ]] || exit 0
        activate_ap
        nm con delete uuid "$saved"
        exit 0 ;;
    1) ;;
    *) die '选项无效，未修改配置。' ;;
esac
echo '切换期间原热点会暂停。请保持 USB 供电，确认路由器不使用 192.168.5.0/24。'
read -r -p '继续请按 y 再回车  ' ok
[[ $ok == y || $ok == Y ]] || exit 0
previous=$(current)
[[ -z $previous || $previous == -- || $previous == "$ap" || $previous == "$saved" ]] || die 'wlan0 正在使用其他配置，已停止。'
ap_auto=$(nm -g connection.autoconnect con show uuid "$ap")
if [[ -n $saved ]]; then saved_auto=$(nm -g connection.autoconnect con show uuid "$saved"); fi
fresh=''
rollback() {
    trap - EXIT INT HUP TERM
    set +e
    echo '未完成连接，正在尝试恢复原配置。'
    if [[ -n $fresh ]]; then nm con delete uuid "$fresh" >/dev/null 2>&1; fi
    nm con mod uuid "$ap" connection.autoconnect "$ap_auto"
    if [[ -n $saved ]]; then nm con mod uuid "$saved" connection.autoconnect "$saved_auto"; fi
    local target=$ap
    if [[ -n $saved && $previous == "$saved" ]]; then target=$saved; fi
    nm -w 30 con up uuid "$target" ifname wlan0 || echo '自动恢复失败，请通过 USB 再运行选项 3。'
}
trap rollback EXIT
trap 'exit 1' INT HUP TERM
if [[ -n $saved ]]; then
    target=$saved
    nm -w 60 con up uuid "$target" ifname wlan0
else
    if [[ $previous == "$ap" ]]; then nm -w 15 device disconnect wlan0; fi
    echo '正在扫描附近的 WPA2 个人网络…'
    names=()
    for attempt in 1 2; do
        sleep 2
        list=$(nm -w 20 -t -e no -f SSID,SECURITY device wifi list ifname wlan0 --rescan yes) || continue
        while IFS= read -r line; do
            security=${line##*:}
            ssid=${line%:*}
            [[ -n $ssid && $ssid != -- && $security == *WPA2* && $security != *802.1X* ]] || continue
            names+=("$ssid")
            printf '%3d   %q   [%s]\n' "${#names[@]}" "$ssid" "$security"
        done <<< "$list"
        if (( ${#names[@]} )); then break; fi
    done
    (( ${#names[@]} )) || die '没有发现可用网络。请确认 2.4 GHz 和 WPA2 个人模式已开启。'
    read -r -p '输入家庭网络的序号（0 取消）  ' n
    [[ $n =~ ^[1-9][0-9]{0,3}$ ]] && (( n <= ${#names[@]} )) || die '已取消或序号无效。'
    fresh=$(cat /proc/sys/kernel/random/uuid)
    target=$fresh
    nm con add type wifi ifname wlan0 con-name "$home" connection.uuid "$target" \
        ssid "${names[n-1]}" 802-11-wireless.mode infrastructure \
        wifi-sec.key-mgmt wpa-psk wifi-sec.psk-flags 0 \
        connection.autoconnect no ipv4.method auto ipv4.may-fail no ipv6.method auto
    echo '请在下面的 Password 或 psk 提示处输入家里的 WiFi 密码。'
    nm --ask -w 90 con up uuid "$target" ifname wlan0
    stored=no
    for profile in /etc/NetworkManager/system-connections/*.nmconnection; do
        if grep -Fqx "uuid=$target" "$profile" && grep -q '^psk=.' "$profile"; then stored=yes; break; fi
    done
    [[ $stored == yes ]] || die '未确认家庭配置已持久保存，取消切换。'
fi
[[ $(current) == "$target" ]] || die '实际连接与所选配置不一致。'
ip -4 -o addr show dev wlan0 scope global | grep -q ' inet ' || die '路由器没有分配 IPv4 地址。'
if ip -4 route show dev wlan0 | grep -q '^192\.168\.5\.0/24 '; then die '家庭网络与 USB 网段冲突。'; fi
ip -4 route show dev wlan0 | grep -q '^default ' || die '未收到路由器的默认网关。'
nm con mod uuid "$target" connection.autoconnect yes connection.autoconnect-priority 100
nm con mod uuid "$ap" connection.autoconnect no
trap - EXIT INT HUP TERM
echo '已连到家庭路由器，已启用开机自动连接。需要切回热点时运行选项 3。'
status

# UFI003 工具箱 · Ubuntu 22.04

> 本页描述旧的 USB 配网菜单。若已安装 [板端自动配网服务](../docs/05-portal.md)，手机可直接配网。使用旧菜单前先在板上运行 `sudo /usr/local/sbin/ufi003-manage pause`，完成后运行 `sudo /usr/local/sbin/ufi003-manage resume`。

在 Ubuntu 电脑的终端运行，板子继续使用 Debian。工具使用系统 Python 3、Bash、OpenSSH 客户端和 iproute2，无需 pip。配网时不需要电脑先联网，也不需要在 Ubuntu 端用 sudo 运行启动器。若精简系统缺少组件，可在有网络时执行 `sudo apt install python3 bash openssh-client iproute2`。

## 打开工具箱

正常插入电脑 USB 数据口，保持按键松开。等约半分钟。若拿到的是自用压缩包，在它所在的目录打开终端。

```bash
tar -xzf UFI003-Ubuntu-22.04.tar.gz
cd UFI003-Ubuntu-22.04
python3 ufi003.py --check
python3 ufi003.py --usb
```

从 GitHub 克隆后进入仓库里的 `UFI003-WiFi`，无需解压。自用包包含原板已核对的公钥文件。公开仓库省略此文件，需从原工具目录复制可信的 `known_hosts`，或运行 `python3 ufi003.py --pair`。配对仅适用于首次绑定，请用原电脑的可信记录核对指纹后再输入 yes。可在原工具目录执行 `ssh-keygen -lf known_hosts` 查看记录。若指纹不符，停止连接并核对设备及系统。

## 首次配网

1. 确认家中路由器已开启可见的 2.4 GHz WPA2 个人网络。双频同名也可尝试。隐藏、开放、企业或纯 WPA3 网络不在菜单范围内。家庭网段不能与 USB 的 `192.168.5.0/24` 重叠。
2. 运行 `python3 ufi003.py`。第一次密码提示是板上 Debian 用户 `user` 的密码。
3. 选择 1，输入 y。原热点暂停后，按序号选择家里的 WiFi，在 Password 或 psk 提示处输入 WiFi 密码。密码由板端 NetworkManager 处理并保存在板子上。
4. 记录分配给 `wlan0` 的地址。在同一局域网另一台设备上执行工具显示的 SSH 命令，首次连接也要核对主机指纹。无线连接成功后，原热点保留但不再自动启动。
5. 验证独立运行时，通过 `python3 ufi003.py --ssh` 登录，执行 `sudo poweroff`。等关机完成后再拔下，换稳定 USB 电源正常开机。等约一分钟，在路由器设备列表确认地址，再通过无线地址登录。路由器可能重新分配地址，可在路由器里设置 DHCP 地址保留。

## 日常维护

| 命令 | 作用 |
| --- | --- |
| `python3 ufi003.py` | 启动 WiFi 菜单。选 1 配网或重新连接，选 2 查看无线地址及联网情况 |
| `python3 ufi003.py --info` | 查看板子内核、内存、磁盘、IP、路由与失败服务 |
| `python3 ufi003.py --ssh` | 打开 USB SSH 终端 |
| `python3 ufi003.py --check` | 不联网，检查本机工具、Bash 语法、SSH 参数与本地公钥文件 |
| `python3 ufi003.py --usb` | 检查到 192.168.5.1 的路由、接口、TCP 22，不登录 |
| `python3 ufi003.py --pair` | 仅在没有绑定时人工核对主机公钥 |

## 恢复与排查

启用方案 B 时，板端服务会在已保存网络不可用时自动开热点并定期重连。以下手动恢复步骤适用于只使用旧工具或已暂停服务的情况。

- 选 3 恢复原热点及其自动启动，保留家庭配置。换路由器或改密码时选 4，输入 YES 忘记本工具创建的家庭配置，再重新运行选 1。
- 首次连接失败会尝试恢复热点。意外断电或强制关闭终端可能中断恢复。可通过 USB 重开工具选 3，或登录板子执行 `sudo nmcli connection up id hotspot ifname wlan0` 临时恢复。
- 若 USB 诊断失败，检查数据口、USB 网卡的 IPv4 自动获取和网段冲突。用 `ip -br -4 addr` 查看 Ubuntu 网卡是否获得 192.168.5.x。工具不会更改电脑网络。
- 联网检测使用无线默认路由、DNS 及 deb.debian.org 的 TCP 443 端口。单个站点不可达时也请检查路由器和外网限制。

参考 [Ubuntu 22.04 OpenSSH](https://manpages.ubuntu.com/manpages/jammy/man1/ssh.1.html) 和 [Debian 12 nmcli](https://manpages.debian.org/bookworm/network-manager/nmcli.1.en.html)。

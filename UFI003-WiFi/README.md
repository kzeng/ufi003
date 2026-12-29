# UFI003 家庭 WiFi 设置 · Windows

> 本页描述旧的 USB 配网菜单。若已安装 [板端自动配网服务](../docs/05-portal.md)，手机可直接配网。使用旧菜单前先在板上运行 `sudo /usr/local/sbin/ufi003-manage pause`，完成后运行 `sudo /usr/local/sbin/ufi003-manage resume`。

适用这块运行 Debian 12 的 UFI003。整个文件夹可以复制，保留同目录的 Setup-WiFi.cmd、wifi.sh 和 known_hosts。使用 Windows 自带的 OpenSSH 客户端，无需管理员权限。工具会核对板子的 SSH 主机密钥，脚本在板端执行前会先通过 bash -n 检查。

> GitHub 仓库未附带 known_hosts。Windows 启动器校验原板公钥文件的摘要，请从原工具目录原样复制该文件。其他设备可参考 [Ubuntu 的首次绑定流程](README-Ubuntu.md)。

## 在家首次连接

1. 确认家里的路由器开启了可见的 2.4 GHz WPA2 个人网络，双频同名或 WPA2/WPA3 混合模式也可以尝试。工具仅列出扫描到的含 WPA2 的个人网络，不处理隐藏网络、纯 WPA3、企业或开放网络。若路由器的局域网也使用 192.168.5.0/24，请先解决与 USB 的网段冲突。
2. 正常插入电脑 USB 口，不按板子按键。等约半分钟，双击 Setup-WiFi.cmd。第一次密码提示对应 Debian 的 user 登录密码。
3. 选 1，输入 y 确认。热点会暂停。按序号选择家庭 WiFi，在 Password 或 psk 提示处输入路由器的无线密码。两个密码都在本机终端输入，WiFi 密码通过 SSH 交给板上的 NetworkManager 保存。无需把密码发给任何人。
4. 记下工具显示的无线 IPv4 地址。在同一路由器下的另一台电脑或手机 SSH 客户端使用该地址和账号 user 登录。首次连接时用原工具目录中的 `ssh-keygen -lf known_hosts` 对照 ED25519 指纹。建议在路由器上为它保留 DHCP 地址。
5. 验证独立工作时，先在 SSH 终端执行 sudo poweroff，等关机完成后再拔下，换稳定的 USB 电源正常启动。约一分钟后查看路由器的已连接设备，用无线地址再登录。若同一局域网设备之间无法访问，请检查访客网络隔离和 DHCP 地址。不要在路由器上将 SSH 端口映射到公网。

## 维护和恢复

- 选 1 默认重用已经保存的 ufi003-home。选 2 查看状态和无线 IP，并检查默认路由、DNS 和 deb.debian.org 的 TCP 443 连通性。站点不可达时也可能是外网访问限制。该项不会删除配置。
- 首次成功连接后关闭原 hotspot 的自动启动，保留热点配置。仅使用旧工具时，若路由器不在附近，下次开机也不会自动改回热点。启用方案 B 后由板端服务负责回退热点和定期重连。USB 的 192.168.5.1 维护入口不变。
- 选 3 手动恢复 ufi003-node 热点和开机自启，保留家庭配置供选项 1 重用。换路由器或更换密码时，先选 4 并输入 YES，再次运行选 1。选 4 仅删除本工具管理的 ufi003-home。
- 普通连接失败时会尝试恢复先前配置。意外断电或强制关闭窗口可能中断恢复。可接回 USB 运行选项 3，或登录 ssh user@192.168.5.1 后执行 sudo nmcli connection up id hotspot ifname wlan0 临时恢复。
- 若有主机密钥不匹配提示，请先确认连接的是否为原板和原系统。不要关闭主机密钥检查。

参考资料见 [Debian 12 nmcli](https://manpages.debian.org/bookworm/network-manager/nmcli.1.en.html) 和 [NetworkManager 连接参数](https://manpages.debian.org/bookworm/network-manager/nm-settings-nmcli.5.en.html)。

# 03　家庭 WiFi、USB 维护和独立供电验收

> 本页描述旧的 USB 配网菜单。若已安装 [板端自动配网服务](05-portal.md)，手机可直接配网。使用旧菜单前先在板上运行 `sudo /usr/local/sbin/ufi003-manage pause`，完成后运行 `sudo /usr/local/sbin/ufi003-manage resume`。

[总目录](../README.md) · [Ubuntu 启动器](../UFI003-WiFi/README-Ubuntu.md) · [Windows 启动器](../UFI003-WiFi/README.md) · [故障速查](04-reference.md)

**目标**是在电脑不接板子的情况下，用独立电源启动 Debian，让板子自行连上家里的路由器，并从同一局域网再次 SSH 登录。当前已经验证 USB 登录和热点可见。家庭路由器接入、互联网访问和独立供电冷启动仍需在现场完成。

## 1. 先分清三条路径

```text
配置期间
电脑 USB 网卡 192.168.5.x ─── USB ─── 板子 usb0 192.168.5.1
                                         │
                                         └─ wlan0 二选一
                                            ├─ 原热点 192.168.4.1
                                            └─ 家庭客户端，由路由器分配地址

独立运行
手机或电脑 ─── 家庭路由器 ─── 板子 wlan0
                                └─ USB 电源只负责供电
```

| 位置 | 本次配置 | 切换后的行为 |
| --- | --- | --- |
| 板子 USB | NetworkManager 配置 usb，接口 usb0 | 保留固定维护地址，配网失败可用数据线接回 |
| 板子热点 | 配置 hotspot，接口 wlan0，模式 ap | 首次成功连接家庭 WiFi 后关闭其自动启动，配置保留 |
| 板子家庭网络 | 工具创建 ufi003-home | 自动获取 IPv4，启用自动连接，优先级 100 |
| Ubuntu 或 Windows | 电脑 USB 接口通过 DHCP 获取地址 | 无需修改电脑 WiFi 密码，也不启用电脑的互联网共享 |
| 家庭路由器 | 提供无线网络、DHCP、网关与 DNS | 记录分配给板子的无线 IP，可配置 DHCP 地址保留 |

本板原来的 USB 和热点配置都使用 IPv4 shared。不要为了切换 wlan0 而停掉整个 NetworkManager、dnsmasq 或所有网络服务。工具只切换 wlan0。热点在扫描期间会消失，所以**先通过 USB 登录**，避免在自己正依赖的热点上执行切换。

## 2. 在家操作前的检查表

- [ ] 电脑到板子的 SSH 已通过 USB 验证。电脑 USB 网卡有 192.168.5.x 的地址，板子的地址是 192.168.5.1。
- [ ] 家里路由器的局域网不与 192.168.5.0/24 重叠。若网关本身也是 192.168.5.1，先解决冲突。
- [ ] 选择可信、可见的家庭网络，优先使用启用了 2.4 GHz 的 WPA2 个人网络。双频同名或 WPA2/WPA3 混合模式可尝试。当前菜单过滤纯 WPA3、企业、开放和隐藏网络。
- [ ] 知道两个不同的密码。第一个是板上 user 的 Debian 登录密码，第二个是家庭 WiFi 密码。终端输入时可能没有回显。
- [ ] 供电和接触稳定。若用访客网络，确认路由器允许无线设备之间互访。

## 3. 启动入口

### Ubuntu 22.04

自用压缩包带有已核对的原板公钥文件。在压缩包所在目录打开终端。

```bash
tar -xzf UFI003-Ubuntu-22.04.tar.gz
cd UFI003-Ubuntu-22.04
python3 ufi003.py --check
python3 ufi003.py --usb
python3 ufi003.py
```

若从 GitHub 克隆，在仓库的 UFI003-WiFi 子目录运行。仓库故意排除了 known_hosts。优先从受控副本复制，或运行 `python3 ufi003.py --pair` 并人工核对指纹。不要在指纹不确定时输入密码。自用包已有绑定，运行 --pair 会拒绝覆盖。

### Windows

保留同目录的 Setup-WiFi.cmd、wifi.sh 和原板 known_hosts。双击 Setup-WiFi.cmd，或在 PowerShell 中从工具目录执行以下命令。

```powershell
.\Setup-WiFi.cmd --check
.\Setup-WiFi.cmd
```

--check 检查本地文件和 SSH 参数，不会实际登录。Windows 启动器校验原板公钥文件的 SHA-256。复制时保留原文件字节，避免手工编辑改变换行符。若换了一块板子，原板的信任记录不适用。

## 4. 菜单与状态变化

| 输入 | 工具会做什么 | 对下次开机的影响 |
| --- | --- | --- |
| 1 | 首次扫描并按序号选择，已有配置时直接重连 | 家庭网络自动连接，热点不自动启动 |
| 2 | 显示接口、无线地址、默认路由，尝试 DNS 与 TCP 连通性检查 | 不更改配置 |
| 3 | 激活原热点，保留已保存的家庭网络 | 热点自动启动，家庭连接不自动启动 |
| 4 | 输入大写 YES 后先恢复热点，再删除 ufi003-home | 下次重新选 1 时重新扫描和输入密码 |
| 0 | 退出 | 不更改配置 |

**首次操作。** 选 1 后输入 y。记住自己路由器的 SSID，按扫描结果输入数字，避免直接拼接带空格或特殊字符的网络名。多个 AP 同名时可能有重复条目，工具保存的是 SSID，不绑定某一个 AP。密码由远端 `nmcli --ask` 从交互终端读取，不写入启动器参数。

**提交条件。** 新建配置起初不自动连接。工具在连接后检查新配置是否持久保存、当前 UUID 是否匹配、是否得到 IPv4 和默认路由，并检查常见的 USB 网段冲突。通过后才启用家庭网络的自动连接并停用原热点自动启动。随后执行的外网诊断失败不会自动删除已保存的家庭配置。

**失败处理。** 正常取消或切换失败会尝试删除本次未完成的新配置，恢复原有自动连接设置，并重新激活先前连接或原热点。突然断电、强制终止、网络服务崩溃时不能保证自动恢复。只用旧工具时，路由器关机或板子离开家后，家庭模式不会自动改回热点。启用 [方案 B](05-portal.md) 后，板端服务会在重连失败时开启配网热点，并在空闲时检查已保存网络。

## 5. 配网后的四级验收

在 USB 终端进入板子后逐级检查。避免将一个网站的失败解释为整块板子失去联网能力。

### A. 无线关联与地址

```bash
nmcli -f DEVICE,TYPE,STATE,CONNECTION device status
nmcli -f NAME,TYPE,DEVICE connection show --active
ip -br -4 addr show dev wlan0
ip -br -4 addr show dev usb0
```

预期 wlan0 绑定 ufi003-home，获得家庭网段地址，usb0 保留 192.168.5.1。记录实际无线地址。若家庭路由器恰好使用 192.168.4.x，也应以连接名和工作模式判断，不能只根据 IP 猜测是否仍是热点。

### B. 默认路由和 DNS

```bash
ip -4 route show default
ip -4 route get 1.1.1.1
nmcli -f IP4.ADDRESS,IP4.GATEWAY,IP4.DNS device show wlan0
getent ahostsv4 deb.debian.org
```

默认路由及路由查询应指向 wlan0。路由查询只显示内核选路，不会向 1.1.1.1 发包。若能拿地址却没有 DNS 解析结果，检查 DHCP 下发的 DNS、NetworkManager 和系统解析器。不要先手工覆盖 /etc/resolv.conf。

### C. 实际访问与局域网互访

在板上测试外部 TCP 连接。下面的命令只打开并关闭连接，不下载文件。

```bash
timeout 8 bash -c 'exec 3<>/dev/tcp/deb.debian.org/443' && echo TCP_OK
```

出现 TCP_OK 说明当时这个域名可连接到 443 端口。没有验证 HTTPS 证书、应用响应或所有站点。若需要验证 HTTPS，可在已安装 curl 的环境里另行运行 `curl -I --max-time 10 https://deb.debian.org/`。时间错误也可能导致证书检查失败。

在同一家庭局域网的**另一台电脑**，使用工具输出的实际地址执行 SSH。下面地址只是格式示例。

```bash
ssh user@192.168.1.123
hostname
uname -r
```

核对与 USB 入口相同的主机指纹。能上网却无法局域网 SSH 时，优先检查路由器 AP 隔离、访客网络、IP 是否已变、主机防火墙和 SSH 服务。

### D. 独立电源冷启动

1. 保留刚才的无线地址和路由器设备列表。从板子执行 `sudo poweroff`，等待关机完成。
2. 拔掉电脑数据连接，使用稳定且与设备规格相符的 USB 电源，正常启动，不按按键。
3. 等约一分钟，在路由器 DHCP 列表查找设备。租约地址可能变化，旧租约仍在也不能证明设备在线。
4. 用无线地址重新 SSH 登录，运行 `uptime`、`ip -4 route get 1.1.1.1` 和上面的 DNS、TCP 测试。
5. 记录结果。只有这一步成功，才说明拔掉电脑后能自动连上路由器并独立提供服务。

## 6. 回退到已知工作状态

优先接回 USB 数据口，打开工具选 3。如果启动器暂时不可用，先通过 `ssh user@192.168.5.1` 进入板子，再检查当前配置。

```bash
nmcli -f NAME,TYPE,DEVICE connection show
nmcli -g connection.autoconnect connection show id hotspot
nmcli -g connection.autoconnect connection show id ufi003-home
```

若尚未创建 ufi003-home，最后一条提示未知连接是正常现象。只在确认原始配置名称为 hotspot、接口为 wlan0 后，执行以下恢复命令。

```bash
sudo nmcli connection modify id hotspot connection.autoconnect yes
sudo nmcli connection up id hotspot ifname wlan0
ip -br -4 addr show dev wlan0
```

若热点已经恢复且存在 ufi003-home，再执行 `sudo nmcli connection modify id ufi003-home connection.autoconnect no`，避免重启后再次优先选择家庭网络。手机刷新列表，检查热点是否出现。实际接入和热点转发需要分别测试。

## 7. 记录现场结果

| 日期 | 启动方式 | 无线地址已记录 | 经 wlan0 出口 | DNS / TCP | 局域网 SSH | 冷启动重连 | 回退 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 首次配置 | USB 供电 | 待测 | 待测 | 待测 | 待测 | 不适用 | 待测 |
| 独立供电 | 电源冷启动 | 待测 | 待测 | 待测 | 待测 | 待测 | 按需 |

公开问题单只需描述软件版本、哪一级失败及脱敏错误。真实 SSID、路由器管理信息、密钥和完整 NetworkManager 配置保留在本机。

参考 [Debian 12 nmcli](https://manpages.debian.org/bookworm/network-manager/nmcli.1.en.html)、[NetworkManager 连接参数](https://manpages.debian.org/bookworm/network-manager/nm-settings-nmcli.5.en.html) 和 [Ubuntu 22.04 SSH 客户端配置](https://manpages.ubuntu.com/manpages/jammy/man5/ssh_config.5.html)。

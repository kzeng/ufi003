# UFI003 USB 网络工具箱

通过 USB 管理运行 Debian 的 MSM8916 随身 WiFi。用同一根 USB 连接配置家里的无线网络、查看板子获得的 IP 地址，或恢复原热点。无线切换期间仍可通过 USB 维护板子。

工具针对 UFI003_MB_V02 上现有的 Debian 12 环境。Ubuntu 22.04 或 Windows 是运行启动器的电脑。使用前应能通过 `ssh user@192.168.5.1` 登录，板上需要 NetworkManager、`usb0`、`wlan0`、名为 `hotspot` 的热点配置，以及能够执行 `sudo -n` 的受信任管理账户。运行前请先审阅 [板端脚本](UFI003-WiFi/wifi.sh)，它以管理员身份调整板上的无线网络配置。

## 项目状态与手册入口

这块 UFI003_MB_V02 在接手时就有 Linux。保留原内核和设备树，分别修正根分区与 /boot 的 PARTUUID 后，原 Debian 12.7 可以启动。已在实物验证 USB SSH、sudo、boot 挂载和根文件系统从 1.5G 扩到 5.8G。手机已看到原热点。还没有验证家中 WiFi 接入、独立电源冷启动重连或 4G 数据业务。ZRAM 只检查过模块，未启用。

| 我现在要做什么 | 从这里开始 |
| --- | --- |
| 能登录，只想让板子连上家里的路由器 | [03　家庭 WiFi、USB 维护和独立供电验收](docs/03-network.md) |
| 手里只有一块板，想先判断模式和启动问题 | [01　USB 识别、备份、分区与启动修复](docs/01-bringup.md) |
| 需要改密码、看资源、判断是否要扩容或试验 ZRAM | [02　登录、容量、内存和日常维护](docs/02-system.md) |
| 遇到故障、需要复核备份或交接项目 | [04　故障速查、备份管理与交接](docs/04-reference.md) |

如果已能登录，请优先使用正常 USB 模式。配网不需要进入 9008。文档中的分区编号、设备名与容量来自这次实物，操作其他板子前须重新确认。

## Ubuntu 22.04

```bash
git clone https://github.com/kzeng/ufi003.git
cd ufi003/UFI003-WiFi
python3 ufi003.py --check
python3 ufi003.py --usb
```

仓库不包含设备绑定。首次使用可从可信的原工具目录复制 `known_hosts`，或执行 `python3 ufi003.py --pair`，用可信记录核对设备指纹。完成后运行 `python3 ufi003.py`，选择 1 配网。详见 [Ubuntu 操作说明](UFI003-WiFi/README-Ubuntu.md)。

## Windows

[Windows 启动器](UFI003-WiFi/README.md) 沿用原板的主机公钥文件校验。需要原有 `known_hosts`，仅下载仓库不能完成这一步。

## 功能与边界

- 选 1 连接可见的 WPA2 个人网络并保存自动连接设置。选 2 查看无线地址、路由和联网状态。
- 选 3 恢复热点，保留家庭配置。选 4 需输入 YES 才会忘记工具创建的家庭配置。
- 预留 USB 管理网段 `192.168.5.0/24`。家庭网络若使用相同网段，请先解决冲突。
- 仅发布启动器、板端脚本、说明和测试。相片、eMMC 镜像、账户恢复资料、固件、主机绑定与自用压缩包均留在本机。

## 测试

```bash
python3 -B UFI003-WiFi/test_ufi003.py -v
bash -n UFI003-WiFi/wifi.sh
```

离线测试覆盖路由判断、主机绑定检查、命令构造和脚本传输。板子的 WiFi、断电重连及热点恢复需要连接实物验证。

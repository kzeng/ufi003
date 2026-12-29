# 01　从 USB 识别到 Debian 启动

[总目录](../README.md) · [系统与存储维护](02-system.md) · [联网与验收](03-network.md) · [故障速查](04-reference.md)

> **已经能通过 USB 登录的板子跳过本章。** 日常配网、查看状态、修改密码都在正常启动模式下完成。只有无法启动、需要做离线备份或恢复时，才考虑 9008。

## 1. 先确认手中是什么

本次实物标注 UFI003_MB_V02、WY-UF5-6。照片可见 PM8916、DP、DM、RX、TX、GND 等丝印。PM8916 是电源管理芯片。实际处理器型号由 Sahara 识别为 MSM8916，运行系统也报告四核 ARM Cortex-A53。不能凭外壳、芯片方案或商家名称推断 eMMC 容量、内存、按键定义和分区布局。

| 观察方式 | 本板的证据 | 可以决定什么 |
| --- | --- | --- |
| 正常上电 | 后来出现 USB 网卡和 WiFi 热点 | 是否可以直接做系统维护 |
| 按住金色按键上电 | 灯灭，USB 标识为 `05c6:9008` | 系统已识别 EDL 下载接口 |
| Sahara 与存储查询 | MSM8916、eMMC、512 字节扇区 | 选择与板子匹配的工具、加载程序和读取单位 |
| GPT 与文件系统 | boot 有内核及 extlinux，userdata 已有 Debian | 优先评估修复已有安装 |
| Debian 实际登录 | 能读取挂载、内核和网络状态 | 验证修复结果 |

这块板子无需短接焊盘。若确实需要串口日志，先核对板号、引脚方向和电平。社区资料标注此系列调试串口为 1.8 V，未在本次实物上量测。不要把 USB 的 DP、DM 当作 UART，也不要直接接 5 V 串口。参阅 [OpenStick 的 UFI003 引脚说明](https://openstick.org/boards/ufi003/pinouts/)。

## 2. 两种插法和对应的电脑操作

| 目的 | 板子操作 | 电脑应看到 | 下一步 |
| --- | --- | --- | --- |
| 正常启动 Debian | 松开按键，直插 USB 数据口，等约半分钟 | RNDIS 网卡，电脑通常获得 192.168.5.x | 尝试 SSH |
| 进入 9008 | 已运行的系统先正常关机。断电后按住 SIM 卡座旁金色按键，直插 USB，约两秒松开 | Windows 识别 Qualcomm HS-USB QDLoader 9008 或带相同硬件 ID 的待驱动设备 | 确认设备和端口，准备备份 |
| 从 9008 回到正常启动 | 确认没有读写活动，完成工具的重启流程，或断电后不按键重新插入 | COM 消失，正常启动后 USB 网卡出现 | 再检查 DHCP、SSH 和挂载 |

**指示灯只作辅助。** 本次出现过灯亮却搜不到热点，也出现过灯灭但 USB 仍未插紧。扩展坞上的端口曾瞬断，改用笔记本直连接口后完成备份。要排除接触问题，优先换已知可以传数据的接口并确认插到底。

### Windows PowerShell

以下命令只查看当前连接，避免把设备管理器里历史记录的 COM 口当作在线设备。

```powershell
pnputil.exe /enum-devices /connected /deviceid 'USB\VID_05C6&PID_9008' /drivers
pnputil.exe /enum-devices /connected /class Ports
pnputil.exe /enum-devices /connected /deviceid 'USB\VID_1D6B&PID_0104&MI_00'
ipconfig.exe
```

- 有 `QHSUSB__BULK`、Code 28 或未知设备时，先核实硬件 ID。如果确为 05C6/9008，由有权限的 IT 安装与系统匹配的签名驱动。本机使用 Qualcomm 2.1.1.0 的 `qcser.inf`，安装时保留完整驱动目录。
- 有 COM 号但状态为 Disconnected 时，继续检查 USB 连接。驱动已安装并不代表此刻设备在线。不同物理接口可能分配不同 COM 号。
- 正常模式已经出现 Remote NDIS Compatible Device 时，不需要为 SSH 安装 9008 驱动。若有多个网卡，看哪个接口实际位于 192.168.5.0/24。

### Ubuntu 22.04 终端

```bash
lsusb
ip -br -4 addr
ip -4 route get 192.168.5.1
```

`lsusb` 由 usbutils 提供。正常模式本板 USB 复合设备曾报告 `1d6b:0104`。接口名可能是 enx 开头，不能假定与板子自身的 usb0 同名。路由应直接指向 USB 网卡，源地址应为 192.168.5.x。若路由走电脑自己的 WiFi，先排除网段重叠。Ubuntu 工具箱只对已启动的板子进行 SSH 管理，不提供 EDL 驱动或固件刷写。

## 3. 第一次修改前先保留恢复依据

以下是本次采用的备份方法，适用于具备合法管理权限的自有设备。仓库没有附带驱动、加载程序、镜像和设备数据。

1. 记录板号、接入模式、实际端口、工具版本及加载程序来源。确认只连接一台目标板，保持供电稳定。备份介质应支持大于 4 GiB 的单文件，并留出镜像、独立读回与另存副本的空间。
2. 核对设备给出的 SoC、签名要求及加载程序兼容性。Firehose 是能访问闪存的程序，即使计划只读，也要先确认来源。被设备拒绝或硬件信息不符时停止。
3. 本次 Windows 工具为 [edl-ng 1.6.0](https://github.com/strongtz/edl-ng/releases/tag/v1.6.0)，eMMC 选用 `Sdcc`。不要套用示例里的 UFS 参数。先查看工具帮助，核对加载程序后再读取 GPT。
4. 分别确认各物理区的扇区大小、起止地址和总数。采用 `read-sector` 从每个区域自身的 0 开始读取。主 GPT 的最后一个分区终点不能用作整片存储的终点，否则会漏掉备用 GPT。
5. 校验文件长度、SHA-256、主备 GPT 及关键分区的独立读回。另存一份受控副本，再分析镜像。发现长度、CRC、容量或读回不符，不进入写入阶段。

仅查看命令帮助时，在 Windows 的工具目录执行以下命令，无需指定加载程序。

```powershell
.\edl-ng.exe printgpt --help
.\edl-ng.exe read-sector --help
```

| edl-ng 参数 | 使用依据 |
| --- | --- |
| `--loader` | 已验证且适用于当前板子的加载程序 |
| `--memory Sdcc` | 本板的 eMMC 类型 |
| `--lun` | 本次已核对的物理区编号，每个区域独立寻址 |
| `read-sector 起始扇区 扇区数 输出文件` | 第二个数字是数量。读取闭区间时，数量为末地址减首地址再加一 |
| `--maxpayload` | 按加载程序协商结果选择。本次批量备份和后续小范围读回的值不同 |

### 本次读取范围

| 区域 | 扇区数 | 字节数 | 用途 |
| --- | ---: | ---: | --- |
| eMMC 用户区 | 14,778,368 | 7,566,524,416 | 主备 GPT 和所有普通分区 |
| 物理区 1 | 8,192 | 4,194,304 | 单独归档的硬件区 |
| 物理区 2 | 8,192 | 4,194,304 | 单独归档的硬件区 |

这份备份记录的是**拿到板子时的内容**，已存在第三方 Linux。未读取 RPMB、熔丝、控制器配置，也没有单独导出 QCN。主备 GPT、从 modem 到 boot 的连续范围、persist、recovery 和两个 4 MiB 区域共 7 段做过独立读回。没有对 system、cache、userdata 做完整第二遍读取。重新计算本地文件哈希只能验证副本是否发生变化。

本次日志出现过 `Configure command NAKed` 和存储 JSON 信息缺失。能继续的依据是随后独立取得了存储参数、目标操作返回成功，且读回比对一致。换一台设备遇到相似提示时，先查完整日志和数据，不能只看末尾进度条。

## 4. 从分区内容推断启动路径

| 分区 | 大小 | 实际内容或用途 |
| --- | ---: | --- |
| p1 modem | 64 MiB | 基带固件，Debian 运行时有挂载 |
| p2–p21 | 多种 | 启动链及备份、校准、基带状态等，保留原样 |
| p22 boot | 16 MiB | ext2，含 vmlinuz、设备树和 extlinux 配置 |
| p23 system | 800 MiB | 旧 Android 4.4.4 文件，未作为本次 Debian 根目录 |
| p24 persist | 32 MiB | 运行时也会用到，勿当作空闲空间 |
| p25 cache | 128 MiB | 保留 |
| p26 recovery | 16 MiB | 保留 |
| p27 userdata | 约 5.89 GiB | ext4，包含 Debian 12.7，实际根目录 |

备份 GPT 有 28 个表项、27 个有效分区。用分区名、文件内容和挂载情况共同判断。其他随身 WiFi 即使采用同一 SoC，分区编号也可能不同。

```text
通电
  └─ 现有引导链
      └─ p22 的 /extlinux/extlinux.conf
          ├─ 内核 /vmlinuz 与原有设备树
          └─ root=PARTUUID 指向 p27
              └─ Debian 根目录 /
                  ├─ /etc/fstab 通过 p22 的 PARTUUID 挂载 /boot
                  ├─ USB 网络 usb0 与 SSH
                  └─ NetworkManager 管理 wlan0 热点或家庭连接
```

## 5. 两处标识为什么要分别核对

**第一处决定内核去哪里找根文件系统。** 原 extlinux 的 `root=PARTUUID` 与 GPT 中任何分区都不匹配。结合 `rootwait`，这可以解释内核等待根设备的现象。未采集串口启动日志，无法证明当时停在具体哪一行。参阅 [Linux 内核参数](https://www.kernel.org/doc/html/latest/admin-guide/kernel-parameters.html)。

**第二处决定 Debian 如何挂载 /boot。** 即便能进入根目录，`/etc/fstab` 的 boot 标识仍可能错误。两处各有一组相邻字节顺序异常，最终以本机 GPT 解析结果为准。没有修改 GPT、内核、设备树或其他启动参数。不要对整串 GUID 统一翻转字节，也不要把文件系统 UUID 当成分区 PARTUUID。

| 配置位置 | 应比对的对象 | 系统启动后怎样确认 |
| --- | --- | --- |
| boot 分区内部的 /extlinux/extlinux.conf | 根分区的 PARTUUID | `cat /proc/cmdline` 和 `lsblk` |
| 根分区内部的 /etc/fstab | boot 分区的 PARTUUID | `findmnt --mountpoint /boot` 和 `findmnt --verify` |

能启动时在板上执行以下只读检查。只看到 /boot 目录存在不能证明它已经挂载。

```bash
lsblk -o NAME,SIZE,FSTYPE,PARTLABEL,PARTUUID,UUID,MOUNTPOINTS
cat /proc/cmdline
findmnt --mountpoint /
findmnt --mountpoint /boot
cat /etc/fstab
sudo findmnt --verify
sudo cat /boot/extlinux/extlinux.conf
systemctl --failed --no-pager
```

若无法启动，在只读镜像中按实际分区起点、文件系统块和文件路径重新定位。先保存当前原件、拟修改版本和差异。即使只改四个字符，离线写回也必须核对实际文件位置，确认无待回放日志覆盖，并独立读回验证。若能在可信维护系统里通过正常文件系统接口修复，优先使用文件级编辑。**历史扇区号不具备通用性，尤其不能用于已经扩容或改过密码的系统。**

本次两次修复各写一个 512 字节扇区。第一处完整比较了 16 MiB boot，第二处比较了根分区前 33,697,792 字节，各只有 4 个字节不同。修复后手机看到了热点，电脑拿到 USB 地址，SSH 主机公钥匹配备份，最终登录确认 /boot 实际挂在 p22。

## 6. 为什么保留现有 Debian 12

下载过 [KyonLi 的 Debian 13.1-14 候选包](https://github.com/KyonLi/ufi003-debian/releases/tag/13.1-14)。两个候选 boot 镜像各为 20,334,592 字节，本机 boot 容量仅 16,777,216 字节，相差 3,557,376 字节。其根分区标识也与本机布局不同。解压后的 rootfs 仍为 Android sparse 格式。不能把这些文件当作整机原始镜像直接覆盖。

运行中的启动配置仍引用 `msm8916-thwc-ufi001c.dtb`。板号与设备树名有差异，本次保留了能启动的组合。USB、SSH 和热点可见已经确认，不能由此推断所有 GPIO、基带或无线客户端功能都已验证。未来更换系统前，先另存当前工作版本并制定匹配分区、启动链和设备树的恢复方案。

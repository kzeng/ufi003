# 02　登录、容量、内存和日常维护

[总目录](../README.md) · [启动与备份](01-bringup.md) · [联网与验收](03-network.md) · [故障速查](04-reference.md)

## 1. 这块板子的运行基线

以下取自本次实物登录和终端输出。可用内存、频率、磁盘用量和地址会随时间变化。

| 项目 | 本次结果 | 如何复核 |
| --- | --- | --- |
| 主机名 | ufi003-node | `hostname` |
| 系统 | Debian 12.7，aarch64 | `cat /etc/debian_version`、`uname -m` |
| 内核 | 6.6.0-msm8916，构建日期 2024-05-30 | `uname -a` |
| CPU | Cortex-A53 四核，200–998.4 MHz | `lscpu` |
| 系统可见内存 | 317 MiB，采样时已用 77 MiB、可用 239 MiB | `free -h` |
| 交换空间 | 0，检查时没有启用 ZRAM | `sudo swapon --show` |
| 根文件系统 | ext4，扩容后 5.8G，可用 5.1G | `df -h /` |
| /boot | p22，df 显示 15M，约 7.3M 可用 | `df -h /boot` |
| USB 维护口 | usb0，192.168.5.1/24 | `ip -br -4 addr` |
| 热点模式 | wlan0，192.168.4.1/24，手机看见 ufi003-node | `nmcli device status` |
| 蜂窝 | wwan0 至 wwan7 当时均为 DOWN | `ip -br link` |
| systemd | 采样时 0 个失败单元 | `systemctl --failed` |

317 MiB 是当前内核交给系统使用的内存总量，不能据此认定焊接的物理内存容量。判断是否紧张，先看 `available` 和实际负载。看到 wwan 接口也不足以认定 SIM 注册、拨号或数据服务可用。

## 2. 登录和权限

**在电脑上执行。** 板子正常插入并获得 USB 网络后，使用 Debian 的用户密码。输入时终端不显示星号。

```bash
ssh user@192.168.5.1
```

第一次连接先核对主机的 ED25519 指纹。已有可信副本时，可在该文件所在目录执行 `ssh-keygen -lf known_hosts`。若已经能通过可信维护通道登录板子，可在板上执行 `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`。不要读取或传播去掉 .pub 后缀的私钥。

**在板子的 SSH 终端执行。**

```bash
whoami
hostname
id
sudo -n id -u
sudo passwd -S user
sudo passwd -S root
```

本板登录名为 `user`，UID 1000，shell 为 /bin/bash。已验证 `sudo -n id -u` 返回 0。账户状态中 P 表示设有可用的密码字段，L 表示密码锁定。root 的密码锁定并不影响 user 通过 sudo 做管理，也不能据此判断其他认证方式。参见 [Debian passwd](https://manpages.debian.org/bookworm/passwd/passwd.1.en.html)。

| 需求 | 板上命令 | 条件 |
| --- | --- | --- |
| 自己修改登录密码 | `passwd` | 已登录并知道当前密码 |
| 已有管理会话，重设 user 密码 | `sudo passwd user` | 必须具有对应的管理权限 |
| 临时使用管理员 shell | `sudo -i` | 完成后用 `exit` 退出 |
| 确认新密码 | 另开终端执行 `ssh user@192.168.5.1` | 新会话成功后再关闭旧会话 |

曾出现 `Permission denied (publickey,password)`。当时主机密钥与原机匹配，SSH 已经走到认证阶段，上游发布页的初始密码在本机无效。经机主授权完成本机账户恢复，保留 root 锁定。恢复后的临时凭据已用于登录验证，用户随后在自己的终端完成登录。仓库不提供默认密码、旧账户文件或通用离线改密工具。

**权限提醒。** 该板 user 原本拥有免密 sudo，获得 user 登录权限就能取得管理权限。使用独立强密码。若收紧 sudo 策略，先保留另一条可信维护途径，并留意工具中的 WiFi 操作依赖 `sudo -n`。不需要开放 root 远程密码登录，也不建议把 SSH 端口映射到公网。

## 3. 新接手一块板子，先采集只读信息

在 SSH 会话逐行执行。记录时间、版本和关键数值，发到公开讨论前去掉实际 WiFi 名称、主机密钥、设备唯一标识及私有网络信息。

```bash
date -Is
uname -a
cat /etc/os-release
lscpu
free -h
sudo swapon --show
lsblk -o NAME,SIZE,FSTYPE,PARTLABEL,MOUNTPOINTS
findmnt --mountpoint /
findmnt --mountpoint /boot
df -h / /boot
df -i /
ip -br addr
ip -4 route
systemctl --failed --no-pager
```

如果 `df -h /boot` 和根目录显示同一文件系统，先用 `findmnt --mountpoint /boot` 确认是否真的挂载。未挂载时往该路径复制内核，只会写到根分区中的普通目录。

## 4. 根文件系统扩容的判断和操作

本板**已经完成**，无需重复执行。以下留给下一次镜像恢复或相同情况的排查。

| 项目 | 操作前 | 操作后 |
| --- | ---: | ---: |
| GPT 中 p27 的容量 | 约 5.89 GiB | 不变 |
| ext4 文件系统块数 | 393,216 | 1,543,791 |
| 单块大小 | 4096 字节 | 4096 字节 |
| df 总量 | 1.5G | 5.8G |
| 已用 | 445M | 445M |
| 可用 | 939M | 5.1G |
| 使用率 | 33% | 8% |

`lsblk` 显示块设备和分区边界，`df` 显示已经建立的文件系统。原来的 p27 已经有 6,323,371,520 字节，但 ext4 只使用了前 1.5 GiB。按 4096 字节向下取整，正好能容纳 1,543,791 块。文件系统本身也需要元数据和预留空间，因此普通用户可用量会小于分区容量。

### 先核对再执行

1. 确保有可验证的备份和稳定供电。用下面命令确认根目录对应的分区、文件系统类型和挂载状态。
2. 必须确认根目录实际在 p27，类型为 ext4、可读写，分区明显大于文件系统且没有存储读写错误。若实际设备不同、文件系统只读、有 ext4 错误或分区本身也只有 1.5G，停止套用本例。
3. 只有满足条件才使用第二段命令。扩容期间保持供电。不要对仍挂载的根目录运行修复性 fsck，也不需要重建 GPT 或格式化。

```bash
findmnt -no SOURCE,MAJ:MIN,FSTYPE,OPTIONS /
lsblk -o NAME,MAJ:MIN,SIZE,FSTYPE,MOUNTPOINTS
sudo blockdev --getsize64 /dev/mmcblk0p27
sudo tune2fs -l /dev/mmcblk0p27 | grep -E 'Block count|Block size|Filesystem state'
df -h /
```

若 SOURCE 显示 /dev/root，可通过 MAJ:MIN 与 lsblk 对照。本次为 179:27。确认后才在板上运行以下命令。

```bash
sudo resize2fs /dev/mmcblk0p27
df -h /
findmnt --mountpoint /
```

[Debian resize2fs 手册](https://manpages.debian.org/bookworm/e2fsprogs/resize2fs.8.en.html) 说明，在支持在线扩展的内核和文件系统上，省略目标大小会扩至当前分区上限。它不调整分区表。本次出现 `on-line resizing required` 后继续完成，最终报告 `1543791 (4k) blocks long`，随后 df 已显示 5.8G。只出现第一句还不能判定成功。

## 5. 内存与 ZRAM，区分检查和启用

截至本次记录，执行过的是下列检查。没有启用交换设备、没有安装 ZRAM 服务，也没有更改开机策略。

```bash
free -h
sudo swapon --show
sudo modprobe -n -v zram
ls /sys/block/ | grep zram
cat /proc/swaps
```

`modprobe -n` 是演练。能解析到 zsmalloc.ko 和 zram.ko，说明模块文件及依赖可被找到。没有 /sys/block/zram0，且 /proc/swaps 只有标题，说明当时没有运行中的 ZRAM 交换区。

### 可选的一次性试验

以下步骤会改变本次启动的内存配置，**本板尚未执行**。先检查是否已经有其他服务管理 ZRAM。若已有设备、交换区或配置管理器，跳过。可先观察真实工作负载再决定。示例用 128 MiB 逻辑容量试运行，后续可比较 256 MiB，不会凭空增加等量物理内存。压缩效果和 CPU 开销取决于负载。

```bash
sudo zramctl
sudo swapon --show
systemctl list-units --all '*zram*'
```

只在确认没有其他 ZRAM 用户的情况下执行，任何一步失败就停下检查。先确认新建的设备为 /dev/zram0 且 DISKSIZE 为 0。

```bash
sudo modprobe zram
cat /sys/block/zram0/disksize
```

确认返回 0 后，以下命令只用于新建的空 ZRAM 设备。**切勿把 mkswap 的目标换成 eMMC 分区。**

```bash
sudo zramctl --size 128M /dev/zram0 &&
sudo mkswap /dev/zram0 &&
sudo swapon --priority 100 /dev/zram0
sudo swapon --show
sudo zramctl
free -h
```

观察一段时间后，比较 zramctl 的 DATA、COMPR 和 TOTAL。Swap 已启用但 USED 为 0 可以是内存充足。撤销前先停掉高内存负载，确认可用内存足以接回交换页。若 swapoff 失败，停止操作，不能继续 reset。

```bash
sudo swapoff /dev/zram0 && sudo zramctl --reset /dev/zram0
sudo swapon --show
```

本试验不写 fstab 或 systemd 单元。若以后需要开机启用，选择一个管理器，记录版本、配置路径和重启后的 swapon 结果，避免两个服务同时初始化同一个设备。参阅 [Linux 6.6 ZRAM](https://docs.kernel.org/6.6/admin-guide/blockdev/zram.html) 和 [Debian zramctl](https://manpages.debian.org/bookworm/util-linux/zramctl.8.en.html)。

## 6. 日常维护和关机

- 定期检查 `df -h / /boot`、`df -i /`、`free -h`、`systemctl --failed`、`journalctl --disk-usage`。空间不足先确认占用来源，不要删除 persist、modem 或 boot 文件腾空间。
- 联网后先检查 `date -Is`、`timedatectl status`、`apt-cache policy`。需要更新时先执行 `sudo apt update`、`apt list --upgradable`，预览 `sudo apt-get -s upgrade`。本板是自定义内核，/boot 很小，升级前核对内核、引导文件和模块的匹配关系。
- 服务部署从一个低内存进程开始。记录启动前后可用内存和重启后的状态。不要把 SSH 通了等同于服务已自启。
- 计划重启用 `sudo systemctl reboot`。换电源前先执行 `sudo poweroff`，等系统完成关机再拔下。SSH 断开只说明连接结束，不能单凭这一刻确认所有写入完成。
- 下一次重要修改前，另做**修复后、扩容后**的工作版本备份。保留最初的备份，两个版本分目录存放，记录日期、哈希和恢复验证情况。

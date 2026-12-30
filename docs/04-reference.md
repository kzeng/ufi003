# 04　故障速查、备份管理与交接

[总目录](../README.md) · [启动与备份](01-bringup.md) · [系统维护](02-system.md) · [联网验收](03-network.md)

## 1. 从症状找第一项检查

先判断问题位于 USB、启动、身份验证还是无线网络。能通过 USB 登录时，先保留当前会话，再用第二个窗口验证操作。

| 现象 | 最先检查 | 判断与处理 |
| --- | --- | --- |
| 亮灯但没热点 | 先确认是否已连上路由器，再看电脑是否枚举 USB | 换直连数据口，检查是否插到底。灯亮只能说明有供电迹象 |
| 按键插入后灯灭 | 硬件 ID 和当前端口 | 有 05c6:9008 才确认进入 EDL。灯灭且没有新记录，先查接触 |
| Windows 只显示历史 COM | pnputil 的 /connected 输出 | Disconnected 不算在线。重新插入后 COM 号可能变化 |
| QHSUSB__BULK 或 Code 28 | 确认 VID/PID 和驱动匹配 | 使用有权限的账户安装完整驱动，普通 SSH 连接无需此驱动 |
| 9008 连接中途消失 | USB 接头、扩展坞、电源和操作日志 | 停止写入，重新确认设备。不能把不完整镜像当成完整备份 |
| 工具日志有 NAK | 明确哪条命令被拒绝 | 核对设备返回、范围、字节数并独立读回。不确定时停止 |
| 正常开机仍只出现 9008 | 松开按键再上电 | 确认没有按键卡住。保留日志，回到启动链检查 |
| 网卡存在但电脑地址是 169.254.x.x | DHCP 是否完成 | 等待启动，查看电脑网卡 IPv4 自动获取及板端 usb0 |
| SSH 超时 | 到 192.168.5.1 的实际路由 | 排除同网段 WiFi、VPN 路由、USB 断开或设备尚在启动 |
| Connection refused | TCP 22 和 ssh 服务 | 等待服务启动。已有管理通道时检查 `systemctl status ssh` |
| 主机指纹变化 | 核对可信公钥记录 | 暂停登录。查明地址冲突、重装或主机密钥变更原因，不盲目删除记录 |
| Permission denied | 账号、主机和认证方式 | 连接已到认证环节。确认是 user 及其当前密码，不反复试默认值 |
| sudo 要求密码 | `sudo -n id -u` | 本工具的板端管理员操作依赖非交互 sudo，普通 SSH 仍可用 |
| /boot 实际未挂载 | `findmnt --mountpoint /boot` | 对照 p22 的 PARTUUID 和 fstab，不先往空目录写文件 |
| lsblk 是 5.9G，df 只有 1.5G | 分区和文件系统是否为同一设备 | 核实 ext4、实际块数和备份后，参照第 02 章扩展文件系统 |
| 没有交换空间 | `sudo swapon --show` | 模块文件存在与交换空间已启用是两项检查 |
| 列表没有家里的 WiFi | 确认路由器频段、广播和加密模式 | 先测试可见的 2.4 GHz WPA2 个人网络。过滤条件见第 03 章 |
| 选 1 一直重连旧网络 | 检查 ufi003-home 是否存在 | 选 4 确认忘记后再选 1。仅恢复热点可以选 3 |
| 密码正确仍无法连接 | `journalctl -b -u NetworkManager` | 区分无线认证失败、DHCP 超时、缺少默认网关和凭据未持久保存 |
| 板子能上网，电脑无法 SSH | 核对板子的无线 IP | 检查访客网络隔离、路由器 DHCP 变化、SSH 监听和防火墙 |
| 能通过 USB 使用，断电重启后找不到 | 路由器 DHCP 列表与实际供电 | 正常上电，不按键。用数据口接回检查自动连接属性和本次启动日志 |
| 板子离开原路由器后没有热点 | 确认是否已切到家庭模式 | 只使用旧工具时，接回 USB，选 3 恢复原热点。已安装 [方案 B](05-portal.md) 时先查服务状态和日志，确认是否正在重连 |

## 2. 日志从哪里看

以下在板子执行。先查看本次开机的记录，范围太大时缩小到故障附近几分钟。部分设备的 journal 只在内存保存，断电后上次启动日志可能不存在。

```bash
date -Is
uptime
systemctl --failed --no-pager
sudo journalctl --list-boots --no-pager
sudo journalctl -b -p warning -n 60 --no-pager
sudo journalctl -b -u ssh -n 40 --no-pager
sudo journalctl -b -u NetworkManager -n 80 --no-pager
sudo journalctl -b -k --no-pager | grep -Ei 'mmc|ext4|wlan|firmware|usb|oom' | tail -n 60
```

遇到 `I/O error`、EXT4-fs error、只读重挂载或重复掉盘时，停止扩容和更新，保留日志并优先检查供电、存储状态和备份。不要在正在使用的根分区上尝试修复性文件系统检查。

## 3. 备份分代和恢复顺序

| 代次 | 建议内容 | 恢复后要注意 |
| --- | --- | --- |
| 接手时 | 用户区、两个物理区、GPT、哈希、读取工具版本 | 会带回当初的错误标识和旧账号状态 |
| 启动修复后 | 修改前后文件、读回、挂载和 USB 证据 | 后续改密与扩容仍需分别核对 |
| 可用工作版本 | 最新完整镜像、配置清单、软件包版本、验证记录 | 需要另外创建。本次没有做扩容后的完整快照 |
| 部署应用后 | 应用配置、数据、服务单元、恢复步骤 | 敏感凭据应使用受控存储，数据库按应用方式一致性备份 |

**本机原备份复核。** 下面的命令只读取本地文件，不连接板子。先进入包含 SHA256SUMS.txt 的目录，保证相对路径结构完整。

Ubuntu 终端可使用以下命令。

```bash
sha256sum -c SHA256SUMS.txt
```

Windows PowerShell 可逐条比对。

```powershell
$ErrorActionPreference = 'Stop'
$checked = 0
foreach ($line in Get-Content -LiteralPath .\SHA256SUMS.txt -Encoding UTF8) {
    if ([string]::IsNullOrWhiteSpace($line)) { continue }
    if ($line -notmatch '^([0-9A-Fa-f]{64})\s+(.+)$') { throw 'Invalid checksum line' }
    $expected = $Matches[1]
    $file = $Matches[2]
    $actual = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash
    if ($actual -ne $expected) { throw "Hash mismatch $file" }
    $checked++
}
Write-Output "Verified $checked files"
```

整机恢复前先确认原板身份、目标实际容量、扇区大小、备份代次、哈希和供电。优先恢复最小范围的可确认故障。若必须整机回滚，先保留当前可读数据并考虑会丢失哪些新增文件。不要把另一台设备的 modemst、fsg、persist 或硬件区覆盖到本机。历史上的 512 字节补丁不能直接写回已变化的文件系统。

恢复完成后依次核验主备 GPT、正常启动、USB DHCP、SSH 身份、根目录、/boot、df、失败服务、无线地址和独立电源重连。每次只改变一个关键条件。

## 4. 发布到公开仓库之前

本项目把整机备份和源码放在同一个本地工作目录。根目录、文档和硬件资料采用白名单。`panel/`、`portal/`、`UFI003-WiFi/` 下的新增源码默认可被 Git 发现。提交前检查新增文件及暂存内容，详见[第 06 章](06-repository.md)。

```bash
git status --short --untracked-files=all
git add --dry-run .
git diff --cached --name-only
git diff --cached --check
git ls-files
git remote -v
```

- 可以公开的内容包括工具源码、脱敏手册、测试和 Git 文本规则。逐文件审查，尤其留意新加入的配置、日志和截图。
- README 直接引用了机主指定的 1.jpg、2.jpg 和 3.jpg，含设备标识。新增照片仍需单独审查。eMMC 镜像、分区、读回扇区、账户文件、临时凭据、个人绑定、自用压缩包、驱动和第三方发布物均不随源码分发。
- .gitignore 只能拦截通常的未跟踪文件，无法从已提交历史中清除资料。不要对工作区执行强制添加，也不要把整个工作目录压缩上传。
- 下载源码的新电脑需要重新建立可信的主机绑定。公钥可用于核对设备，私钥始终留在设备或其受控备份。工具不要求把家庭密码写进仓库。

## 5. 每次维护复制一份的记录模板

```text
日期、操作者、目的
板号、系统版本、内核、供电方式
变更前的现象和复现步骤
已有备份代次、校验结果、回退入口
变更对象与实际命令
变更后观察到的输出
USB 登录 / 根目录 / boot 挂载 / 服务状态
无线地址 / 路由 / DNS / 局域网 SSH / 冷启动
未验证项目与下次优先检查项
```

公开版记录用角色和接口代称。完整标识、日志路径和实际网络信息应留在本机。密码、密钥正文和旧密码字段不要复制进维护记录。

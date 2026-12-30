# 06　目录取舍与离线资料索引

[项目首页](../README.md) · [板子启动与恢复](01-bringup.md) · [故障与备份管理](04-reference.md) · [手机配网服务](05-portal.md)

## 为什么 GitHub 仓库比本地目录小

本地目录同时承担源码工作区、设备档案和离线工具库三个角色。新装板端配网服务需要可审查的源码和安装流程，无需重新分发任何一台板子的存储内容。对于复现硬件排查有价值的部分，单独保留来源、校验值和脱敏分区表。

| 本地路径 | Git 保留什么 | 理由与使用入口 |
| --- | --- | --- |
| `panel/` | 板端管理程序、浏览器界面、测试、USB 入口、板端安装与 HTTPS 配置 | [第 07 章](07-panel.md) 记录依赖、版本、构建、实测与公网接入。密钥、二进制、下载缓存、实机截图均排除 |
| `portal/` | Go 源码、手机页面、测试、systemd 单元、部署与打包脚本 | 可独立编译 Linux ARM64 程序。dist 下的本机构建与绑定包不进源码库 |
| `UFI003-WiFi/` | Ubuntu、Windows 启动器，板端脚本、测试、说明 | 电脑通过 USB 维护。个人 known_hosts 不提交 |
| `docs/` | 操作手册与 [27 个分区的结构表](partition-map.csv) | 仅列名称、LBA 和容量，移除设备唯一 GUID。扇区大小为本板实测 512 字节，不能作为另一块板子的写入脚本 |
| `UFI003_MB_V02/` | [SOURCES.tsv](../UFI003_MB_V02/SOURCES.tsv) | 另含 [获取工具](../UFI003_MB_V02/materials.py)。22 份上游资料的文件名、来源、大小、校验依据和 SHA-256。约 220 MiB 工具、镜像和原始快照留本地 |
| `Qualcomm-QDLoader-9008-2.1.1.0/` | [SHA256SUMS.txt](../Qualcomm-QDLoader-9008-2.1.1.0/SHA256SUMS.txt) | 28 项驱动包和解压文件的本地校验值，便于复核同一版本。安装文件由可信渠道取得 |
| `backup-UFI003-20261229/` | 仅通过上面的结构表与第 01 章保留结论 | 本机约 7.2 GiB。整机备份包含系统密钥、用户数据、校准和基带信息 |
| `boot-repair-UFI003/` | [两处启动标识的判断方法与回读结果](01-bringup.md) | 前后分区片段、原始日志带设备信息，另一台板子的实际位置也可能不同 |
| `user-recovery-UFI003/` 与旧的改密脚本 | [受信任管理会话的改密方法](02-system.md) | 旧扇区、账户字段和恢复时的凭据材料必须与源码隔离 |
| 根目录照片 | [整板](../1.jpg)、[芯片](../2.jpg)、[测试点](../3.jpg) 三张原图 | 经机主明确选择保留，包含原机编号、二维码和出厂无线信息。其他照片仍默认排除 |
| `LOCAL-NOTES.md`、ZIP、tar.gz | 无 | 个人备忘有原机标识，安装包可能含有本机 SSH 公钥绑定 |

## 第三方资料怎么获取

1. **9008 串口驱动。** 仅 EDL 工作流需要。在 [Microsoft Update Catalog 对应型号条目](https://www.catalog.update.microsoft.com/ScopedViewInline.aspx?updateid=bcdb99c1-fd4a-4ded-a97f-5bcf6e57fb58) 或组织认可的驱动库查找 Qualcomm HS-USB QDLoader 9008，核对硬件 ID `USB\VID_05C6&PID_9008`。本次归档的 qcser.inf 标示 DriverVer 为 01/25/2014,2.1.1.0。无法从本机档案确定初始 CAB 的精确下载地址，校验表只用于比对归档版本。让有权限的 IT 审核签名和系统适用性，无需关闭签名检查。
2. **设备读取。** 本次使用 [edl-ng 1.6.0](https://github.com/strongtz/edl-ng/releases/tag/v1.6.0)。匹配的加载程序来自 [MSM8916 加载程序目录的固定版本](https://github.com/bkerler/Loaders/tree/f0cbefa9d77fd8bfa26b7ec015e1f42e2a0d6f2b/qualcomm/factory/msm8916)。先看第 01 章的设备识别和备份边界，不要凭相同型号直接写入。
3. **板级参考。** [UFI003 内核的设备树目录](https://github.com/KyonLi/ufi003-kernel/tree/93a71ee9468dd8d47a9e082e5d818608f08712e3/arch/arm64/boot/dts/qcom) 和 [lk2nd 21.0](https://github.com/msm8916-mainline/lk2nd/tree/21.0) 用于分析。当前设备实际引用的 DTB 与参考源码的文件名有差异，LED 以实际设备树和 sysfs 为准。
4. **候选系统。** [KyonLi Debian 13.1-14](https://github.com/KyonLi/ufi003-debian/releases/tag/13.1-14) 只用于研究。候选 boot 文件超过本机 16 MiB boot 分区。此次保留 Debian 12，不需要下载候选系统即可使用配网服务。
5. **ADB 与 Fastboot。** 可从 [Google Platform-Tools](https://developer.android.com/tools/releases/platform-tools) 获取，归档版本为 Windows 37.0.4。工具箱和配网服务走 USB SSH，不依赖 ADB。

清单中的 upstream 有些是发布附件，有些是 GitHub 源码展示页。下载源码时选对应版本的原文件。网页、自动生成的压缩包、发布 API 响应可能与历史快照字节不同。先确认来源、版本和格式，不要通过修改哈希让检查通过。使用第三方组件时分别核对其分发条件。

## 发布前复核

```bash
git status --short --untracked-files=all
git check-ignore -v -- portal/dist/UFI003-Portal.zip UFI003-WiFi/known_hosts LOCAL-NOTES.md
git ls-files --cached --others --exclude-standard
git diff --cached --name-only
git diff --cached --check
```

根目录用 `/*` 默认忽略新增内容。`docs/`、硬件资料和驱动目录继续逐项放行。新增手册时记得在 `.gitignore` 中加上相应路径。

`panel/`、`portal/` 和 `UFI003-WiFi/` 内的普通源码默认可被 Git 发现。新增页面、测试或子目录通常无需修改忽略规则。构建产物、下载物和实机截图请放在各自的 `dist/` 下。Git 收录范围与离线包的文件清单彼此独立，新增运行依赖还要检查对应打包脚本。

忽略规则按路径匹配，无法识别源码或普通配置文件中写入的密码。请勿将真实凭据放入示例配置。已跟踪文件不受 `.gitignore` 约束，发布前仍需检查暂存差异。若要发布通用安装包，在不含个人绑定的干净源码副本中构建，再逐项检查 ZIP 内容。

## 在一台新电脑上重建本地文件

只为了运行手机配网服务时，完成第 A 项即可。B、C、D 用于还原当时的备份工作环境。E 说明哪些内容不能通过下载还原。以下均从仓库根目录出发，除非另有说明。Windows 的 Python 命令可用 python.exe，Linux 用 python3。

### A. 从源码重新构建程序和安装包

| 忽略的产物 | 获取方法 | 验证 |
| --- | --- | --- |
| panel/dist/ufi003-python-bookworm-arm64.tar.gz | 适用于本板的独立离线 Python 依赖包，见[第 07 章](07-panel.md#python-脚本管理)的 APT 重建步骤。下载缓存 dist/debian 不入库 | 校验整包摘要、内部 SHA256SUMS 和安装模拟结果 |
| panel/dist/ufi003-board-arm64.tar.gz | 按 [第 07 章](07-panel.md) 编译，再运行 `python3 package.py board --download`。包含板端 Caddy、专用 CA 文件和 frpc。阿里云沿用 frps | 依赖版本和上游归档摘要固定在 panel/package.py。解包后执行 sha256sum -c SHA256SUMS |
| portal/dist/ufi003-portal | 按 [第 05 章](05-portal.md) 在 portal 目录用 Go 交叉编译。Linux ARM64，CGO_ENABLED=0 | 运行 python3 deploy.py check，检查 ELF 架构及脚本换行 |
| portal/dist/preview.html 与 UFI003-Portal.zip | 先构建程序，再在 portal 运行 python3 package.py | 解压后核对 SHA256SUMS.txt。preview.html 可离线打开 |
| portal/dist/preview.exe | 可选。在 Windows 新终端切换到 portal，先建 dist，运行 `go build -o dist\preview.exe .`，再运行 `.\dist\preview.exe -preview` | 只监听电脑 127.0.0.1:18080，打开 http://127.0.0.1:18080/，Ctrl+C 结束 |
| UFI003-WiFi/known_hosts | 从已核对过的可信电脑复制，或用 Ubuntu 运行 `python3 UFI003-WiFi/ufi003.py --pair` | 将 `ssh-keygen -lf UFI003-WiFi/known_hosts` 与板子可信终端的 `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` 对照。不复制私钥 |
| 原来的 Windows、Ubuntu 电脑工具压缩包 | 直接在克隆目录运行即可。离线转移时压缩 UFI003-WiFi 子目录即可取得等价可运行副本 | 旧 Windows 启动器检查原始公钥文件的字节摘要，优先原样复制原件。Ubuntu 用 --check 与 --usb |
| 公开源码 ZIP | 推送后在 GitHub 的 Code 菜单下载 ZIP，或在包含所需变更的提交上运行 `git archive --format=zip --prefix=ufi003/ -o ufi003-public-source.zip HEAD` | 用 `git ls-tree -r --name-only HEAD` 审核内容。未提交的文件不会进入 archive |

旧 ZIP 的时间戳和附带说明可能不同，功能复现以源码与生成步骤为准。临时浏览器测试目录、语言缓存和编译缓存由工具运行时重新创建，仓库无需保存。

### B. 驱动 CAB、解压文件与校验值

1. 在微软更新目录选择已核对的 [QDLoader 9008 2.1.1.0 详情](https://www.catalog.update.microsoft.com/ScopedViewInline.aspx?updateid=bcdb99c1-fd4a-4ded-a97f-5bcf6e57fb58)。记录标识为 `bcdb99c1-fd4a-4ded-a97f-5bcf6e57fb58`，架构 AMD64 / X86，日期 2014-01-25，硬件 ID 为 05C6:9008。
2. 在 [Microsoft Update Catalog](https://www.catalog.update.microsoft.com/) 用上述更新标识或完整型号检索，选择匹配的 Download，保存 CAB。公司电脑若无法使用目录，由 IT 获取。不要用来历不明的刷机包替代。
3. 只在新工作目录中把 CAB 命名为 `Qualcomm-QDLoader-9008-2.1.1.0\QDLoader-9008.cab`。本次原件的 SHA-256 是 `47b5301dce3e1639c10b8071b381227ce5237fa87973ff0282893d4e03e52fe5`。已核实微软条目型号和版本，尚未重新下载对比 CAB 字节。不同打包版本可能有不同摘要，遇到差异先交给 IT 核对签名和来源。
4. 在 PowerShell 中按以下示例解压。若原目录已有驱动，不要覆盖。

```powershell
Set-Location .\Qualcomm-QDLoader-9008-2.1.1.0
Get-FileHash .\QDLoader-9008.cab -Algorithm SHA256
if (Test-Path .\Driver) { throw 'Use a clean directory' }
New-Item -ItemType Directory -Path .\Driver | Out-Null
expand.exe -F:* .\QDLoader-9008.cab .\Driver
if ($LASTEXITCODE -ne 0) { throw 'CAB extraction failed' }
Select-String -LiteralPath .\Driver\qcser.inf -Pattern 'DriverVer','VID_05C6&PID_9008'
Get-AuthenticodeSignature .\Driver\qcser.cat
```

按 [第 04 章](04-reference.md) 在此目录复核 SHA256SUMS.txt。安装时保留整个 Driver 子目录。系统已经正常启动并提供 USB 网卡时，不必安装 EDL 驱动。

### C. 重新获取 22 项上游资料

`materials.py` 只依赖 Python 标准库，默认仅列出来源。`--get` 一次下载一项，按本地记录检查字节数与 SHA-256，通过后才放入目录。已有文件先校验，不覆盖。不会安装或执行下载物，也不会读写设备。先看来源，按需要选择。

```bash
python3 UFI003_MB_V02/materials.py --list
python3 UFI003_MB_V02/materials.py --get Windows/edl-ng-windows-x64-v1.6.0.zip
python3 UFI003_MB_V02/materials.py --get Docs/DeviceTree/msm8916-thwc-ufi003.dts
python3 UFI003_MB_V02/materials.py --get Docs/DeviceTree/msm8916-ufi003.dtsi
```

| 需要的材料 | 用 --get 传入的内容或后续操作 |
| --- | --- |
| Windows edl-ng.exe 及依赖 | 上述 edl-ng ZIP 解压为 Windows/edl-ng-1.6.0，保留 DLL 和许可证 |
| ADB、Fastboot | `Windows/platform-tools_r37.0.4-win.zip`，解压至 Windows/Android-37.0.4 |
| Firehose | 从 --list 中复制 Firehose/ 开头的精确路径。必须先确认芯片、签名和兼容性。它在 RAM 中运行，可修改闪存 |
| 设备树、内核参考、启动说明 | 从 --list 中选择 Docs/DeviceTree/、Docs/lk2nd-、Docs/ufi003.patch.txt 等条目 |
| 构建脚本、源码快照 | Docs/ 下的 rootfs、aboot、build.yml、ufi003-debian-source.zip 等条目 |
| 候选 Debian 13 镜像 | 从 Debian-13.1-14/ 中选择需要研究的文件。当前分区不可直接刷入这套 boot 镜像 |
| 历史 API 元数据 | 两个 release.json 条目会随上游变化。在线响应变化时可查发布页，精确快照需要原归档 |

Windows 上解压示例，在仓库根目录执行。只解压已经下载并验证的条目。

```powershell
$win = '.\UFI003_MB_V02\Windows'
Expand-Archive -LiteralPath "$win\edl-ng-windows-x64-v1.6.0.zip" -DestinationPath "$win\edl-ng-1.6.0"
Expand-Archive -LiteralPath "$win\platform-tools_r37.0.4-win.zip" -DestinationPath "$win\Android-37.0.4"
```

运行 `python3 UFI003_MB_V02/materials.py --check` 可复核 22 项。只下载部分资料时，其余项目会报告缺失并返回非零，这是全清单检查的预期行为。GitHub 源码展示链接由工具转成 raw 地址。未通过校验时，请保留原清单，查明上游内容是否发生变化。下载目录需支持硬链接，FAT 或 exFAT 可先在 NTFS 或 Linux 文件系统验证后再复制。

### D. 只能从目标设备获得的内容

- **当前 eMMC 与物理区镜像。** 按 [第 01 章](01-bringup.md) 进入 9008，确认设备和物理区几何信息，使用已验证的 edl-ng 读取 GPT。每个区域在新目录单独执行 `read-sector 0 已核实的扇区总数 输出文件 --lun 已核实的区域号`，并带上匹配的 loader 和存储类型。不要从公开表推测另一台设备的总容量。
- **分区导出与 GPT.csv。** 取本次实际 GPT 的起始 LBA 和长度，从用户区镜像按字节范围导出。偏移等于起始 LBA 乘扇区字节数，长度等于扇区数乘扇区字节数。核对主备 GPT 后保留私有完整表。公开的 partition-map.csv 用原表去掉 GUID 和属性后生成，不能用于重建原分区身份。
- **SHA256SUMS 与 readback.csv。** 对本次全部输出重新计算哈希。验证关键分区时从设备再读相同范围，记录区域号、起始扇区、数量、字节数、哈希与是否匹配。将镜像复制一份再比对无法代替独立读回。
- **运行诊断。** 登录后按 [第 02 章](02-system.md) 收集当前状态。日志通过 journalctl 获取。完整 WiFi 配置、SSH 私钥与系统账号文件不要放入公共问题单。

### E. 不能重新下载或重建的历史内容

修复之前的整机状态、写入当时的原始扇区、早期设备日志和原始账号恢复记录只能向机主索取受控归档，或从自己的历史备份还原。重新读板得到的是当前版本。旧密码恢复入口使用的临时凭据已经完成用途，不能靠下载脚本恢复。已有管理权限时请直接在自己的板上用 `sudo passwd user` 重新设置。

若没有原始备份，应在继续任何新改动前建立新的基线，写明日期、板号、系统版本、已做的变更和校验范围。避免把这份新基线标成出厂状态。

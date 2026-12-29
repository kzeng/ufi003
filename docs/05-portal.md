# 05　上电自动配网与 LED 状态

[总目录](../README.md) · [原有电脑配网工具](03-network.md)

## 需求记录

适用运行 Debian 的 UFI003_MB_V02。目标是只有 USB 电源和手机也能配网，换地方后仍能找回板子。

| 编号 | 用户场景 | 实现方式 | 验收条件 |
| --- | --- | --- | --- |
| R1 | 上电后优先连接曾经用过的路由器 | systemd 启动服务，识别 NetworkManager 保存的无线客户端配置 | 有可用网络时无需手机介入 |
| R2 | 附近没有可用网络或已掉线 | 限时重试后开 ufi003-node 热点，初始密码 12345678 | 手机获得地址并打开 http://192.168.4.1 |
| R3 | 手机选网 | 扫描列表、信号、刷新、手填、密码可见性开关 | 页面无需互联网，错误输入有提示 |
| R4 | 用户提交凭据 | 异步切换，获得地址与网关后才保留新连接 | 失败回到热点，旧网络凭据仍可用 |
| R5 | 显示运行状态 | 通过 Linux LED 类显示无网、配网、连接、失败和正常 | 多灯看颜色、单灯看节奏，缺灯时配网仍可用 |
| R6 | 保持维护能力 | 仅管理 wlan0，保留 USB 和原有热点配置 | 可通过 USB 看状态、停用或卸载 |
| R7 | 方便手机打开 | 尝试系统门户探测，提供固定 HTTP 入口 | 不依赖系统自动弹窗 |
| R8 | 无人配网时正常启动并保留维护入口 | 独立后台服务，热点空闲 30 秒转待机 | 不提交 WiFi 也能经 USB 登录，待机后手机仍能配网 |
| R9 | 路由器稍后恢复，用户无需重启板子 | 约每 60 秒检查已保存网络，网页有操作时让手机优先 | 无人操作时自动恢复，成功后关闭热点，失败后重开 |

## 证据和实现顺序

1. 核对原机镜像、NetworkManager 配置和实际启动的 DTB。确认 wlan0、usb0、dnsmasq、nmcli、systemd，以及三路 gpio-leds 定义。
2. 实现无线状态判断、凭据保存、失败回退和 LED 指示。
3. 添加离线手机界面、热点侧 HTTP 和手机门户探测支持。
4. 打包 ARM64 服务和安装、检查、卸载入口。电脑的工具与板端服务分开发布。
5. 对关键逻辑做离线测试。只有完成实物冷启动、错误密码回退、灯色和无线重连的验证后，才把对应项目标为实测通过。
6. 按方案 B 增加待机计时、网页活动通知和后台重连。在热点模式下先检查可见网络，切换前复查网页活动，切换后再核对扫描结果。补充定时边界和操作冲突测试。

## 目前做到哪一步

**交付状态**　已实现 R1–R9 的代码和安装工具，完成 Windows 上的离线模拟测试及 Linux ARM64 交叉构建。随后通过 USB 实机复核，板端二进制摘要与方案 B 一致，服务处于 active，状态为 standby，wlan0 在 192.168.4.1 提供 HTTP，USB SSH 可登录。手机实际配网、灯色和路由器断线重连仍待验证。独立仪表盘及终端见 [第 07 章](07-panel.md)。

| 需求 | 已核对或已测试 | 上板还需检查 |
| --- | --- | --- |
| R1 | 保存的客户端配置筛选和信号排序逻辑，连接时限 | 插电启动顺序、实际重连耗时 |
| R2 | 本机镜像内存在 NetworkManager、dnsmasq、wcn36xx 模块和热点配置 | 无路由器时手机是否获得地址 |
| R3 | 页面资源嵌入、网络名文本处理、密码长度、显隐、刷新、手填、重扫和重试的 JS 模拟 | 手机真实排版、软键盘遮挡、热点期间是否能刷新 |
| R4 | 用模拟 nmcli 和临时文件夹验证成功、密码错误、无网关、网段冲突、持久化失败 | 真实 WPA2 认证、保存、重启后复用、失败重开热点 |
| R5 | 从实际 boot 备份解析 DTB。7 种单灯节奏不重复，模拟 LED 目录可恢复亮度和触发器 | 实物灯名、亮度、颜色和原触发器恢复 |
| R6 | 校验 ARM64 ELF、部署包清单，HTTP 模拟拒绝非配网网段、错误来源、无令牌和重复提交 | systemd 实际安装、USB 连通、暂停、恢复及卸载 |
| R7 | 模拟 HTTP 探测请求收到 302，目标为配网地址 | 独立 DNS/DHCP 启动、Android 与 iOS 的自动弹窗 |
| R8 | 模拟 29、30、59、60、119、120 秒边界，核对待机灯效及无保存记录时不切网 | 断网冷启动、USB SSH 保持、待机后重新打开页面 |
| R9 | 模拟已知网络消失和恢复、热点扫描不可用、缓存过期、扫描中提交、输入通知节流及不携带密码 | 真实网卡扫描兼容性、热点中断时长、手机操作保护和掉线恢复 |

## 先看效果

自用安装包中双击 `preview.html`，或在构建后打开 `portal/dist/preview.html`。演示使用虚构网络，没有连接设备的能力，内容安全策略禁止通过 fetch 发出网络请求。用虚构密码即可体验。页面使用本地字体、手绘 PCB 和信号图标，点击网络后才出现密码面板。没有 CDN、广告、分析脚本或公网资源。

## 第一次安装

板端需要 Debian ARM64、systemd、NetworkManager、nmcli、dnsmasq、ip、tar、sha256sum、flock 和 Bash。原板有名为 hotspot 的 AP 配置，管理接口是 wlan0，USB 维护地址为 192.168.5.1/24。电脑需要 Python 3.8 或更新版本与 OpenSSH 客户端。安装不依赖板子事先联网。

1. 正常插入数据口，不按硬件按键。先验证 `ssh user@192.168.5.1` 可登录、板上 `sudo -n id -u` 返回 0，并通过 `nmcli device status` 确认无线接口。完成后退出 SSH。
2. 将 `UFI003-Portal.zip` 完整解压。不要直接在压缩软件中打开单个文件。自用包附带本机核对过的 known_hosts。公共源码和在干净环境打出的包不包含设备绑定。将可信的原公钥文件复制到 deploy.py 旁边，或先用仓库中 `python3 UFI003-WiFi/ufi003.py --pair` 人工核对，再复制生成的文件。
3. 可在解压目录运行 `python3 deploy.py check` 检查安装内容。Windows 用 `python.exe`。只有 ARM64 程序、管理脚本、systemd 单元和 SHA256SUMS 会被传给板子。检查 ZIP 完整性时在 Ubuntu 用 `sha256sum -c SHA256SUMS.txt`。
4. Windows 双击 `Install-Windows.cmd`。Ubuntu 在解压目录运行 `python3 deploy.py install`。确认目标后输入大写 YES，再按 SSH 提示输入板上 user 的登录密码。不要在这里输入家里的 WiFi 密码。
5. 等待约一分钟，运行 `python3 deploy.py status`，检查 enabled、active、当前状态、IP 地址、LED 列表和最近日志。systemd 接受启动命令仅说明进程已被拉起，要结合下面的手机验收判断结果。重新运行 install 可更新程序，首次记录的原热点自启值会保留。

安装工具通过固定的 SSH 主机公钥核对目标，用 USB 传输到板上 /run 的临时目录，执行校验和 `bash -n` 后安装。它将原 hotspot 的自动连接值保存到 `/etc/ufi003/original-auto`，再停用这个配置的自动启动。不会覆盖原热点的密码或删除 USB 配置。安装及首次换网可能中断 wlan0 上正在进行的连接。

## 手机使用步骤

1. 已经使用过的 WiFi 在附近时，板子会优先尝试已保存且允许自动连接的无线客户端配置。已有可用连接则保留。开机时不要求先打开网页。
2. 没有可用配置或连接失败时，等待蓝灯慢闪或每 5 秒短闪一次。手机连接 **ufi003-node**，初始密码 **12345678**。若手机询问是否继续使用无互联网的网络，请选择保留连接。若手机缓存了原来同名热点的旧密码，先在手机上忽略该网络再重连。
3. 手机若未弹出页面，在浏览器地址栏完整输入 **http://192.168.4.1/**。使用 HTTP。不要在搜索框中搜索地址，也不要忽略 HTTPS 证书告警。
4. 从附近网络中点选，输入目标 WiFi 密码，点「保存并连接」。支持可见的 WPA2 个人网络，优先 2.4 GHz。名称最多 32 个 UTF-8 字节，密码支持 8–63 个可打印 ASCII 字符。暂不支持开放网络、企业认证、仅 WPA3、需要二次网页登录或真正隐藏的 SSID。手填用于扫描遗漏。
5. 切换时手机与板子的热点会断开。绿灯常亮表示已获得无线地址和默认网关。失败后红灯三连闪反复约 6 秒，随后再次启动热点。重新连接并打开页面可见失败提示。**网页断开本身不能证明成功。**
6. 在目标路由器或手机热点的已连接设备列表查找小主机，或通过 USB 运行 `python3 deploy.py status`。使用分配给 wlan0 的 IPv4 地址 SSH 登录。网络禁止客户端互访时，继续通过 USB 验证。

### 只有一个无线接口时，怎样发现附近网络

开热点前先扫描，重复 SSID 仅展示信号最强项。页面刷新会请求再次扫描。驱动拒绝同时扫描时保留上一次列表。打开「找不到网络？」可以断开热点再扫描，稍等后重连。想立即连接刚恢复供电的路由器，可以点「重试已保存的网络」。也可以关闭页面等待自动重连。

## 方案 B 的计时与优先级

**USB 维护不等待配网。** systemd 以 `Type=simple` 启动服务，服务进程自己等待 NetworkManager 和 wlan0。配网程序只切换 wlan0，不更改 usb0、sshd，也不要求用户先提交密码。电脑枚举出 USB 网卡，拿到 192.168.5.x 地址且板端 SSH 已启动后，即可执行 `ssh user@192.168.5.1`。不要用配网热点是否出现来判断 USB 是否就绪。

| 计时起点 | 时长 | 到时行为 |
| --- | --- | --- |
| wlan0 就绪，开始一轮选网 | 最多约 30 秒 | 包含查询配置、扫描及依次尝试已保存网络。单个保存配置激活最多分配 15 秒，整轮共用预算。没有配置时直接准备热点 |
| 热点门户开始服务或最后一次网页操作 | 30 秒 | 进入 `standby`，蓝灯每 5 秒短闪一次。热点、DHCP 和网页继续工作，仍可随时配网 |
| 本轮门户开始服务 | 约 60 秒 | 首次检查已保存网络，此后按上次检查开始时间间隔约 60 秒。遇到用户操作则延后，重开热点后重新计时 |
| 手机点「保存并连接」 | 约 2.2 秒后切网 | 给手机留出接收提示的时间。新网络首次激活的 nmcli 等待值为 20 秒，另需校验、保存和必要的重新激活时间 |
| 已连上路由器，随后失去地址或默认路由 | 每约 5 秒一次，连续 3 次 | 回到限时选网，失败就重开配网热点。只有外网不可达时仍保留局域网连接 |

两个 30 秒分别用于已保存网络的连接尝试和门户空闲判断。系统开机、等待网卡、准备热点和 DHCP 需要额外时间。USB SSH 没有固定的 30 秒上线承诺。

**操作期间让手机优先。** 页面读取网络列表、刷新、选择网络、触摸、滚动、输入以及切回前台都会更新活动时间。短时间内的连续输入会合并上报，活动通知只发送 `{"Action":"activity"}`，不会发送正在输入的内容。收到操作时取消等待中的后台检查，准备切网前再次检查是否有人操作或已经提交表单。到期前仍在操作时，待空闲满 30 秒再检查。检查过程中被打断时，留到下一轮。仅连接热点、停在页面上读文字或把页面放在后台不会一直禁止重连。若输入中途停顿超过 30 秒，可能恰好遇到自动切网。

**单网卡的限制**

1. 没有允许自动连接的客户端配置时，维持配网热点，无需每分钟切换模式。
2. 有配置时优先在热点运行中扫描。能扫到其他可用网络但没有匹配项时继续开热点。发现匹配项、扫描命令失败、结果为空或只有自身热点时，空闲状态下才会停止门户并切换到客户端模式复扫。后台预检查有 18 秒预算，超出预算就保留热点等下轮检查。
3. 切换后按新列表尝试可见的已保存网络。复扫命令失败时按保存配置限时尝试。连接成功就保持热点关闭，未连上就重建热点和页面。此时手机可能需要重连并刷新页面。扫描可能受驱动缓存影响，必要时可主动重试。
4. 用户手动提交也会先关闭热点再连接路由器。用绿灯、路由器设备列表或 USB 状态确认成功。手机与配网页面断开只是切换过程的一部分。

## 状态转换与联网口径

```text
上电 ┬─ USB 网卡与 sshd 就绪 → 通过 192.168.5.1 维护
     └─ 等待 wlan0 → 尝试已保存网络（最多约 30 秒）
                   ├─ 成功 → 关闭配网热点，监测无线地址和路由
                   │          └─ 持续掉线 → 重新限时选网
                   └─ 失败或无配置 → 开启配网热点和门户
                                      ├─ 空闲 30 秒 → 待机，仍可打开页面
                                      │   └─ 定期检查 → 需要时切网重试
                                      └─ 手机操作 → 推迟自动重试
                                          └─ 提交 → 尝试新网络
切网结果 ┬─ 成功 → 监测连接，已验证的新配置写入磁盘
         └─ 失败 → 恢复热点，重新计时
```

- 新配置先以权限 0600 写入 `/run/NetworkManager/system-connections/`，凭据不进命令行和服务日志。确认选中的是目标连接、已获得可用 IPv4 和默认路由，且未占用 192.168.5.x 后，再写入 `/etc/NetworkManager/system-connections/`。使用优先级 100。失败清除本次候选，原已保存的网络保留。不同 SSID 可分别记忆。
- 每约 5 秒检查无线地址和默认路由，连续 3 次丢失后重新选网。外网探测约每分钟从无线地址尝试连接 deb.debian.org 的 TCP 443 端口，连续两次失败显示外网待查。仅外部站点不可用时保持局域网，避免断开现有 SSH。TCP 可达不等于所有网站或 HTTPS 验证都正常。
- 不希望向该站点发起探测时，在板子上通过 `sudoedit /etc/ufi003/environment` 写入 `UFI_PROBE=off`，再执行 `sudo systemctl restart ufi003-portal`。关闭后只判断本地无线连接。
- 独立 dnsmasq 只在 wlan0 提供 DHCP 和门户 DNS。HTTP 服务仅绑定 wlan0 的 192.168.4.1:80。系统探测可能触发登录弹窗，私有 DNS、手机策略或系统版本会影响表现。独立 dnsmasq 无法启动时尝试 NetworkManager 共享模式，优先手动打开固定地址。配网结束时关闭门户。

## 指示灯与自检

实际备份的启动配置引用 msm8916-thwc-ufi001c.dtb。离线解析其中 gpio-leds 得到下表。只使用 Linux 的 /sys/class/leds 接口，程序不直接操作 GPIO。设备树定义不能代替实际点灯验证。

| 设备树节点 | 功能 | GPIO | 自动识别候选 |
| --- | --- | ---: | --- |
| led-r | power | 22 | red:power |
| led-g | wlan | 21 | green:wlan |
| led-b | wan | 20 | blue:wan |

| 服务状态 | 灯效 | 看见后怎么做 |
| --- | --- | --- |
| no-network | 红灯亮 0.4 秒、灭 1.6 秒 | 正在找网或等待网卡 |
| setup | 蓝灯亮 1 秒、灭 1 秒 | 可用手机连接配网热点 |
| standby | 蓝灯亮 0.2 秒、灭 4.8 秒 | 热点仍开着，可以继续配网或等它自动重连 |
| connecting | 绿灯亮灭各 0.2 秒 | 正在连接，先别断电 |
| failed | 红灯三连闪，每 2 秒一组 | 检查信号和密码，等热点恢复 |
| connected | 绿灯常亮 | 有无线地址和网关，可继续验证外网 |
| limited | 蓝灯双闪，每 2 秒一组 | 仍有局域网，外网或 DNS 待检查 |

通过 USB 在电脑执行 `python3 deploy.py led-test`。工具暂停服务，按表中顺序展示灯效，待机 10 秒，其他各 4 秒，总计约 34 秒，然后恢复之前运行中的服务。测试会短暂关闭配网热点。单灯按节奏区分。没有匹配 LED 也会继续网络服务。正常退出时尝试恢复先前亮度和内核触发器。

如果实际灯名带前缀，先在板上执行 `ls -1 /sys/class/leds`。用 `sudoedit /etc/ufi003/led` 写入一个实际存在的完整目录名可指定单灯，写入 `off` 关闭服务对灯的控制。清空该文件恢复自动识别。修改后重启服务，再做点灯测试。不要写路径、GPIO 号或不相关的系统指示灯名。

## 用手机热点做实测

**最简组合**　手机 A 开启 2.4 GHz、WPA2 个人热点，打开移动数据并关闭「没有设备时自动关闭热点」。手机 B 连 ufi003-node 并填写手机 A 的热点密码。只有一部手机时，电脑 WiFi 代替手机 B，电脑 USB 仍能查看板子状态。不要让同一部手机同时承担两个热点角色。测试会消耗少量移动数据。

| 顺序 | 操作 | 通过标准 | 当前实物结果 |
| --- | --- | --- | --- |
| T1 | 先让板子附近没有可用的已保存网络，上电 | 出现蓝灯慢闪与配网热点 | 待测 |
| T2 | 手机 B 或电脑连接热点，打开固定地址 | 页面可离线加载、选中 A 的 SSID | 待测 |
| T3 | 第一次故意填错一个字符，长度仍需合规 | 红灯三连闪，蓝灯恢复，手机可再次配网 | 待测 |
| T4 | 填写正确密码 | 配网热点关闭，A 出现已连接设备，绿灯常亮 | 待测 |
| T5 | 用 USB 执行下方命令 | 默认路由经 wlan0，DNS、TCP 成功 | 待测 |
| T6 | 保留 A 的热点，板子正常关机后改独立电源启动 | 不重新输入密码即可回到 A 的网络 | 待测 |
| T7 | 关闭 A 的热点，同时确保附近无其他已保存网络 | 丢失地址与网关并重试后恢复配网模式 | 待测 |
| T8 | 再开 A 的热点，关闭配网页面，不点重试 | 下一轮空闲检查发现 A 后自动连回，配网热点消失，绿灯常亮 | 待测 |
| T9 | 用电脑 USB 供电，无可用已保存网络，冷启动后不配网 | USB 就绪后可以 SSH 登录。以门户就绪为零点，约 30 秒转待机，仍能打开网页 | 待测 |
| T10 | 让 A 离线直至门户恢复。打开网页，再开启 A，每隔 5–10 秒输入或滚动，持续 75 秒 | 操作中不自动切网。停止操作后，空闲满 30 秒且检查到期时可自动恢复 A | 待测 |
| T11 | 已连 A 后只关闭移动数据，保持热点和 DHCP 正常 | 保留局域网及 USB。若外网探测连续两次失败则蓝灯双闪，不重开配网热点 | 待测 |
| T12 | 无任何已保存配置时观察两分钟以上 | 保持门户，不因检查周期主动关闭热点 | 待测 |

T9、T10 建议用 USB 登录后运行 `sudo journalctl -u ufi003-portal -b -f -o short-monotonic`，对照 `setup AP ready`、`state=standby` 和 `state=connecting` 的时间。另开一个窗口保持 SSH 会话，观察切换时是否中断。若电脑登录超时，先用 PowerShell 执行 `ipconfig` 和 `Test-NetConnection 192.168.5.1 -Port 22`，核对 USB 地址及端口。

在板子 SSH 会话内检查。

```bash
ip -br -4 addr
ip -4 route get 1.1.1.1
getent ahostsv4 deb.debian.org
timeout 8 bash -c 'exec 3<>/dev/tcp/deb.debian.org/443' && echo TCP_OK
sudo /usr/local/sbin/ufi003-manage status
```

## 维护、密码与回退

在已解压的安装包中执行下列命令，Windows 可将 python3 换成 python.exe。除 check 外都需要 USB 网络、正确的公钥绑定和板子登录权限。SSH 已登录时也可在板上直接用 `sudo /usr/local/sbin/ufi003-manage status` 等子命令。

| 电脑命令 | 效果 |
| --- | --- |
| `python3 deploy.py check` | 本地检查 ELF 和部署包，不连接板子 |
| `python3 deploy.py status` | 查看 systemd、当前状态、接口、LED 和最近日志 |
| `python3 deploy.py password` | 在本机终端输入两遍新配网热点密码，8–63 个无空格的可打印 ASCII 字符，重启服务 |
| `python3 deploy.py led-test` | 依次显示 7 种灯效 |
| `python3 deploy.py pause` | 停止本次运行，释放 wlan0 供旧工具维护。下一次开机仍会启动 |
| `python3 deploy.py resume` | 重新启动服务，按保存的网络配置选网 |
| `python3 deploy.py remove` | 输入 YES 后停用、删除服务和程序，恢复原热点的自动连接值。若原来允许自动启动则尝试重新激活它 |

**配网权限。** 初始密码为公开的 12345678，附近知道密码的人也可以加入并提交网络设置。建议安装后先在可信环境中运行 password 修改，再带到公共场所。网页为局部 HTTP，没有独立管理账号。来源、请求令牌和重复提交检查不能替代用户身份验证。配网期间只连接自己可信的设备。不要把真实密码输入演示页。

**清理范围。** 卸载不会删除已保存的家庭 WiFi 或用户创建的本地设置。需要忘记某一条时，先暂停服务，执行 `nmcli -f NAME,UUID,TYPE con show`，只对核对过的 ufi003-saved- 前缀配置执行 `sudo nmcli connection delete uuid 实际UUID`。不要删除 usb 或 hotspot。旧 USB 工具中的选项 4 只处理 ufi003-home。

**恢复原热点。** USB 登录后可依次执行 `sudo systemctl stop ufi003-portal` 和 `sudo nmcli connection up id hotspot ifname wlan0`。此时使用原热点自己的密码。如需长期回退，使用 remove。不要同时运行新服务和旧配网工具，旧 ZIP 版本可能还没有互斥提醒。

**故障排查。** 看 `sudo journalctl -u ufi003-portal -b -n 60 --no-pager`。如没有 wlan0，检查 `nmcli radio wifi` 和固件日志。已看到热点却没有地址时查 DHCP。地址正常但打不开页面时确认手机没有切换到其他 WiFi，网址使用 HTTP，检查 `sudo ss -lntup` 中端口 80、53、67。若系统显示 active 但没有灯，查看 LED 名称及日志。不要把包含个人网络名或设备标识的原始日志提交到公开仓库。

## 从源码生成安装包

在仓库根目录进入 portal。使用 Go 1.22 或更新版本及 Python 3。仅使用 Go 标准库，不需要在板子安装 Go。开发机可用 Node 18 或更新版本执行 JS 逻辑测试。测试时 Go 在开发机的本机架构运行，交叉构建时再指定 Linux ARM64。

Ubuntu 或 Linux 终端执行以下命令。

```bash
cd portal
go test -count=1 ./...
node web_test.js
bash -n manage.sh
mkdir -p dist
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/ufi003-portal .
python3 deploy.py check
python3 package.py
```

Windows PowerShell 在新的终端窗口执行以下命令。执行时先确认 go、node 和 python.exe 可用。

```powershell
Set-Location .\portal
go test -count=1 ./...
node.exe web_test.js
New-Item -ItemType Directory -Path .\dist -Force | Out-Null
$env:CGO_ENABLED='0'
$env:GOOS='linux'
$env:GOARCH='arm64'
go build -trimpath -ldflags "-s -w" -o dist\ufi003-portal .
if ($LASTEXITCODE -ne 0) { throw 'Build failed' }
python.exe deploy.py check
python.exe package.py
```

输出为 `dist/ufi003-portal`、`dist/preview.html`、`dist/UFI003-Portal.zip`。程序通过 go:embed 内置 HTML、CSS 和 JS，修改页面后必须重新编译。安装包包含程序、服务单元、管理与部署脚本、演示页、说明、校验清单。若打包时本地已有 UFI003-WiFi/known_hosts，将一并放入自用包。对外分发请在干净源码副本中构建，不带个人绑定。

### 源码分工

| 路径 | 作用 |
| --- | --- |
| main.go | 启动选网、断线检测、热点与 DNS 生命周期、可选外网探测 |
| standby.go | 空闲计时、自动重连检查、网页活动优先与取消 |
| network.go | nmcli、扫描解析、候选配置和持久化 |
| led.go | LED 查找、节奏调度、退出恢复 |
| http.go、bind_linux.go | HTTP 限制、请求安全检查、wlan0 接口绑定 |
| web/ | 离线手机页面。SSID 通过 textContent 显示 |
| manage.sh、ufi003-portal.service | 板端安装、管理、开机启动 |
| deploy.py、package.py | 电脑端受信任主机连接、传输、打包 |
| portal_test.go、standby_test.go、web_test.js | 模拟无线命令、LED、HTTP 和前端交互。没有替代实机与浏览器测试 |

参考 [NetworkManager keyfile](https://manpages.debian.org/bookworm/network-manager/nm-settings-keyfile.5.en.html)、[nmcli](https://manpages.debian.org/bookworm/network-manager/nmcli.1.en.html)、[dnsmasq](https://manpages.debian.org/bookworm/dnsmasq-base/dnsmasq.8.en.html) 和 [Linux LED 类](https://docs.kernel.org/leds/leds-class.html)。

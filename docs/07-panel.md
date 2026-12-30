# 07　UFI003 管理面板、SSH 终端和 HTTPS 远程访问

[项目首页](../README.md) · [手机配网](05-portal.md) · [管理服务](../panel/main.go) · [依赖与打包](../panel/package.py)

## 交付状态

本板已经安装管理程序、ttyd、frpc 和 Caddy 2.11.9，并已连入家庭 WiFi。公网地址 `https://ufi003.mitoto.cn/` 已上线。阿里云继续使用现有 frps；Nginx stream 按 SNI 只把本站 TLS 透传到 frps，其他域名仍交给原 Nginx TLS 服务。板端管理服务和 Caddy 上游仍只监听回环地址。

| 功能 | 当前实现 | 验证结果 |
| --- | --- | --- |
| 本地登录 | 电脑 USB SSH 转发；面板管理密钥和终端 SSH 账号分别验证 | 在本板通过 Chrome 登录并退出，退出时终端连接关闭 |
| 仪表盘 | CPU 近两分钟曲线、硬件、内核、运行时间、系统负载、内存与交换区、磁盘、进程、温度、接口和校时 | 实机页面已读取数据。桌面和 390 像素宽度检查通过，手机真机待测 |
| 控制面板 | 管理定时健康检查和重启，手动重启需二次确认 | 在板上新建并删除停用的测试任务。模拟测试通过。未触发真实重启 |
| Python 脚本 | 新建、导入、编辑、下载、运行、停止、删除、查看输出与资源、开机及定时设置 | 实机 USB 经 Chrome 验证脚本操作、运行账号、80 MiB 内存上限、异常输出和定时设置持久化。调度逻辑通过单元测试，尚未实测断电重启或联网校时后的触发 |
| Console | 完整交互终端，浏览器通过 WebSocket 访问 ttyd，再通过 SSH 登录板上的 user | 浏览器实际登录，执行 `uname -m` 返回 `aarch64`，随后退出 |
| 内网穿透 | 阿里云 frps 控制端口 7000；Nginx SNI 将本站送到 frps 回环 17443；板端 frpc 转到 Caddy | frpc 登录成功、代理注册成功。Nginx 通过 PROXY protocol 保留其他网站的客户端地址 |
| HTTPS | 板上 Caddy 终止 TLS，使用 TLS-ALPN-01 自动申请及续签 | 公网请求取得受信任的 Let's Encrypt 证书，TLS 校验通过；首页返回 200，未登录状态接口返回 401。实际续签尚未到期验证 |

实机为 Debian 12 bookworm、ARM64、内核 6.6.0-msm8916，4 核 Cortex-A53，约 317 MiB 内存，根分区约 5.8 GiB。上线后空闲观测约有 197 MiB 可用内存；Caddy、frpc 和面板 RSS 分别约 47、19 和 12 MiB。会上报 modem、camera、gpu、cpu2-3 和 cpu0-1 五个传感器读数，板图显示其中最高值。温度名称来自内核，不据此认定板上有摄像头。进程总数包含内核线程，表格显示有常驻内存的进程，按 RSS 降序排列。进程参数可能含敏感信息，页面不显示命令行。

现场已有 systemd、SSH 客户端与服务端、sudo、Bash、tar、sha256sum、useradd、visudo 和时区数据。实测面板空闲时约占 8–11 MiB RSS，空闲 ttyd 约 1 MiB。这组数据采集于启用公网隧道之前，联网后的长期内存开销仍需观察。原镜像缺失的 CA 证书包、Python 3 和 OpenSSL 命令已在安装 Python 功能时补齐。基础面板用 Go 编写，站点证书在小板上管理。已为 Caddy 安装专用 CA 文件。使用私有 frps CA 时显式提供 CA 文件。

## 现在就能通过 USB 使用

1. 正常插入数据口，等电脑获得 192.168.5.x，确认已有可用的 [SSH 主机绑定](03-network.md)。在本工作区运行时读取 UFI003-WiFi/known_hosts。使用独立离线包时，将已核对的 known_hosts 单独复制到 panel/usb.py 旁。源码和安装包均不含绑定或登录凭据。
2. Windows 双击 [Open-USB.cmd](../panel/Open-USB.cmd)，Ubuntu 在仓库根目录运行 `python3 panel/usb.py`。输入板子的 SSH 登录密码，使用期间保持窗口打开。窗口会显示私密管理密钥，切勿共享屏幕、截图或提交到 Git。
3. 在同一台电脑的 Chrome 或 Edge 浏览器中打开 **http://localhost:18081/**，粘贴管理密钥。务必使用 localhost 这个主机名，程序对 Host 和 Origin 做了限制。HTTP 只在本机和 SSH 隧道内使用。
4. 仪表盘约每 5 秒刷新。点击「打开终端」，另一个窗口会询问 user 的 SSH 密码。这里的 `127.0.0.1` 是小板自身。终端退出用 `exit`，再退出管理面板，用 Ctrl+C 结束 USB 转发。
5. 不要在电脑端同时运行演示版和 USB 转发。若提示地址被占用，先关闭上一次转发或演示程序。若转发被拒绝，核对板上 sshd 的本地转发策略和公钥绑定。

手动使用时先确认已有可信 SSH 主机绑定。在一台仅自己可以访问的电脑上运行以下命令，登录后在板端执行第二行。不要把密钥贴进聊天。

```bash
ssh -o ExitOnForwardFailure=yes -L 127.0.0.1:18081:127.0.0.1:18081 user@192.168.5.1
sudo cat /etc/ufi003-panel/admin.key
```

### 管理权限与计划任务

- 面板首次安装时随机生成 32 字节密钥，以 64 个十六进制字符表示。原文仅 root 可读，服务只读取摘要。登录后发放 Secure、HttpOnly、SameSite=Strict 的会话 Cookie，最长 2 小时，最多 8 个活动会话。连续认证错误受每分钟 8 次的全局限制。退出会终止该会话下的 WebSocket。
- 服务以 ufi-panel 运行，基础 sudo 规则允许读取配网服务状态和请求 systemd 重启。脚本功能另授权启动、停止固定的 `ufi003-python.service`。ttyd 使用权限受限的 Unix 套接字和固定的本机 SSH 命令，校验本机 Ed25519 公钥，不提供直接 root Shell。user 在此镜像中已有免密码 sudo 权限，应将其登录密码视为管理员凭据。
- 面板提供完整交互终端，最多同时两个连接。换用新 SSH 主机密钥时，核对真实公钥后重新安装以更新 `/etc/ufi003-panel/ssh_hosts`。不要关闭主机公钥校验。
- 控制面板可新建、编辑、启停和删除任务。时间为北京时间，支持每天或每周某一天，最多 32 项。健康检查记录可用内存、进程数和平均负载。启用计划重启与立即重启都要输入 `REBOOT`。
- 常规任务页仅管理 `/var/lib/ufi003-panel/tasks.json` 中的任务。既有 cron 与 systemd 定时器不会被修改或导入。需要管理其他系统任务时可在完整终端使用 `crontab -l`、`crontab -e` 或 `systemctl list-timers --all`。
- 系统时钟在离线启动时曾显示 2024 年。面板进程使用 Asia/Shanghai，不修改系统时区。依赖 systemd-timesyncd 的 `/run/systemd/timesync/synchronized` 标记，在本次启动完成首次同步前暂停计划任务。每 10 秒检查，执行前先持久化本次标记，防止重启后在同一分钟再执行。不追补错过的时间。手动重启不受校时标记限制。
- 回家后先确认 `timedatectl status`、`timedatectl timesync-status` 和网页时钟。先建几分钟后的健康检查验证调度，再考虑重启任务。更换时间同步服务后要相应调整同步判断。

## Python 脚本管理

本板已经通过 USB 离线安装 Debian 12 ARM64 的 Python 3.11.2（Debian 修订版 3.11.2-6+deb12u9）、venv、requests 2.28.1、psutil 5.9.4 和 SQLite 支持。虚拟环境的 pip 为 23.0.1。面板、配网和 SSH 仍可独立运行。板子没有外网时也可以运行本地脚本。

### 使用方法

1. 按本章 USB 步骤登录。点顶部 **Python 脚本** 或 **控制面板 → 管理脚本**。脚本库为空时会显示一个尚未保存的示例，点击 **保存并运行** 即可查看 Python 版本和可用内存。
2. 用 **新建** 创建空白脚本，或用 **导入 .py** 将本地文件载入编辑器。导入后要保存才会写入板子。文件采用 UTF-8，单个最大 64 KiB，最多保存 16 个。以字母、汉字、数字、下划线或短横线开头，之后可加空格或点，使用小写 `.py` 后缀。名称只用于显示和下载。
3. 编辑时 Tab 插入四个空格，Ctrl+S 保存。**下载** 导出当前编辑内容，包含尚未保存的修改。若另一窗口已改过同一脚本，请先下载自己的版本，再重新打开核对。运行中可以保存新版本，下次启动生效。
4. 点击 **运行** 后，输出区显示当前运行的脚本名。关闭页面或退出面板不会停止脚本。要结束长任务请点 **停止运行**，结束后才能删除或启动其他脚本。输出对应整台设备最近一次运行，切换脚本不会切换日志。前台约每 2 秒刷新，CPU 百分比按一个核心计算，内存为整个服务的占用。短任务可能在第一次采样前就已退出。
5. 选中 **开机自启** 后保存，从下次开机开始，每次启动只请求一次。限一个脚本，独立于系统校时和网络状态。联网脚本应自行处理断网和重试。没有自动重启失败进程的机制。
6. 选中 **定时执行**，设每天或每周某天的北京时间。脚本计划保存在脚本库内，与健康检查和重启任务分开。调度依赖本章的校时标记，离线未校时不会执行。每 10 秒检查一次，忙时跳过，不排队、不补跑。取消勾选后保存可关闭计划。
7. 开机和定时选项都可能执行代码。**只保存和运行可信脚本**。所有面板管理员共享脚本、环境、网络访问和数据目录。管理密钥持有者能以脚本账号执行代码，应妥善保管密钥。不要把密码、令牌写在代码或输出中。

### 环境、权限与维护

| 项目 | 位置或限制 |
| --- | --- |
| 解释器 | `/opt/ufi003-python/bin/python`，由 root 管理的 venv，可使用系统 Python 软件包。脚本以 `-I -B -u` 运行，禁用用户站点和脚本目录自动导入，输出无缓冲 |
| 脚本库 | `/var/lib/ufi003-panel/scripts.json`，面板账号私有，保存源码、版本和调度状态。备份时按敏感数据保护 |
| 运行副本 | `/var/lib/ufi003-scripts/current.py`，脚本账号只读。异常栈和 `__file__` 中看到的是该路径 |
| 数据目录 | `/var/lib/ufi003-python/`，作为当前工作目录，可在这里读写相对路径。删除脚本不会删除它写入的数据 |
| 执行服务 | `ufi003-python.service`，由面板按需启动，无需 enable。账号 `ufi-python` 无登录 Shell，无 sudo，主目录隔离、系统只读、设备访问受限。服务可以联网，不能用来隔离恶意代码 |
| 资源 | 同时 1 个脚本，内存上限 80 MiB，CPU 最多一个核心的算力，最多 12 个进程或线程。每个文件写入上限 1 MiB，包含日志和数据文件。不能限制文件总数，需关注磁盘余量 |
| 输出 | `/run/ufi003-python/output.log`，合并标准输出和错误。每次启动截断，重启清空。页面取末尾 24 KiB。大量打印可能触发文件限制，删除脚本后日志文件仍可能保留至下次运行或重启 |

### 通过 SSH 查看已保存的脚本

例如，在网页里保存 `hello.py` 后，面板把文件名写入 `scripts.json` 中对应条目的 `Name`，把源码写入 `Code`。只有启动运行时，面板才把选中的源码写到 `current.py`，下一次运行会替换这份副本。若已保存新版本但还没运行，两个位置的代码可能不同。

以下只读命令可在 USB SSH 或面板终端中运行。第一条列出脚本名称、ID 和版本，第二条按文件名查看指定脚本的已保存源码。把 `hello.py` 换成自己的脚本名。

```bash
sudo python3 -I -c 'import json
for s in json.load(open("/var/lib/ufi003-panel/scripts.json"))["Items"] or []:
    print(s["Name"], s["ID"], s["Revision"])'

sudo python3 -I -c 'import json, sys
items = json.load(open("/var/lib/ufi003-panel/scripts.json"))["Items"] or []
s = next((x for x in items if x["Name"] == sys.argv[1]), None)
if s is None:
    sys.exit("未找到指定脚本")
print(s["Code"], end="")' 'hello.py'
```

首次保存前，脚本库文件可能尚未创建。尚未运行过脚本或删除了最近运行的脚本时，运行副本也可能不存在。按需查看以下内容，注意完整脚本库会输出所有源码。

```bash
# 格式化查看完整脚本库和调度信息
sudo python3 -I -m json.tool /var/lib/ufi003-panel/scripts.json
# 查看运行副本
sudo cat /var/lib/ufi003-scripts/current.py
# 查看用相对路径写入的文件
sudo ls -lah /var/lib/ufi003-python/
```

**备份全部源码和脚本计划时，应保存 `scripts.json`。** 脚本自行生成的数据需要另外备份。只取一个脚本时可直接用面板的“下载”。修改源码请在面板中保存，手工修改 `current.py` 不会更新脚本库。每个脚本独立保存为 `.py` 文件的设想尚在讨论中，见第 09 章第 5 节。

### 检查环境和管理依赖

通过面板的 **打开终端** 登录后检查环境。`pip` 在虚拟环境内，无需给系统 Python 全局安装 pip。

```bash
python3 -V
/opt/ufi003-python/bin/python -m pip list
/opt/ufi003-python/bin/python -m pip check
systemctl status ufi003-python --no-pager
sudo journalctl -u ufi003-python -u ufi003-panel -n 30 --no-pager
```

增加第三方依赖由管理员在终端操作。优先通过 Debian 安装对应的 `python3-包名`。必须使用 pip 时，先在电脑上核实来源和校验值，准备适合 Python 3.11 ARM64 的 wheel 和全部依赖。停止运行中的脚本，确认包可信后再安装。以下示例假设已将 wheel 放在板上的 `~/wheels`，将占位名称和版本替换成实际值。

```bash
sudo /opt/ufi003-python/bin/python -m pip install --no-index --only-binary=:all: --find-links="$HOME/wheels" '包名==版本'
/opt/ufi003-python/bin/python -m pip check
```

### 重建与恢复

新板在安装管理面板前先执行以下命令。已经安装新版面板、后来才补齐依赖时，在校验过的板端归档解包目录执行 `sudo bash python.sh` 和 `sudo systemctl restart ufi003-panel`。这会使原网页登录会话失效。全新安装时 `install.sh` 会检测 `python3-venv` 并自动调用该脚本。

```bash
sudo apt-get update
sudo apt-get install --no-install-recommends python3 python3-venv python3-requests python3-psutil
```

本次离线包 `panel/dist/ufi003-python-bookworm-arm64.tar.gz` 与管理面板安装包分开保存，SHA-256 为 `b4748e0c7b9e21fd5d473270ef40f5e28ff7de1095dc0cd0993f3619b6189f8e`。使用了 Debian bookworm 和 bookworm-security 的签名索引，通过板上 Debian 密钥验证签名，按索引 SHA-256 校验包。包含这台板子缺少的 26 个软件包。模拟安装结果为新增 26 项，升级和移除均为 0。其他系统版本或镜像可能需要不同依赖。

如需重新获取离线依赖，可在一台联网的 Debian 12 ARM64 环境使用 APT。先从目标板复制 `/var/lib/dpkg/status` 到这台下载机的 `~/ufi003-status`，确保使用 bookworm 和 bookworm-security 软件源，在下载机运行以下命令。APT 按目标板已装清单计算依赖。若目标板已安装 Python，请改用安装前同镜像的清单。重新打包的版本和摘要会变化。

```bash
sudo apt-get update
work=$(mktemp -d)
cd "$work"
mkdir -p debs/partial
sudo apt-get -o Dir::State::status="$HOME/ufi003-status" -o Dir::Cache::archives="$PWD/debs" \
  --download-only --no-install-recommends --no-remove install python3 python3-venv python3-requests python3-psutil
(cd debs && sha256sum *.deb > SHA256SUMS)
tar czf ufi003-python-bookworm-arm64.tar.gz debs/*.deb debs/SHA256SUMS
sha256sum ufi003-python-bookworm-arm64.tar.gz
```

将归档传至板上家目录，先与可信的下载机核对整包摘要，再在板上解包。仔细检查模拟结果，若提示依赖缺失、移除现有包或降级，请先重新准备依赖。安装使用本地文件的绝对路径。

```bash
sha256sum ~/ufi003-python-bookworm-arm64.tar.gz
work=$(mktemp -d)
tar -xzf ~/ufi003-python-bookworm-arm64.tar.gz -C "$work"
cd "$work/debs"
sha256sum -c SHA256SUMS
sudo apt-get -s --no-remove --no-install-recommends install "$PWD"/*.deb
sudo apt-get --no-remove --no-install-recommends install "$PWD"/*.deb
sudo dpkg --audit
```

如需停用，先在网页取消自动执行选项并保存，停止脚本，然后通过 SSH 移除专用授权并停用服务。保留脚本、数据和环境以便恢复。

```bash
sudo systemctl stop ufi003-python.service
sudo rm -f /etc/sudoers.d/ufi003-python
```

恢复时重新执行 `sudo bash python.sh` 和 `sudo systemctl restart ufi003-panel`。若界面提示未就绪，先检查虚拟环境、上述服务日志和 `sudo visudo -c`。不要给脚本账号添加 sudo 权限。

## 公网架构与端口

**阿里云复用现有 Nginx 和 frps。** Nginx 按域名分流，frps 把本站连接交给板端 frpc。Caddy 在 UFI003 上管理站点证书、终止 TLS，并将 HTTP 和 WebSocket 转给 Go 面板。板上私钥不上传。详见 [第 08 章　SNI 分流与 FRP 内网穿透原理](08-tunnel.md)。

```text
手机或电脑浏览器  https://ufi003.mitoto.cn/
             │ HTTPS / WSS，公网 TCP 443
             ▼
阿里云       Nginx 443 → 17444 → frps 17443
                                   │ FRP 隧道，板子主动连入
UFI003                             ▼
             frpc → 127.0.0.1:18443  Caddy（TLS 在这里终止）
                                   │
                          127.0.0.1:18081  Go 管理面板
                                   └── Unix 套接字 → ttyd → SSH user
```

| 地址或端口 | 作用 |
| --- | --- |
| 云端 frps 的 bindPort 7000 | 板端 frpc 主动连接此端口，进行认证、注册并建立 FRP 通道 |
| 云端 127.0.0.1:17444 → 127.0.0.1:17443 | Nginx 消费 PROXY 头后，把原始 TLS 数据交给 frps 的 HTTPS 虚拟主机入口 |
| 云端 TCP 443 | 本站唯一需要的公网 Web 入口。原样传递 TLS，包括证书验证请求 |
| 板端 127.0.0.1:18443 | Caddy 只绑定回环地址，使用较高端口，无需 root 或低端口绑定能力 |
| 板端 127.0.0.1:18081 | Go 仅在本机提供 HTTP，供 Caddy 和 USB SSH 转发使用 |
| 板端 192.168.4.1:80 | 仅用于本地配网，保持原有方案 B |
| 板端 192.168.5.1:22 | USB 日常维护。不要把 SSH、配网页面或面板 HTTP 端口发布到公网 |

[板端 Caddyfile](../panel/setup/Caddyfile) 禁用自动 HTTP 跳转和 HTTP-01，只使用 TCP 上的 HTTP/1.1、HTTP/2 和 TLS-ALPN-01。日常访问请写完整的 **https://ufi003.mitoto.cn/**。无需为本站开放公网 80 或 UDP 443。Caddy 只代理管理面板，WebSocket 沿同一入口进入。参考 [Caddy 自动 HTTPS](https://caddyserver.com/docs/automatic-https)、[ACME 配置](https://caddyserver.com/docs/caddyfile/directives/tls)、[Let's Encrypt 验证方式](https://letsencrypt.org/docs/challenge-types/) 和 [frp HTTPS 虚拟主机](https://gofrp.org/en/docs/features/http-https/)。

## 回家后的部署步骤

### 1　确认小板联网并更换口令

按 [方案 B](05-portal.md) 连接家庭路由器，保留 USB 会话。公开访问前执行 `passwd` 更换已经使用过的弱口令，另开一个 USB 会话验证新密码。如果配网热点仍用默认密码，也请在可信环境中修改。user 具有免密码 sudo 权限，公网启用前应先备份、检查 Debian 和 OpenSSH 安全更新，并评估额外身份验证保护。验证证书时须允许 CA 访问 443。

```bash
passwd
sudo /usr/local/sbin/ufi003-manage password
ip -br -4 addr
ip route show default
timedatectl status
timedatectl timesync-status
test -e /run/systemd/timesync/synchronized && echo TIME_OK
systemctl is-active ufi003-panel ufi003-console ufi003-portal
```

设备离线时曾显示 2024 年。板端 HTTPS 启动脚本会等待 systemd-timesyncd 本次启动的首次同步标记，再执行 Caddy。等待期间 systemd 可能报告服务 active，但尚未有 HTTPS 监听。不会阻塞 USB SSH、面板或配网。若更换时间服务，需同步调整 [启动脚本](../panel/setup/start-https.sh) 和计划任务的同步判断。

### 2　云端 frps 和 Nginx SNI 分流

本次云端 frps 为 0.71.1，控制端口 7000，`proxyBindAddr` 为 `127.0.0.1`。公网 443 原来由 Nginx 服务多个域名，因此没有让 frps 抢占 443。Nginx stream 在公网 443 读取 TLS SNI：`ufi003.mitoto.cn` 转到 frps 回环 `17443`，其他站点转回 Nginx 的 `127.0.0.1:8443`。FRPS vhost 端口由 `proxyBindAddr` 限制在回环，不需要新增公网端口。

Nginx 转发时发送 PROXY protocol。回环 HTTPS server 只信任来自 `127.0.0.1` 的 PROXY header，保留既有站点的访问日志和按客户端 IP 限流。本站分流另经过 `127.0.0.1:17444`，该入口去掉 PROXY header 后再把 TLS 原样送给 frps，确保 Caddy 能完成 TLS-ALPN-01。

```bash
sudo ss -lntp 'sport = :443'
systemctl is-active frps
frps -v
```

| 现状 | 板上向导选项 | 云端条件 |
| --- | --- | --- |
| 公网 443 空闲，准备供本板独占 | `tcp` | frps 能绑定并允许转发 443；只适用于 443 可由 frps 独占的服务器 |
| Nginx stream 支持 `ssl_preread`，443 已服务其他域名 | `sni` | 用 SNI 分流给现有网站和 frps。frps vhost 可监听回环高端口 |
| 443 已被占用且没有 SNI 透传能力 | 暂不启用 | 保留现有服务，评估独立公网 IP 或主机；仅改 DNS 不会释放端口 |
| 443 只是 frps 控制入口 | 先确认已有配置 | 核对该版本是否已配置 HTTPS 虚拟主机多路复用，不能直接再绑定一个 TCP 443 |

本站使用 SNI 模式。Nginx 的 `ssl_preread` 不终止本站 TLS，只按 ClientHello 中的域名把连接送给 frps；Caddy 仍在板上完成 HTTPS。其他网站的 TLS 由同一台 Nginx 在回环 `8443` 终止。

FRPS 控制连接使用 `mitoto.cn` 的公开证书，板端以 `/usr/local/lib/ufi003-panel/cacert.pem` 校验它。证书由 Certbot 管理；`/etc/letsencrypt/renewal-hooks/deploy/ufi003-frps.sh` 在该证书续期后重启 frps，使新证书生效。板端连接 `mitoto.cn:7000`，Nginx/FRPS 的本站 SNI 端口为回环 `17443`。

域名 A 记录 `ufi003.mitoto.cn` 指向 `47.97.193.62`，未配置 AAAA。公网 DNS 查询与板端查询均返回该 A 记录。当前 Ubuntu 上的 Mihomo 可能把域名显示为 `198.18.0.x` fake-IP；这不是权威 DNS 记录。TLS-ALPN-01 依赖来自证书机构的 TCP 443 请求，中间设备必须原样透传 TLS。未使用 DNS-01，也未保存阿里云 DNS API 密钥。

### 3　配置域名

在 mitoto.cn 的权威 DNS 服务商处新增或核对 A 记录。主机记录为 `ufi003`，记录值为实际运行 frps 的阿里云公网 IPv4。核实已有记录和通配解析用途。没有完整 IPv6 路径时不要新增 AAAA，若已有 AAAA 也要核查。应使用直连解析，避免经会终止 TLS 的 CDN。参考 [阿里云 DNS 添加记录](https://help.aliyun.com/zh/dns/add-a-dns-record)。

在 Ubuntu 22.04 上检查解析，确认地址正确后继续。

```bash
getent ahostsv4 ufi003.mitoto.cn
getent ahostsv6 ufi003.mitoto.cn
```

### 4　仅在板上启用

本板已安装新版 HTTPS 组件。若是旧版或另一块板，先按本章后面的安装或升级步骤处理。以下命令可在板上查看无密钥的代理定义，再启动配置向导。

```bash
cd /usr/local/lib/ufi003-panel
bash tunnel.sh --example tcp
bash tunnel.sh --example sni
sudo ./tunnel.sh board
```

1. 选择 `sni`，输入 `mitoto.cn` 和控制端口 `7000`。使用域名是为了验证 frps 控制连接的 TLS 证书名称。
2. 隐藏输入 frps 的 token。向导支持 token 模式，暂不支持含空白或单引号的 token。若云端使用 OIDC、双向证书或特殊传输参数，需要先适配。不要改动已有 frps 的认证机制来迁就客户端。
3. 指定可信 frps CA 的 PEM 文件。当前 frps 使用 `mitoto.cn` 的有效公开证书，板端使用专用 CA bundle 校验证书名。frps 控制连接 TLS、浏览器访问本站的 Caddy 证书和 Caddy 联系 ACME 服务所需的根证书分别承担不同用途。
4. 向导先验证配置。确认口令已更换、DNS 与公网路由就绪后输入 `ENABLE`。它会写入 `/etc/ufi003-tunnel/frpc.toml` 和激活标记 `board-https`，启用并重启 ufi003-frpc。systemd 会同时拉起 ufi003-caddy。Caddy 单元是 static，跟随 frpc 启停，不用单独 enable。
5. 本次实测 frpc 登录和代理注册成功，Caddy 完成 TLS-ALPN-01 证书签发。配置校验成功本身不能证明云端允许代理或证书可以签发。

```bash
sudo systemctl status ufi003-frpc ufi003-caddy --no-pager
sudo journalctl -b -u ufi003-frpc -u ufi003-caddy -n 80 --no-pager
sudo ss -lntp | grep -E '18081|18443'
free -h
ps -o comm,rss -C caddy,frpc,ufi003-panel
```

### 5　证书、资源与验收

- Caddy 在板上自动申请和续签证书。专用账号为 ufi-caddy。证书、账户及私钥保存在板上 `/var/lib/ufi003-caddy/data/caddy/`，目录需持久化，禁止提交到仓库。自动续签需要板子在续签窗口内开机、时间正确、能访问 ACME 服务且公网 443 可到达。长期断电期间无法续签。
- Caddy 单独使用 `/usr/local/lib/ufi003-panel/cacert.pem` 作为信任根，来自 [curl CA Extract](https://curl.se/docs/caextract.html) 的 Mozilla CA 列表。未修改全局信任库。维护时应核对并更新 package.py 中的版本和摘要，再重新打包升级。
- 通过 systemd 设置 Caddy 和 frpc 各自的 `GOMEMLIMIT=32MiB`、`GOMAXPROCS=2`。Go 内存目标不等于进程 RSS 硬上限。板内短时测试 Caddy RSS 约 44 MiB，frpc 约 14 MiB，Go 面板约 12 MiB。317 MiB 设备还需观察长期运行、真实签发和多终端并发。没有改动 ZRAM 或交换区。
- 本次公开入口只需要 TCP 443；现有 frps 控制端口 7000 沿用原安全组策略。回环端口 17443 和 17444 不应加入公网安全组。
- 从 Ubuntu 或手机移动数据访问域名，确认受信任证书、登录、CPU 曲线、任务列表和 WebSocket 终端。输入 `uname -m`、`exit`。面板退出后旧会话应失效。匿名访问状态接口应返回 401。下列命令应在外部有网络的客户端执行，不使用跳过证书检查的参数。

```bash
curl -sS -o /dev/null -w '%{http_code}\n' https://ufi003.mitoto.cn/api/status
openssl s_client -connect ufi003.mitoto.cn:443 -servername ufi003.mitoto.cn -verify_return_error </dev/null 2>/dev/null | openssl x509 -noout -subject -issuer -dates
```

掉线再恢复后检查方案 B 和 frpc 是否自动恢复。证书申请失败时按顺序核对时间、A/AAAA 解析、安全组、代理注册、TLS 透传、板端 CA 和日志。不要反复清空证书目录或高频重试申请。使用浏览器时不要跳过证书警告。

### 6　停用或回退

```bash
sudo systemctl disable --now ufi003-frpc
sudo systemctl stop ufi003-caddy
systemctl is-active ufi003-portal ufi003-panel ufi003-console
```

上述操作保留本地面板和 USB 维护，不删除证书、任务或凭据。重新启用已验证过的配置可运行 `sudo systemctl enable --now ufi003-frpc`。若要停用本地管理，另行执行 `sudo systemctl disable --now ufi003-panel` 和 `sudo systemctl stop ufi003-console`。

本次云端原配置备份在 `/root/ufi003-edge-backup-20261229-181247/before.tar.gz`。完整恢复会覆盖备份时的 Nginx 和 frps 配置；若其后改过其他网站，先手工合并，不要直接覆盖。确认需要恢复后，在云端执行：

```bash
rm -f /etc/nginx/stream.d/ufi003-sni.conf
tar -xzf /root/ufi003-edge-backup-20261229-181247/before.tar.gz -C /
rm -f /etc/letsencrypt/renewal-hooks/deploy/ufi003-frps.sh
nginx -t
systemctl restart nginx frps
systemctl is-active nginx frps
```


## 从源码重建离线包

使用 Go 1.22 以上版本、Python 3.8 以上版本和 curl。获取依赖的电脑需要能访问 GitHub，已缓存合格文件时可以省略 `--download`。验证程序会检查依赖压缩包 SHA-256、ELF 目标架构和回读内容。板上无需编译器。测试用 Go 1.24 交叉编译。配置脚本为 Bash，请保持 LF 行尾。

```powershell
Set-Location panel
go test -count=1 ./...
go vet ./...
node.exe --check web/app.js
New-Item -ItemType Directory -Force dist
$env:CGO_ENABLED='0'
$env:GOOS='linux'
$env:GOARCH='arm64'
go build -trimpath -ldflags="-s -w" -o dist/ufi003-panel .
python.exe -B package.py board --download
```

```bash
cd panel
go test -count=1 ./...
go vet ./...
node --check web/app.js
mkdir -p dist
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/ufi003-panel .
python3 -B package.py board --download
```

在未设置交叉编译环境变量的开发机终端中，可运行 `go run . -demo` 后打开 `http://localhost:18081/` 查看模拟数据。演示任务只保存在内存中，没有连接板子、重启或打开 SSH 的能力。不要和 USB 转发同时运行。

| 产物 | 来源与作用 |
| --- | --- |
| dist/UFI003-Management.zip | 电脑上解压，内含第 07、08 章、USB 入口、面板源码与板端安装归档。云端复用 Nginx 和 frps |
| dist/ufi003-board-arm64.tar.gz | 本项目的 Go 服务、板端安装脚本、systemd 单元、ttyd、frpc、Caddy 和专用根证书文件 |
| dist/cache、dist/downloads、dist/parts | 第三方缓存和下载中间文件，均不入库。用 package.py --download 可重新取得依赖 |
| dist/ufi003-python-bookworm-arm64.tar.gz | 独立的 Python 离线包，按本章重建与恢复步骤获取。dist/debian 是本地下载缓存 |
| dist/ui-test | 实机测试期间的本地自动化工作区和截图，不属于运行依赖。可按本章验收步骤在真实浏览器复核 |

依赖版本固定为 [frp 0.72.1](https://github.com/fatedier/frp/releases/tag/v0.72.1)、[ttyd 1.7.7](https://github.com/tsl0922/ttyd/releases/tag/1.7.7) 和 [Caddy 2.11.9](https://github.com/caddyserver/caddy/releases/tag/v2.11.9)。本次部署使用板端 frpc 0.72.1 和云端 frps 0.71.1。归档适合本机部署，公开仓库只收源码和下载脚本。再分发二进制前核对各上游项目的许可和相应源码义务。

### 新板安装或升级

本板已完成此版本的 HTTPS 组件安装，可跳过。旧版升级时先停用已配置的旧隧道。先在 USB 端核对主机指纹。将板端归档传给 user。示例使用与主机命令行相同的已绑定 OpenSSH 客户端，使用私有绑定文件时显式指定 UserKnownHostsFile。

```bash
scp -o StrictHostKeyChecking=yes -o UserKnownHostsFile=./UFI003-WiFi/known_hosts panel/dist/ufi003-board-arm64.tar.gz user@192.168.5.1:~/
ssh -o StrictHostKeyChecking=yes -o UserKnownHostsFile=./UFI003-WiFi/known_hosts user@192.168.5.1
```

以下命令在板上运行。先与打包机打印的归档 SHA-256 对照，确认无误后再解包并执行安装。

```bash
sha256sum ~/ufi003-board-arm64.tar.gz
work=$(mktemp -d)
tar -xzf ~/ufi003-board-arm64.tar.gz -C "$work"
cd "$work"
sha256sum -c SHA256SUMS
sudo bash install.sh
sudo systemctl status ufi003-panel ufi003-console
```

已有面板且只升级 HTTPS 组件时，将上面的安装命令换成 `sudo bash install.sh --https-only`，不会重启本地面板和终端。若已启用新版隧道，可在维护窗口执行 `sudo systemctl restart ufi003-frpc` 重新加载两项服务。

安装程序保留原管理密钥与计划任务，更新服务会断开旧面板会话。软件位于 `/usr/local/lib/ufi003-panel`。终端通过管理服务的 Wants 启动，单独执行 is-enabled 可能显示 disabled，使用 is-active 检查。重复安装不会主动启动尚未配置的 frpc。已在运行的 frpc 更新后可单独重启加载新版本。

### 管理密钥轮换

在可信 USB 登录会话中执行 `sudo /usr/local/lib/ufi003-panel/set-admin-key.sh`。面板接受 12–128 个字节的管理密钥，建议使用随机且唯一的长密码。网页面板和终端分别验证凭据；轮换管理密钥只会更新网页面板登录，不会修改 SSH 账号密码。该操作会使旧面板会话失效。

```bash
sudo /usr/local/lib/ufi003-panel/set-admin-key.sh
```

用新管理密钥登录面板。不要在公共 Issue、提交记录、实机截图或测试日志中发布管理密钥、token、SSH 口令或证书私钥。

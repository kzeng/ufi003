# 07　UFI003 管理面板、SSH 终端和 HTTPS 远程访问

[项目首页](../README.md) · [手机配网](05-portal.md) · [管理服务](../panel/main.go) · [依赖与打包](../panel/package.py)

## 交付状态

本次选择先完成离线部署。本板已经安装管理程序、ttyd、frpc 和 Caddy 2.11.9。管理服务开机自启并拉起终端，frpc 和 Caddy 在完成联网配置前保持停用。目标地址 `https://ufi003.mitoto.cn/` 尚未上线。没有改动阿里云、现有 frps、域名记录或其他网站。板子尚未通过家庭路由器测试。

| 功能 | 当前实现 | 验证结果 |
| --- | --- | --- |
| 本地登录 | 电脑 USB SSH 转发，管理密钥独立于系统密码 | 在本板通过 Chrome 登录并退出，退出时终端连接关闭 |
| 仪表盘 | CPU 近两分钟曲线、硬件、内核、运行时间、系统负载、内存与交换区、磁盘、进程、温度、接口和校时 | 实机页面已读取数据。桌面和 390 像素宽度检查通过，手机真机待测 |
| 控制面板 | 管理定时健康检查和重启，手动重启需二次确认 | 在板上新建并删除停用的测试任务。模拟测试通过。未触发真实重启 |
| Console | 完整交互终端，浏览器通过 WebSocket 访问 ttyd，再通过 SSH 登录板上的 user | 浏览器实际登录，执行 `uname -m` 返回 `aarch64`，随后退出 |
| 内网穿透 | 阿里云只用 frps，板端使用一个 frpc | 临时本机 frps 模拟入口，专用 TCP 与按 SNI 转发两条链路均已验证。真实云端版本、认证和端口待核实 |
| HTTPS | 板上 Caddy 终止 TLS，使用 TLS-ALPN-01 自动申请及续签 | 正式配置通过 caddy validate。实机临时使用本地 CA 和回环端口 19443 模拟公网 443，域名和证书链校验通过。首页 200，未登录状态接口 401。未签发公网证书，未验证实际续签 |

实机为 Debian 12 bookworm、ARM64、内核 6.6.0-msm8916，4 核 Cortex-A53，约 317 MiB 内存，根分区约 5.8 GiB。会上报 modem、camera、gpu、cpu2-3 和 cpu0-1 五个传感器读数，板图显示其中最高值。温度名称来自内核，不据此认定板上有摄像头。进程总数包含内核线程，表格显示有常驻内存的进程，按 RSS 降序排列。进程参数可能含敏感信息，页面不显示命令行。

现场已有 systemd、SSH 客户端与服务端、sudo、Bash、tar、sha256sum、useradd、visudo 和时区数据。实测面板空闲时约占 8–11 MiB RSS，空闲 ttyd 约 1 MiB。此时 frpc 未常驻，实际联网内存开销仍需观察。本机没有系统 CA 证书包、Python 3 和 OpenSSL 命令。板端程序无 Python 依赖，站点证书在小板上管理。已为 Caddy 安装专用 CA 文件。使用私有 frps CA 时显式提供 CA 文件。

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
- 服务以 ufi-panel 运行，sudo 只授予两条固定指令，分别读取配网服务状态和请求 systemd 重启。ttyd 使用权限受限的 Unix 套接字和固定的本机 SSH 命令，校验本机 Ed25519 公钥，不提供直接 root Shell。user 在此镜像中已有免密码 sudo 权限，应将其登录密码视为管理员凭据。
- 面板提供完整交互终端，最多同时两个连接。换用新 SSH 主机密钥时，核对真实公钥后重新安装以更新 `/etc/ufi003-panel/ssh_hosts`。不要关闭主机公钥校验。
- 控制面板可新建、编辑、启停和删除任务。时间为北京时间，支持每天或每周某一天，最多 32 项。健康检查记录可用内存、进程数和平均负载。启用计划重启与立即重启都要输入 `REBOOT`。
- 仅管理 `/var/lib/ufi003-panel/tasks.json` 中的任务。既有 cron 与 systemd 定时器不会被修改或导入。需要管理其他系统任务时可在完整终端使用 `crontab -l`、`crontab -e` 或 `systemctl list-timers --all`。
- 系统时钟在离线启动时曾显示 2024 年。面板进程使用 Asia/Shanghai，不修改系统时区。依赖 systemd-timesyncd 的 `/run/systemd/timesync/synchronized` 标记，在本次启动完成首次同步前暂停计划任务。每 10 秒检查，执行前先持久化本次标记，防止重启后在同一分钟再执行。不追补错过的时间。手动重启不受校时标记限制。
- 回家后先确认 `timedatectl status`、`timedatectl timesync-status` 和网页时钟。先建几分钟后的健康检查验证调度，再考虑重启任务。更换时间同步服务后要相应调整同步判断。

## 公网架构与端口

**阿里云只负责 frps 转发。** 板端 frpc 发起出站连接，Caddy 在 UFI003 上接收原始 TLS 连接、管理证书，并将 HTTP 和 WebSocket 转给 Go 面板。板上私钥不上传。云端不运行本项目的 Caddy、Nginx 或第二个 frpc。此版本取代旧的 STCP 访问者方案，旧的云端压缩包不再使用。

```text
手机或电脑浏览器  https://ufi003.mitoto.cn/
             │ HTTPS / WSS，公网 TCP 443
             ▼
阿里云       现有 frps ──────────────┐
                                   │ FRP 隧道，板子主动连入
UFI003                             ▼
             frpc → 127.0.0.1:18443  Caddy（TLS 在这里终止）
                                   │
                          127.0.0.1:18081  Go 管理面板
                                   └── Unix 套接字 → ttyd → SSH user
```

| 地址或端口 | 作用 |
| --- | --- |
| 云端 frps 的 bindPort | 板端 frpc 连接使用，需与原服务器的认证及传输方式匹配 |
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

### 2　确认云端 frps 和 TCP 443 的使用情况

以下命令只读，在阿里云服务器执行。确认现有 frps 版本、bindPort、认证方式、允许的代理类型、端口白名单及容器端口发布策略。不要公开 token、私钥或整份配置文件。若 frps 在容器里，需同时检查宿主机的端口映射。

```bash
sudo ss -lntp 'sport = :443'
systemctl is-active frps
frps -v
```

| 现状 | 板上向导选项 | 云端条件 |
| --- | --- | --- |
| 公网 443 空闲，准备供本板独占 | `tcp`，优先采用 | frps 能绑定并允许转发 443。若使用 allowPorts，合并放行 443，保留原有端口。bindPort 不能同时独占这个端口 |
| 已有 frps 的 HTTPS 虚拟主机使用 443 | `sni` | 使用已有 `vhostHTTPSPort = 443`，由 frps 按 TLS SNI 将本域名送到板端。确认该域名未被其他代理占用 |
| 443 已由其他网站或反向代理占用 | 暂不启用 | 保留现有服务。若不能让 frps 接管 443，可用独立公网 IP 或独立主机。仅改 DNS 不会释放端口 |
| 443 只是 frps 控制入口 | 先确认已有配置 | 核对该版本是否已配置 HTTPS 虚拟主机多路复用，不能直接再绑定一个 TCP 443 |

专用 TCP 模式不需要启用 frps 的 HTTP 或 HTTPS 虚拟主机。SNI 模式需要 frps 在公网 443 接收并透传 TLS。云端程序如果只能监听高端口，可以保留公网 443，再通过云网络或容器把流量映射到对应的内部监听端口，届时需使配置中的端口与实际监听匹配。当前向导的 tcp 模式固定请求 443。

检查阿里云安全组和主机防火墙。保持原 frps 入口的访问策略，为本站放通 TCP 443。TLS-ALPN-01 依赖来自证书机构的 443 请求。中间设备不应提前解密 TLS、替换证书或丢弃 `acme-tls/1`。本方案未启用 DNS-01，不需要保存阿里云 DNS API 密钥。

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

1. 选择 `tcp` 或 `sni`，输入真实 frps 地址和控制端口。地址不含协议或路径。端口取自现有 frps 配置。
2. 隐藏输入 frps 的 token。向导支持 token 模式，暂不支持含空白或单引号的 token。若云端使用 OIDC、双向证书或特殊传输参数，需要先适配。不要改动已有 frps 的认证机制来迁就客户端。
3. 建议指定可信 frps CA 的 PEM 文件，服务器地址需与其证书匹配。留空表示仅加密、不验证 frps 身份，向导需要单独确认。frps 自身的 TLS、浏览器看到的站点证书、Caddy 联系 ACME 服务所需的根证书是三个不同用途。
4. 向导先验证配置。确认口令已更换、DNS 与公网路由就绪后输入 `ENABLE`。它会写入 `/etc/ufi003-tunnel/frpc.toml` 和激活标记 `board-https`，启用并重启 ufi003-frpc。systemd 会同时拉起 ufi003-caddy。Caddy 单元是 static，跟随 frpc 启停，不用单独 enable。
5. 观察日志，确认 frpc 代理注册成功、系统已校时、Caddy 开始监听并完成签发。配置校验成功不能证明云端允许代理或证书可以签发。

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

上述操作保留本地面板和 USB 维护，不删除证书、任务或凭据。重新启用已验证过的配置可运行 `sudo systemctl enable --now ufi003-frpc`。若要停用本地管理，另行执行 `sudo systemctl disable --now ufi003-panel` 和 `sudo systemctl stop ufi003-console`。不要停掉其他设备共享的 frps。旧版如已安装云端访问者或专用反代，请先确认具体用途再退役。本次未对云端执行任何操作。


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
| dist/UFI003-Management.zip | 电脑上解压，内含本手册、USB 入口、面板源码与板端安装归档。云端只沿用 frps |
| dist/ufi003-board-arm64.tar.gz | 本项目的 Go 服务、板端安装脚本、systemd 单元、ttyd、frpc、Caddy 和专用根证书文件 |
| dist/cache、dist/downloads、dist/parts | 第三方缓存和下载中间文件，均不入库。用 package.py --download 可重新取得依赖 |
| dist/ui-test | 实机测试期间的本地自动化工作区和截图，不属于运行依赖。可按本章验收步骤在真实浏览器复核 |

依赖版本固定为 [frp 0.72.1](https://github.com/fatedier/frp/releases/tag/v0.72.1)、[ttyd 1.7.7](https://github.com/tsl0922/ttyd/releases/tag/1.7.7) 和 [Caddy 2.11.9](https://github.com/caddyserver/caddy/releases/tag/v2.11.9)。包中 frpc 版本是离线准备时选定的版本，已有 frps 的版本仍需确认。归档适合本机部署，公开仓库只收源码和下载脚本。再分发二进制前核对各上游项目的许可和相应源码义务。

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

仅在可信 USB 登录会话中执行。该操作会使旧面板会话失效，与 SSH 登录密码互相独立。

```bash
sudo bash -euo pipefail <<'ROTATE'
umask 077
cd /etc/ufi003-panel
/usr/local/lib/ufi003-panel/ufi003-panel -keygen > admin.key.new
tr -d '\n' < admin.key.new | sha256sum | cut -d' ' -f1 > key.sha256.new
chgrp ufi-panel key.sha256.new
chmod 640 key.sha256.new
mv admin.key.new admin.key
mv key.sha256.new key.sha256
systemctl restart ufi003-panel
ROTATE
```

重新打开 USB 工具获取新密钥。不要在公共 Issue、提交记录、实机截图或测试日志中发布管理密钥、token、SSH 口令或证书私钥。

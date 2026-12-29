# 07　UFI003 管理面板、SSH 终端和 HTTPS 远程访问

[项目首页](../README.md) · [手机配网](05-portal.md) · [管理服务](../panel/main.go) · [依赖与打包](../panel/package.py)

## 交付状态

本次选择先完成离线部署。本板已经安装管理程序、ttyd 和 frpc。管理服务开机自启并拉起终端，frpc 尚未启用。目标地址 `https://ufi003.mitoto.cn/` 尚未上线。没有改动阿里云、现有 frps、域名记录或其他网站。板子尚未通过家庭路由器测试。

| 功能 | 当前实现 | 验证结果 |
| --- | --- | --- |
| 本地登录 | 电脑 USB SSH 转发，管理密钥独立于系统密码 | 在本板通过 Chrome 登录并退出，退出时终端连接关闭 |
| 仪表盘 | CPU 近两分钟曲线、硬件、内核、运行时间、系统负载、内存与交换区、磁盘、进程、温度、接口和校时 | 实机页面已读取数据。桌面和 390 像素宽度检查通过，手机真机待测 |
| 控制面板 | 管理定时健康检查和重启，手动重启需二次确认 | 在板上新建并删除停用的测试任务。模拟测试通过。未触发真实重启 |
| Console | 完整交互终端，浏览器通过 WebSocket 访问 ttyd，再通过 SSH 登录板上的 user | 浏览器实际登录，执行 `uname -m` 返回 `aarch64`，随后退出 |
| 内网穿透 | 板端 frpc 与云端 frpc 访问者复用既有 frps，采用 STCP | 本地临时 frps、两个 frpc 和反向代理连通。云端版本、认证和端口待核实 |
| HTTPS | 默认提供 Caddy 配置，附已有 Nginx 的接入示例 | 板内临时 Caddy 使用本地 CA，域名和证书链校验通过。首页 200，未登录状态接口 401。未签发公网证书，未验证实际续签 |

实机为 Debian 12 bookworm、ARM64、内核 6.6.0-msm8916，4 核 Cortex-A53，约 317 MiB 内存，根分区约 5.8 GiB。会上报 modem、camera、gpu、cpu2-3 和 cpu0-1 五个传感器读数，板图显示其中最高值。温度名称来自内核，不据此认定板上有摄像头。进程总数包含内核线程，表格显示有常驻内存的进程，按 RSS 降序排列。进程参数可能含敏感信息，页面不显示命令行。

现场已有 systemd、SSH 客户端与服务端、sudo、Bash、tar、sha256sum、useradd、visudo 和时区数据。实测面板空闲时约占 8–11 MiB RSS，空闲 ttyd 约 1 MiB。此时 frpc 未常驻，实际联网内存开销仍需观察。本机没有系统 CA 证书包、Python 3 和 OpenSSL 命令。板端程序无 Python 依赖，公网证书交给云端处理。使用私有 frps CA 时显式提供 CA 文件。

## 现在就能通过 USB 使用

1. 正常插入数据口，等电脑获得 192.168.5.x，确认已有可用的 [SSH 主机绑定](03-network.md)。在本工作区运行时读取 UFI003-WiFi/known_hosts，公开源码不含此文件。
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

## 公网拓扑和端口

```text
浏览器 HTTPS / WSS
    │ ufi003.mitoto.cn，公网 443
    ▼
阿里云 Caddy 或现有 Nginx
    │ 127.0.0.1:18082
    ▼
云端 frpc 访问者 ─── 既有 frps ─── 板端 frpc 主动连接
                                       │ 127.0.0.1:18081
                                       ▼
                                  Go 管理面板
                                       │ Unix 套接字
                                       ▼
                                  ttyd → SSH user@127.0.0.1
```

STCP 让两端通过约定的代理名和共享密钥配对，无需给面板分配公网 TCP 映射端口。访问者运行在反向代理所在的 Linux 主机上。若 Nginx 或 frps 位于容器中，容器内部的 127.0.0.1 与宿主机不同，先确认网络命名空间，不能照抄本机地址。参考 [frp STCP 示例](https://gofrp.org/en/docs/examples/stcp/) 和 [客户端参数](https://gofrp.org/en/docs/reference/client-configures/)。

| 端口 | 使用范围 | 说明 |
| --- | --- | --- |
| 80、443 TCP | 云服务器公网 | 自动证书验证、HTTP 跳转、HTTPS 和 WebSocket |
| frps 实际 bindPort | 原有 frps 入口 | 保留原有访问策略，板端需要能主动建立连接，禁止猜端口 |
| 18082 TCP | 云服务器本机 | STCP 访问者只绑定 127.0.0.1 |
| 18081 TCP | 板上本机和可选 USB 转发 | 面板只绑定 127.0.0.1，绝不将 18081、18082 或板端 SSH 直接开放公网 |
| 192.168.4.1:80 | 板子配网热点 | 保持方案 B，管理服务没有接管配网入口 |

### Caddy 和 Nginx 怎么选

| 事项 | Caddy | Nginx |
| --- | --- | --- |
| 公网证书 | 配置域名，满足验证条件后自动申请、续签，并处理 HTTP 跳转 | 可用现有证书平台、ACME 模块或 Certbot 等工具，需核对具体版本和续签方式 |
| 交互终端 | reverse_proxy 支持 WebSocket | 示例明确配置 Upgrade、Connection 和超时 |
| 已有网站 | 可以把本站配置合并到现有 Caddy | 已有 Nginx 或宝塔时优先沿用，避免第二个程序抢占 80/443 |
| 在本项目的资源位置 | 在云端运行 | 同样在云端运行。两者都不需要在小板上常驻 |

空闲服务器优先采用提供的 Caddy 方案以减少证书维护工作。本项目没有对两者进行吞吐量或内存基准测试。参考 [Caddy 自动 HTTPS](https://caddyserver.com/docs/automatic-https)、[Caddy 反向代理](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy) 和 [Nginx WebSocket](https://nginx.org/en/docs/http/websocket.html)。

## 回家后部署顺序

### 1　确认板端联网并更换口令

用 [方案 B](05-portal.md) 连接路由器。继续保留 USB 会话以便回退。先更换已在聊天中使用过的短密码，再开第二个 USB 会话确认新密码能登录。若配网热点仍用公开默认密码，也应在可信环境中修改。公网服务启用前核对 Debian 和 OpenSSH 安全更新，并安排备份。建议云端另加访问来源限制或支持多因素认证的访问网关。

```bash
passwd
sudo /usr/local/sbin/ufi003-manage password
ip -br -4 addr
ip route show default
timedatectl status
systemctl is-active ufi003-panel ufi003-console ufi003-portal
```

### 2　云端盘点

确认 CPU 架构、frps 版本、认证方式、bindPort、TLS 设置、是否允许 STCP、80/443 的当前占用和 DNS 管理位置。不要公开原始配置文件或密钥。若已有 frps 使用 OIDC、客户端双向证书、特殊协议或版本不兼容，先适配，不要替换正在使用的 frps。离线包按 Linux + systemd 准备。云端建议有可用的系统 CA 根证书、正确的时间和足够的证书持久化空间。

```bash
uname -m
sudo ss -lntp
systemctl is-active frps nginx caddy
frps -v
```

选择适配架构的包，x86_64 用 amd64，aarch64 用 arm64。通过可信方式将归档传入云主机，核对电脑和服务器两端的归档 SHA-256，解压到新目录。以下示例在云端运行。

```bash
mkdir -m 700 ufi003-cloud
tar -xzf ufi003-cloud-amd64.tar.gz -C ufi003-cloud
cd ufi003-cloud
sha256sum -c SHA256SUMS
sudo bash cloud.sh check
```

check 只做环境和语法检查。visitor 安装单独的 frpc，不改动 frps。https 只用于尚未运行其他 Web 服务的云主机。保留已有 80、443、2019 的服务，避免直接覆盖旧站点配置。

### 3　DNS

在 mitoto.cn 的权威 DNS 提供商处新增或核对 A 记录。主机记录填写 `ufi003`，记录值填写阿里云服务器实际公网 IPv4。若已有同名记录或通配解析，先确认原用途。没有可用 IPv6 路径时不要新增 AAAA，已有 AAAA 也要核对。不要填板端地址或局域网 IP。参考 [阿里云 DNS 添加记录](https://help.aliyun.com/zh/dns/add-a-dns-record)。

```powershell
Resolve-DnsName ufi003.mitoto.cn -Type A
Resolve-DnsName ufi003.mitoto.cn -Type AAAA
```

### 4　两端配置隧道

在可信终端运行一次 `openssl rand -hex 32` 生成专用 STCP 共享密钥并保存在密码管理器。它与已有 frps token、管理密钥、SSH 密码各自独立。不要在命令行、聊天或 Git 提交中写入这些值。

在云端解压目录运行以下命令。

```bash
sudo bash cloud.sh visitor
sudo /usr/local/lib/ufi003-panel/tunnel.sh cloud
```

在小板的 SSH 终端运行以下命令。

```bash
sudo /usr/local/lib/ufi003-panel/tunnel.sh board
```

两端使用同一 frps 的实际地址、bindPort、token 和新生成的 STCP 密钥。云端访问者可以使用内部可达地址，但开启证书验证时地址要匹配服务端证书。向导默认适配 token 模式，当前输入格式不支持含空白或单引号的 token。口令隐藏输入，先生成临时 TOML，用 frpc verify 检查后才可输入 ENABLE 启动。具体配置在 `/etc/ufi003-tunnel/frpc.toml`，不要复制到仓库。

两端建议提供可信 frps CA 的 PEM 文件以验证服务端身份。TLS 加密和校验服务端身份是两个步骤。无 CA 时脚本会提醒并要求单独确认，公网生产环境建议先解决证书验证。域名的公网 HTTPS 证书由云端反向代理管理，和 frps 的 TLS 证书用途不同。

两端都检查 `sudo systemctl status ufi003-frpc` 和 `sudo journalctl -u ufi003-frpc -n 30 --no-pager`。在云端确认 `ss -lnt | grep 18082` 只显示 127.0.0.1。在云端本机执行以下检查，预期返回 401，证明请求到达面板且匿名访问受限。

```bash
curl -i -H 'Host: ufi003.mitoto.cn' -H 'X-Forwarded-Proto: https' http://127.0.0.1:18082/api/status
```

### 5　配置 HTTPS，以下方案只选一种

**没有其他 Web 服务时使用独立 Caddy。** 在云端确认安全组和主机防火墙允许正常 HTTP 和 HTTPS 验证，解析已指向本机，再运行下列命令。部署脚本会检查端口、本机访问者、DNS 和配置。输入 HTTPS 后才启用服务。

```bash
sudo bash cloud.sh https
sudo systemctl status ufi003-caddy
sudo journalctl -u ufi003-caddy -n 60 --no-pager
```

证书和账户数据保存在 `/var/lib/ufi003-caddy/data`。保持目录可写、系统时间正确、DNS 和验证端口长期有效。Caddy 会自动管理证书。已有 Caddy 时将 [站点块](../panel/setup/Caddyfile) 合并到已有主配置，通过验证后重载原服务，继续使用原来的证书存储。

**已有 Nginx 时继续用现有实例。** [nginx.conf](../panel/setup/nginx.conf) 是站点示例，放入现有 http 上下文的 include 目录，不能覆盖 nginx.conf 主文件。先核对是否存在同名站点，备份并使用 nginx -t 校验。它初始只监听 80，用来引导证书签发。未通过 HTTPS 的请求会被管理程序拒绝。宝塔等管理面板优先使用其内置站点管理、证书续签和 WebSocket 功能。使用 Certbot 且已有相应插件的普通 Nginx 可参考下列步骤，命令会变更对应站点，操作前应确认站点路径和代理位置。

```bash
sudo nginx -t
sudo systemctl reload nginx
sudo certbot --nginx --redirect -d ufi003.mitoto.cn
sudo nginx -t
sudo certbot renew --dry-run
systemctl list-timers --all | grep -i certbot
```

确认 HTTPS 的 location 保留示例的代理头与 WebSocket 设置。若用 cron 或其他 ACME 客户端，应检查其实际续签任务和续签后 Nginx 重载方式。参考 [Certbot 文档](https://eff-certbot.readthedocs.io/en/stable/using.html)。

### 6　正式验收与回退

- 用手机移动数据访问 `https://ufi003.mitoto.cn/`，浏览器应验证证书链和域名，不跳过警告。未登录访问 `/api/status` 应返回 401。通过 HTTP 访问应跳转到 HTTPS。
- 登录后核对真实主机名、进程、内存及温度。终端应能再次登录，运行 `uname -m`，测试窗口调整和 `exit`。退出面板后原会话应失效。
- 板子掉线再恢复时观察方案 B 和 frpc 自动重连。保留 USB。临时中断期间代理出现 502 时先检查两端 frpc、访问者端口和面板状态。
- 若需停用公网访问，先在板端运行 `sudo systemctl disable --now ufi003-frpc`。在云端停用专用访问者和本项目独占的 ufi003-caddy，或移除新增的独立站点后校验重载。保留其他网站、已有 frps 和证书目录。
- 若需停用本地管理，运行 `sudo systemctl disable --now ufi003-panel` 和 `sudo systemctl stop ufi003-console`。原有 USB SSH 和手机配网服务各自独立。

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
python.exe -B package.py cloud --arch amd64 --download
python.exe -B package.py cloud --arch arm64 --download
```

```bash
cd panel
go test -count=1 ./...
go vet ./...
node --check web/app.js
mkdir -p dist
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/ufi003-panel .
python3 -B package.py board --download
python3 -B package.py cloud --arch amd64 --download
python3 -B package.py cloud --arch arm64 --download
```

在未设置交叉编译环境变量的开发机终端中，可运行 `go run . -demo` 后打开 `http://localhost:18081/` 查看模拟数据。演示任务只保存在内存中，没有连接板子、重启或打开 SSH 的能力。不要和 USB 转发同时运行。

| 产物 | 来源与作用 |
| --- | --- |
| dist/ufi003-board-arm64.tar.gz | 本项目的 Go 服务、板端安装脚本、systemd 单元、ttyd 和 frpc |
| dist/ufi003-cloud-amd64.tar.gz | Linux x86_64 云主机用的 frpc、Caddy、脚本及反代示例 |
| dist/ufi003-cloud-arm64.tar.gz | Linux ARM64 云主机使用，不要在小板上作为云服务安装 |
| dist/cache、dist/downloads、dist/parts | 第三方缓存和下载中间文件，均不入库。用 package.py --download 可重新取得依赖 |
| dist/ui-test | 实机测试期间的本地自动化工作区和截图，不属于运行依赖。可按本章验收步骤在真实浏览器复核 |

依赖版本固定为 [frp 0.72.1](https://github.com/fatedier/frp/releases/tag/v0.72.1)、[ttyd 1.7.7](https://github.com/tsl0922/ttyd/releases/tag/1.7.7) 和 [Caddy 2.11.9](https://github.com/caddyserver/caddy/releases/tag/v2.11.9)。包中 frpc 版本是离线准备时选定的版本，已有 frps 的版本仍需确认。归档适合本机部署，公开仓库只收源码和下载脚本。再分发二进制前核对各上游项目的许可和相应源码义务。

### 新板安装或升级

已完成本次安装的板子可以跳过。先在 USB 端核对主机指纹。将板端归档传给 user。示例使用与主机命令行相同的已绑定 OpenSSH 客户端，使用私有绑定文件时显式指定 UserKnownHostsFile。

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

重新打开 USB 工具获取新密钥。不要在公共 Issue、提交记录、实机截图或测试日志中发布管理密钥、token、SSH 口令或 STCP 密钥。

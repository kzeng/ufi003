# 08　从公网 443 到 UFI003：Nginx SNI 分流与 FRP 内网穿透

[第 07 章　部署、验收与回退](07-panel.md) · [板端隧道配置生成器](../panel/setup/tunnel.sh) · [板端 Caddyfile](../panel/setup/Caddyfile)

**浏览器连接云端 `443`，板子主动连接云端 `7000`。这两条连接在 frps 内部通过域名注册信息和工作通道关联起来。** Nginx 给本站选定的路径是 `443 → 17444 → 17443`。到达 `17443` 后，frps 查找已经注册的代理，使用对应的 FRP 工作通道转发数据。这里没有一条把 `17443` 直接转发到 `7000` 的 Nginx 规则。

本文依据 2026-12-29 的项目部署记录（提交 `7f233f7`）及板端配置编写。云端 frps 为 0.71.1，板端 frpc 为 0.72.1，Caddy 为 2.11.9。云端配置片段用于说明关键指令，省略了其他站点、证书和认证配置，不能直接覆盖生产文件。

## 1　先看两条连接

假设你在外面用手机流量打开 [UFI003 管理面板](https://ufi003.mitoto.cn/)。在手机发起访问前，家里的板子通常已经完成了第一步。

| 谁发起 | 连接到哪里 | 目的 |
| --- | --- | --- |
| 家里的 UFI003 上的 frpc | 云端 `mitoto.cn:7000` | 建立 FRP 会话，完成认证、注册代理、维护控制连接，按需提供工作通道 |
| 手机浏览器 | 云端 `ufi003.mitoto.cn:443` | 建立到管理面板的 HTTPS 连接，接收板上 Caddy 提供的站点证书 |

下图中实线表示访问数据的传递方向，虚线表示板子先发起的注册。响应沿访问路径反向返回。

```mermaid
flowchart TB
    B["手机浏览器"] -->|"ufi003.mitoto.cn"| N
    subgraph cloud["阿里云 ECS"]
        N["Nginx Stream · TCP 443"]
        N -->|"本站 SNI"| H["Nginx · 127.0.0.1:17444<br/>读取并移除 PROXY 头"]
        N -->|"其他域名"| O["原站点 Nginx · 127.0.0.1:8443"]
        H -->|"原始 TLS 字节流"| V
        subgraph server["同一个 frps 进程"]
            V["HTTPS 虚拟主机 · 17443"] -->|"按 SNI 查找代理"| R["已注册代理与工作通道"]
            K["FRP 客户端入口 · 7000"] -.->|"登记域名和客户端"| R
        end
    end
    subgraph home["家庭网络 · UFI003"]
        F["frpc"] --> C["Caddy · 127.0.0.1:18443"]
        C -->|"本机 HTTP / WebSocket"| P["Go 面板 · 127.0.0.1:18081"]
    end
    F -.->|"板子主动连接并注册"| K
    R -->|"FRP 工作通道中的浏览器数据"| F
```

家庭路由器允许板子发起出站连接，并为连接维护 NAT 状态。连接建立后双方都能发送数据。即使家庭宽带没有公网 IPv4，云端也能通过板子建立的通道把请求送回家。手机无需安装 frpc，家庭路由器无需为面板设置入站端口映射。公网访问的数据要经过阿里云，会占用云端带宽。

## 2　板子先在 7000 上注册

板端 [ufi003-frpc.service](../panel/setup/ufi003-frpc.service) 启动 frpc，读取 `/etc/ufi003-tunnel/frpc.toml`。下列节选展示实际选用的 `sni` 模式，已省略认证凭据。

```toml
serverAddr = "mitoto.cn"
serverPort = 7000
loginFailExit = false
transport.tls.enable = true
transport.tls.trustedCaFile = "/etc/ufi003-tunnel/ca.pem"
transport.tls.serverName = "mitoto.cn"

[[proxies]]
name = "ufi003-panel-https"
type = "https"
customDomains = ["ufi003.mitoto.cn"]
localIP = "127.0.0.1"
localPort = 18443
```

1. frpc 从家庭网络主动连接 `mitoto.cn:7000`，验证云端 FRP 服务的 TLS 证书，并完成 token 认证。
2. frpc 请求注册名为 `ufi003-panel-https` 的 HTTPS 代理，声明自己负责域名 `ufi003.mitoto.cn`。
3. 注册成功后，frps 就能根据这个域名选到对应代理和客户端。板端 frpc 保存该代理对应的本机目标 `127.0.0.1:18443`。
4. frpc 维持控制连接。等到公网用户到来，frps 可以通过它通知 frpc 提供工作通道。

**注册成功只说明域名和客户端的关联已经建立。** 此时 Caddy 可能还在等校时，Go 面板也可能尚未启动。对外能否打开页面，需要继续验证后面的环节。

## 3　浏览器进入 443，Nginx 怎么知道该往哪里送

部署时 `ufi003.mitoto.cn` 的 DNS A 记录指向阿里云公网 IPv4。用户输入 HTTPS 地址且省略端口，浏览器默认连接 TCP 443。很多域名可以解析到同一个 IP，单看目标 IP 和端口无法区分用户要访问哪个网站。

浏览器建立 TCP 连接后，会发送 TLS 握手的第一条消息 **ClientHello**。本次部署依赖其中可读的 **SNI**（Server Name Indication，服务器名称指示）字段。

```text
ClientHello
  server_name = ufi003.mitoto.cn
  ALPN        = h2, http/1.1        （普通浏览器示例）
```

Nginx Stream 的 `ssl_preread` 预读这段握手信息，把目标域名放到 `$ssl_preread_server_name`。此时还没有发出 HTTP 请求。Nginx 在这里可以按域名选路，无法按 `/api/status`、`/console/` 等加密后的 URL 路径选路。登录密钥和 Cookie 也无需交给云端处理。参见 [Nginx ssl_preread 文档](https://nginx.org/en/docs/stream/ngx_stream_ssl_preread_module.html)。

下面用一段等价的简化配置说明选择过程。

```nginx
stream {
    map $ssl_preread_server_name $target {
        ufi003.mitoto.cn  127.0.0.1:17444;
        default           127.0.0.1:8443;
    }

    server {
        listen 443;
        ssl_preread on;
        proxy_protocol on;
        proxy_pass $target;
    }

    server {
        listen 127.0.0.1:17444 proxy_protocol;
        proxy_pass 127.0.0.1:17443;
    }
}
```

| ClientHello 中的域名 | 第一个上游 | 谁最终完成浏览器 TLS 握手 |
| --- | --- | --- |
| `ufi003.mitoto.cn` | 云端回环 `17444`，继续到 frps | 板上的 Caddy |
| 其他既有网站 | 云端回环 `8443` | 云端原有 Nginx HTTPS 服务 |

按上述默认规则，如果客户端没有提供可识别的本站 SNI，就会走默认分支。因此直接访问公网 IP、只改 HTTP Host 头，都不能等价模拟正常的本站域名访问。

## 4　为什么多走一跳 17444

原有网站需要记录真实访客 IP，并按来源地址限流。外层 Nginx 接受访客连接后，会新建一条到本机上游的 TCP 连接。上游直接看到的连接来源是回环地址。为了保留原始地址，外层启用了 **PROXY protocol**，在原始 TLS 数据前加一段连接信息。

```text
浏览器 → Nginx 443          [TLS ClientHello][后续 TLS 数据…]
443 → 本机 17444           [PROXY 头][TLS ClientHello][后续 TLS 数据…]
17444 → 本机 frps 17443    [TLS ClientHello][后续 TLS 数据…]
```

两处相似的指令方向相反。

| 指令 | 方向 | 在这里做什么 |
| --- | --- | --- |
| `proxy_protocol on;` | 向上游发送 | 外层 443 转发时在数据前添加 PROXY 头 |
| `listen 127.0.0.1:17444 proxy_protocol;` | 接收连接 | 内层 17444 先读取该头，随后只把 TLS 字节流转给 17443 |

其他网站的 `8443` 入口会读取这个头以恢复客户端地址。本站的 frps HTTPS 入口则期望从 TLS ClientHello 开始解析。若保留外层加头行为却直接绕过 `17444`，frps 会先读到 PROXY 头，可能在识别域名之前就失败。普通登录和证书验证都会受影响。

**17444 是本机为兼容已有网站设置的适配端口。** 它不解密 TLS，也不向公网开放。这个分支去掉了来源地址头，不能据此假定板端日志能记录公网访客的真实 IP。参见 Nginx 的 [发送端指令](https://nginx.org/en/docs/stream/ngx_stream_proxy_module.html#proxy_protocol) 和 [接收端指令](https://nginx.org/en/docs/stream/ngx_stream_core_module.html#listen)。

## 5　到达 17443 后，frps 如何找到 7000 连接进来的板子

同一个 frps 进程承担两项职责。下面是云端配置中与这两个入口有关的三个字段。

```toml
bindPort = 7000
proxyBindAddr = "127.0.0.1"
vhostHTTPSPort = 17443
```

`bindPort` 接受 FRP 客户端连接。`vhostHTTPSPort` 接受用户的 HTTPS 流量。`proxyBindAddr` 让这个代理入口只监听云机回环地址，Nginx 可以在本机访问它。

**为什么 Nginx 和 frps 都要读一次 SNI？** 因为两次查找解决的问题不同。

| 查找位置 | 要回答的问题 | 本次结果 |
| --- | --- | --- |
| Nginx 443 | 这个域名由本机网站处理，还是交给 FRP？ | 交给 FRP，先经过 17444 |
| frps 17443 | 哪个已注册的 HTTPS 代理负责这个域名？ | `ufi003-panel-https`，对应 UFI003 上的 frpc |

frps 预读 ClientHello 取得域名，匹配注册的代理，并保留读过的数据供后续转发。接下来它为该用户连接取得一个 FRP **工作通道**。

1. 如果已有可用的工作通道，frps 可以直接取用。
2. 如果没有，frps 在控制连接上发出 `ReqWorkConn`，让对应 frpc 提供工作通道。开启 TCP 多路复用时，可以复用已有底层 TCP 连接，在其上建立逻辑流。
3. frps 把用户连接与工作通道关联，通知 frpc 使用哪个代理。frpc 根据自己的 `localIP` 和 `localPort` 连接板上 Caddy。
4. 双方双向转发数据。浏览器最初的 ClientHello 到达 Caddy，Caddy 返回站点证书并完成握手，随后加密的 HTTP 请求和响应沿这条路径往返。

因此，`7000` 既是板端连接 frps 的入口，也可以承载复用的工作流。**控制消息与网页字节流在逻辑上分开**。即使看不到每次打开网页都新增一条到 `7000` 的 TCP 连接，隧道也可能完全正常。一个浏览器连接还可以承载多次 HTTP 请求。

可沿着 frps 0.71.1 的源码核对这四步：[解析 ClientHello](https://github.com/fatedier/frp/blob/v0.71.1/pkg/util/vhost/https.go) → [登记 HTTPS 域名](https://github.com/fatedier/frp/blob/v0.71.1/server/proxy/https.go) → [获取工作通道](https://github.com/fatedier/frp/blob/v0.71.1/server/control.go) → [关联用户连接与工作通道](https://github.com/fatedier/frp/blob/v0.71.1/server/proxy/proxy.go)。另见 [FRP TCP 多路复用说明](https://gofrp.org/zh-cn/docs/features/common/network/network/)。

## 6　谁持有证书，谁能看到请求内容

| TLS 连接 | 客户端校验的名称 | 提供证书的服务 | 证书维护 |
| --- | --- | --- | --- |
| 板端 frpc → 云端 frps | `mitoto.cn` | 云端 frps，端口 7000 | 云端 Certbot，续期部署钩子让 frps 加载新证书 |
| 浏览器 → 板端 Caddy | `ufi003.mitoto.cn` | 板上 Caddy，端口 18443 | 板上 Caddy 通过 ACME 申请及续签 |

云端可以根据域名、地址等连接信息分流。在这套透传配置下，浏览器的 HTTPS 内容一直加密到板上 Caddy。Caddy 完成解密后，才把 HTTP 请求交给板上 `127.0.0.1:18081` 的 Go 面板。面板检查管理会话，浏览器终端的 WebSocket 也走同一入口，再由面板通过 Unix 套接字连接 ttyd，最后由 ttyd 在板上运行 SSH 客户端。

签发证书时，Let's Encrypt 也连接公网 443，发送包含本站 SNI 和特殊 ALPN 标识 `acme-tls/1` 的握手。Nginx 和 frps 沿用前面的分流路径，板上 Caddy 处理 TLS-ALPN-01 验证。若云端提前终止本站 TLS，验证握手就无法原样到达 Caddy。此方案无需给本站另开公网 80，也无需在板上保存 DNS API 密钥。参见 [Caddy 自动 HTTPS](https://caddyserver.com/docs/automatic-https) 和 [Let's Encrypt 验证方式](https://letsencrypt.org/docs/challenge-types/#tls-alpn-01)。

板子离线启动时可能时间不准。[启动脚本](../panel/setup/start-https.sh) 会先等 systemd-timesyncd 完成首次校时，再执行 Caddy。因此即使 `ufi003-caddy` 显示 active，也应检查 `18443` 是否已监听。长期断电、时间异常、代理未注册或公网 443 不通都可能影响续签。

## 7　按端口定位问题

相同的 `127.0.0.1` 在两台机器上分别指向各自本机。云端的 `17443` 和板端的 `18443` 相差一位，排查时先确认所在机器。

| 机器 | TCP 端口 | 接收方 | 正常访问来源 |
| --- | ---: | --- | --- |
| 阿里云 | 443 | Nginx Stream | 公网浏览器、证书机构 |
| 阿里云 | 7000 | frps 客户端入口 | 获准连接的 frpc |
| 阿里云 | 8443 | 其他网站的 Nginx HTTPS | 云机本地 Nginx |
| 阿里云 | 17444 | Nginx 读取 PROXY 头 | 云机本地 Nginx |
| 阿里云 | 17443 | frps HTTPS 虚拟主机 | 云机本地 17444 |
| UFI003 | 18443 | Caddy | 板端 frpc |
| UFI003 | 18081 | Go 面板 | 板端 Caddy、USB SSH 转发 |

### 第一步　在外网客户端确认域名和 HTTPS

以下示例适用于 Ubuntu 终端。第一条检查完整访问路径，第二条用同一条路径检查未登录时的访问控制。

```bash
curl -sS --max-time 10 -o /dev/null -w '首页 %{http_code}\n' https://ufi003.mitoto.cn/
curl -sS --max-time 10 -o /dev/null -w '匿名状态接口 %{http_code}\n' https://ufi003.mitoto.cn/api/status
```

正常情况下，首页返回 200，匿名状态接口返回 401。首页还应当显示 UFI003 登录页，避免把同一台云机上其他网站的 200 当作成功。若证书域名不符，优先核对 DNS、访问域名和 443 的 SNI 分流，不要关闭证书验证。

### 第二步　在阿里云主机检查各入口

```bash
sudo ss -lntp | grep -E ':(443|7000|8443|17443|17444)[[:space:]]'
systemctl is-active nginx frps
sudo journalctl -u frps -n 30 --no-pager
```

检查 443 归属 Nginx，7000 和 17443 归属 frps，17444 归属 Nginx。确认三个回环入口 8443、17443、17444 都只绑定本机。不要为了调试把这些回环端口加入公网安全组。

如果云机已装 curl，可以直接连接本机 frps 的 17443，保留原域名、SNI 和证书校验，以便单独验证 FRP 到板子的路径。

```bash
curl -sS --max-time 10 --noproxy '*' \
  --connect-to ufi003.mitoto.cn:443:127.0.0.1:17443 \
  -o /dev/null -w '从 frps 开始 %{http_code}\n' https://ufi003.mitoto.cn/
```

若此处成功而外网失败，优先检查 DNS、云安全组、443 分流和 17444 的头部处理。直接用普通 HTTPS 客户端访问 17444 会缺少它期待的 PROXY 头，无法模拟外层 Nginx 的行为。

### 第三步　在板子上通过 USB SSH 检查

```bash
systemctl is-active ufi003-frpc ufi003-caddy ufi003-panel
timedatectl status
sudo ss -lntp | grep -E ':(18443|18081)[[:space:]]'
sudo journalctl -u ufi003-frpc -u ufi003-caddy -n 40 --no-pager
```

| 观察结果 | 优先检查 |
| --- | --- |
| frpc 登录失败 | 家庭网络、DNS、时间、7000 可达性、frps 证书与 token |
| 登录成功，代理注册失败 | 同名代理或域名冲突、frps 的 HTTPS 虚拟主机配置 |
| 代理已注册，18443 未监听 | 等待校时的启动脚本、Caddy 启动日志 |
| 站点证书正确，页面返回 502 | 板端 18081 是否监听、Go 面板是否运行、Caddy 上游配置 |
| 页面正常，只有终端打不开 | 管理会话、WebSocket、ufi003-console 和本机 SSH |

以上命令用于观察状态。分享日志前请移除凭据和个人信息。具体部署、停用、证书目录与回退步骤见 [第 07 章](07-panel.md)。

## 8　验收记录与范围

- 2026-12-29 部署时，已记录 frpc 登录及代理注册成功、首次证书签发成功、首页 200、匿名状态接口 401。
- 2026-12-30 从当前电脑再次访问公网首页，证书校验通过，HTTP 200，页面包含 UFI003 登录表单和 Python 脚本入口。本文的云端内部端口来自部署记录，本次未登录云机逐项核对。
- 实际到期续签、家庭网络中断后自动恢复和独立供电冷启动仍需分别验证。本文的分段检查命令可用于后续验收。

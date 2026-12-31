# FnNekoBox（fnnekobox）

把 [NekoBoxForAndroid](https://github.com/MatsuriDayo/NekoBoxForAndroid) 的 **sing-box 内核**移植到飞牛 fnOS，配一套 Web 面板，打成可安装的 fpk 包。
Android 图形界面无法运行在 fnOS 上，因此保留内核与协议能力，交互改为浏览器面板（与 [FnClash](https://github.com/yinpengjv/FnClash) 同一套思路）。

- 项目仓库：<https://github.com/yinpengjv/FnNekoBox>
- 产品显示名：**FnNekoBox**；应用标识 / 包名：`fnnekobox`；版本：`1.1.3`；平台：`x86`
- 发布包：`Releases` 中的 `fnnekobox.fpk`

## 命名与来源

- **FnNekoBox** 是本项目的显示名（与 FnClash 命名体系一致，明确为 fnOS 移植/衍生版，避免与官方 NekoBox 混淆）。
- 应用标识 `fnnekobox` 保持稳定，升级路径与数据目录 `/var/apps/fnnekobox` 不受影响；包名 `fnnekobox.fpk` 由 appname 决定。
- 上游：NekoBox for Android（GPL-3.0）与 sing-box（GPL-3.0），详见下文「开源许可」。

## 目录

```
├── fpk/                    fpk 源文件目录
│   ├── manifest            应用元信息（appname=fnnekobox, display_name=FnNekoBox, version=1.1.3）
│   ├── ICON.PNG / ICON_256.PNG
│   ├── app/
│   │   ├── ui/             fnOS 桌面入口配置与图标
│   │   ├── LICENSE         GPL-3.0 许可全文（随包）
│   │   └── THIRD-PARTY-NOTICES.md  第三方组件、修改说明与源码获取方式
│   │   （app/sing-box 与 app/fnnekobox-server 不提交到仓库）
│   ├── cmd/                start / stop / status / cleanup-tun 与安装、升级、卸载钩子
│   ├── config/             privilege（root 运行，供 TUN 使用）、resource
│   └── wizard/             安装向导（无步骤）
├── manager/                管理服务源码（Go）
│   ├── main.go             HTTP API + 静态资源 + Clash API 反向代理
│   ├── store.go            设置 / 订阅 / 节点持久化，sing-box 配置生成，免责声明状态
│   ├── parse.go            订阅解析：Clash YAML、v2rayN/SS 链接、sing-box JSON
│   ├── fetch.go            拉取订阅、解析 subscription-userinfo 与 Content-Disposition
│   ├── proc.go             内核进程管理、日志环形缓冲、就绪探测
│   ├── traffic.go          每秒采样 Clash API 的流量，计算速率 / 峰值 / 60 秒历史
│   ├── services.go         经本地代理端口并发检测 4 个国外站点连通性
│   ├── proc_unix.go / proc_windows.go
│   └── web/                面板前端（index.html / style.css / app.js / icon.png，编译时内嵌）
├── tools/
│   ├── icon.svg            应用图标矢量源文件（蓝底 + 白猫 + 橙色箱子）
│   └── icongen/            图标缩放工具，生成 fpk 所需各尺寸 PNG
├── samples/                测试用示例订阅（无真实节点）
├── LICENSE                 GPL-3.0 许可全文
└── README.md
```

## 内核来源与版本

- 上游仓库 `NekoBoxForAndroid/libcore/go.mod` 指定 `github.com/sagernet/sing v0.7.18`、`quic-go v0.52.0-sing-box-mod.3`，对应 sing-box **v1.12.x** 系列；本项目使用同系列最新稳定版 **v1.12.25**（未修改上游源码）。
- 对应源码地址、版权通知与编译标签记录见 `fpk/app/THIRD-PARTY-NOTICES.md` 与 `NOTICE`。

## 功能（1.1.3）

- **订阅导入**：订阅链接或直接粘贴内容，自动识别 Clash(Meta) YAML、v2rayN / SIP002 分享链接（base64 或纯文本）、sing-box JSON；按 `Content-Disposition` 推断订阅名称，读取 `subscription-userinfo` 显示流量与到期。
- **协议**：Shadowsocks、VMess（WS/gRPC/H2/HTTPUpgrade + TLS/uTLS）、VLESS（含 REALITY、flow）、Trojan、Hysteria / Hysteria2、TUIC、SOCKS5、HTTP(S)、AnyTLS。
- **节点管理**：逐节点测速（Clash API delay）、按延迟排序、搜索、切换节点、自动选择（urltest，3 分钟，容差 50ms）。
- **代理端口**：mixed 入站同时支持 HTTP 与 SOCKS5，默认 7890，可改端口、可关闭局域网访问。
- **TUN 全局模式**：gvisor 栈，`auto_route` + `auto_detect_interface`，排除内网网段，规则索引 9000 / 路由表 2022，启停与卸载均清理残留；需要 root 与 `/dev/net/tun`。
- **DNS**：`223.5.5.5` 直连解析 `localhost` / `.local` / `.lan` / `.internal` / `.arpa` 及规则模式下的 `.cn`；其余域名经代理链走 DoH（`https://1.1.1.1/dns-query`，`detour: proxy`），避免 TUN 下拿到被污染的境外域名地址；无节点时退回纯直连。
- **仪表盘**：
  - 上传 / 下载实时流量卡：当前速率、峰值、累计与最近 60 秒**折线图**（每秒采样）；位于内核卡片正下方。
  - 配置卡片：主订阅名称、更新时间、已用百分比与进度条、全部 / 已用 / 剩余流量，标题栏显示「N 订阅 · M 节点」。
  - 服务状态卡片：Google、GitHub、YouTube、ChatGPT 四项，内核启动后自动 / 手动经代理检测，区分正常 / 受限 / 超时 / 不可用。
  - 配置卡与服务状态卡与上下卡片等宽对齐。
- **免责声明**：首次启动（或声明版本更新后首次打开）弹出，同意状态按版本记录在数据目录 `settings.json`；设置页「关于」可回看；含 GPL-3.0 优先条款。
- **应用图标**：原创矢量图（`tools/icon.svg`）。
- **界面交互**：侧栏 / 底部导航带滑动高亮游标；页面切换左右滑动进入；适配移动端。
- **关于与链接**：关于区的应用版本、开发者、项目仓库均链接到 <https://github.com/yinpengjv/FnNekoBox>。
- **网关接入**：管理服务监听 `${TRIM_APPDEST}/app.sock`（unix socket），由 fnOS 统一网关挂载到 `/app/fnnekobox`；另有 `-http 127.0.0.1:8787` 调试监听。

## 数据与文件

数据目录 `${TRIM_PKGVAR}`（默认 `/var/apps/fnnekobox/var`）：

| 文件 | 说明 |
|---|---|
| `settings.json` | 端口、局域网、TUN、路由模式、测速地址、随应用启动、免责声明已同意版本 |
| `subscriptions.json` | 订阅与解析后的出站（tag / server / port / outbound / 流量元数据） |
| `config.json` | 每次启动或变更时生成的 sing-box 配置（可读，便于排障） |
| `core.log` | 内核与管理服务日志（4 MB 轮转） |
| `cache.db` | sing-box cache_file（记住选择器当前节点等） |

## 上传 / 下载流量的统计方式（实现说明）

- 后端 `traffic.go` 每秒（`time.Ticker` 1s）请求一次内核 Clash API 的 `/connections`，读取 `uploadTotal` / `downloadTotal`（sing-box 进程启动以来的累计字节）。
- 速率 = 两次采样的增量 ÷ 实际时间间隔（`dt` 下限钳制为 0.2s）；峰值 = 本次内核进程运行期间的最大速率；累计直接取 API 返回值。
- 每次采样把速率追加进 `upHistory` / `downHistory`，只保留最近 60 个点（约 60 秒）；内核停止或重启后清零。
- 采样请求失败（内核启动中 / 停止中）时不改累计，仅补 0；若累计值回退则视为新进程重新建立基线。
- 前端在仪表盘可见时每 1 秒拉一次 `/api/traffic`，用 Canvas 按 60 点绘制折线、渐变面积、平滑曲线与最新采样点；页面不可见（`document.hidden`）时暂停。

## 开源许可与合规

- 本项目以 **GPL-3.0-or-later** 发布，许可全文见 `LICENSE`（GNU GPL v3 全文，35 KB）；随包 `fpk/app/LICENSE` 同步附带。
- 上游版权与许可通知原文（sing-box、NekoBox for Android，含 sing-box 的名称使用附加条款）见 `NOTICE`，随包 `fpk/app/NOTICE` 同步附带。
- 随包分发 sing-box v1.12.25（GPL-3.0-or-later，未修改，源码：<https://github.com/SagerNet/sing-box/tree/v1.12.25>）。
- 参考 NekoBox for Android（GPL-3.0）的内核方案与协议实现；原因 Android 界面与原始图标未包含在本包内。
- 修改说明、第三方组件、对应源码获取方式与 GPL-3.0 第 5 条要求的变更声明见 `fpk/app/THIRD-PARTY-NOTICES.md`（随包分发）。
- 免责声明不限制、也不替代 GPL-3.0 授予用户的权利；如冲突以 GPL-3.0 为准。

## 测试记录（2026-12-31）

运行环境：Windows 上使用同一份管理服务源码 + 同版本 sing-box（Windows 构建）冒烟；Linux 产物为同一源码交叉编译，开发机无 fnOS 设备与可用 Docker/WSL。

- 示例订阅（7 种协议 + 1 个不支持类型）：解析 7 个节点、跳过 1 个，`sing-box check` 通过。
- v2rayN base64 订阅（7 条链接）：全部解析，SOCKS `base64(user:pass)` 兼容；删订阅、去重合并、更新接口正常。
- 真实订阅（测试用，未写入仓库）：
  - 69 个节点：anytls 27、hysteria2 26、vless 16，0 跳过；名称「青瓷」与约 310 GB / 324 GB 流量正确显示。
  - 逐节点测速：57 可用 / 12 失败（其中 3 个为机场信息占位节点）；最快 148 ms。
  - 经自研内核（空闲端口 17890，避免与本机其它代理的 7890 冲突）：6 MB 限速下载成功；`/api/traffic` 实时速率、峰值、累计与 60 秒历史正常；`/connections` 连接数与上下行字节持续增长。
  - 自动连通性检测 4 项均有响应：Google 204、GitHub 200、YouTube 200、ChatGPT 403（判为受限，属站点侧策略）。
- DNS 污染对比：直连 `223.5.5.5` 会把 `www.youtube.com` 解析到 `31.13.92.37`、`www.google.com` 解析到 `174.132.167.252`；经本应用 `dns-proxy` 解析为 `142.251.x.x` / `74.125.200.x` 真实地址。
- 1.1.2 / 1.1.3 界面：流量折线图、服务状态 4 项、配置/服务状态卡与上下卡片等宽对齐、导航滑动游标、桌面 1440px 与窄屏 520px 截图检查通过。

### 未在真实 fnOS 上验证的部分

- fnOS 网关对 `app.sock` 的挂载与 `/app/fnnekobox/ui/` 访问（实现与 FnClash 一致；1.0.1 起服务可被拉起，新版本页面的真机表现待确认）。
- Linux 下 TUN 实际建链；root 运行时内核内存显示（读取 `/proc/<pid>/status`）。
- 真实代理端口在 NAS 上可能被其它应用占用（如 FnClash 默认也是 7890），可在设置页改端口。

## 已知限制与提示

- 订阅流量来自 `subscription-userinfo` 响应头，部分机场不返回或不实时；仪表盘取「第一个带流量信息的订阅」，多订阅暂不支持手动切换主订阅。
- 上传 / 下载流量只统计经过代理内核的流量（含规则直连），不含 NAS 其它进程；累计为本次内核运行期间，重启清零。
- 服务状态检测会经代理访问这些站点，产生少量流量；HTTP 4xx/5xx（如 ChatGPT 对机房 IP 返回 403）标为「受限」而非网络故障。
- 机场下发的 Clash 分流规则、策略组、规则集会忽略，只取节点；路由由应用内「规则 / 全局」与内网直连策略生成。
- 仅提供 x86_64（amd64）内核；ARM 版 fnOS 需自行 `GOARCH=arm64` 交叉编译。

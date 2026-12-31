# FnNekoBox（fnnekobox）

把 [NekoBox for Android](https://github.com/MatsuriDayo/NekoBoxForAndroid) 的 **sing-box 内核**移植到飞牛 fnOS 的原生应用：内核 + Go 管理服务 + 内嵌 Web 面板，无需 Docker。

- 显示名：**FnNekoBox**　应用标识 / 包名：`fnnekobox`　版本：`1.1.4`　平台：`x86`
- 项目主页与发布包：<https://github.com/yinpengjv/FnNekoBox>

## 功能

- 订阅导入：Clash YAML、v2rayN / SIP002 链接、sing-box JSON；显示流量与到期。
- 协议：Shadowsocks、VMess、VLESS（含 REALITY）、Trojan、Hysteria / Hysteria2、TUIC、SOCKS5、HTTP(S)、AnyTLS。
- 节点：测速、排序、搜索、切换、自动选择（urltest）。
- 代理：HTTP / SOCKS5 混合端口；TUN 全局模式（root + `/dev/net/tun`）；规则 / 全局路由；境外域名经代理 DoH 解析。
- 面板：仪表盘（站点流量、上传 / 下载折线图、服务状态）、节点、订阅、设置、日志；适配桌面与飞牛手机 App。
- 合规：首次启动展示免责声明（按版本记录同意状态），设置页可回看。

## 目录

```
├── fpk/               fpk 源文件（manifest、cmd 生命周期脚本、config、ui、图标、LICENSE、NOTICE、第三方声明）
├── manager/           管理服务源码（Go）与内嵌 Web 面板
├── tools/             图标矢量源文件与缩放工具
├── samples/           示例订阅（无真实节点）
├── LICENSE / NOTICE    GPL-3.0 全文与上游版权通知
└── README.md
```

## 数据文件

数据目录为 `${TRIM_PKGVAR}`（默认 `/var/apps/fnnekobox/var`）：

| 文件 | 说明 |
|---|---|
| `settings.json` | 端口、TUN、路由模式、测速地址、自启、免责声明版本 |
| `subscriptions.json` | 订阅与解析后的节点（含流量元数据） |
| `config.json` / `core.log` / `cache.db` | 生成的 sing-box 配置、运行日志、内核缓存 |

## 开源许可

- 本项目以 **GPL-3.0-or-later** 发布，全文见 `LICENSE`；源码见项目主页。
- 随包分发未修改的 sing-box v1.12.25（GPL-3.0-or-later，源码：<https://github.com/SagerNet/sing-box/tree/v1.12.25>）。
- 移植思路参考 NekoBox for Android（GPL-3.0）；未包含其 Android 代码、界面与图标。
- 上游版权通知与修改说明见 `NOTICE`、`fpk/app/THIRD-PARTY-NOTICES.md`（随包附带）。
- 免责声明不限制、也不替代 GPL-3.0 授予的权利，冲突时以 GPL-3.0 为准。

## 已知限制

- 仅提供 x86_64 内核；ARM 版 fnOS 需自行交叉编译。
- 订阅流量来自 `subscription-userinfo` 响应头，部分机场不返回或不实时；多个订阅时取第一个带流量信息的订阅。
- 上传 / 下载流量仅统计经过代理内核的流量，累计随内核重启清零。
- 默认端口 7890 如被占用可在设置页修改；服务状态中的「受限」（如 403）表示网络可达但被站点策略限制。

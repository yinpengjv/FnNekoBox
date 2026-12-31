# Third-Party Notices / 第三方组件与开源许可声明

FnNekoBox（应用标识 `fnnekobox`，版本 1.1.3）是 GPL-3.0-or-later 许可的自由软件。
本项目源代码：https://github.com/yinpengjv/FnNekoBox
完整许可全文见随包附带的 `LICENSE`（GNU GPL v3 全文）；上游版权与许可通知原文见 `NOTICE`。

## 1. 本项目

- 名称：FnNekoBox（NekoBox for fnOS）
- 版权：Copyright (C) 2026 yinpengjv
- 许可：GPL-3.0-or-later
- 源码：https://github.com/yinpengjv/FnNekoBox

### 相对上游的修改说明（GPL-3.0 第 5 条）

本应用移植自 NekoBox for Android 的 sing-box 内核方案，针对飞牛 fnOS 做了以下修改，并全部以 GPL-3.0-or-later 发布：

- 新增 Go 编写的管理服务 `fnnekobox-server`（订阅解析、配置生成、进程管理、Clash API 代理、流量采样、连通性检测）及内嵌 Web 面板，替代原 Android 图形界面；
- 新增 fnOS 应用生命周期脚本（`cmd/`）、网关接入（unix socket + `/app/fnnekobox`）与 TUN 清理逻辑；
- 新增原创应用图标与界面资源（`tools/icon.svg`）；
- 未修改 sing-box 内核源码，仅以公开源码按下列版本与标签编译。

## 2. sing-box

- 项目：https://github.com/SagerNet/sing-box
- 版本：v1.12.25
- 许可：GPL-3.0-or-later
- 版权：Copyright (C) SagerNet 及 sing-box 贡献者；完整版权列表见上游源码与 `LICENSE`。
- 用途：随包分发的代理内核 `app/sing-box`（linux/amd64 静态编译）
- 对应源码：https://github.com/SagerNet/sing-box/tree/v1.12.25 （与本包内二进制对应的未修改上游源码）
- 上游许可附带条款：sing-box 的 LICENSE 声明「未经事先同意，衍生作品不得使用其名称或暗示与其关联」。本应用名为 FnNekoBox，仅在说明内置组件时如实提及 sing-box，不存在暗示由 sing-box 官方背书或关联的情形；上游 NOTICE 原文已随包附于 `NOTICE`。
- 编译方式（可复现）：

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -tags "with_conntrack,with_gvisor,with_quic,with_wireguard,with_utls,with_clash_api" \
  -ldflags "-s -w -X github.com/sagernet/sing-box/constant.Version=1.12.25" \
  -o sing-box github.com/sagernet/sing-box/cmd/sing-box
```

  依赖模块版本由 sing-box 自身的 `go.mod` / `go.sum` 锁定（Go 模块代理可获取完整源码）。

## 3. NekoBox for Android

- 项目：https://github.com/MatsuriDayo/NekoBoxForAndroid
- 许可：GPL-3.0
- 用途：本应用由该项目的 sing-box 内核方案移植到飞牛 fnOS；协议支持范围、内核编译标签与配置思路参考其实现。
- 本包不包含 NekoBox for Android 的任何 Android 二进制、APK、界面资源或原始图标；界面与图标均为本项目原创实现。

## 4. 前端与图标

- Web 面板（`fnnekobox-server` 内嵌的 HTML / CSS / JavaScript）为本项目原创实现，未使用第三方前端框架、字体或图标库。
- 应用图标 `ICON.PNG`、`ICON_256.PNG`、`app/ui/images/icon_*.png` 为本项目原创矢量图（`tools/icon.svg`）生成。

## 5. 获取对应源码

- FnNekoBox 修改版源码：https://github.com/yinpengjv/FnNekoBox
- sing-box 对应源码：https://github.com/SagerNet/sing-box/tree/v1.12.25
- GPL-3.0 全文：随包 `LICENSE` 文件，或 https://www.gnu.org/licenses/gpl-3.0.txt

如无法访问上述网络地址，可联系维护者（https://github.com/yinpengjv）获取对应源码副本。

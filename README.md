# BVN Online Mod

《死神 VS 火影》竞技版的非官方双人联机插件。装好后，从原版标题菜单的 **ONLINE PLAY** 进入房间。双方同时选人，各自控制自己的角色。游戏资源由两台电脑各自加载，联机可选中转或 P2P 直连。

**[① 官网下载原版游戏](https://bvn-sports.com/)**　·　**[② 下载联机 Mod](https://github.com/MetalLuroun/bvn-online-mod/releases/latest/download/BVN-Online-3.8.8.zip)**　·　[服主下载开服脚本](https://github.com/MetalLuroun/bvn-online-mod/releases/latest/download/BVN-Server-Setup.sh)　·　[校验文件](https://github.com/MetalLuroun/bvn-online-mod/releases/latest/download/SHA256SUMS.txt)　·　[版本记录](https://github.com/MetalLuroun/bvn-online-mod/releases)

## 第一次玩，先下载什么？

| 需要准备 | 下载与确认 |
| --- | --- |
| 原版游戏 | 打开 [5DPLAY 竞技版官网](https://bvn-sports.com/)，在 **游戏下载** 里选夸克网盘、百度网盘或腾讯微云。提取码以官网为准。下载 **Windows 竞技版 3.8.8.6 完整包**。若首页版本已更新，在综合下载中找历史竞技版。 |
| 联机插件 | 下载 [BVN-Online-3.8.8.zip](https://github.com/MetalLuroun/bvn-online-mod/releases/latest/download/BVN-Online-3.8.8.zip)。已安装原版的玩家只需这个 ZIP。GitHub 的 Source code 供开发者编译。 |
| 同一台联机服务器 | 向服主索取 `BVN1\|` 开头的连接码，或由一人按[开服指南](server/README.md)搭建。直连也需要服务器建房。下载包不带公共服务器或私人连接码。 |

**选对完整包。** 例如 `死神vs火影_竞技版 3.8.8.6.exe`。标有“旧版人物补充包”的文件只能补充角色。安装或解压后，确认目录中有 `Bleach vs. Naruto.exe`、`assets` 和 `version.json`。打开 `version.json`，检查 `version` 字段。两人应使用相同的原版小版本、角色补充包和 Mod。

本插件面向 **Windows x64**，实测原版为 **3.8.8.6**。手机 APK、原生 Mac 版和网页版无法安装这个 ZIP。Mac 用户可使用 [CrossOver 运行 Windows 版](#macos-可选启动方式)。官网友情链接中的 [BVNOL 网页联机大厅](https://bvnol.com/) 是独立服务，与本插件的房间码不互通。

> **从 v0.5.0 升级**　双方都要更新到 v0.6.0，保留原有 `BVN-Online/bvn-server.txt`。服主更新[开服脚本](server/README.md)并重新运行后，保持连接的房间不再有固定时限。

## 玩家安装

1. 先启动一次原版，确认能进入标题画面。关闭游戏，打开 `Bleach vs. Naruto.exe` 所在目录。
2. 解压 `BVN-Online-3.8.8.zip`。把里面的 **`assets` 和 `BVN-Online` 两个文件夹一起拖入游戏目录**，允许合并文件夹。首次安装只增加文件。更新时仅替换同名 Mod 文件，保留私人配置。
3. 双击原来的 `Bleach vs. Naruto.exe`。若原版提示更新，两人先保持版本一致。点击标题进入菜单，选第一项 **ONLINE PLAY**。看到原版局域网菜单下方的线路按钮就装好了。

```text
游戏目录/
├─ Bleach vs. Naruto.exe       原版启动文件
├─ version.json                原版版本信息
├─ assets/
│  └─ plugin/
│     └─ BvnOnline.swf         新增的标题入口
└─ BVN-Online/
   ├─ MenuAddon.swf
   ├─ dvn-net.exe              由游戏自动启动
   └─ …                        说明、许可和可选 Mac 启动工具
```

## 和朋友开一局

**第一次连接服务器**　向服主索取以 `BVN1|` 开头的整行连接码。两人各自复制这行，在 ONLINE PLAY 菜单按 **V** 或点击 **导入服务器**。看到相同的八位服务器编号后，就能开房。普通导入会记住服务器，下次可直接开局。

**已经拿到配置文件**　把服主私发的 `bvn-server.txt` 放入 `BVN-Online` 后启动即可。有预配置文件时可以跳过导入，按 V 仅在本次运行中切换。连接码和该文件包含使用服务器的邀请凭据，请私下传递。

| 谁来操作 | 怎么做 |
| --- | --- |
| 房主 | 在联机菜单按 S 选 **START A GAME**，按 J 建房。点击左上角的六位房间码复制，发给好友。 |
| 好友 | 选 **JOIN A GAME**，按 J，输入六位房间码后回车。房间码不含 0、1、I、O。 |
| 房主 | 等好友进入，按 J 或点 **START** 开始选人。 |
| 双方 | 都使用本机 **1P 键位**。房主控制蓝色 1P，好友控制粉色 2P。两人同时选主战、各自确认，再分别选择援护，房主选地图。 |
| 对战中 | F8 查看延迟。F9 调整本机缓冲，默认 0 帧，卡顿频繁可先试 1 帧。F11 切换全屏，三秒内按两次 F2 一起回房。 |

**分清两个码**　长连接码决定连哪台服务器。六位房间码只用来加入这次对战。八位服务器编号只供核对，无需输入。

## 选线路

默认 **R 仅中转**。不确定网络条件时，先用它完成第一局。

| 按键 | 功能 |
| --- | --- |
| R | 仅中转。任一方选 R，两端都用 TURN，不向对手发送本机直连地址。 |
| P | P2P 优先。双方都选 P 才会交换内外网 IP。建连阶段直连失败会尝试中转。只和可信好友使用。 |
| N | 检测出口 IPv4、UDP 端口映射、应答、延迟和波动。检测期间也可开房。 |
| I | 显示公网 IPv4 八秒，再按一次立即隐藏。 |

P 或 N 会向哔哩哔哩和 Cloudflare 的 STUN 节点查询网络地址。NAT 类型是对 UDP 映射的估计。实际线路以房间显示为准。P2P 也要通过同一台服务器建房。从 0.6.0 开始，双方并行发送每帧输入，收齐双边按键后再推进原版游戏。请两端都更新，无法与旧版联机。严重抖动仍可能暂停，未做预测回滚。[网络检测、隐私和同步细节](docs/network.md)

## 想自己开服

准备一台独立的 Debian 12 或 Ubuntu 24.04 服务器，使用 systemd 和固定公网 IPv4。在安全组及主机防火墙放行 **TCP 443、3478** 和 **UDP 3478、49160–49200**。下载上方的开服脚本，在它所在目录运行以下命令，按提示填公网 IPv4。

```bash
sudo bash BVN-Server-Setup.sh
```

脚本安装房间服务、TURN、独立证书和开机启动，完成后检查建房。无需域名。使用 `sudo bash BVN-Server-Setup.sh --show-code` 查看整行连接码，私发给两位玩家。打开公网端口由服主负责。已有其他服务占用端口时请先读[开服、更新与故障排查](server/README.md)。

## 常见问题

| 现象 | 处理方法 |
| --- | --- |
| 标题没有 ONLINE PLAY | 检查 `assets/plugin/BvnOnline.swf` 是否多套了一层目录，确认启动了装好 Mod 的这份原版。 |
| 提示联机组件未运行 | 检查 `BVN-Online/dvn-net.exe` 和 `MenuAddon.swf` 是否完整。程序未做商业代码签名，可对照 Release 的 SHA-256 验证来源。无需单独运行 EXE 或关闭安全软件。 |
| 导入失败或重开后又切回 | 复制完整单行，回到联机菜单再按 V。预置的 `BVN-Online/bvn-server.txt` 优先于记住的服务器。普通导入保存在 `%APPDATA%\BvnOnline\bvn-server.txt`。 |
| 找不到房间或版本不同 | 核对八位服务器编号、六位房间码、原版完整版本号、Mod 版本和已装的角色补充包。两人重新选 R 建房。 |
| 能建房却连不上 | 请服主检查中转端口与云安全组。长时间断网后需重建房间。联机会临时沿用房主规则和镜头缩放，离房后恢复。 |
| 左上角为什么仍是 30 FPS | 角标统计原版舞台刷新。v0.6.0 在两次刷新间有新确认帧时可额外请求重绘。战斗仍按 30 Hz 推进，玩家包不含补帧图集，也不保证 60 FPS。 |
| 想停用 | 关闭游戏，把 `assets/plugin/BvnOnline.swf` 移出游戏目录即可。需要保留配置时一并备份连接码。 |

### macOS 可选启动方式

已用 Mac 上的 CrossOver 和 Windows 版 3.8.8.6 验证标题、建房、选人、对战与回房。尚未在原生 Windows 机器和其他 3.8.8 小版本上完成实机回归。

1. 自备 CrossOver。**保留游戏原有的 `assets`**，在 Finder 中只把 `BvnOnline.swf` 放进现有的 `assets/plugin`，再把整个 `BVN-Online` 放到原版 EXE 旁。
2. 打开 `BVN-Online/Start-CrossOver.command`。首次运行会在 CrossOver 中创建 `BVN-Online` 容器。该入口在本机应用支持目录创建启动副本，直接引用原有资源。原版 Windows 玩家无需使用它。
3. 如果解压工具丢失了执行权限，在终端进入游戏目录，运行 `bash BVN-Online/Start-CrossOver.command`。如使用自定义安装位置，可设置 `CX_DIR` 指向 CrossOver 的运行工具目录，`BVN_BOTTLE` 可指定已有的 64 位容器。

## 源码和许可

[源码结构、编译与测试](docs/development.md) · [服务端配置](server/README.md) · [补帧实验源码](experimental/motion/README.md) · [GPL-3.0-or-later](LICENSE)

参考工程为 [5DPLAY Game Studio 的 BleachVsNaruto](https://github.com/5DPLAY-Game-Studio/BleachVsNaruto/tree/7bd4f7c9408e1aad1cff2f9994277565af19d860)。该源码修订与实测发行版有差异。上游相关版权声明包括 Copyright (C) 2021-2024, 5DPLAY Game Studio 和 Copyright (C) 2021-2026, 5DPLAY Game Studio。

2026-12-23 修改说明。本扩展提供标题入口、邀请房间、双人独立选角、规则恢复、双向逐帧输入确认、延迟统计、P2P 协商、中转适配、网络检测、服务器配置导入和独立部署工具。扩展按 GNU GPL 第 3 版或后续版本发布，不提供担保。本项目为非官方扩展，未获原作或其他权利人背书。

公开源码与发布包均不附带游戏本体、美术、音频、角色、AIR 运行时或私人部署凭据。项目许可不授予这些内容的使用权。依赖适用各自许可证，见 `bridge/go.mod`、`server/package-lock.json` 和玩家包内的 `THIRD-PARTY.txt`。

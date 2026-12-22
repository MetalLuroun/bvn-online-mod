# BVN Online Mod

非官方双人联机扩展，面向《死神 VS 火影》竞技版 3.8.6.6 的 AIR 桌面接口。仓库仅提供实现、构建脚本和测试。运行游戏需要自行准备有权使用的兼容原作文件和 AIR 工具链。

## 设计

- `air/` 载入原版入口。借用原局域网弹窗、玩家列表和房间，双方选人后使用房主的对战设置，离房时恢复。
- `menu/src/` 为标题追加 ONLINE PLAY。原作负责菜单绘制和操作。`menu/external/` 仅声明编译所需的两个接口类型，运行时由原作提供。
- `bridge/` 将原版 LAN 控制和输入接入 WebRTC。仅接受配置的 TURN 中转候选地址。房主逐帧确认按键，客机按序执行，贴身时核对横坐标。采用锁帧，未实现预测回滚。
- `server/` 通过 WSS 处理六位房间码、版本匹配、信令和临时 TURN 凭据。需要自行部署 coturn。服务器不提供静态资源。

## 编译和测试

需要 Go 1.26、Node.js 22 或更新版本、Java 和配置好 AIR 的 Apache Flex 4.16.1 SDK。设置 FLEX_HOME 指向带有 lib/mxmlc.jar 与 frameworks/air-config.xml 的 SDK 根目录。在仓库根目录运行以下命令。

```sh
./build.sh
(cd bridge && go test ./...)
(cd server && npm ci --ignore-scripts && npm test)
```

输出在 out 目录。将 Arena.swf、MenuAddon.swf、对应平台的 dvn-net 或 dvn-net.exe 置于本地游戏开发副本的 launch.swf 同级，保持原有目录结构。menu-api.swc 只供编译。macOS 的 dvn-net 要有执行权限。可用 AIR SDK 的 adl 从设置了客户端环境变量的终端启动。

```sh
adl -profile extendedDesktop application.xml "$GAME_DIR"
```

GAME_DIR 是上述本地开发副本的绝对路径。两端需使用同一游戏和 Mod 版本。协议或游戏兼容性变更时同步更新 bridge/relay.go 里的 defaultBuild，保持 12 位小写十六进制。房主选 START A GAME，好友选 JOIN A GAME 输入房间码。两端使用各自 1P 按键，连按两次 F2 回房。

## 自托管配置

服务端在 server 目录运行 npm start。下列配置均从环境变量读取，不要提交实际值。

| 变量 | 用途 |
| --- | --- |
| DVN_DOMAIN | 信令和 TURN 共用的主机名或 IPv4，客户端通过标准 HTTPS 端口访问 |
| DVN_PATH | 用安全随机源生成的 36 位小写十六进制路径段，不含斜杠 |
| DVN_SECRET | 与 coturn 的 static-auth-secret 匹配，仅保留在服务端 |
| DVN_TURN_PORT | TURN 监听端口，默认 3478 |
| TLS_KEY、TLS_CERT | TLS 私钥和完整证书链的本地路径 |
| PORT | 信令监听端口，默认 443。若使用其他端口，由前置代理转发 WSS 并保留原 Host |

coturn 启用共享密钥临时凭据，分配端口范围设为 49160 至 49200。两端需要能够访问同一中转。客户端配置以下变量，随启动进程传入，不会写入编译产物。

- DVN_INVITE 的格式为 `https://<主机>/<路径段>/`，包括结尾斜杠。TLS 证书须受本机信任。
- DVN_RELAY_IPS 为用逗号分隔的中转 IPv4 白名单。只列出本部署的 TURN 候选实际公布的地址。

有自己的中转环境时可在 bridge 目录运行 `DVN_RELAY_TEST=1 go test -race -count=1 -timeout 90s ./...`。运行前关闭游戏，避免占用原版端口。分享邀请路径会授予建房权限，建议只发给可信参与者。

## 来源和许可

本扩展采用 [GNU GPL 第 3 版或后续版本](LICENSE)（SPDX 代号 GPL-3.0-or-later），不提供担保。参考工程为 [5DPLAY Game Studio 的 BleachVsNaruto](https://github.com/5DPLAY-Game-Studio/BleachVsNaruto/tree/7bd4f7c9408e1aad1cff2f9994277565af19d860)。该源码修订与实测的 3.8.6.6 发行版版本不同。

上游相关代码的版权声明包括 Copyright (C) 2021-2024, 5DPLAY Game Studio 和 Copyright (C) 2021-2026, 5DPLAY Game Studio。

2026-12-22 修改说明。联机扩展增加标题入口、邀请房间、规则恢复、输入确认与中转适配，独立源码版移除私有部署配置、游戏文件和本机测试数据。任何原作人士、组织或其他权利人均未被表述为本扩展的背书方。

仓库未附带游戏本体、美术、音频、角色资源、AIR 运行时、部署凭据或编译产物。项目许可不授予这些内容的使用权。外部依赖各自适用其许可证，版本见 bridge/go.mod 和 server/package-lock.json。

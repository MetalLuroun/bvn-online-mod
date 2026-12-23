# 源码与本地构建

[返回玩家指南](../README.md) · [开服](../server/README.md) · [网络检测原理](network.md)

## 代码分工

| 目录 | 内容 |
| --- | --- |
| `air/` | `BvnOnline.as` 通过原版插件加载器挂到主窗口。`Arena.as` 处理生命周期，`OriginalMatch.as` 接入局域网控制器，`RoomUI.as` 与 `RoutePanel.as` 复用原版弹窗和房间。 |
| `menu/src/` | 给原版菜单追加 ONLINE PLAY。`menu/external/` 只声明编译所需的两个接口，实际实现由本机游戏提供。 |
| `bridge/` | Go 本地进程，通过标准输入和输出与插件交换消息。转发原版 LAN 协议、逐帧输入和状态，负责连接码、WSS、WebRTC、TURN 与可选网络检测。 |
| `crossover/` | macOS 可选启动工具。在本机应用支持目录创建独立的 AIR 描述文件和原版启动器副本，通过 AIR 流读取游戏自带入口，规避部分 Wine 环境上虚拟入口大小异常。 |
| `server/` | 房间码、客户端版本匹配、线路协商、临时 TURN 凭据和一键安装器源码。 |
| `tools/` | 固定清单打包、许可证汇总、单文件开服脚本生成及公开 ZIP 检查。 |
| [`experimental/motion/`](../experimental/motion/README.md) | 独立的离线补帧算法与 AIR 显示层源码。需开发者自行准备本地输入。玩家插件不编译这个目录。 |

## 构建发布文件

使用带 POSIX shell 的环境、Go 1.26、Python 3.9+、Java 和已配置 AIR 的 Apache Flex 4.16.1 SDK。将 `FLEX_HOME` 设为包含 `lib/mxmlc.jar` 和 `frameworks/air-config.xml` 的 SDK 根目录。构建无需原版游戏或私有配置。首次构建需要访问 Go 依赖源。

```sh
python3 tools/release.py
python3 tools/check_release.py out/release/BVN-Online-3.8.8.zip
```

得到 `out/release/BVN-Online-3.8.8.zip`、`BVN-Server-Setup.sh` 和 `SHA256SUMS.txt`。只打包服务器时运行 `python3 tools/release.py --server-only`，仅需 Python 和 Bash。开服脚本用可读的文本块内嵌当前服务代码、systemd 单元、TURN 模板与依赖锁，运行时再下载系统依赖和 `ws`。

Windows 构建使用 `GOOS=windows GOARCH=amd64 CGO_ENABLED=0`。默认使用 `tools/win_overlay.py` 在 `out` 下生成 Go 1.26 的临时编译覆盖文件。仅当两个可选的 UDP 错误上报选项返回 WSAEOPNOTSUPP 时才保留系统默认行为，其他错误仍会返回。它不修改本机 GOROOT。只需要普通 Windows 构建时，可运行 `GOOS=windows GOARCH=amd64 WINE_COMPAT=0 ./build.sh`。

打包时将 ZIP 时间、Flex 元数据日期和 SWF 的 ProductInfo 编译时间统一到 `tools/release.py` 中的版本日期。比较构建结果时请使用相同的工具链、依赖和压缩库。发布检查器限制 ZIP 文件名、普通文件类型和 SWF 标签。它会拒绝预配置的包、包含媒体资源标签的 SWF、已知格式的邀请链接以及构建路径。发布前还需检查 Git 变更和构建日志，避免出现私有信息。`out/menu-api.swc` 仅供编译，`out/Arena.swf` 仅用于旧的开发入口。它们均不随玩家包分发。

## 测试

在仓库根目录运行。Node.js 18+ 用于房间服务，开发测试建议用 Node.js 22 或更新版本。

```sh
(cd bridge && go vet ./... && go test -race ./...)
(cd server && npm ci --ignore-scripts && npm test)
node --test experimental/motion/motion.test.mjs
bash -n server/setup.sh
bash -n crossover/Start-CrossOver.command
```

离线测试覆盖连接码导入和保存、证书隔离、邀请隐私、版本拒绝、输入顺序、双路由器、稳定映射、严格入站过滤以及单边和双边目标相关映射。真实网络测试需要自行提供配置，使用受系统信任的 HTTPS 证书和 `DVN_INVITE`、`DVN_RELAY_IPS` 环境变量。运行前关闭游戏，避免占用原版端口。

```sh
(cd bridge && DVN_RELAY_TEST=1 go test -race -count=1 -timeout 90s ./...)
(cd bridge && DVN_RELAY_TEST=1 DVN_P2P_TEST=1 go test -race -count=1 -timeout 150s ./...)
```

第二条会访问外部 STUN 节点。用一键安装器生成的自签名证书时，请用客户端导入连接码进行双端测试。先以 R 进入对战并回房，再尝试 P 与混合线路。请勿把证书校验关闭。

## 本地开发模式

`./build.sh` 默认构建当前平台的联机程序与插件。如果已持有带独立 `launch.swf` 的老版开发副本，可把 `Arena.swf`、`MenuAddon.swf` 和对应平台的 `dvn-net` 或 `dvn-net.exe` 放进同一目录，使用 AIR SDK 的 ADL 启动。保留其他原有目录。Windows 3.8.8.6 的入口由原版 EXE 自带，请直接使用插件安装方式。

```sh
adl -profile extendedDesktop application.xml "$GAME_DIR"
```

`GAME_DIR` 指向本机开发副本的绝对路径。两端需使用相同的游戏和 Mod。插件会把 `version.json` 的完整版本号纳入匹配标识。协议有不兼容改动时，请更新 `bridge/relay.go` 的 `defaultBuild`，保持 12 位小写十六进制。

客户端按优先级读取以下配置。

1. 环境变量 `DVN_INVITE` 和 `DVN_RELAY_IPS`，前者格式为 `https://<主机>/<36 位路径段>/`，后者为逗号分隔的中转 IPv4 白名单。
2. 联机程序旁的 `bvn-server.txt`。建议独立服主通过一键脚本生成。
3. 用户设置目录中的 `BvnOnline/bvn-server.txt`。游戏中按 V 导入后保存到这里，已有前两种固定配置时按 V 只会临时切换。

连接码格式为 `BVN1|邀请 URL|中转 IPv4 列表|证书信息`。一键版的最后一项为 Base64 编码的 DER 服务器证书，客户端限定到该证书和主机。使用系统信任的证书链时省略最后一个分隔符和证书项。需要独立公共根证书时可使用 `ca:` 加逗号分隔的 Base64 DER 根证书列表。连接码为单行 ASCII，最长 3000 字符。证书只应用于选中的服务器，见 [Go TLS 配置说明](https://pkg.go.dev/crypto/tls#Config)。

## 手动配置信令

常规部署请优先使用[一键开服](../server/README.md)。自建环境可在 `server` 目录安装锁定依赖后运行 `npm start`。服务器还需一台兼容的 coturn，使用相同共享密钥及短期凭据。请自行配置访问控制并限制中转范围。

| 环境变量 | 用途 |
| --- | --- |
| `DVN_DOMAIN` | 信令和 TURN 共用的主机名或 IPv4，需与证书和客户端邀请匹配 |
| `DVN_BIND` | 本机监听地址，默认所有 IPv4 网卡 |
| `DVN_PATH` | 安全随机生成的 36 位小写十六进制路径段，不含斜杠 |
| `DVN_SECRET` | 与 coturn 的 static-auth-secret 匹配，仅留在服务器 |
| `DVN_TURN_PORT` | TURN 端口，默认 3478 |
| `TLS_KEY`、`TLS_CERT` | 手动运行时指定本地私钥和证书链。安装器使用 systemd 的凭据目录。 |
| `PORT` | 信令端口，默认 443。若由前置代理转发 WSS，请保留原 Host 并避免记录邀请路径。 |

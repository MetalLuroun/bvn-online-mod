# 一键开服

一台机器即可提供好友房间、版本匹配、P2P 协商和 TURN 中转。两边的游戏资源都由客户端读取。主机无需安装游戏、Flash、AIR 或图形界面。

本版房间没有固定时限。只要房主在线并保持连接，等好友、选人和再战都不会因为房间开得久而断开。每回合的战斗时间仍由原版规则决定。已经安装旧版的服主可在无人对战时用本版脚本更新，客户端不用重装。仅更新客户端不会移除旧服务的时限。

## 首次安装

脚本已在 **Debian 12** 和 **Ubuntu Server 24.04** 验证。支持使用 systemd 的 Debian 12+ 和 Ubuntu 24.04+。建议选择独立的固定 IPv4 主机，确保系统时间准确，并允许服务器访问系统软件源和 `registry.npmjs.org`。安装需管理员权限。脚本不会改变安全组、主机防火墙、SSH 或系统信任库。

在云控制台安全组和主机防火墙设置以下入站规则。可根据实际玩家来源限制访问范围。

| 协议与端口 | 作用 |
| --- | --- |
| TCP 443 | WSS 房间服务、信令和临时中转凭据 |
| TCP 3478、UDP 3478 | TURN 客户端连接 |
| UDP 49160–49200 | TURN 中转分配范围 |

端口已被网站、旧版中转或其他程序占用时，首次安装会停止。请使用专用主机。无需配置 80 端口或域名。若云商将公网 IPv4 映射到主机内网网卡，请填写玩家能访问的**公网地址**。

[下载 BVN-Server-Setup.sh](https://github.com/MetalLuroun/bvn-online-mod/releases/latest/download/BVN-Server-Setup.sh) 到服务器后运行以下命令。脚本会提示输入 IPv4。

```bash
sudo bash BVN-Server-Setup.sh
```

也可从服务器终端完整下载、查看和校验。第一行固定到当前版本，便于核对下载内容。

```bash
base=https://github.com/MetalLuroun/bvn-online-mod/releases/download/v0.6.0
curl -fL "$base/BVN-Server-Setup.sh" -o BVN-Server-Setup.sh &&
curl -fL "$base/SHA256SUMS.txt" -o SHA256SUMS.txt &&
grep '  BVN-Server-Setup.sh$' SHA256SUMS.txt | sha256sum --check - &&
sudo bash BVN-Server-Setup.sh
```

默认使用路由表选出的本机地址。多网卡可在首次运行时手动指定。下行地址仅为示例，分别换成本机网卡 IPv4 和服务器公网 IPv4。

```bash
sudo env BVN_BIND_IP=10.0.0.8 bash BVN-Server-Setup.sh 203.0.113.8
```

装好后会给出八位服务器编号。它只用于双方核对。以下命令会显示**私密连接码**，请把 `BVN1|` 开头的整行私发给好友，也可私发 `/etc/bvn-online/bvn-server.txt` 文件。

```bash
sudo bash BVN-Server-Setup.sh --show-code
```

玩家在 ONLINE PLAY 按 **V** 导入连接码，或者把文件放在游戏的 `BVN-Online` 目录。想让好友直接拖入生效，可以在自己下载的插件副本中加上 `BVN-Online/bvn-server.txt` 再私发。**不要把这个副本、连接码或包含它的终端截图发到公开仓库。** 请勿把 `server.env`、`turnserver.conf` 或 `key.pem` 发给玩家。

## 验收和维护

```bash
sudo bash BVN-Server-Setup.sh --check
sudo systemctl status bvn-signal bvn-turn --no-pager
sudo journalctl -u bvn-signal -u bvn-turn -n 50 --no-pager
```

`--check` 在服务器本机检查两个服务、TCP 和 UDP 监听、证书身份及真实的 WSS 建房流程。最终请让两名玩家选 R，仅中转加入同一个房间进入选人，确认房间显示中转。再分别选择 P，观察实际线路。本机自检无法验证外部安全组与运营商路由。

| 操作 | 方法和影响 |
| --- | --- |
| 安装中断或版本更新 | 重新运行脚本。保留已配置的地址、证书和邀请。服务代码、配置或 coturn 版本变更时会重启服务，建议避开对战。已配置的地址不同时脚本会停止。 |
| 邀请泄露 | 用 `sudo bash BVN-Server-Setup.sh --rotate-invite` 换码，会断开现有房间。再运行 `--show-code` 分发新码。旧码无法新建连接，已签发的 TURN 临时凭据最长仍可用一小时。 |
| 暂停服务 | `sudo systemctl disable --now bvn-signal bvn-turn`。配置与程序保留。 |
| 恢复服务 | `sudo systemctl enable --now bvn-turn bvn-signal`，随后执行 `--check`。 |
| 建房失败 | 检查公网地址、443 端口、系统时钟和连接码是否被更换。服务器普通 HTTPS 请求返回 404 属于预期行为。 |
| 建房成功但连接超时 | 先检查 TCP 和 UDP 3478、UDP 中转范围、出站规则和绑定网卡。双方确认使用同一份未经修改的连接码。 |
| 检测显示 UDP 不通 | 尝试 R。网络检测使用外部 STUN 节点，检测失败本身不能判定中转不可用。 |

## 脚本做了什么

- 从系统软件源安装 Node.js 18+ 和所需依赖，单独提取发行版的 coturn 程序并保留许可。不会启用系统全局的 coturn 服务。`ws` 依赖按 `package-lock.json` 锁定并核验 SHA-512。升级 coturn 或 Mod 时重新运行最新脚本。
- 程序和依赖位于 `/opt/bvn-online`，独立安装器的源码缓存位于 `/var/cache/bvn-online`。两个 systemd 单元分别为 `bvn-signal.service` 与 `bvn-turn.service`，采用动态用户。`/etc/bvn-online` 仅管理员可读，请安全备份。
- 本机生成带公网 IPv4 的独立证书和随机邀请路径。连接码带有本服证书，客户端只对该连接使用它，并检查匹配的主机与有效期。该证书有效期为十年，脚本没有自动续期。更换地址或证书需要重新分发连接码。请通过可信渠道获取首次邀请。
- 两边都在同一台 TURN 上分配中转端口。配置将对端范围限制到本机中转 IP，并限制分配数量和带宽。云主机内外网地址分离时，连接码可包含两种地址，以便两端识别服务器实际分配的候选。参考 [coturn 配置选项](https://github.com/coturn/coturn/blob/master/examples/etc/turnserver.conf)。
- 上面的单文件安装器已内嵌服务端源码。使用 Git 工作副本时也可直接在 `server` 目录运行 `sudo bash setup.sh`，须保留同目录的服务文件。手动配置细节见[开发说明](../docs/development.md)。

# 离线补帧实验

[返回玩家安装指南](../../README.md) · [插件构建](../../docs/development.md)

这里保留基于竞技版 3.8.6.6 验证的通用补帧代码，供开发者研究。**3.8.8.6 玩家插件 v0.6.0 不编译这个目录**，也不会在运行时下载图集。这里没有游戏文件、采样记录、角色图集、手绘修订或逐招绘图数据。不同发行版的时间轴和图层可能变化，不能直接套用。

本地对照使用同一批 3.8.6.6 时间轴、像素和跨平台排除列表。117 个形态中，114 个生成的绘图表与完整实验版逐字节相同，另有 3 个不同。这项检查只比较离线编码结果，不能推断 3.8.8.6 的画面覆盖率或实际帧率。

## 用合成数据跑测试

在仓库根目录运行以下命令。测试用内存中的矩形检查绘图表、源数据保持和保护帧，不需要游戏或联网。

```sh
node --test experimental/motion/motion.test.mjs
```

## 离线生成

[motion.test.mjs](motion.test.mjs) 的 `fixture()` 给出了最小输入。使用 Node.js 22 或更新版本，从 [bake.mjs](bake.mjs) 导入 `buildAtlas([{ actor, clips, rejects, blocked }])`，每个数组元素代表一个角色形态。只在本机使用有权处理且版本一致的数据。

| 输入 | 格式 |
| --- | --- |
| `actor` | `id` 为唯一形态标识，`type` 为完整的 MovieClip 类名，`length` 为总帧数，`marks` 是按帧号排列的 `[起始帧, 动作名]`。帧号从 1 开始。 |
| `actor.images` | 图层数组，每项含宽高 `w, h` 和按行排列的 ARGB `Uint32Array` 像素 `px`。 |
| `actor.rows` | 每帧对应一个显示列表。每层依次记录子剪辑标志、显示列表下标、图片或子剪辑下标、x、y、矩阵 a/b/c/d、透明度和可见性。图片行另在下标 11、12 放本地边界原点，15 放遮罩标记，16 放混合模式。数组下标从 0 开始。 |
| `actor.children` | 子剪辑数组，每项同样含 `type, length, marks, rows`。无子剪辑时传空数组。 |
| `clips` | 按动作名索引的原始动作记录，每个动作含 `frames`。每帧的 `n` 是时间轴帧号，按实况提供 `hits, rehit, safe, cross`。新对象在 `objects[].at` 记录动作内从 0 开始的步号。缺少记录会使保护判断不完整。 |
| `rejects, blocked` | 可选。跨平台校验未通过的图片下标和子剪辑下标。 |

[plan.mjs](plan.mjs) 在同一动作内寻找相邻姿势，[ink.mjs](ink.mjs) 和 [rig.mjs](rig.mjs) 计算局部位移并保留输入颜色。生成器排除瞬步、攻击框变化、对象生成等关键帧。[pack.mjs](pack.mjs) 将结果写成 PC62 字节流。返回的 `stats` 记录覆盖率，`bytes` 含本地生成的像素，**请勿提交或随包分发**。

## AIR 显示层

两个 AS3 文件可单独编译。在仓库根目录设置开发文档所述的 `FLEX_HOME` 后运行以下命令。

```sh
mkdir -p out
java -Djava.awt.headless=true -Dapplication.home="$FLEX_HOME" \
  -jar "$FLEX_HOME/lib/compc.jar" +configname=air -swf-version=50 \
  -source-path=experimental/motion -include-classes MotionLayer MotionSet \
  -output=out/motion-api.swc
```

实验宿主通过 `new MotionLayer(stage, gameRender, gameCtrl, atlas)` 传入原版舞台、渲染接口、控制器和本机生成的可信 PC62 `ByteArray`。每个显示层独占一份字节流。结束时调用 `dispose()`，移除监听并恢复显示列表。不要加载从对手或网络收到的绘图表。

显示层只在原版更新之间请求额外绘制，下一次逻辑计算前恢复原图。暂停、慢动作、瞬步和超过时间窗口的回调会跳过。角标仍统计舞台刷新，额外绘制次数也无法直接换算成显示器帧率。移植到其他游戏版本前，应先用相同输入逐帧比对动作、位置、判定和体力。

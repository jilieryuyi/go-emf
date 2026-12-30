# go-emf

[English](README.md)

**go-emf** 是一个使用 Go 语言实现的 Enhanced Metafile（EMF）解析与回放引擎。

## 特性

- **Go 原生实现**：EMF 文件头、记录解析、设备上下文和图形记录处理由 Go 实现。
- **无需 cgo**：不调用 C/C++ 代码或平台原生动态库。
- **记录解析与回放**：支持读取 EMF 记录，并通过绘制设备进行图形回放。
- **混合折线/Bezier 回放**：支持 `EMR_POLYDRAW` 和 `EMR_POLYDRAW16` 的移动、直线、三次 Bezier、闭合图形及当前位置语义。
- **折线/多边形/Bezier 多几何族部分回放**：支持 32 位和 16 位 `EMR_POLYLINE`/`EMR_POLYGON`/`EMR_POLYBEZIER`、`EMR_POLYBEZIERTO`/`EMR_POLYLINETO`、`EMR_POLYPOLYLINE`/`EMR_POLYPOLYGON` 回放，包含严格/兼容校验、畸形记录诊断且不绘制、路径记录及后端/SVG/Raster 定向测试。多组记录采用 GDI 每组至少两点的策略（规范措辞仍待复核）；不完整的 `POLYBEZIERTO` 尾组不绘制。几何展平和后端像素输出属于近似实现，不代表精确 GDI/亚像素行为；结构、语义和测试审计仍未全部完成。
- **Arc 族部分回放**：支持 `EMR_ARC`、`EMR_ARCTO`、`EMR_ANGLEARC`、`EMR_CHORD`、`EMR_PIE` 和 `EMR_SETARCDIRECTION` 的方向感知采样、端点归一化、当前点更新、路径内连线、AngleArc 角度/扫掠语义、Raster 闭合描边及后端填充规则回放。GraphicsMode 弧 MUST、ArcDirection 对 `EMR_ELLIPSE`/`EMR_RECTANGLE`/`EMR_ROUNDRECT` 的影响、精确 GDI/亚像素差分与完整协议审计仍未完成。
- **Raster 路径填充与几何真实记录流回归（部分）**：`RasterDevice` 的 `EMR_FILLPATH` 将整个路径的多条环作为同一区域扫描填充，支持 `ALTERNATE` 与 `WINDING` 下的嵌套内环镂空，并沿用当前画刷/图案、ROP2 与裁剪；`BS_NULL` 画刷不填充 `EMR_FILLPATH`，但仍可为 `EMR_STROKEANDFILLPATH` 描边。新增严格真实记录流与独立像素 oracle 回归，覆盖多边形与路径、自交和嵌套环、图案/ROP/裁剪、空画刷以及 `EMR_STROKEPATH` 分离语义。仅为纯 Go Raster 对整数直线和轴对齐描边的近似，不代表精确 GDI；曲线多环组合、任意变换/缩放、复杂描边和完整 Path 协议审计仍未完成。
- **部分区域绘制与真实裁剪回放**：`EMR_FILLRGN`、`EMR_FRAMERGN`、`EMR_INVERTRGN` 和 `EMR_PAINTRGN` 已进入严格及兼容回放，校验 wire 布局、`RegionData` 与记录 `Bounds`；畸形记录诊断且不绘制，超预算或不支持的映射/后端遵循既定策略且不提交部分效果。纯 Go Raster 按正向整数仿射映射绘制原样源几何，支持显式/当前实色或 24 位 DIB 图案画刷、边框对角蚀刻、ROP2 和反色，并经有效裁剪及元区域逐像素门控。独立像素 oracle 对照真实 wire 流的有限裁剪组合、排除/偏移、图案、像素缩放、多层保存恢复及畸形 `Bounds` 恢复；本批两个相关 target 均有界运行未发现崩溃。该条目仅为 Raster 近似与本地健壮性证据：COPY 采用不透明写入，hatch、复杂纹理/alpha、非 Raster、曲线/非整数映射/GDI 差分及完整协议审计仍未完成。
- **裁剪区域与 DC 保存恢复（部分）**：`EMR_EXTSELECTCLIPRGN` 严格解析有限 `RegionData` 并规范化，支持 `RGN_AND`/`OR`/`XOR`/`DIFF`/`COPY` 组合；`EMR_INTERSECTCLIPRECT`、`EMR_EXCLUDECLIPRECT`、`EMR_OFFSETCLIPRGN` 和 `EMR_SETMETARGN` 更新有限裁剪或元区域。畸形、超预算或不支持的操作遵循严格/兼容策略，不提交部分状态；`EMR_SAVEDC`/`RESTOREDC` 以非别名快照保存和恢复裁剪、元区域及已覆盖的 DC 状态。`EMR_SELECTCLIPPATH` 校验后仍报告 Unsupported，不以路径外接矩形代替裁剪。已补充裁剪与保存恢复 fuzz 种子，两个相关 target 的有界运行未发现崩溃，但这只说明健壮性，不代表完整语义审计或精确 GDI 行为。非矩形路径裁剪、从无界默认区域执行 `EXCLUDE`/`OR`/`XOR`/`DIFF`、其他后端及复杂真实文件仍未完整验证，结构/语义/测试审计仍未完成。
- **调色板记录与对象图恢复有限证据**：`EMR_CREATEPALETTE`、`EMR_SETPALETTEENTRIES`、`EMR_RESIZEPALETTE` 和 `EMR_SELECTPALETTE` 已有有限本地回放校验与状态处理，已覆盖的畸形记录支持严格/兼容诊断且不部分修改。wire 条目按 Reserved 后的 Blue/Green/Red 顺序解码为不透明 RGBA；覆盖非零条目创建及本地范围/对齐/容量检查。`SETPALETTEENTRIES` 零条不修改、越界增长补不透明白、调整大小时保留前缀或补白均属本地政策，而非规范指定的设备行为。`DEFAULT_PALETTE` 为全新 256 项 3/3/2 位整数色立方替代，不是 Windows/GDI 设备调色板。真实 wire 保存/恢复生命周期测试检查嵌套快照选择、调色板与对象表的独立克隆、live 编辑、删除选中调色板及本地默认选择恢复。当前仅内部状态：渲染器不消费调色板条目，不执行索引颜色或设备调色板映射，台账结构/语义/测试审计仍保持未审计。`EMR_REALIZEPALETTE` 仅有最小长度检查；`EMR_COLORCORRECTPALETTE` 是无条件占位 no-op，并非符合规范的 no-op。颜色空间派发记录仅登记空占位对象身份/选择；未实现 LogColorSpace/W 解析、WCS 校正或 ICC profile。
- **颜色调整状态部分支持**：`EMR_SETCOLORADJUSTMENT` 将 24 字节 `ColorAdjustment` 的各字段解码并保存到回放 DC 状态，支持严格/兼容尺寸校验、有符号字段原样保留、畸形记录诊断且不覆盖旧状态，以及 `SaveDC`/`RestoreDC` 恢复。当前仅保存状态，不执行颜色数学、`STRETCH_HALFTONE` 位图集成、`EMR_DELETEOBJECT` 生命周期联动及完整协议审计。
- **Raster 洪泛部分支持**：`EMR_EXTFLOODFILL` 校验记录布局和 `FloodFillMode`，支持严格/兼容诊断及其他后端可观测的 Unsupported 策略。仅 Raster 后端使用当前画刷/图案/ROP/clip 近似四邻接填充，并以迭代方式发现区域。精确 GDI 行为、抗锯齿、其他后端、尾随字节规则及完整协议审计仍未完成。
- **扩展画笔记录部分支持**：`EMR_EXTCREATEPEN` 在严格/兼容模式下校验 52 字节固定记录、`NumStyleEntries` 数组边界、可选 DIB 区间及 `LogPenEx` 线型/画刷/hatch/ColorUsage 关系；畸形记录生成诊断且不改变对象表。几何笔与 cosmetic 笔的笔宽及 `PS_USERSTYLE` 条目进入带变换的 DC 状态，并驱动 SVG 描边宽度、端帽、连接、miter、虚线图案与 DPI 缩放；Raster 以实线近似并防护极端线宽与坐标溢出。可选的 DIB 图案在支持时解码保存但不会绘制；内置线型的精确 GDI 行为、`PS_ALTERNATE`/`PS_INSIDEFRAME` 语义、图案/hatch 或纹理描边及完整协议审计仍未完成。
- **固定宽度 DC 状态与变换记录（部分）**：另有 23 条固定宽度记录接入统一的严格/兼容 framing 与原子回放，覆盖窗口/视口范围及原点、画刷原点、映射模式、背景模式、多边形填充模式、二元 ROP、拉伸模式、文本对齐、文本/背景颜色、世界变换赋值与修改、miter 限制、弧方向、ICM 模式、布局及文本对齐间距。畸形 framing、非法硬枚举或非零颜色保留字节均被拒绝且不部分修改 DC；软字段保留原始位型。`SCALEWINDOWEXTEX`/`SCALEVIEWPORTEXTEX` 采用明确记录的本地向零截断策略，溢出原子拒绝，固定映射模式为 no-op。世界变换保存 float32 位型，并按 GDI 风格 LEFT/RIGHT 顺序组合。全部 23 条记录（包括原有 `EMR_SETARCDIRECTION` 支持）均有真实 wire 与全字段 SAVE/RESTORE 回归，以及有限的独立 oracle SVG/Raster 验证。台账仅标为结构完成，语义及记录级测试审计仍未完成。背景模式、拉伸模式、字体映射器标志、ICM 模式、布局及文本对齐间距仅保存状态；完整映射模式精度、文本布局、色彩管理、StretchBlt 与 GDI 差分仍未完成。
- **文本与字体**：支持 `EXTTEXTOUTA/W`、`POLYTEXTOUTA/W`、`SMALLTEXTOUT`、`EXTCREATEFONTINDIRECTW` 的解析与回放；对齐、`ETO_OPAQUE`/`ETO_CLIPPED`、dx/PDY、RTL 与当前点更新已实现。字体映射器、代码页转换、下划线/删除线和字体旋转等仍属部分支持。
- **SVG 矢量输出**：支持将 EMF 回放为 SVG 字节或栅格图像。

## SVG 矢量输出

源码提供以下 SVG/绘制设备接口：

- `RenderToSVG(data, maxW, maxH) ([]byte, error)`：将 EMF 回放为 SVG 字节。
- `PlayOnDevice(data, dev, maxW, maxH) error`：将 EMF 回放到已打开页面的绘制设备。

调用形式：

```go
svg, err := emf.RenderToSVG(data, 1024, 1024)
if err != nil {
    return err
}
if err := os.WriteFile("output.svg", svg, 0644); err != nil {
    return err
}
```

**重要：当前独立模块的 SVG/栅格渲染代码已完全解耦为纯 Go 实现。** 上述接口可作为一个完全独立、开箱即用的 Go module API 使用，执行 `go get github.com/jilieryuyi/go-emf` 后无需任何额外依赖或宿主编译环境。

## 安装

```bash
go get github.com/jilieryuyi/go-emf
```

> 本模块为纯 Go 实现：`go.mod` 无任何外部依赖，也不需要 cgo。


## 协议一致性路线图

协议实现证据记录在 [docs/protocol-coverage.json](docs/protocol-coverage.json)；目标、范围边界、规范审计、测试策略、渲染一致性和发布门槛见 [docs/ROADMAP-100.md](docs/ROADMAP-100.md) 与 [文档索引](docs/README.md)。100% 目标指 MS-EMF；MS-EMF+ 单独跟踪。当前覆盖尚未达到 100%，只有全部发布验收条件通过后才能作此声明。

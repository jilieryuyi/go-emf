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
- **颜色调整状态部分支持**：`EMR_SETCOLORADJUSTMENT` 将 24 字节 `ColorAdjustment` 的各字段解码并保存到回放 DC 状态，支持严格/兼容尺寸校验、有符号字段原样保留、畸形记录诊断且不覆盖旧状态，以及 `SaveDC`/`RestoreDC` 恢复。当前仅保存状态，不执行颜色数学、`STRETCH_HALFTONE` 位图集成、`EMR_DELETEOBJECT` 生命周期联动及完整协议审计。
- **Raster 洪泛部分支持**：`EMR_EXTFLOODFILL` 校验记录布局和 `FloodFillMode`，支持严格/兼容诊断及其他后端可观测的 Unsupported 策略。仅 Raster 后端使用当前画刷/图案/ROP/clip 近似四邻接填充，并以迭代方式发现区域。精确 GDI 行为、抗锯齿、其他后端、尾随字节规则及完整协议审计仍未完成。
- **扩展画笔记录部分支持**：`EMR_EXTCREATEPEN` 在严格/兼容模式下校验 52 字节固定记录、`NumStyleEntries` 数组边界、可选 DIB 区间及 `LogPenEx` 线型/画刷/hatch/ColorUsage 关系；畸形记录生成诊断且不改变对象表。几何笔与 cosmetic 笔的笔宽及 `PS_USERSTYLE` 条目进入带变换的 DC 状态，并驱动 SVG 描边宽度、端帽、连接、miter、虚线图案与 DPI 缩放；Raster 以实线近似并防护极端线宽与坐标溢出。可选的 DIB 图案在支持时解码保存但不会绘制；内置线型的精确 GDI 行为、`PS_ALTERNATE`/`PS_INSIDEFRAME` 语义、图案/hatch 或纹理描边及完整协议审计仍未完成。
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

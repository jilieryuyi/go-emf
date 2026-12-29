# go-emf

[English](README.md)

**go-emf** 是一个使用 Go 语言实现的 Enhanced Metafile（EMF）解析与回放引擎。

## 特性

- **Go 原生实现**：EMF 文件头、记录解析、设备上下文和图形记录处理由 Go 实现。
- **无需 cgo**：不调用 C/C++ 代码或平台原生动态库。
- **记录解析与回放**：支持读取 EMF 记录，并通过绘制设备进行图形回放。
- **混合折线/Bezier 回放**：支持 `EMR_POLYDRAW` 和 `EMR_POLYDRAW16` 的移动、直线、三次 Bezier、闭合图形及当前位置语义。
- **Arc 族部分回放**：支持 `EMR_ARC`、`EMR_ARCTO`、`EMR_ANGLEARC`、`EMR_CHORD`、`EMR_PIE` 和 `EMR_SETARCDIRECTION` 的方向感知采样、端点归一化、当前点更新、路径内连线、AngleArc 角度/扫掠语义、Raster 闭合描边及后端填充规则回放。GraphicsMode 弧 MUST、ArcDirection 对 `EMR_ELLIPSE`/`EMR_RECTANGLE`/`EMR_ROUNDRECT` 的影响、精确 GDI/亚像素差分与完整协议审计仍未完成。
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

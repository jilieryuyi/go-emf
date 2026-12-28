# go-emf

**go-emf** 是一个使用 Go 语言实现的 Enhanced Metafile（EMF）解析与回放引擎。

## 特性

- **Go 原生实现**：EMF 文件头、记录解析、设备上下文和图形记录处理由 Go 实现。
- **无需 cgo**：不调用 C/C++ 代码或平台原生动态库。
- **记录解析与回放**：支持读取 EMF 记录，并通过绘制设备进行图形回放。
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

**重要：当前独立模块的 SVG/栅格渲染代码已完全解耦为纯 Go 实现。** 上述接口可作为一个完全独立、开箱即用的 Go module API 使用，`go get github.com/jilieryuyi/go-emf` 后无需任何额外依赖或宿主编译环境。

## 安装

```bash
go get github.com/jilieryuyi/go-emf
```

> 本模块为纯 Go 实现：`go.mod` 无任何外部依赖，也不需要 cgo。

## English

**go-emf** is a Go implementation of an Enhanced Metafile (EMF) parsing and playback engine.

### Features

- **Native Go implementation**: EMF headers, record parsing, device context, and drawing-record processing are implemented in Go.
- **No cgo**: It does not call C/C++ code or platform-native shared libraries.
- **Record parsing and playback**: Parses EMF records and replays drawing operations through a device interface.
- **Text and fonts**: Parses and replays `EXTTEXTOUTA/W`, `POLYTEXTOUTA/W`, `SMALLTEXTOUT`, and `EXTCREATEFONTINDIRECTW`, including alignment, `ETO_OPAQUE`/`ETO_CLIPPED`, dx/PDY, RTL, and current-position updates. Font mapping, code-page conversion, underline/strikeout, and rotated fonts remain partially supported.
- **SVG vector output**: replays an EMF into SVG bytes or a raster image.

### SVG vector output

The source provides these SVG/rendering APIs:

- `RenderToSVG(data, maxW, maxH) ([]byte, error)`: replays an EMF and returns SVG bytes.
- `PlayOnDevice(data, dev, maxW, maxH) error`: replays an EMF onto an already-open drawing device page.

Usage:

```go
svg, err := emf.RenderToSVG(data, 1024, 1024)
if err != nil {
    return err
}
if err := os.WriteFile("output.svg", svg, 0644); err != nil {
    return err
}
```

**Important: the SVG and raster rendering code in this standalone module is now fully self-contained pure Go.** These APIs are available as a ready-to-use standalone Go module API: after `go get github.com/jilieryuyi/go-emf`, no extra dependency or host build environment is required.

### Installation

```bash
go get github.com/jilieryuyi/go-emf
```

> This module is pure Go: `go.mod` has no external dependencies, and cgo is not required.

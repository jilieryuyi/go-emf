# go-emf

**go-emf** 是一个使用 Go 语言实现的 Enhanced Metafile（EMF）解析与回放引擎。

## 特性

- **Go 原生实现**：EMF 文件头、记录解析、设备上下文和图形记录处理由 Go 实现。
- **无需 cgo**：不调用 C/C++ 代码或平台原生动态库。
- **记录解析与回放**：支持读取 EMF 记录，并通过绘制设备进行图形回放。
- **SVG 矢量输出适配**：源码包含 SVG 输出接口，具体独立使用状态见下文。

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

**重要：当前独立模块的 SVG/栅格渲染代码仍引用宿主项目的 `penpilot/render` 包。** 因此上述接口目前是宿主工程中的渲染适配能力，尚不能作为一个完全独立、开箱即用的 Go module API 使用。要让 `go get github.com/jilieryuyi/go-emf` 后可独立编译和调用，需要先将渲染适配层从宿主包解耦。这里明确记录该限制，避免把源码中存在接口误写成独立模块已完成集成。

## 安装

```bash
go get github.com/jilieryuyi/go-emf
```

> 当前版本的渲染相关源码仍有宿主包依赖；独立使用前请先确认该依赖已在你的构建环境中解决。

## English

**go-emf** is a Go implementation of an Enhanced Metafile (EMF) parsing and playback engine.

### Features

- **Native Go implementation**: EMF headers, record parsing, device context, and drawing-record processing are implemented in Go.
- **No cgo**: It does not call C/C++ code or platform-native shared libraries.
- **Record parsing and playback**: Parses EMF records and replays drawing operations through a device interface.
- **SVG vector-output adapter**: The source includes an SVG output API; see the standalone-integration status below.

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

**Important: the current standalone module's SVG and raster rendering source still imports the host application's `penpilot/render` package.** These APIs therefore represent rendering-adapter functionality in the host application, not a fully standalone, ready-to-use Go module API yet. Before consumers can independently build and call the package after `go get github.com/jilieryuyi/go-emf`, the rendering adapter must be decoupled from the host package. This limitation is stated explicitly so the presence of the API in source is not mistaken for completed standalone integration.

### Installation

```bash
go get github.com/jilieryuyi/go-emf
```

> Rendering-related source in the current revision still has a host-package dependency. Verify that dependency is resolved in your build environment before standalone use.

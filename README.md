# go-emf

**go-emf** 是一个使用 Go 语言实现的 Enhanced Metafile（EMF）解析与回放引擎。

## 特性

- **Go 原生实现**：EMF 文件头、记录解析、设备上下文和图形记录处理由 Go 实现。
- **无需 cgo**：不调用 C/C++ 代码或平台原生动态库。
- **记录解析与回放**：支持读取 EMF 记录，并通过绘制设备进行图形回放。
- **图像输出**：提供栅格图像输出；同时保留 SVG 矢量输出适配接口。

> **关于 SVG 与独立模块的说明**
>
> 源码中提供了 `RenderToSVG(data, maxW, maxH)` 和 `PlayOnDevice(...)` SVG/绘制设备适配接口。不过当前适配实现引用了宿主项目的 `penpilot/render` 包，因此它还不是一个可在任意 Go 项目中直接调用的完全独立 SVG 后端。独立化该适配层是后续工作；请勿将其误认为不需要任何宿主渲染接口的独立 SVG 编码器。

## 安装

```bash
go get github.com/jilieryuyi/go-emf
```

## 解析 EMF

```go
package main

import (
    "fmt"
    "os"

    emf "github.com/jilieryuyi/go-emf"
)

func main() {
    data, err := os.ReadFile("sample.emf")
    if err != nil {
        panic(err)
    }

    doc, err := emf.Parse(data, nil)
    if err != nil {
        panic(err)
    }

    fmt.Printf("Parsed EMF: %+v\\n", doc)
}
```

## SVG 矢量输出接口

当应用环境提供项目的 `penpilot/render` 渲染适配包时，可使用现有 SVG 输出接口：

```go
svg, err := emf.RenderToSVG(data, 1024, 1024)
if err != nil {
    panic(err)
}
if err := os.WriteFile("output.svg", svg, 0644); err != nil {
    panic(err)
}
```

该接口输出 SVG 字节；宽、高参数用于限制输出尺寸。注意：此接口当前依赖宿主项目的渲染适配实现，尚未达到独立模块开箱即用的状态。

## English

**go-emf** is a Go implementation of an Enhanced Metafile (EMF) parsing and playback engine.

### Features

- **Native Go implementation**: EMF headers, record parsing, device context, and drawing-record processing are implemented in Go.
- **No cgo**: It does not call C/C++ code or platform-native shared libraries.
- **Record parsing and playback**: Parses EMF records and replays drawing operations through a device interface.
- **Image output**: Provides raster image output and retains an SVG vector-output adapter API.

> **SVG and standalone-module status**
>
> The source provides `RenderToSVG(data, maxW, maxH)` and `PlayOnDevice(...)` rendering adapter APIs. However, the current adapter imports the host application's `penpilot/render` package. It is therefore not yet a fully standalone SVG backend that can be called from an arbitrary Go module without the host rendering package. Decoupling this adapter remains follow-up work.

### Installation

```bash
go get github.com/jilieryuyi/go-emf
```

### Parse an EMF file

```go
package main

import (
    "fmt"
    "os"

    emf "github.com/jilieryuyi/go-emf"
)

func main() {
    data, err := os.ReadFile("sample.emf")
    if err != nil {
        panic(err)
    }

    doc, err := emf.Parse(data, nil)
    if err != nil {
        panic(err)
    }

    fmt.Printf("Parsed EMF: %+v\\n", doc)
}
```

### SVG vector output API

In an application environment that provides the project's `penpilot/render` adapter package, the existing SVG API can be used:

```go
svg, err := emf.RenderToSVG(data, 1024, 1024)
if err != nil {
    panic(err)
}
if err := os.WriteFile("output.svg", svg, 0644); err != nil {
    panic(err)
}
```

The function returns SVG bytes and accepts maximum output dimensions. **The current adapter still depends on the host rendering package and is not yet standalone out of the box.**

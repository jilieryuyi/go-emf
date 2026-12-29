# go-emf

[简体中文](README.zh-CN.md)

**go-emf** is a Go implementation of an Enhanced Metafile (EMF) parsing and playback engine.

## Features

- **Native Go implementation**: EMF headers, record parsing, device context, and drawing-record processing are implemented in Go.
- **No cgo**: It does not call C/C++ code or platform-native shared libraries.
- **Record parsing and playback**: Parses EMF records and replays drawing operations through a device interface.
- **Mixed polyline/Bezier playback**: Supports `EMR_POLYDRAW` and `EMR_POLYDRAW16` move, line, cubic Bezier, closed-figure, and current-position semantics.
- **Partial polyline/polygon/Bezier family**: Supports 32-bit and 16-bit `EMR_POLYLINE`/`EMR_POLYGON`/`EMR_POLYBEZIER`, `EMR_POLYBEZIERTO`/`EMR_POLYLINETO`, and `EMR_POLYPOLYLINE`/`EMR_POLYPOLYGON` playback, with strict and compatibility validation, malformed-record diagnostics without drawing, path recording, and backend/SVG/Raster coverage. PolyPoly validation follows the GDI at-least-two-points-per-group rule (spec wording still needs review); incomplete `POLYBEZIERTO` tails are ignored. Geometry flattening and backends are approximations rather than exact GDI or subpixel parity, and structure/semantic/test audit status remains incomplete.
- **Partial Arc-family playback**: `EMR_ARC`, `EMR_ARCTO`, `EMR_ANGLEARC`, `EMR_CHORD`, `EMR_PIE`, and `EMR_SETARCDIRECTION` support direction-aware sampling, normalized endpoints, current-point updates, path/angle sweep semantics, closed Raster strokes, and fill-rule-aware backend playback. GraphicsMode arc requirements, ArcDirection on `EMR_ELLIPSE`/`EMR_RECTANGLE`/`EMR_ROUNDRECT`, exact GDI/subpixel parity, and full protocol auditing remain incomplete.
- **Text and fonts**: Parses and replays `EXTTEXTOUTA/W`, `POLYTEXTOUTA/W`, `SMALLTEXTOUT`, and `EXTCREATEFONTINDIRECTW`, including alignment, `ETO_OPAQUE`/`ETO_CLIPPED`, dx/PDY, RTL, and current-position updates. Font mapping, code-page conversion, underline/strikeout, and rotated fonts remain partially supported.
- **SVG vector output**: Replays an EMF into SVG bytes or a raster image.

## SVG vector output

The source provides these SVG/rendering APIs:

- `RenderToSVG(data, maxW, maxH) ([]byte, error)`: Replays an EMF and returns SVG bytes.
- `PlayOnDevice(data, dev, maxW, maxH) error`: Replays an EMF onto an already-open drawing device page.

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

**Important:** The SVG and raster rendering code in this standalone module is fully self-contained pure Go. These APIs are available as a ready-to-use standalone Go module API: after `go get github.com/jilieryuyi/go-emf`, no extra dependency or host build environment is required.

## Installation

```bash
go get github.com/jilieryuyi/go-emf
```

> This module is pure Go: `go.mod` has no external dependencies, and cgo is not required.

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
- **Partial color-adjustment state**: `EMR_SETCOLORADJUSTMENT` decodes the 24-byte `ColorAdjustment` fields into playback DC state with strict/compatibility size validation, signed-field preservation, malformed-record diagnostics without overwriting state, and `SaveDC`/`RestoreDC` preservation. This stores state only: color math, `STRETCH_HALFTONE` integration, `EMR_DELETEOBJECT` lifetime behavior, and full protocol auditing remain incomplete.
- **Partial Raster flood fill**: `EMR_EXTFLOODFILL` validates the record layout and `FloodFillMode`, with strict/compatibility diagnostics and observable unsupported-backend policies. Only the Raster backend approximates four-connected fill using the current brush/pattern/ROP/clip with iterative region discovery. Exact GDI parity, antialiasing, other backends, trailing-byte rules, and full protocol auditing remain incomplete.
- **Partial extended-pen records (`EMR_EXTCREATEPEN`)**: Strict/compatibility validation covers the 52-byte record, `NumStyleEntries` bounds, optional DIB ranges, and `LogPenEx` line-style/brush/hatch/ColorUsage relationships; malformed records produce diagnostics without changing the object table. Geometric and cosmetic widths plus `PS_USERSTYLE` entries drive transformed DC state and SVG stroke width, caps, joins, miter, dash pattern, and DPI scaling; Raster approximates solid strokes with thickness/extreme-coordinate guards. Optional DIB patterns are decoded and stored when supported but are not painted; built-in dash parity, `PS_ALTERNATE`/`PS_INSIDEFRAME` semantics, patterned/hatched or textured strokes, exact GDI behavior, and full protocol auditing remain incomplete.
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

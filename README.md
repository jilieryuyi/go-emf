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
- **Partial Raster path fill and real-record geometry regression**: `RasterDevice` fills all rings of an `EMR_FILLPATH` path as one scan-converted region, so nested inner rings become holes under both `ALTERNATE` and `WINDING`, using the current brush/pattern, ROP2, and clip. A `BS_NULL` brush leaves `EMR_FILLPATH` untouched but still allows `EMR_STROKEANDFILLPATH` to stroke. New strict real-record tests compare against an independent pixel oracle for polygons and paths, self-crossing and nested rings, pattern/ROP/clip, null brushes, and `EMR_STROKEPATH` separation. This remains a pure-Go Raster approximation for integer straight edges and axis-aligned strokes, not exact GDI; curved multi-ring combinations, arbitrary transforms/scaling, complex strokes, and full Path protocol auditing remain incomplete.
- **Partial region drawing through real clipping streams**: `EMR_FILLRGN`, `EMR_FRAMERGN`, `EMR_INVERTRGN`, and `EMR_PAINTRGN` now replay in strict and compatibility modes, validating wire layout, `RegionData`, and record `Bounds`; malformed records are diagnosed without drawing, while over-budget or unsupported mappings/backends follow the selected policy without committing partial effects. Pure-Go Raster draws the original source geometry through positive-integer affine mapping, with explicit or selected solid brushes or 24-bit DIB patterns, diagonal frame erosion, ROP2, and inversion gated per pixel by the effective clip and metaregion. Independent pixel oracles check real wire streams covering finite clip combinations, exclusion/offset, patterns, pixel scaling, nested save/restore, and malformed-`Bounds` recovery; the two related fuzz targets each completed a bounded run without crashes. This is Raster approximation and local robustness evidence only: COPY writes opaque pixels, and hatch, complex texture/alpha, other backends, curved/non-integer mappings, exact GDI parity, and full protocol auditing remain incomplete.
- **Partial clipping regions and DC save/restore**: `EMR_EXTSELECTCLIPRGN` strictly parses and normalizes finite `RegionData`, supporting `RGN_AND`/`OR`/`XOR`/`DIFF`/`COPY` combinations; `EMR_INTERSECTCLIPRECT`, `EMR_EXCLUDECLIPRECT`, `EMR_OFFSETCLIPRGN`, and `EMR_SETMETARGN` update finite clip or metaregion state. Malformed, over-budget, or unsupported operations follow strict/compatibility policies without partially committing state, and `EMR_SAVEDC`/`RESTOREDC` preserve clip, metaregion, and covered DC state through non-aliasing snapshots. `EMR_SELECTCLIPPATH` is validated but still reported as unsupported rather than substituted by a path bounding box. Clip and save/restore fuzz seeds were added and bounded runs of the two related targets found no crashes, which is robustness evidence only, not a full semantic audit or exact GDI parity. Arbitrary non-rectangular path clipping, `EXCLUDE`/`OR`/`XOR`/`DIFF` from the unbounded default, other backends, and complex real-world files remain incompletely verified; structure, semantic, and test auditing remains incomplete.
- **Bounded palette records and object-graph restore evidence**: `EMR_CREATEPALETTE`, `EMR_SETPALETTEENTRIES`, `EMR_RESIZEPALETTE`, and `EMR_SELECTPALETTE` have bounded local playback validation and state handling, including strict/compatible diagnostics without partial mutation on covered malformed records. Wire entries decode reserved bytes followed by Blue/Green/Red into opaque RGBA; nonzero-entry creation and the local range/alignment/capacity checks are covered. Zero-entry `SETPALETTEENTRIES` changes nothing, out-of-range growth fills opaque white, and resize retains the prefix or pads opaque white: these are local policies, not specified device behavior. `DEFAULT_PALETTE` is a fresh 256-entry 3/3/2-bit integer-cube substitute, not a Windows/GDI device palette. Real-wire save/restore lifecycle tests check nested snapshot selection, independent palette clones and object tables, live edits, deletion of a selected palette, and recovery of local default selections. This is internal state only: no renderer consumes palette entries, no indexed-color or device-palette mapping is performed, and the ledger keeps structure, semantic, and test audit status as un-audited. `EMR_REALIZEPALETTE` only checks minimal length; `EMR_COLORCORRECTPALETTE` is an unconditional placeholder no-op, not a conforming no-op. Color-space dispatch records empty placeholder object identity/selection only; LogColorSpace/W parsing, WCS correction, and ICC profiles are not implemented.
- **Partial color-adjustment state**: `EMR_SETCOLORADJUSTMENT` decodes the 24-byte `ColorAdjustment` fields into playback DC state with strict/compatibility size validation, signed-field preservation, malformed-record diagnostics without overwriting state, and `SaveDC`/`RestoreDC` preservation. This stores state only: color math, `STRETCH_HALFTONE` integration, `EMR_DELETEOBJECT` lifetime behavior, and full protocol auditing remain incomplete.
- **Partial Raster flood fill**: `EMR_EXTFLOODFILL` validates the record layout and `FloodFillMode`, with strict/compatibility diagnostics and observable unsupported-backend policies. Only the Raster backend approximates four-connected fill using the current brush/pattern/ROP/clip with iterative region discovery. Exact GDI parity, antialiasing, other backends, trailing-byte rules, and full protocol auditing remain incomplete.
- **Partial extended-pen records (`EMR_EXTCREATEPEN`)**: Strict/compatibility validation covers the 52-byte record, `NumStyleEntries` bounds, optional DIB ranges, and `LogPenEx` line-style/brush/hatch/ColorUsage relationships; malformed records produce diagnostics without changing the object table. Geometric and cosmetic widths plus `PS_USERSTYLE` entries drive transformed DC state and SVG stroke width, caps, joins, miter, dash pattern, and DPI scaling; Raster approximates solid strokes with thickness/extreme-coordinate guards. Optional DIB patterns are decoded and stored when supported but are not painted; built-in dash parity, `PS_ALTERNATE`/`PS_INSIDEFRAME` semantics, patterned/hatched or textured strokes, exact GDI behavior, and full protocol auditing remain incomplete.
- **Partial fixed-width DC state and transform records**: 23 additional fixed-width records now share strict/compat framing and atomic playback for the window/viewport extents and origins, brush origin, mapping mode, background mode, polygon fill mode, binary ROP, stretch mode, text alignment, text/background colors, world-transform assignment and modification, miter limit, arc direction, ICM mode, layout, and text justification. Malformed framing, invalid hard enums, and nonzero reserved color octets are rejected without partial DC changes; soft fields retain their bits. `SCALEWINDOWEXTEX`/`SCALEVIEWPORTEXTEX` use a documented local truncating policy with atomic overflow rejection and no-ops for fixed map modes. World transforms preserve float32 bits and use GDI-style LEFT/RIGHT multiplication order. All 23 records, including the existing `EMR_SETARCDIRECTION` support, have real-wire and full-state SAVE/RESTORE regressions, plus finite independent-oracle SVG/Raster checks. Their ledger status is structure-complete only; semantic and record-level test audits remain pending. Background mode, stretch mode, mapper flags, ICM mode, layout, and text justification are stored only; full mapping-mode precision, text layout, color management, StretchBlt, and GDI parity remain incomplete.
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


## Protocol conformance roadmap

The project tracks protocol implementation evidence in [docs/protocol-coverage.json](docs/protocol-coverage.json). The goal, scope boundaries, audit process, testing strategy, rendering conformance plan, and release gates are documented in [docs/ROADMAP-100.md](docs/ROADMAP-100.md) and the [protocol documentation index](docs/README.md). The 100% target is MS-EMF; MS-EMF+ is tracked separately. Current coverage is not 100% and must not be represented as such until all release criteria pass.

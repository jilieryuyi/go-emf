# Rendering conformance plan

MS-EMF record interpretation and GDI state belong to the protocol/playback layer. SVG and Raster are output backends. Backend limitations must not silently redefine protocol semantics.

The playback layer should expose backend-neutral operations and state transitions. Each backend declares supported operations and returns deterministic, observable capability errors for operations it cannot represent.

## Required areas

- Device/world transforms, mapping modes, window/viewport origins and extents.
- Clipping and meta-region composition.
- Path construction, fill rules, stroke geometry, joins, caps, miter limits and dash patterns.
- Pen/brush styles, patterns, hatch, null objects and object selection.
- Raster operations and destination-dependent behavior.
- DIB formats, color tables, bitfields, compression, stretching and sampling.
- Text alignment, glyph placement, font mapping, code pages, rotation and clipping.
- DPI, bounds, coordinate rounding and extreme coordinates.

## SVG

Define faithful vector mappings and operations requiring raster fallback or explicit unsupported behavior. Do not claim exact GDI parity where SVG fill, stroke, compositing or text semantics differ. Test transforms, clipping, path rules, stroke attributes, embedded images and text independently.

## Pure-Go Raster

Use independent pixel oracles for deterministic operations. Cover edge inclusion, winding/alternate fills, clipping, brush origin, ROP, stroke width, pattern sampling, DIB placement and transforms. Keep oracle logic independent from production algorithms.

## Differential validation

Compare with a pinned Windows GDI reference environment when available. Store fixture provenance, OS/build, DPI, fonts, color settings and hashes. Classify differences as semantic bugs, backend limitations, environment variation or documented approximation. Approximation is not exact rendering parity.

Report protocol completion and each backend's rendering fidelity separately. Parsing or dispatching every record does not prove rendering parity.

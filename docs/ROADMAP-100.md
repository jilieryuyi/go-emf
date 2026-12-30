# go-emf roadmap: MS-EMF protocol coverage to 100%

## Mission and scope

Deliver a pure-Go implementation of the complete Microsoft Enhanced Metafile (MS-EMF) protocol. Every normative requirement must be inventoried, implemented according to its specified behavior (including mandated no-op/control behavior), and backed by reproducible tests. This is a conformance goal, not a parser count or Go line-coverage target.

MS-EMF is the primary 100% target. MS-EMF+ is a separate protocol with separate inventory, metrics, roadmap, and completion claim. Do not combine the protocols into one percentage.

## Definition of 100%

A 100% claim requires: a complete specification-derived inventory of records, structures and fields, enumerations, flags and normative value domains; exact specification references; deliberate handling for every item; complete parsing and validation of required fields; implementation of every normative semantic effect; focused tests; and all release gates in release-criteria.md.

Unsupported and unaudited items are never complete. A no-op counts only where the specification mandates no observable action and a test proves it. Platform-dependent behavior must have an explicit capability policy and diagnostics; silently dropping a record is not acceptable.

## Phases and exit gates

### Phase 0 — Freeze scope and complete inventory
Pin the MS-EMF specification version, publication date, source URL and errata. Enumerate all records, nested structures, fields, constraints, enums, flags, reserved/obsolete values and cross-references. Reconcile the inventory against specification tables, source constants and dispatch tables in both directions. Keep EMF+ separate. Set inventoryComplete=true only after reproducible automated and human audits pass.

Exit: no unreviewed inventory category; every required item has a stable ID and specification section.

### Phase 1 — Binary framing and structure parsing
Validate header and record framing, sizes, alignment, offsets, counts, variable payloads and reserved fields. Use explicit little-endian decoding and overflow-safe arithmetic. Validate offsets against the correct record/file base. Define strict and compatibility behavior. Preserve extensions where required. Malformed input must return errors/diagnostics without panic, out-of-bounds access or partial state mutation.

Exit: every record layout has field-level valid, truncation, overflow, offset and boundary tests.

### Phase 2 — GDI device-context state machine
Implement mapping modes, window/viewport origins and extents, layout, graphics mode, world transforms, current position, arc direction, fill/stretch modes, text state, colors, palettes, selected objects, object lifetime, SaveDC/RestoreDC, clipping, meta regions and path state.

Exit: state-transition tests cover every setter, save/restore, object lifecycle, invalid transition and defined interaction.

### Phase 3 — Drawing, paths, regions and raster operations
Implement all primitive families and 16/32-bit variants, multi-primitive records, paths, regions, pixel operations, bitmap/DIB transfers and ROP behavior. Preserve ordering and current-position semantics. Apply transforms, clipping, fill rules and pen/brush behavior at the protocol layer. Backend limitations must be explicit, never silently approximated.

Exit: every drawing record has semantic assertions and backend capability tests.

### Phase 4 — Text, fonts, palettes, images and advanced records
Complete text layouts/options, character mapping, glyph positioning, clipping/opaque behavior and current-position effects. Complete font mapping policy, DIB variants, color tables, masks, compression/bitfields, image placement/stretching, palettes, color adjustment, pen/brush variants, Escape, Comment, OpenGL and special/control records.

Exit: no normative record family remains an implicit no-op or silent unsupported path.

### Phase 5 — Backend conformance
Keep protocol execution backend-neutral. Define device capabilities and deterministic unsupported-capability results. Verify SVG and pure-Go Raster behavior for each claimed operation, including transforms, clipping, paths, compositing/ROP, image sampling, text metrics and edge cases. Report backend fidelity separately from protocol coverage.

Exit: every backend capability declaration is tested and no unsupported operation is silently approximated.

### Phase 6 — Corpus, differential testing and robustness
Build valid and malformed EMF corpora covering every record family and state interaction. Use Windows GDI or independent reference tooling where available. Compare semantic traces separately from pixels. Pin renderer, OS, fonts, DPI, color profile and tolerances. Fuzz framing, decoders, playback, DIB and stateful sequences; enforce bounded resource use.

Exit: corpus maps to ledger entries; all divergences are fixed or explicitly block completion.

### Phase 7 — Completion audit and release
Reconcile the inventory against the pinned specification. Require zero unaudited items, zero unresolved unsupported items and zero missing evidence. Generate per-kind and per-domain metrics. Publish baseline, exclusions, environment and known limitations.

Exit: a reviewer can reproduce the 100% result from repository state and CI artifacts.

## Priority order

1. Inventory completeness and metric correctness.
2. Record parsing and GDI state correctness.
3. Paths, clipping, transforms, regions, DIB/bitmap and object lifetime.
4. Text/font and advanced/special records.
5. Backend fidelity and differential corpus.
6. Final audit and release evidence.

## Engineering rules

Every implementation PR updates the ledger and adds focused tests. Every status promotion cites the specification section, implementation source and exact tests. Parsing success is not semantic completion. Fuzz crash-freedom is not conformance. Go statement coverage is not protocol coverage. No known record may be silently dropped. Report numerator, denominator, baseline and exclusions with every percentage.

## Progress reporting

Report inventory count, structure-complete count, semantic-complete count, execution-complete count, test-complete count, spec-defined no-op count, unsupported count and unaudited count, separately for each protocol and inventory kind. Before inventoryComplete=true, publish counts only and label percentages provisional.

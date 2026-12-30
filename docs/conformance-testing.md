# Conformance testing strategy

## Structure tests

For every record and nested structure, test minimum valid input, each required field, legal boundaries, truncated headers/payloads, count-size overflow, offsets outside record bounds, invalid alignment/reserved fields, trailing data rules, strict/compatibility behavior, and absence of partial state mutation on rejection.

## Semantic tests

Assert expected device operations and state transitions, current-position updates, coordinate mapping/world transforms, selected objects and lifetimes, SaveDC/RestoreDC, path and clip interactions, fill/outline and ROP behavior, invalid handles/modes/enums, and backend capability failures. A successful parse alone is not a semantic assertion.

## Stream interaction tests

Construct streams that combine create/select/delete objects, save/restore, mapping and transforms, path construction/consumption, clip modification and drawing. Include malformed records between valid records and verify state recovery/abort behavior as specified.

## Differential corpus

Maintain versioned valid and malformed EMF fixtures with provenance and expected results. Where possible, compare with Windows GDI or an independent reference implementation. Compare semantic traces separately from pixels. Pin OS/build, renderer, fonts, DPI, color profile and comparison tolerances.

## Fuzzing and CI

Fuzz framing, individual decoders, playback, variable-length structures, DIB decoding and stateful sequences. Assert no panic, bounded resource use and no out-of-bounds access. Fuzzing is robustness evidence, not semantic conformance.

Every ledger entry must reference focused test files and stable test names. CI should fail if a required item lacks tests, a referenced test disappears, a new protocol constant is not inventoried, a record has no dispatch/disposition, or a completed item loses evidence.

Run the full Go suite with: go test ./...

Record actual commands and results in PR descriptions. Do not claim tests passed unless they were run.

# Specification audit procedure

## Repeatable audit

1. Pin protocol ID, specification version/date, canonical source and errata.
2. Extract every record table, structure, field, enum, flag, value domain and cross-reference; record section identifiers.
3. Reconcile normative values with source constants and dispatch tables in both directions; detect missing, extra, duplicate and incorrectly valued entries.
4. Trace every record through decoder, validation, playback dispatch, DC/state mutation, object lifecycle and backend operation.
5. Verify field sizes, offsets, counts, alignment, reserved fields, overflow and record-boundary rules.
6. Link focused tests to each requirement; inspect assertions rather than merely checking that a test exists.
7. Classify each item as implemented, spec-defined no-op, reserved/obsolete handling or capability-dependent behavior. Unsupported remains an open gap.
8. Record spec section, source path, test names, disposition, limitations, reviewer and audit date.
9. Re-audit affected entries whenever parser, playback, DC, object model or backend code changes.

## Traceability questions

For every record: where is its layout parsed; which validation rules apply; which handler receives it; what state/drawing effect occurs; what happens in strict and compatibility modes; what happens when a backend lacks a capability; which tests cover valid, invalid, boundary and interaction cases?

For every enum/flag: what values/bits are legal; which are reserved/context-dependent; where are they validated; what behavior do they select; how are invalid combinations handled?

## Automation

Add checks to compare constants, inventory and dispatch in both directions; validate unique IDs and protocol scoping; detect missing source/test references and empty spec links; require explicit disposition for each record; and generate JSON and Markdown reports from the same ledger.

Static checks prove traceability, not semantic correctness. Normative review and behavioral tests remain required. High-risk state, transform, clipping, object-lifetime and raster-operation semantics should receive independent review. Unresolved normative questions block completion.

# Protocol scope and coverage model

## Primary target

The 100% commitment means MS-EMF conformance against a pinned Microsoft Open Specifications baseline. MS-EMF+ is separate and excluded from the MS-EMF numerator and denominator. Reports must filter by protocol.

## Inventory kinds

Track at least records; structures and fields (including nested and variable-length layouts); enumerations and legal values; flags, masks and normative combinations; and reserved, obsolete, deprecated, conditional and capability-dependent values. EMF+ object types and object-data subtypes belong to the separate EMF+ inventory.

A record entry alone does not prove all its fields are covered. Use field-level child entries or a structured field checklist.

## Completion dimensions

| Dimension | Meaning | Evidence |
|---|---|---|
| Inventory | Reconciled to the specification | Spec section and audit |
| Structure | Wire layout and constraints handled | Field-level parser tests |
| Semantics | Normative behavior implemented | State/behavior tests |
| Execution | Correct dispatch/effect or mandated no-op | Playback and observable-effect tests |
| Conformance | Independently verified | Corpus/reference tests |

Track dimensions independently. A record may be structurally complete but semantically incomplete.

## Status vocabulary

- 未审计: not reviewed against normative text.
- 结构完成: required wire fields and constraints implemented and tested.
- 语义完成: normative behavior and side effects implemented.
- 测试完成: required evidence passes.
- 规范 no-op: specification explicitly requires no observable effect; cite and test the rule.
- 不支持: known gap and blocker for 100%.

Do not collapse these dimensions into one status. Extend the existing JSON schema only with a schemaVersion bump and a migration when adding execution status, dispositions, field-level entries or evidence metadata.

## Metrics

For a complete inventory, report structure, semantic, test and execution coverage independently. Overall completion is the number of required items passing every applicable dimension divided by all required items. Unsupported and unaudited items remain in the denominator. A spec-defined no-op counts only for dimensions it actually satisfies.

Before inventoryComplete=true, report counts only and label percentages provisional. Never infer the true denominator from current ledger length.

Every entry should carry a stable ID, protocol, kind/domain, exact spec section, implementation source, focused test names, disposition/rationale and known limitations.

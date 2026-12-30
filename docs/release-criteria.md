# Release criteria: MS-EMF 100%

A release may claim 100% MS-EMF protocol coverage only when every gate passes.

## Scope and inventory

- [ ] Pin the exact MS-EMF specification baseline, source and errata.
- [ ] Inventory every record, structure/field, enum, flag and normative value domain.
- [ ] Review and reproduce inventory reconciliation against the specification.
- [ ] Set inventoryComplete=true only with automated and human audit evidence.
- [ ] Report MS-EMF+ separately and exclude it from the MS-EMF denominator.

## Implementation

- [ ] Every required record has a normative disposition and correct parser/handler or mandated behavior.
- [ ] All required fields, lengths, offsets, counts, reserved values and constraints are handled.
- [ ] Every normative state transition and observable effect is implemented.
- [ ] No unresolved unsupported or silently dropped MS-EMF item remains.
- [ ] Backend capability gaps are explicit and never disguised as protocol no-ops.

## Verification

- [ ] Every required item has focused structure and semantic tests as applicable.
- [ ] Stream interaction and malformed-input tests pass.
- [ ] Fuzz and resource-limit checks pass for relevant paths.
- [ ] Curated real-file corpus passes.
- [ ] Differential/reference results pass or all variances are resolved against the normative spec.
- [ ] CI runs full tests and inventory consistency checks.

## Reporting

- [ ] Structure, semantic, execution and test metrics are reported independently.
- [ ] Every percentage states numerator, denominator, baseline and exclusions.
- [ ] No unaudited item is counted complete.
- [ ] Spec-defined no-op classifications cite normative rules and tests.
- [ ] Known limitations and backend fidelity are reported honestly.

Any missing inventory item, unaudited requirement, unresolved unsupported behavior, absent test evidence, unexplained differential mismatch or silently ignored record blocks the 100% claim. Go line coverage, a complete constant list, fuzz success or parsing a sample corpus cannot independently satisfy these gates.

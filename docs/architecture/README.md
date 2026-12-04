# Architecture

Current implementation contracts for the GoGoClaw runtime. English documents are the source text; each adjacent `.zh.md` is the maintained translation.

## Start Here

1. [Agent Runtime](agent-refactor/README.md): ownership boundaries and invariants.
2. [Turn Lifecycle](turn-lifecycle.md): phase machine and async delivery.
3. [Context Management](agent-refactor/context.md): assembly, budgets, and compaction.
4. [Session System](session-system.md): route-to-session allocation and SQLite persistence.
5. [SubTurn](subturn.md): child-agent isolation, limits, and result delivery.

## Subsystems

- [Steering](steering.md): same-session message injection between tool calls.
- [Routing System](routing-system.md): agent dispatch, session policy, and light/heavy model selection.
- [Runtime Events](runtime-events.md): event envelope, logging filters, and event catalog.
- [Agent Self-Evolution](agent-self-evolution.md): evidence, drafts, approval, publication, and rollback.
- [Evaluation Harness](harness.md): deterministic scenarios, faults, traces, and product-path tests.
- [Hooks](hooks/README.md): synchronous hook architecture; protocol and plugin examples are linked from there.

## Document Scope

`docs/architecture/` describes what the code does now. Historical proposals, migration plans, and investigations live in `docs/design/` or Git history and must not be treated as current behavior without code confirmation.

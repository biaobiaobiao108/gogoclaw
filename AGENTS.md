# GoGoClaw Repository Guide

## Product Boundary

- GoGoClaw is a single-host, private-deployment agent. One trusted instance owns one data directory; multi-tenancy, RBAC, and horizontal scaling are out of scope.
- Production runs only in the container. Local binaries are for development and testing.
- The container/runtime permission boundary is the security boundary. With YOLO enabled, enabled tools execute without additional application approval.
- All agents share one workspace. `sessions/sessions.db` is the canonical store for session facts, Seahorse indexes, scheduler jobs, channel state, skill origins, evolution records, and usage aggregates.

## Architecture

- `cmd/gogoclaw` owns CLI wiring; `pkg/` owns the agent runtime, providers, channels, tools, routing, sessions, MCP, and storage.
- `web/backend` embeds and serves the console; `web/frontend` is React 19 on TanStack Router and Tailwind CSS v4, managed with Bun 1.4.4+.
- Prompt assembly lives in `pkg/agent/context.go` and `pkg/agent/prompt*.go`; phase transitions belong to `turn_coord.go`; pipeline stages execute work without changing phases.
- `ContextManager` owns storage-aware context assembly/compaction. `ContextBuilder` owns the final provider message and system-prompt assembly. Do not duplicate either responsibility elsewhere.
- Workspace `AGENT.md`, `SOUL.md`, `USER.md`, nested `AGENTS.md`, memory, and skills are operator context. They do not override runtime security or the user's explicit instruction.
- Skills are discovered from workspace, global, then builtin roots. Selection uses `name` and `description`; `SKILL.md` bodies load on demand.

## Source Of Truth

- Use code, config structs/defaults, tests, and `docs/architecture/` as current behavior.
- `docs/design/` contains historical proposals and investigations. Do not treat those documents as current architecture unless code confirms them.
- Keep English docs as the base file and update the adjacent `.zh.md` translation in the same change.
- Do not copy command tables, config schemas, provider matrices, or implementation walkthroughs into agent instructions. Put stable detail in its owning doc and link to it.
- Add or keep an instruction only when it is project-specific, non-obvious, and costly to rediscover. Prefer naming, types, tests, lint, and CI over prose.

## Platform And UI

- Only `amd64` and `arm64` are supported. Keep the Makefile and CI architecture gates intact.
- Only Chinese and English locales are maintained.
- Read `DESIGN.md` before UI work. Preserve its tokens, geometry, interaction language, and accessibility requirements.
- Safari is the primary frontend target. On Windows, use the installed global Playwright/browser setup for temporary browser verification without adding project dependencies.

## Verification

- Required for code changes: `make fmt` and `make test`.
- Focused Go runs use `-tags goolm,stdjson`; include `web/backend` when changing launcher APIs.
- Run `go vet -tags goolm,stdjson ./...` when touching production Go code.
- Build the affected artifact: `make build` for the CLI, `make build-launcher` for the console, and `make docker-build` for container changes.
- UI changes require a real browser check in addition to unit tests. Report any validation that could not be performed.

## Delivery

- After verified changes, create a Chinese Conventional Commit immediately, for example `docs(agent): 精简运行时指令`.
- Do not push, tag, release, or deploy unless explicitly requested.
- Keep changes scoped; do not add dependencies, abstractions, generated artifacts, or unrelated documentation.

---
name: skill-creator
description: Create, update, or review GoGoClaw skills. Use when writing a new SKILL.md, turning a repeated workflow into a reusable skill, or organizing scripts, references, and assets for on-demand loading.
---

# Skill Creator

Create skills for another GoGoClaw agent. Keep the trigger metadata precise and the body procedural; omit knowledge the agent can obtain from tools, the repository, or normal model reasoning.

## GoGoClaw Skill Contract

- Shipped skills live in `workspace/skills/<skill-name>/`; installed skills live in `<workspace>/skills/<skill-name>/`.
- `SKILL.md` is required. Keep the directory name equal to the metadata name.
- `name` and `description` are required. Names use ASCII letters, digits, and hyphens (lowercase by convention), with at most 64 characters; descriptions allow at most 1024.
- Skill selection uses `name` and `description`. The generated catalog also carries location/source for diagnostics, but those fields cannot supply missing trigger context. GoGoClaw loads the body only after selection.
- Frontmatter beyond `name` and `description` is ignored by the Go loader. Preserve registry metadata only when another package requires it; do not rely on it at runtime.
- GoGoClaw does not expand `{baseDir}` or similar placeholders. Refer to files relative to the skill, or state that paths are relative to the directory containing `SKILL.md`.
- Do not add README, installation, changelog, or other auxiliary documents inside a skill.

## Design

Use the description for all trigger information: what the skill does and the concrete requests, tools, or contexts that should activate it. Do not put a "when to use" section in the body, because it is unavailable before selection.

Put in `SKILL.md` only the workflow, constraints, and routing needed after activation. Move detailed schemas, format variants, and long examples into `references/`; create `scripts/` only for repeated or fragile executable work; use `assets/` for files consumed by the output.

Prefer one level of references. Link every reference directly from `SKILL.md` and say exactly when to read it. Keep instructions short enough to scan; split by task or variant when the body starts carrying unrelated material.

Match specificity to risk: use judgment-based instructions for open-ended work, parameterized scripts for repeatable workflows, and a fixed script or sequence for fragile operations.

## Workflow

1. Name three realistic user requests that should trigger the skill. If the description would not select the skill for those requests, fix the description before writing the body.
2. Identify the non-obvious procedure, domain facts, and reusable resources needed for those requests. Drop generic programming, writing, and tool-use advice.
3. Create only the required directories:

```text
skill-name/
├── SKILL.md
├── scripts/       # optional
├── references/    # optional
└── assets/        # optional
```

4. Write `SKILL.md` in imperative form. Include exact commands, paths, schemas, failure handling, and verification steps that the agent cannot reliably infer.
5. Test scripts and representative instructions against a real task. Remove unused files and every reference to a file that does not exist.

Minimal `SKILL.md`:

```markdown
---
name: example
description: Perform the specific task. Use when the user asks for trigger one, trigger two, or works with tool-or-format X.
---

# Example

1. Inspect the required input.
2. Run `scripts/example.sh` with the documented arguments.
3. Verify the output and report the concrete result.
```

## Verification

Before finishing:

1. Confirm `SKILL.md` exists and the metadata name matches the directory.
2. Confirm `name` and `description` are valid and the description contains the trigger contexts.
3. Confirm every referenced file exists and no placeholder requires runtime expansion.
4. Run every added script or a representative sample.
5. Test at least one realistic request end to end.
6. For a repository-shipped skill, run `go test -tags goolm,stdjson .` so the onboarding fixture validates the skill.

Revise the skill after real use when it failed to trigger, loaded irrelevant material, omitted a required step, or required rediscovering project behavior.

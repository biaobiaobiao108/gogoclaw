---
name: github
description: Inspect or operate GitHub issues, pull requests, workflows, releases, and API data with the `gh` CLI. Use when the user asks about GitHub state or wants repository operations performed with GitHub CLI.
metadata: {"nanobot":{"emoji":"🐙","requires":{"bins":["gh"]},"install":[{"id":"brew","kind":"brew","formula":"gh","bins":["gh"],"label":"Install GitHub CLI (brew)"},{"id":"apt","kind":"apt","package":"gh","bins":["gh"],"label":"Install GitHub CLI (apt)"}]}}
---

# GitHub

Use `gh` instead of scraping GitHub pages. Run `gh auth status` first when authentication may be missing.

## Rules

- Inside a checked-out repository, let `gh` infer the repository.
- Outside one, pass `--repo owner/repo` or use a full URL.
- Prefer structured output: `--json` with `--jq` for fields, and `--log-failed` for failed workflow logs.
- Read current state before mutation. Do not force-push, merge, close, publish, or delete anything unless the user explicitly asked.
- In this repository, follow `AGENTS.md` and use Chinese Conventional Commit messages.

## Common Queries

```bash
gh pr checks <number> --repo owner/repo
gh pr view <number> --json title,state,author,mergeStateStatus,statusCheckRollup
gh run list --repo owner/repo --limit 10
gh run view <run-id> --repo owner/repo
gh run view <run-id> --repo owner/repo --log-failed
gh issue list --repo owner/repo --json number,title --jq '.[] | "\(.number): \(.title)"'
gh api repos/owner/repo/pulls/<number> --jq '{title, state, user: .user.login}'
```

Use `gh <command> --help` for uncommon flags instead of guessing them.

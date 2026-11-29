---
name: english-repo-hygiene
description: Repository-wide English language consistency playbook for container-ctl: enforces idiomatic English in AGENTS.md, SKILL.md playbooks, code comments, error/log messages, config descriptions, and CI workflows without altering dependencies, identifiers, or UTF-8 test fixtures.
---

# English Repo Hygiene (`container-ctl`)

Use this playbook when auditing or updating text in `container-ctl`. It extends the project-agnostic `english-tech-prose` skill with `container-ctl`-specific paths, legacy `DOCKPULSE_*` invariants, and intentional UTF-8 test fixtures.

## 1. Repository Guardrails

- **Zero dependency changes:** Never add packages to `go.mod` or modify `go.sum` during language hygiene passes.
- **Preserve public contracts & compatibility:** Never rename exported symbols, CLI flags, config paths, or legacy `DOCKPULSE_*` environment variables (`DOCKPULSE_INTERVAL`, `DOCKPULSE_TAB`, `DOCKPULSE_SHOW_SWARM`, `DOCKPULSE_CONFIG`, `DOCKPULSE_SOCKET`, `DOCKPULSE_UNUSED_IMAGES`, `DOCKPULSE_SORT`).
- **Preserve intentional Unicode & UTF-8 fixtures:**
  - Keep TUI glyphs/box-drawing characters (`•`, `│`, `┌`, `└`, `─`, `→`, `↓`, `↑`, `✖`, `●`, `▸`, `█`, etc.) untouched.
  - Keep multi-byte UTF-8 test strings verifying rune handling in `internal/tui/components/text_test.go`, `internal/tui/keys_test.go`, `internal/tui/keys_modals_test.go`, and `internal/tui/shell/keys_test.go` untouched.

---

## 2. Repository Scope

Enforce clear, idiomatic English across `AGENTS.md`, `.agents/skills/*/SKILL.md`, `README.md`, `CONTRIBUTING.md`, Go comments/errors/test diagnostics, `GenerateDefaultConfig` YAML comments, `Makefile`, `.golangci.yml`, `revive.toml`, and `.github/workflows/*.yml`.

---

## 3. Audit & Verification

### Step A — Scan for Non-English Text
Run targeted scans from the repository root to detect stray non-ASCII letters (such as Cyrillic prose or comments) across docs, skills, code, configs, and CI:

```bash
# 1. Check files containing Cyrillic characters (ignore binary screenshots/build artifacts)
grep -rlP '[\p{Cyrillic}]' . --exclude-dir=.git --exclude-dir=dist --exclude-dir=bin --exclude-dir=docs

# 2. Inspect non-ASCII letters across code, skills, configs, and CI
grep -rnP '[\p{L}]' AGENTS.md .agents cmd internal test Makefile .golangci.yml revive.toml .github \
  | grep -P '[^\x00-\x7F]'
```

Review every match and confirm whether each hit is:
- An intentional UI symbol / box-drawing glyph / Unicode rune test fixture (keep untouched), or
- Non-English prose, comment, error string, log line, or workflow text (translate to clear English without changing behavior).

### Step B — Verification Gate
After any edits, run formatting, static checks, and the full race-enabled test suite:

```bash
make fmt
gofmt -l .
go vet ./...
go test -count=1 -race ./...
git diff --exit-code -- go.mod go.sum
```

All commands must exit `0` with clean `gofmt -l .` output and untouched `go.mod` / `go.sum`.

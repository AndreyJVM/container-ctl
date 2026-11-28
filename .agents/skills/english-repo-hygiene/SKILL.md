---
name: english-repo-hygiene
description: Repository-wide English language consistency playbook for container-ctl: enforces idiomatic English in AGENTS.md, SKILL.md playbooks, code comments, error/log messages, config descriptions, and CI workflows without altering dependencies, identifiers, or UTF-8 test fixtures.
---

# English Repo Hygiene (`container-ctl`)

Use this playbook when auditing or updating documentation, skills, code comments, error strings, log messages, configuration files, or CI workflows to keep all repository text in clear, idiomatic English.

## 1. Guardrails

- **Zero dependency changes:** Never add packages to `go.mod` or modify `go.sum` during language hygiene passes.
- **Preserve public contracts & compatibility:** Never rename exported symbols, CLI flags, file paths, or legacy `DOCKPULSE_*` environment variables (`DOCKPULSE_INTERVAL`, `DOCKPULSE_TAB`, `DOCKPULSE_SHOW_SWARM`, `DOCKPULSE_CONFIG`, `DOCKPULSE_SOCKET`, `DOCKPULSE_UNUSED_IMAGES`, `DOCKPULSE_SORT`).
- **Preserve intentional Unicode & UTF-8 fixtures:**
  - Do not alter TUI glyphs/box-drawing characters (`•`, `│`, `┌`, `└`, `─`, `→`, `↓`, `↑`, `✖`, `●`, `▸`, `█`, etc.).
  - Do not alter multi-byte UTF-8 test strings intentionally used to verify rune handling (for example, Unicode `KeyRunes`, `PadLeft`/`PadRight`, or `Truncate` fuzz/unit cases in `internal/tui/components/text_test.go`, `internal/tui/keys_test.go`, `internal/tui/keys_modals_test.go`, `internal/tui/shell/keys_test.go`).

---

## 2. Language Rules

All newly written or audited repository artifacts must use clear, idiomatic English across:
1. **Repository instructions & playbooks:** `AGENTS.md`, `.agents/skills/*/SKILL.md`, and Markdown docs (`README.md`, `CONTRIBUTING.md`).
2. **Source code & tests:** Go doc comments, inline comments, error messages (`errors.New`, `fmt.Errorf`, `FormatCLIError`), user-facing CLI/TUI messages, and test failure diagnostics (`t.Errorf`, `t.Fatalf`).
3. **Configuration & build automation:** sample YAML comments (`GenerateDefaultConfig`), `Makefile` targets/help text, `.golangci.yml`, `revive.toml`, and `.github/workflows/*.yml` step names and shell output.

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

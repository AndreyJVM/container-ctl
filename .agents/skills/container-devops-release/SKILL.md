---
name: container-devops-release
description: DevOps, CI/CD, linter parity, config/output security, and release readiness playbook for container-ctl: verifies CGO_ENABLED=0 builds, Makefile/golangci/revive/CI alignment, govulncheck/CodeQL hygiene, secret-safe config/inspect/log output, and GoReleaser/SLSA release gates.
---

# Container DevOps, Security & Release Playbook (`container-ctl`)

Use this playbook when auditing or updating build tooling (`Makefile`), linter configs, CI workflows, config/socket validation, secret masking, or release readiness in `container-ctl`. It extends the project-agnostic `release-ci-hygiene` and `ci-pipeline-architect` skills with `container-ctl`-specific targets, platforms, and symbols.

## 1. Guardrails (Before Making Changes)

- **Zero dependency creep:** Keep `go.mod` and `go.sum` unchanged and preserve the Go toolchain baseline.
- **Static binary invariant:** All release and CI binary builds (`Makefile`, `.github/workflows/ci.yml`, `.goreleaser.yaml`) must compile with `CGO_ENABLED=0` and stripped symbols (`-ldflags="-s -w -X main.version=..."`).
- **Backward compatibility:** Preserve `DOCKPULSE_*` env vars, default config search order (`XDG_CONFIG_HOME`, `~/.config/container-ctl/config.yaml`, `~/.container-ctl.yaml`, `./container-ctl.yaml`), and public monitor/module facades.
- **Safety & release discipline:** Never disable destructive confirmation prompts, commit real secrets/credentials, or alter `VERSION` / `debian/changelog` / release tags outside an explicit release bump.

---

## 2. Checklists

### Step A — `Makefile`, Linters & CI Parity
1. **No dead `.PHONY` targets:** Every name in `.PHONY` (`Makefile`) must map to a real target (`check`, `test`, `test-race`, `lint`, `vuln`, `fmt`, `build`, `clean`, `release-check`, `snapshot`).
2. **Honest optional-tool behavior:**
   - Mandatory core checks (`gofmt -l .`, `go vet ./...`, `go mod verify`, `go test -count=1 -race ./...`) always run and hard-fail on error.
   - Optional local tools (`revive`, `golangci-lint`, `govulncheck`) must exit non-zero if installed and failing, print an explicit `[SKIP]` diagnostic (not a false "all ok") when absent locally, and fail when `STRICT=1` is passed (`make lint STRICT=1` / `make check STRICT=1`).
3. **Rule & flag sync:**
   - Keep `linters-settings.revive.rules` in `.golangci.yml` synchronized with `revive.toml`.
   - Keep `CGO_ENABLED=0` across `Makefile` (`build`), `.github/workflows/ci.yml` (`Build binary` and Linux/FreeBSD cross-compilation), and `.goreleaser.yaml` (targeting Linux `amd64`/`arm64` servers and best-effort `freebsd/amd64`, with no `darwin`/macOS targets).

### Step B — Config & Socket Security Hygiene
1. **Local socket validation:**
   - `config.NormalizeSocketPath` / `config.Validate` and `engine.resolveLocalUnixSocket` must trim whitespace, reject control characters (`\r`, `\n`, `\x00`), reject non-`unix://` schemes (`tcp://`, `http://`, `ssh://`), enforce `filepath.IsAbs`, and skip directories (`!info.IsDir()`).
2. **Untrusted CWD & permission advisories:**
   - When `LoadConfig("")` auto-discovers `./container-ctl.yaml` (without `--config` or `DOCKPULSE_CONFIG`) or reads a group/world-writable config (`mode&0o022 != 0`), populate `Config.Warnings`.
   - Surface warnings in `--print-config` (`# Warning: ...`) and on `stderr` prior to TUI startup in `cmd/container-ctl/main.go`.
3. **CodeQL / `#nosec` hygiene:**
   - Only use targeted `#nosec` annotations after path cleaning (`filepath.Clean`) and explicit invariants (`!info.IsDir()`, `filepath.IsAbs`).

### Step C — Output & Secret Redaction Hygiene
1. **Inspect & Details views:**
   - Mask environment secrets (`modals.MaskEnvVar`), container `Command` and `Mounts` (`components.MaskSensitiveText`), network/volume `Options` and `Labels` (`components.IsSensitiveKey` + `components.MaskSensitiveText`), and `── RAW DOCKER INSPECT JSON ──` (`components.MaskJSON`).
   - Sanitize `Mounts` and `Last Error` snippets in `internal/tui/views/docker_details.go` without breaking ordinary prose errors or introducing TUI import cycles (keep shared redaction in `internal/tui/components`).
2. **Visible logs & clipboard:**
   - Apply `components.MaskSensitiveText` to visible log lines in `RenderLogsWithMatcher` before truncation/highlighting so leaked `Bearer` tokens, URL credentials, or `password=` flags are obscured without scanning off-screen lines.
3. **Clipboard limits:** Keep OSC 52 writes bounded cleanly (`internal/clipboard` 100 KB limit).

### Step D — Vulnerability Scanning & Release Readiness
1. **Dependency & security checks:**
   - Run `go mod verify` and `make vuln` (`govulncheck ./...` locally when installed; CI runs `golang/govulncheck-action@v1` + `.github/workflows/codeql.yml`).
2. **Pre-release gate:**
   - Confirm `make release-check` reports a clean git working tree and expected `VERSION`.
   - When preparing a release, keep `VERSION` and `debian/changelog` aligned via `make update-changelog` (`update-changelog.sh`), and dry-run packaging with `make snapshot` (`goreleaser release --snapshot --clean --skip=publish --skip=docker`).
   - Verify `.github/workflows/release.yml` retains `actions/attest-build-provenance@v2` coverage for archives, `.deb`/`.rpm`/`.apk` packages, and `checksums.txt`.

---

## 3. Verification Gate

Run from repository root before concluding CI/DevOps/security changes:

```bash
make fmt
gofmt -l .
make lint
make test-race
make check
make build && make clean
git diff --exit-code -- go.mod go.sum
```

Report any `[SKIP]` notices from `make lint` / `make check` explicitly if `revive`, `golangci-lint`, or `govulncheck` are not installed locally.

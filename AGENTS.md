# AGENTS.md

Guide for AI agents and developers working on the **container-ctl** repository (historically known as **Dockpulse**). Repository-specific audit, release, and language playbooks live in `.agents/skills/` and extend any project-agnostic system skills.

---

## 1. Project Overview & Philosophy

**container-ctl** is a fast, lightweight terminal TUI tool for monitoring and managing Docker and Podman (containers, images, Docker Compose, networks, volumes, Docker Swarm, resource pruning, and an embedded interactive shell) on Linux servers.

Core project principles:
- **Zero-bloat & performance**: a single static binary (`CGO_ENABLED=0`, <12 MB) without a heavy Docker SDK; prioritizes direct HTTP communication over a Unix socket with fallback to the `docker`/`podman` CLI.
- **Simplicity & predictability**: an intuitive Bubble Tea TUI, predictable keybindings, and mandatory confirmation prompts for destructive operations (`rm`, `down`, `prune`, `kill`).
- **Clean modularity**: pluggable tab registry (`internal/module`) and strict separation between the engine monitoring layer (`internal/monitor`) and the presentation layer (`internal/tui`).
- **Honest, resilient error handling**: the application must start cleanly and degrade gracefully when the daemon is stopped, Docker is missing, permissions are insufficient, timeouts occur, command output is empty, or terminal dimensions are extreme.
- **Planned roadmap (Linux)**: future **LXC** container monitoring and lifecycle support for Linux servers (planned as a modular backend under `internal/monitor` and `internal/module`; not yet implemented).

> **Naming note:** the project was renamed from **Dockpulse** to **container-ctl**, but the `DOCKPULSE_*` environment variables (`DOCKPULSE_INTERVAL`, `DOCKPULSE_TAB`, `DOCKPULSE_SHOW_SWARM`, `DOCKPULSE_CONFIG`, `DOCKPULSE_SOCKET`, `DOCKPULSE_UNUSED_IMAGES`, `DOCKPULSE_SORT`) are preserved for backward compatibility.

---

## 2. Tech Stack & Repository Layout

### Tech Stack & Dependencies (`go.mod`)
- **Language**: Go `1.27.4` (targets Linux `amd64`/`arm64` servers, plus best-effort `freebsd/amd64` cross-compilation with `CGO_ENABLED=0`; macOS/Darwin is not supported).
- **TUI & Terminal**:
  - `github.com/charmbracelet/bubbletea` + `github.com/charmbracelet/lipgloss`
  - `github.com/charmbracelet/x/vt`, `github.com/charmbracelet/x/xpty`, `github.com/charmbracelet/x/term` (embedded PTY shell and TTY detection)
  - `github.com/aymanbagabas/go-osc52/v2` (OSC 52 clipboard integration)
- **Configuration**: `gopkg.in/yaml.v3`
- **Test dependencies**: `github.com/creack/pty` (used in `test/e2e/cli_test.go`)

### Directory Structure
```text
cmd/container-ctl/              # Entry point (main.go), CLI flags, config loading, TUI bootstrap
internal/
├── config/                     # Config discovery, loading, validation, config.yaml generation, DOCKPULSE_* env vars
├── module/                     # Pluggable tab/module registry (ordering, visibility, titles)
├── clipboard/                  # OSC 52 clipboard writer (100 KB cap and tmux/screen detection)
├── monitor/                    # Monitoring facade (monitor.go) and domain subpackages
│   ├── docker/
│   │   ├── engine/             # Socket discovery, pooled Unix-socket http.Client, CLI runner
│   │   ├── types/              # Domain models, statuses, health/exit-code parsing
│   │   ├── operations/         # Container operations: start/stop/restart/kill/rm, inspect, logs, stats, exec
│   │   └── resources/          # Images, networks, volumes, system df, byte size formatting
│   ├── compose/                # Compose stack grouping, logs, and lifecycle via CLI/fallback
│   ├── swarm/                  # Swarm nodes/services/tasks monitoring, logs, scale
│   └── prune/                  # Cleanup for containers, images, volumes, and build cache
├── tui/                        # Bubble Tea model, Update/View, keybindings
│   ├── actions/                # tea.Cmd wrappers and batch operations
│   ├── components/             # Reusable UI widgets & helpers (gauge, text truncation, viewport, redaction)
│   ├── filter/                 # List filtering and sorting
│   ├── modals/                 # Modals (logs + regex highlight, inspect + MaskEnvVar, prune, exec, confirm, help)
│   ├── shell/                  # Embedded PTY terminal session and key mapping
│   ├── theme/                  # Lip Gloss styles and colors
│   └── views/                  # Tab views, header, footer, and container details card
└── testutil/                   # Shared test fixtures, builders, and assertions
test/
├── e2e/                        # E2E tests for TUI state, resilience, and PTY CLI sessions
└── integration/                # Live tests against a real Docker daemon (auto-skipped without a socket)
debian/, .goreleaser.yaml       # Packaging (.deb/.rpm/.apk) and release automation
```

---

## 3. Build, Run, and Verification Commands

### Working Commands
```bash
# Build static binary ./container-ctl
make build
# equivalent: CGO_ENABLED=0 go build -ldflags="-s -w -X main.version=v$(cat VERSION)" -o container-ctl ./cmd/container-ctl

# Run locally
make run

# Run all tests (including E2E and integration with auto-skip)
make test

# Run tests with the race detector (matches CI)
make test-race
# equivalent: go test -count=1 -race ./...

# Run internal unit tests without E2E PTY builds
go test -race ./cmd/... ./internal/...

# Formatting, lint, and security checks
make fmt          # gofmt -w -s .
go vet ./...
make lint         # gofmt -l . + go vet ./... + revive/golangci-lint if installed (STRICT=1 fails if missing)
make vuln         # govulncheck ./... if installed (STRICT=1 fails if missing)
make check        # go mod verify + lint + test-race + vuln
```

### Tooling Notes & Constraints
- **`STRICT=0` vs `STRICT=1` in `Makefile`**: mandatory checks (`gofmt -l .`, `go vet ./...`, `go mod verify`, `make test-race`) always fail on error. Optional local tools (`revive`, `golangci-lint`, `govulncheck`) fail when present and reporting issues, print an explicit `[SKIP]` notice when missing (`STRICT=0`), or fail immediately if `STRICT=1`.
- **`.golangci.yml` & CI**: `.golangci.yml` enables `govet`, `errcheck`, `staticcheck`, `unused`, `gosimple`, `ineffassign`, `revive`, `misspell`, and `gofmt` (synchronized with `revive.toml`). In `.github/workflows/ci.yml`, `lint` runs `gofmt`, `go mod verify`, `go vet`, and `revive`, while `security` runs `govulncheck` and CodeQL runs via `.github/workflows/codeql.yml`.
- **No standalone `gosec` target in `Makefile`**: targeted `#nosec` annotations are maintained in code alongside CodeQL scanning in CI.

---

## 4. Architectural Invariants & Code Quality Standards

### Module Boundaries & Data Flow
1. **Unidirectional dependencies**: `cmd` -> `internal/tui` -> `internal/monitor` -> `internal/monitor/docker/{operations,resources}` -> `engine` / `types`. Packages under `internal/monitor/**` **must never** import `internal/tui/**` or write directly to `os.Stdout`/`os.Stderr`.
2. **Non-blocking Bubble Tea event loop**:
   - `Init()` and `Update()` must never execute synchronous network calls or CLI invocations. Dispatch all I/O asynchronously via `tea.Cmd`.
   - `views/**` and `modals/**` may only perform pure formatting and rendering from supplied state/context.
3. **Standard Docker operation path**:
   - Prefer an HTTP request over the Unix socket (`engine.SocketClientFactory`), falling back to the CLI (`engine.DockerCLIRunner`) only when no socket is available or the socket endpoint is unsupported.
   - Never mask explicit 4xx/5xx API errors (such as `404`, `409`, `403`) with a silent fallback to CLI.
   - Use a **fresh** `context.WithTimeout` for each phase (socket call and CLI fallback separately) so socket latency/timeout does not break the fallback.

### Reliability, Errors & Resource Limits
4. **No empty or swallowed errors**:
   - On CLI failures (`CombinedOutput` / bounded buffers), always check whether output is empty before wrapping it into an error (use `engine.FormatCLIError` or preserve `%w` / exit reason).
   - Distinguish environment states (`not_installed`, `stopped`, `permission denied`, `timeout`); never replace actionable diagnostics with a generic status when the cause is known.
5. **Memory & goroutine bounds**:
   - Cap reads on potentially large streams (`resp.Body` for logs, inspect, and API responses) using `io.LimitReader` / `engine.ReadLimited` or line-based caps (`MaxLogReadBytes`, `MaxAPIResponseBytes`, `MaxErrorBodyBytes`).
   - Do not spawn unbounded goroutines; ensure periodic polling handles overlapping slow ticks safely.
6. **UI resilience**:
   - Every screen and modal must render without panics on negative/zero terminal dimensions, empty data, and out-of-range cursor indices (see `test/e2e/resilience_test.go`).

### Security
7. **CLI arguments, URLs & paths**:
   - Pass external/user-supplied identifiers to `exec.CommandContext` as discrete arguments (use `--` when leading dashes could be interpreted as flags); never build shell command strings from untrusted container/image/volume names.
   - Escape Docker Engine API HTTP path segments with `url.PathEscape`.
   - Normalize and validate config and socket paths (`filepath.Clean`, absolute Unix socket checks, rejecting control characters and non-`unix://` schemes).
8. **Secrets & clipboard**:
   - Never expose unmasked secrets in environment lists, inspect views, details cards, or visible logs; use and extend `modals.MaskEnvVar`, `components.MaskSensitiveText`, and `components.MaskJSON` (covering raw JSON, container commands, mounts, driver options, and error snippets).
   - Never log or commit real tokens, keys, or environment dumps.

### Code Cleanliness, Language & Testing
9. **Minimal abstractions & duplication**:
   - Do not introduce trivial pass-through wrappers or duplicate constants across packages (`tui`, `filter`, `config`).
   - Prefer `--format '{{json .}}'` over fragile `strings.Split` on `|` or `\t` when adding or updating CLI parsers.
10. **Language consistency**:
    - All repository documentation (`AGENTS.md`, `.agents/skills/*/SKILL.md`), code comments, error strings, log messages, configuration descriptions, and CI workflow metadata must be written in clear, idiomatic English (preserving legacy `DOCKPULSE_*` env vars, CLI flags, and intentional multi-byte UTF-8 test fixtures).
11. **Testability & race safety**:
    - Cover new logic with unit/e2e tests and verify with `go test -count=1 -race ./...`.
    - Tests that swap global package hooks (`DockerSocketFinder`, `DockerCLIRunner`, `SetComposeCommandRunnerForTesting`, etc.) or mutate `os.Chdir` / env vars must **not** call `t.Parallel()`.
    - Always check `gofmt -l .` and `go vet ./...`.
12. **Commit style**:
    - Conventional Commits (`feat(scope): ...`, `fix(scope): ...`, `refactor(scope): ...`, `test(scope): ...`, `docs: ...`, `chore: ...`); see `CONTRIBUTING.md` and `commit-template.txt`.

---

## 5. Actions Forbidden Without Explicit Approval

- **Do not add new dependencies to `go.mod`** (especially Docker Go SDK or heavy CLI/TUI frameworks) and do not change the minimum Go version.
- **Do not rename the project/module/binary**, change default config paths (`~/.config/container-ctl/config.yaml`, `./container-ctl.yaml`), or remove backward compatibility with `DOCKPULSE_*` environment variables.
- **Do not make sweeping changes to public contracts or facades** (`internal/monitor/monitor.go`, `internal/monitor/docker/facade.go`, `internal/module`) without a dedicated refactoring task.
- **Do not disable or weaken destructive-action confirmations** (removing containers/images/networks/volumes, `compose down`, `prune`, `kill`) or alter core keybindings unless explicitly requested.
- **Do not modify release and CI/CD infrastructure** (`.goreleaser.yaml`, `debian/*`, `.github/workflows/*`, `VERSION`, `install.sh`, `update-changelog.sh`) as part of routine code tasks.
- **Do not run mutating Docker operations in tests or scripts** against the user's live daemon.
- **Do not leave temporary/experimental code or commented-out blocks** in production packages.

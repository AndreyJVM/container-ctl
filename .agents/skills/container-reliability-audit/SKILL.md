---
name: container-reliability-audit
description: Repeatable reliability and DevOps audit playbook for container-ctl: verifies bounded stream/CLI reads, socket vs CLI timeout isolation, contextual CLI/HTTP errors, structured JSON CLI parsing, TUI non-blocking I/O, and race-safe tests without adding dependencies.
---

# Container Reliability Audit (`container-ctl`)

Use this playbook when auditing existing packages (`internal/monitor/**`, `internal/tui/**`) or adding new Docker, Podman, Compose, Swarm, or planned Linux LXC operations. It extends the project-agnostic `code-reliability-io` skill with `container-ctl`-specific symbols, boundaries, and verification commands.

## 1. Guardrails (Before Making Changes)

- **Zero new dependencies:** Do not add packages to `go.mod` or change the Go toolchain version.
- **Module boundaries:** Keep imports strictly unidirectional (`cmd` -> `internal/tui` -> `internal/monitor` -> `internal/monitor/docker/{operations,resources}` -> `engine`/`types`). Never import `internal/tui` or write to `os.Stdout`/`os.Stderr` from `internal/monitor/**`.
- **Compatibility:** Preserve `DOCKPULSE_*` env vars, default config paths, public monitor/docker facades, hotkeys, and destructive-action confirmation prompts.
- **Live safety:** Tests must mock `DockerSocketFinder`, `SocketClientFactory`, `DockerCLIRunner`, or `SetComposeCommandRunnerForTesting` rather than mutating a user's live daemon.

---

## 2. Step-by-Step Audit Checklist

### Step A — Bounded Reads & Memory Caps
Verify no daemon HTTP body, log stream, or CLI command output can grow without bound:
1. Socket JSON/text reads use `engine.ReadLimited(resp.Body, engine.MaxAPIResponseBytes)` or `io.LimitReader(..., engine.MaxAPIResponseBytes)` before `json.NewDecoder` / `io.ReadAll`.
2. HTTP error diagnostics cap body reads with `engine.ReadHTTPError(resp)` (`MaxErrorBodyBytes = 64 KiB`).
3. Log streams (`DemuxDockerLogs`, `compose`, `swarm`) cap reads at `engine.MaxLogReadBytes` (4 MiB) and emit an explicit truncation notice when exceeded.
4. Direct `exec.CommandContext` calls that may return logs or large output use bounded writers (e.g., `cappedBuffer`) instead of unbounded `CombinedOutput()`.

### Step B — Timeout Isolation & Context Hygiene
Verify each I/O phase has an independent, bounded deadline:
1. Socket attempt and CLI fallback each create a **fresh** `context.WithTimeout(...)` so socket latency or timeout does not exhaust the fallback budget.
2. When falling back from one CLI binary to another (e.g., `docker compose` -> `docker-compose`), check `ctx.Err() == nil` first and give the fallback its own fresh timeout.
3. No production `http.NewRequestWithContext` or `exec.CommandContext` uses bare `context.Background()` without a timeout.

### Step C — Predictable Errors (No Empty or Masked Failures)
Verify failures always explain **operation**, **target**, and **reason/exit code**:
1. Wrap failed CLI calls with `engine.FormatCLIError(op, target, out, err)` so empty `CombinedOutput` still reports the underlying error (`%w`).
2. Wrap non-2xx socket responses with `engine.ReadHTTPError(resp)` and **do not** silently fall back to CLI on explicit 4xx/5xx API errors (such as `404` or `409`).
3. Distinguish missing binaries (`exec.ErrNotFound`), stopped daemon, permission denied, and `context.DeadlineExceeded`.

### Step D — Structured CLI Output Parsing
Verify CLI list/inspect fallbacks avoid fragile delimiter splitting:
1. Prefer `--format '{{json .}}'` over `strings.Split` / `strings.SplitN` on `|` or `\t`.
2. Handle empty/whitespace CLI output cleanly (empty slice, `nil` error).
3. Return explicit parse errors on malformed JSON lines rather than silently dropping corrupted output.
4. Where Docker CLI emits string booleans/labels/sizes while Podman or mocks may emit native JSON types or arrays, accept both cleanly (`flexBool`, `flexLabels`, `flexSize`, `decodeJSONLines`).

### Step E — TUI Responsiveness, Security & Test Discipline
1. `Init()` and `Update()` must dispatch all Docker/CLI I/O asynchronously via `tea.Cmd`; never call `monitor.*` synchronously in key handlers or `views/**`.
2. Compile heavy objects (e.g., log search `regexp.Regexp` via `modals.CompileLogMatcher` / `NewLogMatcher`) outside per-line or per-frame render loops.
3. Pass user/container identifiers to `exec.CommandContext` as discrete arguments (never `sh -c` string concatenation); escape HTTP path segments with `url.PathEscape`; normalize paths with `filepath.Clean`; mask sensitive env vars via `modals.MaskEnvVar`.
4. Tests that mutate global hooks (`DockerSocketFinder`, `DockerCLIRunner`, `SetComposeCommandRunnerForTesting`) must **not** call `t.Parallel()`.

---

## 3. Quick Grep Probes

Run targeted searches from the repository root to surface common regressions:

```bash
# Unbounded reads or raw CombinedOutput calls
grep -rnE "io\.ReadAll|CombinedOutput" internal/

# Fragile delimiter parsing in CLI fallbacks
grep -rnE 'strings\.SplitN?\(.*(\"\||\"\\t\")' internal/monitor/

# Untimed contexts in production code
grep -rn "context\.Background()" internal/ | grep -v "_test\.go:"
```

---

## 4. Verification Gate

Before concluding any reliability change, run the full check suite from the repository root:

```bash
make fmt
gofmt -l .
go vet ./...
go test -count=1 -race ./...
make lint
make build && make clean
git diff -- go.mod go.sum
```

All commands must exit `0` (`go.mod` and `go.sum` untouched). If `revive` is not installed locally, note that `make lint` only ran `gofmt` and `go vet`.

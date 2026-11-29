# Design Note: Sensitive-Data Sanitization & AI-Safe Export

> **Status:** Proposed design (not yet implemented). Designed for **container-ctl** post-`v0.23.1` with zero external dependencies (`go.mod` / `go.sum` unchanged).

## 1. Motivation & Problem Statement

Operators frequently copy container logs, `docker inspect` JSON, or error snippets from **container-ctl** to share in bug reports, team chats, or AI debugging assistants.

Today, **container-ctl** already masks secrets in interactive display paths (`components.MaskSensitiveText`, `components.MaskJSON`, `modals.MaskEnvVar` across details cards, inspect modals, and visible log lines). However, three gaps remain for safe external/AI sharing:

1. **Non-secret infrastructure identifiers still leak:** private/public IPv4 & IPv6 addresses, host usernames, home/workspace paths (`/home/<user>/...`), and internal hostnames are left unredacted.
2. **Irreversible masking breaks correlation:** replacing every secret or host with `******` makes it impossible to tell whether two log lines reference the same IP, user, or host.
3. **Clipboard bypass in log viewer:** pressing `y` in `ModalLogs` (`internal/tui/keys_modals.go`) currently copies raw `m.logsLines` without passing through `MaskSensitiveText` or summarizing what was copied safely in the toast.

---

## 2. Design Goals & Guardrails

- **Zero new dependencies:** use only the Go standard library (`regexp`, `net/netip`, `net/url`, `strings`, `os`, `path/filepath`).
- **100% local & offline:** no external AI APIs or network calls; all sanitization happens locally before clipboard or disk output.
- **Bounded & non-blocking:** enforce hard input caps (`MaxSanitizeBytes = 4 MiB`, matching `engine.MaxLogReadBytes`), precompile regexes once at package init, and dispatch file exports asynchronously via `tea.Cmd`.
- **Idempotent & correlation-preserving:** running sanitization multiple times must not double-garble placeholders, while indexed placeholders (`<IP_1>`, `<USER_1>`) preserve debugging structure.
- **Unidirectional architecture:** core sanitization lives in `internal/tui/components` (or a pure helper imported by `modals`/`actions`/`tui`), never imported by `internal/monitor`.

---

## 3. Package Layout & Public API

Extend [`internal/tui/components/redact.go`](../internal/tui/components/redact.go) (and add focused unit/fuzz tests in `redact_test.go`):

```go
package components

type RedactMode int

const (
	// ModeStrict replaces sensitive values irreversibly (****** / [REDACTED]).
	ModeStrict RedactMode = iota
	// ModeIndexed replaces values with deterministic per-run placeholders (<IP_1>, <USER_1>, <SECRET_1>).
	ModeIndexed
)

type SanitizeCategory string

const (
	CategorySecret   SanitizeCategory = "secret"
	CategoryIP       SanitizeCategory = "ip"
	CategoryUserPath SanitizeCategory = "user_path"
	CategoryHost     SanitizeCategory = "host"
)

type SanitizeOptions struct {
	Mode             RedactMode
	RedactSecrets    bool // default: true
	RedactIPs        bool // default: true
	RedactUserPaths  bool // default: true
	RedactHostnames  bool // optional: internal/FQDN hosts
	PreserveLoopback bool // default: true (keep 127.0.0.1, ::1, localhost)
	MaxBytes         int  // default: 4 MiB (0 uses default cap)
}

type SanitizeResult struct {
	Text          string
	Counts        map[SanitizeCategory]int
	TotalRedacted int
	Truncated     bool
}

func DefaultAISafeOptions() SanitizeOptions
func SanitizeText(input string, opts SanitizeOptions) SanitizeResult
func SanitizeLines(lines []string, opts SanitizeOptions) ([]string, SanitizeResult)
func SanitizeJSON(rawJSON string, opts SanitizeOptions) SanitizeResult
func (r SanitizeResult) Summary() string // e.g. "redacted: 2 secrets, 3 IPs, 1 user path"
```

---

## 4. Detection Categories & Pipeline Order

To avoid overlapping regex replacements and broken URLs, run sanitization in a deterministic ordered pipeline with a per-call mapping table (`map[string]string` per category):

1. **Bounds check:** if `len(input) > maxBytes`, slice safely on a UTF-8 boundary, append `\n... [truncated before sanitization]`, and set `Truncated = true`.
2. **Multi-line & high-risk secret patterns (first pass):**
   - PEM private key blocks (`-----BEGIN [A-Z0-9 ]*PRIVATE KEY----- ... -----END ...-----`) -> `<PRIVATE_KEY_N>` / `[REDACTED_KEY]`.
   - Known token prefixes (`ghp_`, `github_pat_`, `glpat-`, `xox[baprs]-`, `AKIA[0-9A-Z]{16}`, JWT `eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`).
3. **Structured credentials & URLs (extending existing logic):**
   - `RedactURLCredentials`: redact embedded `user:pass@` inside URLs while preserving scheme, path, and query structure so step 5 can still sanitize an IP/host inside the URL cleanly.
   - `Bearer` / `Basic` headers, `IsSensitiveKey`-matched `key=value` and `--flag value` pairs.
   - In `ModeIndexed`, map identical secret values within the same export to the same `<SECRET_N>` token (without storing secrets beyond the single `SanitizeText` call).
4. **Usernames & home paths:**
   - Match `/home/<user>` and `/Users/<user>` path prefixes -> `/home/<USER_1>`, `/Users/<USER_1>` (preserving trailing relative paths like `/home/<USER_1>/app/config.yaml`).
   - Optionally redact explicit `user=<name>` / `username=<name>` fields -> `username=<USER_1>`.
5. **IPv4 & IPv6 addresses (validated with `net/netip`):**
   - Scan candidate tokens and validate via `netip.ParseAddr` (splitting optional `:port` or `/prefix` CIDR suffix first) instead of relying purely on regexes.
   - This eliminates false positives on version strings (`v1.2.3.4`), timestamps, or floating-point numbers.
   - When `PreserveLoopback` is true, leave `127.0.0.1`, `::1`, and `0.0.0.0` intact; otherwise map each unique IP to `<IP_1>`, `<IP_2>` (or `<IP_1>:8080`, `<IP_1>/24`) in `ModeIndexed` or `***` in `ModeStrict`.
6. **Optional internal hostnames (`RedactHostnames`):**
   - Match internal suffixes (`.local`, `.internal`, `.lan`, `.corp`) and URL hosts that are not `localhost` -> `<HOST_1>`.
7. **Idempotency guard:**
   - Skip tokens matching `<(SECRET|IP|USER|HOST|PRIVATE_KEY)_[0-9]+>`, `[REDACTED]`, `******`, and `xxxxx` so re-running `SanitizeText(res.Text, opts)` returns identical text and `TotalRedacted == 0`.

---

## 5. TUI Actions, Clipboard & Export Integration

### A. Clipboard (`internal/tui/keys_modals.go` & `internal/tui/tui.go`)
- **Fix raw log copy:** route `[y]` in `ModalLogs` through `components.MaskSensitiveText` at minimum, and add `[S]` / `[Y]` ("Copy AI-safe / sanitized") in `ModalLogs` and `ModalInspect` using `components.SanitizeLines` / `components.SanitizeJSON` with `DefaultAISafeOptions()`.
- **Safe toast notifications:** update `Model.copyToClipboard` (`internal/tui/tui.go`) so multi-line or sanitized copies display a bounded confirmation toast (e.g., `Copied 120 lines (redacted: 2 secrets, 4 IPs)`), never dumping multi-line or raw secret-bearing text into the toast bar.
- **OSC 52 limit handling:** when payload exceeds `clipboard.DefaultMaxClipboardSize` (100 KiB), surface an actionable hint suggesting file export (`[W]`).

### B. Asynchronous File Export (`internal/tui/actions/` + `internal/tui/commands.go`)
- Add `ExportSanitizedCmd(filenameHint, header string, payload string) tea.Cmd` so disk writes run off the Bubble Tea render loop.
- Validate and normalize the export directory (`filepath.Clean`, reject control chars, create with `0o700`, write file with `0o600` permissions, collision-safe timestamped name under `$XDG_STATE_HOME/container-ctl/exports/` or current dir fallback).
- Prepend a compact metadata header:
  ```text
  # container-ctl sanitized export (mode=indexed)
  # Target: <name> (<short-id>)
  # Summary: redacted 2 secrets, 3 IPs, 1 user path
  ```
- **Optional Diagnostics Bundle:** combine masked container inspect summary (`BuildInspectLines`), sanitized tail logs, and sanitized `ErrorSnippet` into one self-contained text export ready for GitHub issues or AI troubleshooting.

---

## 6. Verification & Testing Plan

- **Unit tests (`internal/tui/components/redact_test.go`):**
  - Secret, URL credential, PEM, JWT, IPv4/IPv6 + port/CIDR, loopback preservation, `/home/<user>` path preservation, and `ModeIndexed` vs. `ModeStrict` determinism.
  - Non-IP false-positive tests (`v0.23.1`, `1.2.3.4` inside semver/image tags, timestamps).
  - Idempotency check: `SanitizeText(first.Text, opts).TotalRedacted == 0`.
  - Input size cap (`MaxBytes`) truncation behavior.
- **TUI & action tests (`internal/tui/keys_modals_test.go`, `internal/tui/actions/`):**
  - Mock `clipboard.SetOutputWriter` (serialized with `clipboard.TestLock()`, no `t.Parallel()`) to verify `ModalLogs` and `ModalInspect` sanitized copy never leaks raw IPs, tokens, or usernames and enforces the 100 KiB limit.
  - Export command test verifying `0o600` file permissions and valid summary header in `t.TempDir()`.
- **Fuzzing & race check:** add `FuzzSanitizeText` and verify the full suite with `make check` (`go mod verify`, `gofmt -l .`, `go vet ./...`, `go test -count=1 -race ./...`).
